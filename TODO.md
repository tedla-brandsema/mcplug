# MCPlug TODO

MCPlug is a pure MCP aggregating gateway. The old MCPFS TODO list (native fs/git/command tools) is preserved on the `legacy/v1` branch and no longer applies.

## Deferred from the gateway plan

* [ ] Managed runtime download: auto-install `bun`/`uv` into the MCPlug data dir when a config references `npx`/`bunx`/`uvx` and the runtime is missing from PATH (opt-in convenience; commands still run verbatim by default).
* [ ] Live tool-list refresh for HTTP upstreams. Stdio upstreams already refresh on MCP tool-list change notifications and supervised restarts.
* [ ] User-facing per-upstream timeout config (currently a fixed 60s `upstream.DefaultTimeout`).
* [ ] Optional `Stateless`/`JSONResponse` flags for the streamable HTTP handler (some remote clients prefer stateless mode).
* [ ] Proxy upstream resources and prompts in addition to tools.
* [ ] Per-tool aliasing / richer policy (the routing map in `lib/core/gateway/aggregate.go` is built to keep the naming policy swappable).

## Ideas

* [ ] CLI tool inputs with enumerated choices and variadic arguments.
* [ ] Import machine-readable CLI metadata into editable CLI tool drafts.
* [ ] `plug ls --json` for machine-readable smoke tests.
* [ ] Health endpoint reporting per-upstream supervisor state.
* [ ] Reconnect-on-demand for optional upstreams that failed at startup (would lift the restart-required limitation).
