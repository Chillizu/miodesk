# Changelog

## Unreleased

- Removed built-in Cloudflare, ngrok, Tailscale and auto-discovery tunnel providers.
  Local MCP and independent OpenAI Secure Tunnel remain; custom HTTPS ingress is
  externally managed. Old provider settings remain readable but fail remote
  connect with migration guidance. Removed the now-unused connect --timeout flag.
- Custom connect validates URLs before credential changes, does not print bearer
  tokens, and identifies external ingress as unverified. Foreground OpenAI
  tunnel failures are reported rather than mistaken for cancellation.
- External plugin discovery has a shared startup context budget and reports
  transport disconnects in plugins_status. Failed calls are not auto-replayed.

- Added a local-only `/panel/` dashboard with logo-coordinated light/dark/system
  themes, responsive connection cards, tool usage and readable filtered logs.
  Core, Bridge authorization and Tunnel readiness are shown separately.
- Refined Panel navigation and Chinese copy: focused overview, collapsed
  diagnostics/settings/tool details, newest-first logs, stable log expansion
  and keyboard focus during refresh, and token copying without on-screen reveal.
- Added explicit mioweave token import/reveal/copy/update using a private XDG
  credentials file. Writes are confined with directory-relative filesystem
  operations; remote Core modes never bypass panel Host/peer/Origin/CSRF checks.
  File-backed mioweave Bridge credentials can reload without restarting Bridge;
  the extension still needs its token updated after rotation.
- `logs` now selects `core`, `tunnel`, `mioweave` or `all`, filters minimum
  severity and literal text, and emits normalized NDJSON with `--json` rather
  than raw journal wrappers. Credentials are redacted before filtering/output.
- Optional Tunnel diagnostics can use a private Unix socket, keeping one local
  panel entry point without a separate TCP admin listener such as 10721.


## 0.2.3 — 2026-10-21

- **Feedback improvements:** bilingual GitHub Issue forms for bugs and UX ideas,
  stage-specific fields, a short redacted-diagnostic guide, and a clear private
  security-reporting route; no telemetry, automatic uploads, or new runtime
  permissions were added.
- **Release usability:** include the SHA-256-verified Windows PowerShell
  installer as a tagged asset alongside the Linux/macOS script and five binaries.

- Shortened both README ChatGPT installation prompts into one copyable code
  block. The bilingual Agent guides now provide a full command block per
  verified step, including Unix/Windows local interactive Tunnel ID and
  hidden runtime-key entry; scripts store only private local key files and
  use the existing `miodesk setup` flags. The original `setup --interactive`
  wizard remains available and covered by its existing regression tests; no
  extra key-management CLI was added.

- Added bilingual, **agent-assisted setup**: English and Chinese READMEs,
  step-by-step prompt/runbooks for ordinary ChatGPT web conversations, and
  paired setup, ChatGPT, Code Mode and security guides. Guides separate
  pre-connection human-led installation from post-connection actions; only a
  verified ChatGPT-side MCP tool call completes remote onboarding.
- Added a read-only cross-platform `miodesk preflight --json` probe and an
  explicit `setup --non-interactive` flag (first run requires a trusted
  `--workspace`). The default ten native MCP tools remain unchanged.
- Added a SHA-256-verifying Windows x64 PowerShell installer with no implicit
  PATH, policy, service or registry edits, and Windows CI for installation,
  CLI diagnostics and checksum failure rollback. Unix installer output now
  links to the agent setup path and offers persistence only after connection.
  These additions ship in v0.2.3; v0.2.2 users can still follow the
  documented stable `setup --workspace` flow.

- Increased the Experimental Linux Code Mode worker's RLIMIT_DATA from
  128 MiB to 256 MiB to allow for allocator/runtime differences on CI runners
  while retaining a finite per-process budget; made MCP smoke errors show
  actual diagnostic text rather than Go pointer addresses.
- Documentation cleanup: removed completed historical planning/review files
  (preserved in Git history), consolidated ChatGPT setup guidance, refreshed
  release maintenance instructions and API references, and added CI checks
  for local Markdown links. Reused the plugin logo in the README instead of
  tracking two identical images; aligned draft plugin manifest versions with
  the published `v0.2.2` Core. No MCP tools, installed services, or Tunnel
  configuration changed.

## 0.2.2 — 2026-10-21

- **Experimental Linux Code Mode**: opt-in `[codemode] enabled = true` adds
  a read-only `code` MCP tool, now visibly labeled Experimental. The worker
  runs as an independent resource-limited subprocess and can compose only
  `read`, literal `search`, and `list`; the Tunnel is unchanged. This is not
  a complete OS sandbox and the experimental API is subject to change.
- Sanitized Code Mode exception logging: model-facing errors remain useful,
  but potentially sensitive user-authored JavaScript exception text is not
  recorded in persistent Core tool logs.

- Public onboarding polish: refreshed README with a local-first quick start,
  separate optional ChatGPT tunnel instructions, explicit release-vs-main
  expectations, and actionable troubleshooting. The installer now prints a
  copyable PATH fix, includes the foreground serve step, and explains missing
  GitHub assets; failed downloads still leave the previous installation intact.
- Fixed noninteractive setup detection: character devices such as `/dev/null`
  are not necessarily terminals. Use actual TTY detection so scripts and
  redirected input never unexpectedly enter the wizard.
- Added a fresh-user smoke from isolated XDG configuration through
  `setup` / `doctor` / `serve` / real MCP tools, and run it in GitHub CI.

- Added an optional **read-only Code Mode tool** inside miodesk Core on Linux:
  `[codemode] enabled = true` exposes `code` in addition to the usual ten MCP
  tools. JavaScript runs in a short-lived process with a Linux memory limit,
  sanitized environment, bounded IPC, deadline, concurrency limit and a
  Core-side `read` / literal `search` / `list` allowlist. Default remains off;
  it is not a full OS sandbox. OpenAI Tunnel remains an independent transport.
  Added native and real-MCP regression/smoke tests for composed calls, rejected
  writes and escapes, memory exhaustion and run-away loops.

- Improved model-facing tool descriptions and bundled workspace instructions so
  agents choose `list` for paths, literal `search` for content, focused `read`
  windows for context, guarded `edit` for changes, and `exec_command` with an
  explicit workdir for tests. Command sessions remain incremental and bounded.
- Fixed `read` line offsets beyond the first 512 KiB by streaming to the
  requested line window while preserving the per-result byte cap.
- Unified `search` as literal substring matching across built-in and ripgrep
  engines. Ripgrep now always emits filenames for single-file searches and
  retains previews of matches on long lines.
- `list` returns workspace-relative paths even when listing a subdirectory;
  paths can be passed directly to other file tools.
- Exec output now reports optional `truncated=true` when its 1 MiB capture cap
  is hit, so clients can recognize incomplete logs. No tool names or required
  input fields changed.

- Adaptive maintenance: upgraded the official MCP Go SDK from v1.7.0 to v1.8.0
  for transport hardening without altering the supported MCP protocol revision
  or model-facing tool schemas; CI now cross-compiles every release target
  and uses Node.js 24-compatible checkout/setup-go actions.
- Perfective maintenance: made the workspace-root write warning in `doctor`
  explain that read-only operations and writes under writable subdirectories
  may still work. The warning remains visible instead of relaxing permissions.
- Reliability: `list` preserves accessible entries and returns `truncated=true`
  when an unrelated child directory is unreadable; an unreadable requested root
  still fails.

- Decoupled Core and OpenAI Tunnel lifecycles: new configurations are local-only;
  `miodesk service` operates only on Core, while `miodesk tunnel service`
  explicitly installs and manages the optional independent tunnel unit. The
  tunnel unit no longer has a hard systemd dependency on Core. Existing tunnel
  profiles and `miodesk connect` stay supported; already-installed tunnel units
  must be explicitly reinstalled to adopt the new dependency policy.
- One loopback MCP endpoint can now be shared by local clients (including
  MioWeave/WebMCP) and an independently running OpenAI tunnel. Tool names and
  schemas remain unchanged; ChatGPT still controls its own action refresh.

- Removed the embedded MCP Apps diagnostics widget and its static assets,
  `ui://` resources and `/widget` / `/preview` HTTP routes. The ten native MCP
  tools are unchanged; `status` remains a read-only structured result with
  native invocation labels. `/api/status` and `/api/edits` retain local JSON
  diagnostics. Historical `[widget]` config is accepted on load but no longer
  persisted when configuration is saved. Hosts with cached status UI metadata
  must refresh their MCP tool schema before adopting this build.
- Added a ChatGPT plugin packaging draft under `plugins/miodesk/`, keeping the
  account-specific `.app.json` binding local and ignored by Git. Operators
  create it from `.app.example.json` and validate their app ID before upload.
- Added persistent cross-session working contexts: one `context` tool can keep a
  rolling active handoff, freeze immutable checkpoints, resume the latest state,
  and list available context ids. `working_directory` is a workspace-contained
  locator only and does not change the configured workspace root.
- Collapsed the old model-facing command lifecycle into a Codex-shaped
  `exec_command` + `write_stdin` surface. Quick commands finish inline; longer
  commands return a numeric `session_id`, and later calls consume only new output,
  can write stdin, or cancel pipe-backed sessions with Ctrl-C. The existing bounded
  session manager remains internal, so the safety limits survive without exposing
  lifecycle bookkeeping. `tty=true` now allocates a real Unix PTY for interactive
  programs; pipe mode remains the default, and terminal multiplexers such as tmux
  are deliberately not part of the MCP contract.
- Added a narrow migration shim for stale clients that still call the formerly
  advertised `command`, `command_start`, `command_poll`, or `command_cancel`
  tools. The shim rewrites only fields that existed in the retired schemas,
  never injects new-only optional arguments, does not re-advertise retired
  tools, and is intended to be removed after client-side schema caches age out.
- Kept command execution UI-free. Command sessions use lightweight native
  invocation feedback and never advertise an output template or create polling cards.
- Tightened process lifecycle cleanup: failed/pre-cap exec starts close their
  stdin resources, server shutdown gives all active exec sessions one shared
  bounded grace period, while process-backed tunnel providers share bounded
  stop logic and acquisition timers are explicitly stopped on early return.
- Added a companion `miodesk-tunnel.service` for configured OpenAI Secure MCP
  Tunnel profiles, so Linux service commands supervise the loopback MCP server
  and outbound tunnel together.
- Made `doctor`, `status`, and `connect` report the tunnel lifecycle
  explicitly and avoid starting a duplicate tunnel-client when the persistent
  tunnel service is already running.
- Included the tunnel companion journal in `miodesk logs`.
- Hardened persistent OpenAI tunnel reuse against port/profile mismatches and
  completed tunnel reporting in local status JSON.

## 0.2.1 — 2026-09-08

- Kept valid server state after a transient health-check failure so `status`
  can recover without requiring a service restart.
- Made `doctor` verify the exact occupied port is served by miodesk instead
  of attributing it to any active systemd user service.
- Kept the embedded MCP Apps identity aligned with the binary build version.

## 0.2.0 — 2026-09-07

- Added a new-device `miodesk setup` flow with a stable local port, canonical
  workspace path, secure runtime-key checks, and OpenAI Secure MCP Tunnel
  profile generation through the official `tunnel-client`.
- Made OpenAI Secure MCP Tunnel the default for fresh configurations while
  keeping legacy connection values readable for existing installations.
- Kept the primary CLI native-first and moved regular tool results away from
  the optional widget; status and long-running command lifecycle results keep
  the rich UI.
- Added structured diagnostics, request correlation, secret-safe logs, and
  release preflight documentation.
- Changed the Go module path to `github.com/Chillizu/miodesk` so source
  installation works from the public repository.
- Release packaging now emits platform binaries, checksums, and an updater
  manifest.
- Licensed the repository under MPL-2.0; see `LICENSE`.
