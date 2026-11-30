# Security Model

**English** · [简体中文](SECURITY.zh-CN.md)

This document describes miodesk's real, implemented security boundaries.
For implementation references, see `docs/REFERENCES.md`.

## Workspace sandbox

All file tools (`read`, `search`, `list`, `write`, `edit`, `delete`) are
confined to the configured `workspace.root`. Paths are validated on
canonical, symlink-resolved locations — never on string prefixes — so `../`
traversal, absolute-path escapes, and symlinks pointing outside the workspace
are all rejected. `delete` refuses the workspace root itself. Large operations
are bounded (depth, entry count, byte caps).

## Command tools

`exec_command` and `write_stdin` run with the current user's operating-system
permissions. The command's working directory is resolved inside the configured
workspace (or a workspace-contained subdirectory), but that only constrains
`cwd`; commands are not confined by an OS filesystem sandbox and can access
other resources permitted to the account. A command that outlives the initial
yield window returns an explicit numeric `session_id`; the process remains
subject to the same bounded runtime, output cap, and 32-session concurrency
limit. Pipe mode is the default; `tty=true` creates an interactive Unix PTY.
Common privilege-escalation commands (`sudo`, `doas`, `su`, `pkexec`,
`runuser`, and `runas`) are conservatively refused. That refusal is a
guardrail, not an account sandbox — treat every MCP client you connect as a
full agent on this machine.

## Experimental Code Mode (Linux)

The `[codemode] enabled = true` setting is an explicit opt-in that adds a
read-only `code` MCP tool to Core. JavaScript executes in a short-lived Linux
child process under a 256 MiB data/mmap resource limit; the parent has a
4-second deadline and accepts at most two workers concurrently. Worker
stdin/stdout contain size-limited JSON protocol messages, and its environment
is cleared. **Only** `read`, literal `search`, and `list` can be invoked from
JavaScript; these are independently revalidated and executed by the trusted
Core against `workspace.root`.

This is process/resource containment with a strict host-API allowlist, **not
an OS filesystem/container sandbox**. The child runs as the same Unix user;
a vulnerability in the native JavaScript engine could escape its intended API
surface. Therefore the optional tool is disabled by default, cannot execute
shell or file writes, and should not be exposed to third-party untrusted code
without additional kernel-level isolation. Code Mode is not tied to the OpenAI
Tunnel: tunnel/transport controls remain separate from the Core tool policy.

## Trust levels

| mode (`[remote]` in config.toml) | who can reach the tools | when to use |
| -------------------------------- | ----------------------- | ----------- |
| `""` / `local` (default)         | local processes only    | stdio clients and local MCP hosts |
| `token`                          | anyone presenting the bearer token | custom or legacy public ingress |
| `unsafe`                         | anyone with the URL     | short-lived debugging, explicitly requested |

### Local trusted access

`miodesk serve` binds `127.0.0.1` by default and requires no token — local
usage stays zero-config. Binding a non-loopback interface without
authentication is refused, and the browser `Origin` header is validated on
every request (the DNS-rebinding defense the MCP Streamable HTTP spec
requires), so web pages cannot reach the local server from a victim's
browser.

### OpenAI Secure MCP Tunnel

For an explicitly configured OpenAI connection, the optional Secure MCP
Tunnel forwards requests to the same loopback Core. The compatibility command
`miodesk connect` can still launch both in the foreground, while independent
systemd units are preferred for persistent service. The official `tunnel-client` makes an outbound
HTTPS connection. This is not a public listener on the configured local port;
the tunnel ID, runtime key, workspace association, and control-plane policy
are managed by OpenAI and the external client. See `docs/SETUP.md` for the
setup sequence.

### Remote authenticated access

An operator-owned public ingress, such as `miodesk connect --provider custom`,
is a remote entrance and requires token authentication by default: a 256-bit
token is generated automatically when needed and stored in the private
`config.toml`; connect does not print the token.
Clients must send `Authorization: Bearer <token>` on every request. If
`[remote].mode` is explicitly set to `"local"`, connect refuses to open a
remote entrance at all.

Note: ChatGPT connectors do not currently accept static bearer tokens (their
documented options are `noauth` and `oauth2`). For a ChatGPT connection use
OpenAI Secure MCP Tunnel, or configure OAuth/no-auth explicitly on a
user-managed HTTPS ingress. See unsafe mode below only for short local tests.

### Unsafe development mode

`miodesk connect --unsafe-remote` (or `remote.mode = "unsafe"`) disables all
authentication and Origin checks. The CLI prints a prominent warning and the
access mode. It exists for short-lived debugging with clients that cannot
send headers. Never combine it with a long-lived tunnel.

## Token handling

- The token lives in `config.toml` (user-only file under the XDG config
  directory).
- It is never included in `/api/status`, `miodesk status`, `miodesk doctor`,
  error messages, or debug output — enforced by tests.
- Requests are compared with a constant-time comparison.
- On the Core APIs, `/healthz` is the only endpoint exempt from bearer checks
  in token mode. The native Panel has the separate local-only boundary below.

## Local management panel (Unreleased)

`/panel/` and `/api/panel/*` are **not remote MCP APIs**. They use independent
checks in every Core access mode, including unsafe: loopback peer, literal
loopback/localhost Host, same-origin browser Origin, Fetch Metadata and rejection
of forwarded/proxy headers. Writes and token reveal require POST, same-origin
Origin, JSON and a custom panel header; GET never reveals a credential.
Do not expose/reverse-proxy these routes. A hostile process running as the same
OS user is outside this boundary, just as it is for command tools.

Panel token writes target only the private XDG
`miodesk/credentials/mioweave-token` file, never an arbitrary client-selected path.
Directory-relative `os.Root` operations confine replacement; credential-directory
and final-file symlinks are refused, directories are secured to 0700, and new
files to 0600. Reads validate the opened descriptor, file identity and private
permissions. A legacy configured external token file may be read, but Panel
imports replacement credentials into its managed directory rather than
overwriting the external file.

The mioweave token is separate from Core bearer and OpenAI runtime credentials.
Only an explicit reveal/copy reads it into browser memory, with no-store
responses and no browser token storage; hiding/closing settings, changing views,
leaving the page or the reveal timeout clears it. Rotation does not update the
extension's storage. Tunnel status is an allowlisted, non-secret summary read
over an optional private Unix socket; neither readiness nor Core health proves
a live ChatGPT MCP connection.

## Data surfaces

`/api/status` does not contain bearer tokens or edited file text; it exposes
local diagnostics such as workspace paths and usage counters.
`/api/edits` can contain edited workspace text. It is retained in memory only
(up to 10 records and 2 MiB of diff data) and is controlled by the configured
access mode: local/origin validation, bearer-token authentication, or the
explicitly unsafe mode. MCP tool results can also contain workspace content
requested by the client, such as file reads or command output. When a tunnel is
active, Core data surfaces follow the active trust level; Panel routes retain
their independent local-management checks.

## Logging

The server uses Go's structured `log/slog` logger. HTTP requests, authentication
denials, MCP tool completion/errors, and panics include a short request ID and
elapsed time. The default stderr sink is collected by the systemd user journal;
set `[logging].format = "json"` for machine-readable records or
`MIODESK_LOG=debug` for health checks and other verbose diagnostics.

HTTP request logs contain metadata, not request bodies. MCP tool logging omits
raw arguments and result payloads; failure entries can still include an error
summary. Logs do not include file contents, command lines, bearer tokens, or
Authorization headers. Both `miodesk logs` and Panel log output additionally
redact configured Core/Bridge credentials and credential-shaped fields before
filtering or display. Journal sources are restricted to the three known local
user services; no arbitrary unit or shell command can be requested by Panel.

## Reporting

For a possible security vulnerability, use [GitHub private vulnerability reporting](https://github.com/Chillizu/miodesk/security/advisories/new) rather than a public Issue. Do not post exploits, keys or sensitive reproduction details publicly. Regular bugs use the [bug report form](https://github.com/Chillizu/miodesk/issues/new?template=bug_report.yml).
