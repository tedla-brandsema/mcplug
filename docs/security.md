# Security

MCPlug is security-sensitive software: it executes the programs you configure and can expose their capabilities to remote clients. Read this page before enabling HTTP or ngrok.

## Trust boundaries

- **MCPlug does not sandbox upstream servers.** stdio children run with the same OS privileges as the MCPlug process. A malicious or compromised upstream server can do anything your user account can. Configure only servers you trust.
- **Clients authorized for the aggregate get every aggregated tool.** If the filesystem server you configure can write files, a client that can reach and authenticate to the aggregate can write files. Use `includeTools`/`excludeTools` to narrow what is exposed.
- **Tool groups share the gateway's HTTP authentication.** A group restricts which tools its endpoint can list or invoke. The same credential also grants access to the aggregate. For a group-only client, enforce endpoint-level access with a reverse proxy and block direct access to the gateway listener.
- **The browser UI trusts local processes.** Use `plug -ui` on a trusted machine. The embedded frontend and editor APIs share a separate IPv4 loopback port. Requests check the Host and browser origin metadata, and changes require a form token. Publishing a CLI definition makes it callable through the configured CLI upstream that reads that file.
- **CLI discovery executes the selected program locally to read help.** Help probes inherit MCPlug's privileges and environment. Inspect executables you trust. Help and man page output are shown in the loopback editor. Import creates drafts that require explicit publication before MCP clients can call them.
- **Commands are executed directly** with `exec` (argv as configured), never through a shell. There is no shell-expansion or injection surface in the config itself.
- **Publishing a CLI tool grants the capabilities of its configured command.** The local editor can change that command for every group that exposes the tool. Review the executable, working directory, and argument layout before publishing. The supervised CLI worker runs as the same user as `plug` and receives the configured upstream environment. For positional inputs, use the command's end-of-options delimiter where supported to keep caller values from being interpreted as flags.

## Secrets

- `mcpServers.*.env` and `mcpServers.*.headers` values may contain credentials. MCPlug never logs these values, and redacts values whose keys look secret-like (`token`, `authorization`, `api_key`, `apikey`, `secret`, `password`, `bearer`) in any config output.
- Config files created by MCPlug use mode 0600. MCPlug warns at startup when a config containing `headers`/`env` values is world-readable; fix with `chmod 600`.
- The group editor saves its separate definitions file with mode 0600. The file holds group names, tool names, aliases, and enablement.
- The CLI definitions file is also written with mode 0600. Command output is returned to the MCP caller. Use configured tools whose output you are comfortable sharing with that caller.
- CLI call previews bind sample values on the local editor listener and return the resulting argument vector to the browser. Commands run when the MCP tool is invoked.
- Bearer tokens for MCPlug's own auth are read from the environment (`auth.token_env`), never stored in the config.
- The OpenAI tunnel launcher reads a trusted shell `.env` when present and passes the dedicated `CONTROL_PLANE_API_KEY` to the tunnel client. It removes that key from the environment of `plug` and its upstream children.

## Exposure guidance

In order of increasing risk:

1. **`stdio`** — no network surface. Default and safest.
2. **`http` on localhost** — reachable by local processes. Use bearer auth if other users share the machine.
3. **`http` on a non-localhost address** — only behind a TLS-terminating reverse proxy with auth.
4. **`http_ngrok`** — publicly reachable. **Always** configure `bearer` or `oidc` auth; the example configs in this repository do. Treat the printed public URL as sensitive.

With [OpenAI Secure MCP Tunnel](transports.md#openai-secure-mcp-tunnel), keep MCPlug on loopback and limit the tunnel to the organization and workspace that should be able to invoke its tools. The tunnel runtime key authorizes the client process to connect to OpenAI. MCPlug HTTP authentication still governs requests to the gateway.

## Operational notes

- A crashing upstream is restarted with backoff; during restart its tools return tool errors. This is not an auth bypass — the endpoint auth is unaffected.
- `plug ls` probes upstreams (it spawns the configured commands) but never starts the HTTP listener or tunnel.
- Upstream calls are bounded by a 60-second timeout to prevent a hung upstream from pinning client connections indefinitely.

## Reporting

See [SECURITY.md](../SECURITY.md) in the repository root for vulnerability reporting.
