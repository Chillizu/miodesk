package extplugins

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestManifestGrantsAndPermissions(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "p.json")
	m := Manifest{ID: "dsh", Command: "/usr/bin/true", Tools: []Grant{{Name: "dsh_read", Permission: "read"}}}
	b, _ := json.Marshal(m)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(path, false); err != nil {
		t.Fatal(err)
	}
	m.Tools = append(m.Tools, Grant{Name: "dsh_send", Permission: "write"})
	b, _ = json.Marshal(m)
	_ = os.WriteFile(path, b, 0600)
	if _, err := loadManifest(path, false); err == nil {
		t.Fatal("write grant bypassed global write gate")
	}
	if _, err := loadManifest(path, true); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0666); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(path, true); err == nil {
		t.Fatal("world-writable plugin manifest accepted")
	}
}
func TestManifestValidation(t *testing.T) {
	base := Manifest{ID: "mio", Command: "/bin/true", Tools: []Grant{{Name: "ok", Permission: "read"}}}
	if err := validateManifest(base, false); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Manifest){
		func(m *Manifest) { m.ID = "../bad" },
		func(m *Manifest) { m.Command = "sh -c echo" },
		func(m *Manifest) { m.Tools[0].Permission = "exec" },
		func(m *Manifest) { m.Tools = append(m.Tools, m.Tools[0]) },
		func(m *Manifest) { m.Tools = nil },
		func(m *Manifest) { m.Tools[0].Name = "path/escape" },
	} {
		m := base
		m.Tools = append([]Grant(nil), base.Tools...)
		mutate(&m)
		if err := validateManifest(m, false); err == nil {
			t.Fatalf("unsafe manifest accepted: %#v", m)
		}
	}
}
func TestNoPluginStartupWhenDirectoryInsecure(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0777); err != nil {
		t.Fatal(err)
	}
	mgr := Load(t.Context(), dir, false)
	if len(mgr.Plugins) != 0 || len(mgr.Tools) != 0 {
		t.Fatal("unsafe directory loaded")
	}
	mgr.Close()
}

func TestReadGrantRequiresReadOnlyAdvertisement(t *testing.T) {
	read := Grant{Name: "scan", Permission: "read"}
	write := Grant{Name: "send", Permission: "write"}
	if grantMatchesTool(read, &mcp.Tool{Name: "scan"}) {
		t.Fatal("missing annotation accepted")
	}
	if grantMatchesTool(read, &mcp.Tool{Name: "scan", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false}}) {
		t.Fatal("mutating tool exposed as read")
	}
	if !grantMatchesTool(read, &mcp.Tool{Name: "scan", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}) {
		t.Fatal("valid read hint rejected")
	}
	if !grantMatchesTool(write, &mcp.Tool{Name: "send"}) {
		t.Fatal("write grant rejected despite global approval")
	}
}
func TestNamespacedToolAliasesMustBeUnique(t *testing.T) {
	manager := &Manager{Tools: []Tool{{Name: "a__b__c"}}}
	if !manager.hasAlias("a__b__c") {
		t.Fatal("duplicate tool name permitted")
	}
	if manager.hasAlias("a__other") {
		t.Fatal("different tool name rejected")
	}
}

// Run a real stdio server in a child test process; no external dependencies.
func TestPluginFixture(t *testing.T) {
	if len(os.Args) == 0 || os.Args[len(os.Args)-1] != "miodesk-fixture" {
		return
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	mcp.AddTool(srv, &mcp.Tool{Name: "scan", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, struct{}, error) {
		return nil, struct{}{}, nil
	})
	mcp.AddTool(srv, &mcp.Tool{Name: "crash", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, struct{}, error) {
		os.Exit(7)
		return nil, struct{}{}, nil
	})
	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestPluginRetainsOnlyUsableSessions(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"missing", "scan"} {
		t.Run(name, func(t *testing.T) {
			mgr := &Manager{}
			defer mgr.Close()
			mgr.loadOne(t.Context(), Manifest{ID: "fixture", Command: exe, Args: []string{"-test.run=^TestPluginFixture$", "--", "miodesk-fixture"}, Tools: []Grant{{Name: name, Permission: "read"}}})
			want := 0
			if name == "scan" {
				want = 1
			}
			if len(mgr.sessions) != want || len(mgr.Plugins) != want || len(mgr.Tools) != want {
				t.Fatalf("sessions=%d plugins=%d tools=%d want=%d", len(mgr.sessions), len(mgr.Plugins), len(mgr.Tools), want)
			}
			if want == 1 {
				if mgr.Status()[0].State != "connected" {
					t.Fatal("plugin not connected")
				}
				if _, err := mgr.Tools[0].Call(t.Context(), nil); err != nil {
					t.Fatal(err)
				}
			}
			mgr.Close()
			mgr.Close()
			if want == 1 {
				if mgr.Status()[0].State != "disconnected" {
					t.Fatal("plugin still connected")
				}
				if _, err := mgr.Tools[0].Call(t.Context(), nil); err == nil {
					t.Fatal("disconnected call succeeded")
				}
			}
			if len(mgr.sessions) != 0 {
				t.Fatal("sessions retained after close")
			}
		})
	}
}

func TestPluginEnvironmentNeverInheritsImplicitly(t *testing.T) {
	empty := pluginEnv(func(string) (string, bool) { return "", false })
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected explicit empty environment: %#v", empty)
	}
	values := map[string]string{"HOME": "/fixture", "XDG_DATA_HOME": "/data", "PRIVATE_TOKEN": "not-for-child"}
	got := pluginEnv(func(k string) (string, bool) { v, ok := values[k]; return v, ok })
	if len(got) != 2 || got[0] != "HOME=/fixture" || got[1] != "XDG_DATA_HOME=/data" {
		t.Fatalf("unexpected environment: %#v", got)
	}
}

func TestPluginUnexpectedDisconnect(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	mgr := &Manager{}
	defer mgr.Close()
	mgr.loadOne(t.Context(), Manifest{ID: "fixture", Command: exe, Args: []string{"-test.run=^TestPluginFixture$", "--", "miodesk-fixture"}, Tools: []Grant{{Name: "crash", Permission: "read"}, {Name: "scan", Permission: "read"}}})
	if len(mgr.Tools) != 2 {
		t.Fatalf("unexpected tools: %d", len(mgr.Tools))
	}
	if _, err := mgr.Tools[0].Call(t.Context(), nil); err == nil {
		t.Fatal("crashed call succeeded")
	}
	deadline := time.Now().Add(2 * time.Second)
	for mgr.Status()[0].State != "disconnected" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if mgr.Status()[0].State != "disconnected" {
		t.Fatal("disconnect not observed")
	}
	if _, err := mgr.Tools[1].Call(t.Context(), nil); err == nil {
		t.Fatal("disconnected call succeeded")
	}
}
