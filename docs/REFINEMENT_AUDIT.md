# Refinement audit — 2026-11-30

Scope: the local refinement branch based on b5de015, with the first
refinement commit 551c432. No deployment, remote push or public API removal.

## Changes

- Consolidate repeated bounds/default handling inside tools; keep distinct
  limits and error semantics. Remove redundant byte copies under buffer locks.
- Remove unused internal tunnel inventory functions and unused cache locator.
  Exercise actual provider detection in tests instead of the dead inventory.
- Move test-only in-process Code Mode and default diff wrappers out of production;
  exercise the real service-unit writer directly. Keep HTTP ResponseWriter.Unwrap
  (a standard interface convention, not dead code).
- Remove pre-Go-1.22 range capture workarounds and redundant metadata wrappers.
- Ensure external plugin environment is explicitly non-nil even when every
  allowed variable is absent. Include XDG_DATA_HOME with the other XDG paths.
  This remains environment filtering, not process isolation.

## Dependency and footprint audit

All six direct dependencies have live imports. Offline go mod tidy -diff
produced no changes; go mod verify passed. An AST identifier-reference scan
across internal Go files identified unused/test-only functions, followed by
manual call-site review. This is not a whole-program reachability proof:
cached x/tools/deadcode could not be built offline because required modules
were absent. No vulnerability database scan was performed.

Controlled Linux amd64 build with identical -trimpath -buildvcs=false
-ldflags="-s -w" flags:

| Variant | Bytes |
| --- | ---: |
| Full candidate | 20,472,071 |
| Measurement-only stub replacing JS evaluation | 11,772,167 |
| Difference | 8,699,904 |

The stub was compiled through a temporary Go overlay, not committed or run.
It is not a feature-complete minimal edition. The Goja-linked execution path
is the largest measured optional footprint; merely disabling Code Mode in
config does not remove it from the binary. Consider a compile-time profile
only after deciding packaging and compatibility requirements. Do not replace
the official MCP SDK or TOML parser merely to reduce bytes.

## Remaining architectural decisions

- Legacy command shim: preserve the 16 MiB body limit, and observe the explicit
  legacy_exec_used event after rollout before removing obsolete translations.
  Existing logs cannot establish legacy traffic because calls were normalized.
- Legacy tunnel providers: Cloudflare, ngrok and Tailscale are live CLI paths,
  not dead code. Their three implementation files plus parser total 450 lines;
  additional shared tunnel/CLI logic is involved. Deprecate with a migration
  policy or move ownership outside Core if supported configurations can change.
- CLI: share narrowly identical setup/cleanup only; foreground core, combined
  connect and OpenAI connect have different lifecycles and failure handling.
- Context: preserve backward decoding of existing persisted handoffs until
  migration and client compatibility are verified.
- File boundary: canonical path validation followed by separate OS operations
  is not a race-resistant filesystem confinement mechanism. Evaluate Go
  os.Root and dangling-link/concurrent replacement tests in a dedicated
  security pass; no exploit validation or boundary rewrite in this pass.
- Plugin host: environment allowlists do not confine OS permissions. Review
  process lifecycle, startup/discovery budgets and the post-decode result cap
  before stable release. Do not treat declared MCP read-only hints as a sandbox.
- Build identity: release script supports ldflags; local builds still need
  consistent version/commit/date stamping. Avoid publishing unidentified dev builds.

## Verification

Linux amd64: full Go vet and race-enabled suite passed for line-level cleanup;
external-plugin environment change separately passed race tests. An isolated
HTTP server with Code Mode enabled exposed all eleven native/experimental
tool declarations identical to the running production endpoint, and passed
write/read/list/search/Code Mode/exec/delete smoke checks. Production services
were left alone. Cross-platform runtime behavior remains untested.

## Third pass — transport retirement and connection reliability

Operator approved removal of the legacy third-party tunnel implementations.
Removed internal/tunnel entirely, preserving local MCP, the independent OpenAI
tunnel-client and custom externally managed HTTPS ingress. Retired selectors
remain parseable but cannot start a connection; no silent config migration.
Keep the command compatibility shim until a later version.

Connection fixes: validate custom URL before credentials are persisted, omit
bearer secrets from terminal output, distinguish external URL from verified
readiness, preserve foreground tunnel failure before context cancellation,
serialize non-file CLI output writers, and correct separate tunnel service hints.

Plugin host: shared 20-second startup context budget in addition to individual
6-second discovery deadline (cleanup and filesystem operations are not covered
by a hard wall-clock bound). Report live transport disconnect in plugins_status,
fail fast after disconnect, record tool-level errors correctly. Never auto-replay
writes. Automatic restart, hot reload, application-level readiness and failure
inventory for plugins that did not load remain future work.

Full go vet and race-enabled suite passed. An isolated release-parameter build
(20,427,015 bytes, Linux amd64) rejected ngrok connect while local Core served
normally, preserved all eleven native/experimental MCP tool declarations
exactly, and detected a genuine fixture stdio child crash without losing Core
status or exec capability. Foreground OpenAI failure covered by a local stub;
real tunnel and DSH services were not modified or restarted.
