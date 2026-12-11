# AGENTS.md — miodesk

Status: v0.2.3 released; external MCP plugins are opt-in and under review. The Core exposes ten stable native tools, with an optional **Experimental** Linux-only, read-only Code Mode tool. File operations validate workspace boundaries; shell commands still run with the current user's OS permissions. The OpenAI Secure MCP Tunnel is a separately managed optional client, not part of the execution engine. `internal/adapter` registers native status and invocation labels without MCP Apps UI resources. The three access modes are local / token / unsafe; only local is the default. See `README.md` / `README.zh-CN.md` for onboarding; `docs/AGENT_SETUP.md` /
`docs/AGENT_SETUP.zh-CN.md` for a **plain web-reading ChatGPT's** guided
first-run flow before it can call local tools; `docs/SECURITY.md` for trust
boundaries; `docs/REFERENCES.md` for external API decisions. Never imply a
web-only chat can run local commands or that local Core health means ChatGPT
has a live MCP connection.

## What this is

`miodesk` is a **local AI / MCP tool bridge** written in Go: it lets ChatGPT, MCP clients, IDE agents, and coding agents safely access the user's workspace, files, and dev tools. Goals: small · fast · elegant · portable · predictable. Single static binary, zero Node/Python/Rust runtime at release, not bound to any single AI client.

Design philosophy: prefer "slightly fewer features but clear" over "more features but complex"; prefer simple direct code over clever abstraction (no interfaces/abstractions until there are ≥2 real implementations); if a feature needs lots of host-specific workarounds, redesign it instead of stacking patches.

## Naming (hard rule)

Always lowercase **`miodesk`** — project name, binary, CLI, config dir, docs. Never `MioDesk`, `MIODesk`, `Mio Desk`, or `mio`. (The workspace folder `MioDesk/` is a pre-existing exception; do not propagate it.)

## Stack rules

- **Go** for everything: CLI, server, MCP, tools, workspace security, config, tunnel orchestration, service mgmt, update.
- Keep dependencies minimal; prefer stdlib, but don't hand-roll what stdlib already provides. Performance budgets: binary < 20 MB, idle RSS < 30 MB, near-instant startup.

## Architecture boundaries

Intended layout (use something simpler if it's genuinely better):

```
cmd/miodesk/
internal/   xdg, config, workspace, tools, server, doctor, service, cli, buildinfo
docs/
```

- **Transports** (stdio, Streamable HTTP) ≠ **adapters** (mcp, chatgpt, future) ≠ **core tools** (read, search, list, write, edit, delete, exec sessions). Tools must not know about ChatGPT-specific metadata; host workarounds stay in the host's adapter.
- **Tunnel is independent**: fresh configurations default to local-only MCP. OpenAI Secure MCP Tunnel is an explicit optional client; `custom` remains available for an operator-owned HTTPS endpoint, and retired third-party provider values remain readable but are rejected for connection startup. Core never hard-depends on a provider and never contains provider-specific URLs/params. `--provider custom --url ...` means miodesk does NOT own/build the public endpoint.
- **Workspace is the security boundary.** All file tools are sandboxed to the workspace root. Validate on canonical/resolved paths (`filepath.EvalSymlinks`) — never string-prefix checks. Must block: `../` escape, absolute-path escape, symlink escape, writes outside workspace. Large ops need limit/offset/depth/truncation.
- **Experimental Code Mode**: Linux Core may expose a read-only `code` tool behind `[codemode] enabled = true`. JavaScript executes only in a short-lived resource-limited child, and each `read/search/list` request is brokered and validated by Core. No independent tunnel integration, unguarded host APIs, or claims of a full OS filesystem sandbox. Existing ten tools remain available and mode stays default-off.
- **Command surface**: model-facing execution is `exec_command` + `write_stdin`. `exec_command` defaults to the workspace and either finishes inline or returns a numeric `session_id`; pipe mode is the default and `tty=true` opts into the PTY backend for genuinely interactive programs. `write_stdin` resumes/polls/writes that session. Never sudo, auto-escalate, or install deps silently; every wait and total runtime stays bounded. PTY is an implementation detail and tmux must not become a required protocol or dependency. `edit` batches are atomic: any failed op ⇒ zero partial writes.
- **Legacy exec compatibility is temporary and one-way.** `internal/server/legacy_exec_compat.go` may translate the formerly advertised `command`, `command_start`, `command_poll`, and `command_cancel` calls from stale client caches into the unified exec surface. Those retired tools must never reappear in `tools/list`; the shim must not grow new behavior or inject arguments that were absent from the retired schemas. Let unified-tool defaults handle new-only options. Remove the shim once stale connector schemas have aged out; use the payload-free legacy_exec_used log event to verify actual use.
- **`context` tool**: a context id names a long-lived line of work across AI sessions/hosts. The mutable active handoff carries semantic state; checkpoints are immutable milestones. `working_directory` is only a workspace-contained locator for the related project/content and must never be confused with or mutate `workspace.root`. Persist contexts under the XDG data dir, not in repositories or config.toml.
- **Config**: XDG dirs (`$XDG_CONFIG_HOME/miodesk`, data/state/cache likewise; fallback `~/.config/miodesk` etc.), file `config.toml`. Runtime state never goes into config.toml.

## CLI contract

Subcommands: `setup`, `init`, `serve`, `connect`, `status`, `doctor`, `config`, `workspace`, `tunnel`, `service`, `logs`, `update`, `version`. Fresh `setup` defaults to a loopback server only; OpenAI Tunnel is opt-in; it does not install dependencies or start daemons silently. Style: fast, quiet, predictable. `[OK] / [WARN] / [INFO]` prefixes. Errors explain what/why/how to fix, e.g.:

```
Error: port 8787 is already in use
Hint: use `miodesk serve --port 0`
```

`--json` machine-readable output required for `doctor` and `status`. `init` must not perform large irreversible changes.

## Build / verify

Standard Go toolchain (no Makefile yet):

```sh
gofmt -w $(git ls-files '*.go')
go vet -all ./...
go test -vet=all ./...
go build -buildvcs=false ./cmd/miodesk
scripts/release-check.sh
```

Definition of done: implemented + formatted + tested + **actually executed** — CLI really run, server really started, a request really made, clean exit. "The code looks correct" is not done.

## Testing priorities

Security paths must be automated tests, never manual-only: `../../../etc/passwd`, symlink escape, command cwd, unsafe/recursive delete, unexpected absolute paths. Also: config parsing, XDG paths, read/list limits, edit atomicity, server start/stop, occupied port, MCP transport, tunnel detection, custom endpoint, CLI smoke tests, diff parser, structured `status`, empty MCP resource list, JSON endpoint authorization.

## Docs protocol

Never implement protocol details from model memory or old blog posts. Check official docs first: official spec → official SDK → product docs → examples → third-party; prefer llms.txt/markdown; read only the minimal scope needed.

- MCP spec (2026-07-28): https://modelcontextprotocol.io/specification/2026-07-28/index.md — index: https://modelcontextprotocol.io/llms.txt
- Official Go MCP SDK — use it, don't re-implement JSON-RPC/MCP: https://github.com/modelcontextprotocol/go-sdk
- OpenAI/ChatGPT MCP & UI: https://developers.openai.com/llms.txt
- OpenAI Secure MCP Tunnel: https://developers.openai.com/api/docs/guides/secure-mcp-tunnels (optional outbound connection; keep local MCP server on loopback)
- XDG base dirs: https://specifications.freedesktop.org/basedir-spec/latest/

Record confirmed findings (topic, official URL, version, relevant module, decision, checked date) in `docs/REFERENCES.md` so later agents don't re-search.

## Working style

High autonomy: inspect → decide → implement → test → verify → continue. Stop only for major architectural ambiguity, irreversible decisions, credentials, or security-sensitive operations. Build in milestones: (1) runnable MVP — config + XDG + `version`/`init`/`doctor`/`serve` + workspace sandbox + MCP server + read/search/list + structured status + tests; (2) write/edit/delete/command + long-command lifecycle + diff viewer + token stats + service mgmt; (3) `connect` + tunnel providers + packaging + update + cross-platform polish.
