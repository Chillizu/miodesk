package cli

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/Chillizu/miodesk/internal/config"
	"github.com/Chillizu/miodesk/internal/server"
	"github.com/Chillizu/miodesk/internal/workspace"
)

// runConnect supports OpenAI or an externally managed HTTPS endpoint.
func runConnect(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("connect", stderr)
	providerFlag := fs.String("provider", "", "optional connection: openai or custom endpoint (default from config)")
	urlFlag := fs.String("url", "", "public endpoint URL (required for --provider custom)")
	portFlag := fs.Int("port", 0, "local listen port (default: from config, 0 = random)")
	unsafeFlag := fs.Bool("unsafe-remote", false, "EXPLICIT: expose the MCP endpoint without authentication (development only)")
	if help, err := parseFlags(fs, args); help {
		return 0
	} else if err != nil {
		hintf(stderr, "run `miodesk connect -h`")
		return 2
	}
	if !requireNoPositional(fs, stderr) {
		return 2
	}
	portSet := flagWasSet(fs, "port")

	cfg, _, ok := loadConfig(stderr)
	if !ok {
		return 1
	}
	providerName := *providerFlag
	if providerName == "" {
		providerName = cfg.Tunnel.Provider
	}
	if providerName == "" {
		providerName = "local"
	}
	switch providerName {
	case "openai", "custom", "local":
	default:
		errf(stderr, "unsupported connection %q; use openai, local, or custom", providerName)
		hintf(stderr, "manage third-party tunnels separately and use --provider custom --url https://…")
		return 2
	}
	if providerName == "local" {
		errf(stderr, "no tunnel is configured; use `miodesk serve` for local MCP")
		hintf(stderr, "configure OpenAI tunnel using `miodesk setup --tunnel-id … --runtime-key-file …` first")
		return 2
	}
	if *urlFlag != "" && providerName != "custom" {
		errf(stderr, "--url is only valid with --provider custom")
		hintf(stderr, "use `miodesk connect --provider custom --url https://…`")
		return 2
	}
	if providerName == "custom" && *urlFlag == "" {
		errf(stderr, "custom provider requires --url")
		hintf(stderr, "use `miodesk connect --provider custom --url https://…`")
		return 2
	}
	if providerName == "openai" && *unsafeFlag {
		errf(stderr, "--unsafe-remote is not used with the OpenAI Secure MCP Tunnel")
		hintf(stderr, "the OpenAI tunnel supplies the remote boundary; omit --unsafe-remote")
		return 2
	}
	portOverride := portSet && *portFlag != cfg.Server.Port
	if portSet {
		cfg.Server.Port = *portFlag
	}
	if err := cfg.ValidateCore(); err != nil {
		errf(stderr, "%v", err)
		return 1
	}
	configureLogging(cfg, stderr)
	if err := validateBindSecurity(cfg); err != nil {
		errf(stderr, "%v", err)
		hintf(stderr, "bind 127.0.0.1, or set remote.mode = \"token\" with remote.token; --unsafe-remote is for short tests only")
		return 1
	}
	ws, err := workspace.New(cfg.Workspace.Root)
	if err != nil {
		errf(stderr, "workspace: %v", err)
		hintf(stderr, "create the directory or run `miodesk init --workspace …`")
		return 1
	}
	if providerName == "openai" {
		// An explicit port override changes the tunnel-client's local target;
		// refresh the externally-owned profile in that case.
		return runOpenAIConnect(cfg, ws, stdout, stderr, portOverride)
	}

	// Validate the externally managed endpoint before changing credentials or
	// starting a local server. miodesk never creates or probes that endpoint.
	endpoint, err := customEndpoint(*urlFlag)
	if err != nil {
		errf(stderr, "%v", err)
		return 2
	}
	mode, err := resolveRemoteAuth(cfg, *unsafeFlag)
	if err != nil {
		errf(stderr, "%v", err)
		hintf(stderr, "configure token authentication, or explicitly accept --unsafe-remote")
		return 1
	}
	cfg.Remote.Mode = mode

	s := server.New(cfg, ws)
	defer s.Close()
	ln, err := s.Listen()
	if err != nil {
		errf(stderr, "%v", err)
		var portErr *server.PortInUseError
		if errors.As(err, &portErr) {
			hintf(stderr, "use `miodesk connect --port 0` to pick a free port, or stop the process using it")
		}
		return 1
	}

	ctx, stop := signalContext()
	defer stop()

	okf(stdout, "local server: %s", s.URL())
	infof(stdout, "external endpoint (not managed or verified by miodesk): %s", endpoint)
	switch s.AccessMode() {
	case server.AccessToken:
		okf(stdout, "access: token authentication")
		infof(stdout, "clients must send: Authorization: Bearer <token>")
		infof(stdout, "retrieve the bearer token locally from the private config file")
		warnf(stdout, "ChatGPT connectors cannot use static bearer tokens; prefer a client that sends Authorization headers")
	case server.AccessUnsafe:
		warnf(stdout, "access: UNSAFE — no authentication; anyone with the URL can read and modify the workspace")
		warnf(stdout, "keep this exposure short-lived and stop it when done")
	}
	infof(stdout, "MCP endpoint: %s", endpoint+"/mcp")
	infof(stdout, "press Ctrl-C to stop")

	if err := s.Serve(ctx, ln); err != nil {
		errf(stderr, "%v", err)
		return 1
	}
	okf(stdout, "stopped")
	return 0
}

// customEndpoint validates a base URL without echoing potentially secret input.
func customEndpoint(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("custom URL must be an HTTPS base endpoint without credentials, query, or fragment")
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	loopback := strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
	if !strings.EqualFold(u.Scheme, "https") && !(strings.EqualFold(u.Scheme, "http") && loopback) {
		return "", fmt.Errorf("custom URL must use HTTPS (HTTP is allowed only for loopback development endpoints)")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// resolveRemoteAuth returns the access mode for a remote entrance. A remote
// entrance is never unauthenticated without an explicit unsafe opt-in; with
// no configuration it generates a token and persists it.
func resolveRemoteAuth(cfg *config.Config, unsafe bool) (string, error) {
	if unsafe {
		return "unsafe", nil
	}
	switch cfg.Remote.Mode {
	case "unsafe":
		return "unsafe", nil
	case "local":
		return "", fmt.Errorf("remote.mode is %q: miodesk refuses to open an unauthenticated remote entrance", cfg.Remote.Mode)
	case "token":
		return "token", nil
	default: // empty mode: adopt a legacy token or generate a new one.
		changed := false
		if cfg.Remote.Token == "" {
			cfg.Remote.Token = generateToken()
			changed = true
		}
		if cfg.Remote.Mode != "token" {
			cfg.Remote.Mode = "token"
			changed = true
		}
		if changed {
			path, err := config.Path()
			if err != nil {
				return "", fmt.Errorf("resolve config path for remote token: %w", err)
			}
			if err := cfg.Save(path); err != nil {
				return "", fmt.Errorf("persist remote token mode: %w", err)
			}
		}
		return "token", nil
	}
}

func generateToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand unavailable: %v", err)) // cannot happen on supported platforms
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func runTunnel(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("tunnel", stderr)
	if help, err := parseFlags(fs, args); help {
		return 0
	} else if err != nil {
		hintf(stderr, "run `miodesk tunnel -h`")
		return 2
	}
	if fs.NArg() == 0 {
		errf(stderr, "missing subcommand")
		hintf(stderr, "use: miodesk tunnel <list|doctor|setup|service>")
		return 2
	}
	if fs.Arg(0) == "service" {
		if fs.NArg() != 2 {
			errf(stderr, "use: miodesk tunnel service <install|start|stop|restart|status|uninstall>")
			return 2
		}
		return runTunnelService(fs.Arg(1), stdout, stderr)
	}
	if fs.NArg() != 1 {
		errf(stderr, "unexpected positional arguments after tunnel subcommand")
		return 2
	}
	switch fs.Arg(0) {
	case "list":
		okf(stdout, "optional remote connection: OpenAI Secure MCP Tunnel")
		infof(stdout, "the local MCP server stays on 127.0.0.1; tunnel-client opens outbound HTTPS to OpenAI")
		infof(stdout, "custom endpoint: use `miodesk connect --provider custom --url https://…`")
		return 0
	case "doctor":
		return tunnelDoctor(stdout, stderr)
	case "setup":
		return runTunnelSetup(stdout, stderr)
	default:
		errf(stderr, "unknown tunnel subcommand %q", fs.Arg(0))
		hintf(stderr, "use: miodesk tunnel <list|doctor|setup|service>")
		return 2
	}
}

func tunnelDoctor(stdout, stderr io.Writer) int {
	cfg, _, ok := loadConfig(stderr)
	if !ok {
		return 1
	}
	if cfg.Tunnel.Provider == "openai" {
		if cfg.Tunnel.OpenAI.TunnelID == "" {
			warnf(stdout, "OpenAI Secure MCP Tunnel is not configured")
			hintf(stdout, "run `miodesk setup --tunnel-id tunnel_… --runtime-key-file <file>`")
			return 0
		}
		settings, err := openAISettingsFromConfig(cfg, true)
		if err != nil {
			warnf(stdout, "%v", err)
			return 0
		}
		if _, err := os.Stat(openAIProfilePath(settings)); err != nil {
			warnf(stdout, "tunnel-client profile is missing: %s", openAIProfilePath(settings))
			hintf(stdout, "run `miodesk setup --tunnel-id %s --runtime-key-file %s`", settings.TunnelID, settings.KeyFile)
			return 0
		}
		okf(stdout, "OpenAI tunnel-client profile: %s", openAIProfilePath(settings))
		infof(stdout, "tunnel id: %s", settings.TunnelID)
		infof(stdout, "local MCP target: %s", openAILocalMCPURL(cfg.Server.Port))
		infof(stdout, "run `tunnel-client doctor --profile %s --explain` for control-plane readiness", settings.Profile)
		return 0
	}
	if cfg.Tunnel.Provider == "custom" {
		infof(stdout, "custom endpoint mode: miodesk does not create or list a public endpoint")
	} else if cfg.Tunnel.Provider == "local" {
		infof(stdout, "local mode: no remote endpoint")
	} else {
		warnf(stdout, "unsupported connection %q; use openai, local, or custom", cfg.Tunnel.Provider)
	}
	infof(stdout, "remote clients require an HTTPS endpoint; local MCP clients need none")
	return 0
}
