package service

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUnitPathFollowsXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/custom/cfg")
	path, err := UnitPath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join("/custom/cfg", "systemd", "user", "miodesk.service")
	if path != want {
		t.Errorf("UnitPath = %q, want %q", path, want)
	}
}

func TestTunnelUnitPathFollowsXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/custom/cfg")
	path, err := TunnelUnitPath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join("/custom/cfg", "systemd", "user", "miodesk-tunnel.service")
	if path != want {
		t.Errorf("TunnelUnitPath = %q, want %q", path, want)
	}
}

func TestTunnelUnitContent(t *testing.T) {
	content := TunnelUnitContent("/home/me/.local/bin/tunnel-client", "/home/me/.config/tunnel-client", "miodesk")
	if strings.Contains(content, "network-online.target") {
		t.Fatal("user network-online.target is not an effective network-readiness gate")
	}
	for _, want := range []string{
		"Description=miodesk OpenAI Secure MCP Tunnel",
		"After=miodesk.service",
		"ExecStart=/home/me/.local/bin/tunnel-client run --profile-dir /home/me/.config/tunnel-client --profile miodesk",
		"Restart=always",
		"UMask=0077",
		"NoNewPrivileges=true",
		"PrivateTmp=true",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("tunnel unit missing %q:\n%s", want, content)
		}
	}
	for _, dependency := range []string{"Requires=miodesk.service", "PartOf=miodesk.service", "Wants=miodesk.service"} {
		if strings.Contains(content, dependency) {
			t.Errorf("optional tunnel must not be tied to the Core unit by %s", dependency)
		}
	}
	quoted := TunnelUnitContent("/opt/Tunnel Client/tunnel-client", "/home/me/Config Dir", "mio profile")
	if !strings.Contains(quoted, `ExecStart="/opt/Tunnel Client/tunnel-client" run --profile-dir "/home/me/Config Dir" --profile "mio profile"`) {
		t.Errorf("tunnel unit must quote arguments with spaces:\n%s", quoted)
	}
}

func TestUnitContent(t *testing.T) {
	content := UnitContent("/opt/miodesk")
	if strings.Contains(content, "After=default.target") {
		t.Fatalf("local server unit must not be ordered after its own default target: %s", content)
	}
	for _, want := range []string{
		"[Unit]",
		"Description=miodesk local MCP server",
		"ExecStart=/opt/miodesk serve",
		"Restart=on-failure",
		"WantedBy=default.target",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("unit missing %q:\n%s", want, content)
		}
	}
	quoted := UnitContent("/opt/Mio Desk/miodesk")
	if !strings.Contains(quoted, `ExecStart="/opt/Mio Desk/miodesk" serve`) {
		t.Errorf("unit must quote paths with spaces:\n%s", quoted)
	}
}

func TestWriteUnit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := UnitPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeUnitContent(UnitContent("/usr/local/bin/miodesk"), path, ".miodesk.service-*"); err != nil {
		t.Fatalf("writeUnitContent: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "ExecStart=/usr/local/bin/miodesk serve") {
		t.Errorf("written unit:\n%s", data)
	}
	if fi, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if fi.Mode().Perm() != 0o600 {
		t.Errorf("unit mode = %o, want 600", fi.Mode().Perm())
	}
	if fi, err := os.Stat(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	} else if fi.Mode().Perm() != 0o700 {
		t.Errorf("unit directory mode = %o, want 700", fi.Mode().Perm())
	}
}

func TestSupported(t *testing.T) {
	// This test file only runs on linux in CI for this project; on other
	// platforms the service commands report a clear error instead.
	if runtime.GOOS == "linux" && !Supported() {
		t.Error("Supported should be true on linux")
	}
}

// Installing an upgraded tunnel unit must not silently drop a custom
// EnvironmentFile which could provide the actual active control-plane key.
func TestInstallTunnelRefusesToOverwriteCredentialEnvironment(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	unit, err := TunnelUnitPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(unit), 0700); err != nil {
		t.Fatal(err)
	}
	existing := "[Unit]\nPartOf=miodesk.service\n[Service]\nEnvironmentFile=%h/.config/tunnel-client/miodesk.env\nExecStart=/usr/bin/tunnel-client run --profile miodesk\n"
	if err := os.WriteFile(unit, []byte(existing), 0600); err != nil {
		t.Fatal(err)
	}
	err = InstallTunnel("/usr/bin/tunnel-client", "/home/example/.config/tunnel-client", "miodesk")
	if err == nil || !strings.Contains(err.Error(), "EnvironmentFile") {
		t.Fatalf("expected credential-preserving migration refusal, got: %v", err)
	}
	current, err := os.ReadFile(unit)
	if err != nil {
		t.Fatal(err)
	}
	if string(current) != existing {
		t.Fatal("failed migration attempt modified existing unit")
	}
}
