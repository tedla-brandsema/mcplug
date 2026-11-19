# AGENTS.md

MCPlug is a pure MCP aggregating gateway (see README.md). Agents working here follow these rules. This file is authoritative for the repo.

## Non-negotiables

**Unit tests are first class.** Every behavior change ships with tests in the same change, at production level. Use table tests for pure logic and integration tests for lifecycle behavior (the self-exec MCP child pattern in `lib/core/upstream/supervisor_test.go` is the reference). Supervisor, config validation, sanitizer, filtering, and error-mapping changes are untested only if you can argue why in the PR. Run `go test ./app/plug/... ./lib/cli/... ./lib/core/...`, `go vet ./app/plug/... ./lib/cli/... ./lib/core/...`, and the Unix launcher test `go test ./scripts/openai_tunnel_test.go`. Supervisor changes must also pass `go test -race ./lib/core/upstream/`.

**Logging is first class.** All logging goes through `log/slog` with structured fields — no `fmt.Print*` outside CLI user output. State transitions, upstream lifecycle events, and proxied calls (latency + failure category) are logged with stable field names (`upstream`, `tool`, `from`, `to`, `error`). Never log header values, env values, or anything matching the secret-key list in `lib/core/config/redact.go`; route any config echo through `RedactValue`.

## Architecture boundaries

- `app/plug` — CLI wiring for the single executable, kept thin.
- `lib/cli` — CLI worker, command discovery and execution, tool definitions, and browser editor.
- `lib/core/config` — schema, validation, sanitizer, redaction. No MCP SDK imports.
- `lib/core/upstream` — upstream clients, `StartAll`, supervisor. Owns upstream startup and the initial tool listing, exclusively.
- `lib/core/gateway` — aggregator, HTTP handler, ngrok. `BuildServer` consumes `StartupResult`; it must never create, start, or list upstreams.
- `lib/core/auth` — authenticators only.

## Contracts to preserve

- `Upstream.CallTool`: expected upstream/runtime failures return `(CallToolResult{IsError: true}, nil)`; Go errors are reserved for gateway invariants. Documented on the interface — do not blur it.
- Tool names: always `<server>_<tool>`, sanitizer in `lib/core/config/sanitize.go` is the single source of truth.
- `optional` affects startup failure only; `disabled` means ignored; enabled servers are required by default.
- External commands run verbatim via `exec.CommandContext`, never through a shell. A `cli_tools` entry or its legacy `plug-cli -config` form launches the bundled worker from the current executable. The SDK `CommandTransport` owns `Start`/`Close`; factories hand it unstarted `exec.Cmd`s.
- `plug ls` never starts the transport, HTTP listener, or ngrok tunnel.

## Workflow

- `gofmt -w .` before committing; CI checks format, vet, tests, build.
- Config files may contain secrets: write them 0600, keep the world-readable warning intact.
- Behavior changes update docs (`docs/`, README) and `CHANGELOG.md` in the same change; trust-boundary changes update `docs/security.md`.
- Deferred work goes in `TODO.md`, not code comments.
- Pre-0.5 MCPFS lives on `legacy/v1`; do not resurrect roots/commands/native tools.

### Releases

Every behavior change lands a `CHANGELOG.md` entry under `## [Unreleased]` in the same change. Releases are cut from that section by severity, using the commit prefix as the signal:

- A `fix:` that **restores broken functionality** (a regression that made a feature unusable) is its own trigger: cut a patch release immediately, on its own. Do not let it sit in `[Unreleased]`.
- Ordinary `fix:`/`feat:` changes accumulate under `[Unreleased]` and ship together on a cadence or when enough has piled up to be worth tagging.
- Breaking changes (`!` in the prefix) bump the minor version (`0.N` → `0.N+1`); we are pre-1.0, so minor acts as major. Never tag `v1`/`v2` (see the versioning policy in the README).

To cut an application release, move the `[Unreleased]` entries under a new `## vX.Y.Z` heading, commit, then run `git tag app/plug/vX.Y.Z`. Library releases use their own `lib/core/vX.Y.Z` and `lib/cli/vX.Y.Z` tags. See [Module releases](CONTRIBUTING.md#module-releases) for dependency order.
