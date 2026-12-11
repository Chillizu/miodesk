# External MCP plugins

miodesk Core can host opt-in, independent MCP plugins over stdio without embedding the plugins' application-specific protocols, dependencies, or credentials. This works with any external program that implements a compatible **stdio MCP server**.

## Trust boundary and default behavior

- External plugins are **disabled by default**: the original 10 Core tools stay unchanged.
- Enabling is an explicit operator configuration, not discovery of arbitrary executables from `PATH`.
- Every plugin needs a private JSON manifest; the manifest must name an **absolute executable path** and an explicit per-tool grant.
- The manifest directory must be a real directory and not writable by group/others; each manifest must be a real regular file and not writable by group/others. Keep both owner-only (0700 directory, 0600 files) as best practice.
- No shell is used. Only `HOME`, `USER`, `PATH`, `LANG` and XDG directory environment values are inherited. Sensitive Core keys and tunnel credentials are not injected.
- Each declared plugin tool appears as `<id>__<tool_name>` in the Core's tool catalog; undeclared tools are not exported. `plugins_status` lists plugin IDs, exported tools and transport state (connected/disconnected) without command lines or secrets.
- Write authorization comes from the trusted manifest and the operator's `plugins.allow_writes` gate, never from third-party annotations. A tool granted `read` must **also** advertise `readOnlyHint: true`; this hint can veto exposure but can never authorize a write. Even read-only tools are code running in the Core OS user: **this is not an OS sandbox**. Only install code you trust.
- MCP tool calls have a 90 s timeout and bounded payload/result sizes; startup/discovery uses a 6 s per-plugin and 20 s shared context budget (excluding process cleanup), and failures do not prevent Core startup.
- Plugin process lifecycle is tied to the Core instance; stdio is shut down when the Core exits. Plugin registration is currently startup-only: changes require a controlled Core restart, not a live reload. A disconnected plugin fails fast and requires a controlled restart; no write calls are automatically retried. Transport state does not certify application-level health.
- The existing OpenAI Secure MCP Tunnel continues to forward the same Core server; no separate public port or external tunnel is required for plugins.

## Config

Add to the normal miodesk `config.toml` (no change by default):

```toml
[plugins]
enabled = true
directory = "/home/you/.config/miodesk/plugins.d"
allow_writes = false
```

Install a plugin declaration there, for example `dsh.json`:

```json
{
  "id": "dsh",
  "command": "/absolute/path/to/miodesk-dsh",
  "args": [
    "--url", "http://127.0.0.1:3080",
    "--token-file", "/home/you/.config/miodesk-dsh/launch-token",
    "--state-dir", "/home/you/.local/state/miodesk-dsh"
  ],
  "tools": [
    { "name": "list_sessions", "permission": "read" },
    { "name": "get_session", "permission": "read" },
    { "name": "get_execution_status", "permission": "read" }
  ]
}
```

Granting writes requires both `plugins.allow_writes = true` and an explicit `{ "name": "...", "permission": "write" }` grant. The plugin itself may impose extra gates such as `--allow-send`; the DSH plugin does. A writable tool declaration in a read-only Core config is rejected instead of implicitly authorized.

Use `miodesk doctor` and `plugins_status` after a safe restart. The MCP action inventory on ChatGPT may require an explicit refresh/approval for new names.

## Security limits and future work

This provides process modularity and explicit MCP exposure, **not per-plugin filesystem sandboxing**. The child process inherits the OS UID and can open files that UID can open. For untrusted plugins, run a separate OS account/container with least privileges and connect using an independently secured transport rather than launching it from the Core.

Future extension candidates: per-plugin OS sandbox policy and subprocess privilege reduction, safe hot-reload with replacement generations, bounded restart/backoff for crashed processes, plugin signature checks, separate local-UI management, and external authenticated Streamable HTTP client support. None is silently implied by this MVP.

## DSH adapter public names (2026-11-12)

The independent `miodesk-dsh` adapter has consolidated its initial tools:
`list_sessions` discovers accessible workspaces and sessions,
`get_session` combines recent messages with Session state and history pagination,
`send_message` performs explicitly authorized idle-checked idempotent submission,
and `get_execution_status` reports session activity or a specific submission.
Core prefixes these with `dsh__`, while privileged `cancel_execution` is optional.
Legacy prototype tool names are deliberately not installed as aliases.


## Verified integration status (2026-11-13)

An isolated Core instance on a random loopback port successfully loaded the independent `miodesk-dsh` process, exposed only its four explicitly permitted namespaced MCP tools, read a real DSH Session's two human-facing messages, verified a completed native turn and deduplicated a replay through Core's write-gated path. The production Core on port 8787 remains unchanged and does not load the new plugin. A rotation-aware DSH credential broker and review of opt-in privileges remain prerequisites for unattended rollout.


## Single-host opt-in rollout (2026-11-23)

A Core build from `feat/external-mcp-plugins` has been deployed to one trusted
Linux user service on port 8787, preserving the OpenAI Secure Tunnel. Its
owner-only manifest exposes only the `dsh` plugin's four daily-use tools.
The initial Core catalog comparison and successful native DSH API read passed
against DSH `0.2.2-rc.1`. The external plugin's write gate is explicitly
enabled only for `dsh__send_message`; `dsh__cancel_execution` remains absent.
The DSH pairing file is published by the standalone startup bridge
(documented in the plugin repository) rather than scraped from the journal.

This update supersedes the 2026-11-13 note above that production Core was
unchanged. Other installations still default to `[plugins].enabled=false`.
Backups, rollback conditions and tested states are recorded in the RFC.
