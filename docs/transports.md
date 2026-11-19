# Transports

MCPlug serves the aggregated MCP endpoint over one of three transports, configured in `server.transport`. Choose the narrowest transport that works for your client.

## `stdio` (default)

For local MCP clients that spawn the server themselves (Claude Desktop, IDEs, the MCP Inspector).

```json
{"server": {"name": "mcplug", "version": "0.5.0", "transport": "stdio"}}
```

Client config (Claude Desktop style):

```json
{
  "mcpServers": {
    "mcplug": {"command": "/path/to/bin/plug"}
  }
}
```

## `http`

Streamable HTTP on a local address. `GET /healthz` reports liveness.

```json
{
  "server": {
    "name": "mcplug",
    "version": "0.5.0",
    "transport": "http",
    "addr": "127.0.0.1:8080",
    "path": "/mcp",
    "auth": {"mode": "bearer", "token_env": "MCPLUG_TOKEN"}
  }
}
```

Keep `addr` on localhost unless you have a reverse proxy with TLS and auth in front.

## `http_ngrok`

Same HTTP server plus an embedded ngrok tunnel. MCPlug logs the public MCP URL at startup; add it as a connector in remote clients (e.g. ChatGPT). Requires ngrok credentials in the environment (`NGROK_AUTHTOKEN`). `ngrok_url` optionally pins a reserved domain.

Always combine `http_ngrok` with `bearer` or `oidc` auth — see [security](security.md).

## OpenAI Secure MCP Tunnel

Use the `http` transport on loopback and install `plug` and OpenAI's [`tunnel-client`](https://github.com/openai/tunnel-client/releases/latest) on `PATH`. Create a tunnel for your organization or workspace and provision a dedicated runtime key with Tunnels Read + Use. See the [OpenAI setup guide](https://developers.openai.com/api/docs/guides/secure-mcp-tunnels).

Export these variables in your shell or set them in a trusted, Git-ignored `.env` at the repository root. Keep any `.env` containing credentials private with mode 0600.

| Variable | Value |
| --- | --- |
| `CONTROL_PLANE_TUNNEL_ID` | ID of the provisioned tunnel |
| `CONTROL_PLANE_API_KEY` | Dedicated tunnel runtime key |
| `MCP_SERVER_URL` | Local HTTP endpoint from the MCPlug config, for example `http://127.0.0.1:8080/mcp` |
| `HEALTH_LISTEN_ADDR` | Tunnel client health listener, defaults to `127.0.0.1:8081` |
| `MCP_STARTUP_WAIT_TIMEOUT` | Time the tunnel client gives MCPlug to start, defaults to `120s` |

Run `./scripts/openai-tunnel.sh` from the repository root. Pass `-config path/to/config.json` if you use a custom MCPlug config. The launcher stops both processes on Ctrl+C or when either exits. Check the client’s `/readyz` before adding the tunnel ID to your private ChatGPT connection. If you use MCPlug HTTP authentication, configure the connection to supply credentials your gateway accepts.

## Authentication modes (`server.auth`)

### `none`

No authentication. Only acceptable for localhost.

### `bearer`

Shared token compared in constant time. The token is read from the environment variable named by `token_env`, never from the config file.

```json
{"auth": {"mode": "bearer", "token_env": "MCPLUG_TOKEN"}}
```

```bash
MCPLUG_TOKEN=$(openssl rand -hex 32) ./bin/plug
```

Clients send `Authorization: Bearer <token>`.

### `oidc`

Validates JWTs against an identity provider: issuer, audience, expiry, and a subject/email allowlist, with JWKS fetched from `jwks_url` (cached 5 minutes).

```json
{
  "auth": {
    "mode": "oidc",
    "issuer": "https://issuer.example.com",
    "audience": "mcplug",
    "jwks_url": "https://issuer.example.com/jwks",
    "allowed_emails": ["you@example.com"]
  }
}
```

`allowed_subjects` may be used instead of (or alongside) `allowed_emails`; at least one of the two lists is required.

## Failure semantics at the endpoint

- Missing/invalid credentials → HTTP 401.
- Auth backend failure (e.g. JWKS unreachable) → HTTP 500.
- Upstream server failures (crash, restart, timeout) surface as MCP **tool errors** on the affected tools; the endpoint itself stays up.
