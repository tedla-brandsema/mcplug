# MCPlug

MCPlug is an MCP (Model Context Protocol) aggregating gateway. It launches and connects to the MCP servers you configure — reference servers, community servers, remote endpoints — and exposes all of their tools through a single MCP endpoint, locally over stdio or HTTP, and remotely through an embedded ngrok tunnel with bearer or OIDC authentication.

## What MCPlug is

The MCP ecosystem has excellent servers (filesystem, git, fetch, and many more), but most of them speak stdio only: no HTTP transport, no auth, no public URL. Remote MCP clients such as ChatGPT connectors need exactly that.

MCPlug fills the gap. You describe your servers in a Claude/Cursor-compatible `mcpServers` map, and MCPlug:

- spawns stdio entries as supervised child processes (restarted with backoff if they crash);
- connects to `url` entries over streamable HTTP;
- aggregates the configured tools into one MCP server, each tool prefixed with its server name (`filesystem_read_file`, `git_status`, …);
- serves named HTTP tool groups with selected tools and optional aliases, managed in a local browser;
- can expose configured CLI operations as MCP tools, with editable drafts and live publication;
- serves the aggregate over stdio, localhost HTTP, or HTTP + ngrok;
- authenticates remote clients with bearer tokens or OIDC.

MCPlug implements no tools of its own. (Before v0.5.0 this project was MCPFS, a filesystem/git MCP server with native tools; see [Migration from MCPFS](#migration-from-mcpfs).)

## Quick start

Build:

```bash
git clone https://github.com/tedla-brandsema/mcplug.git
cd mcplug
go test ./app/plug/... ./lib/cli/... ./lib/core/...
go build -o ./bin/plug ./app/plug
```

Create a starter config (written with mode 0600 to your user config directory, e.g. `~/.config/mcplug/mcplug.cfg.json`):

```bash
./bin/plug init
```

Edit it to add servers. A minimal local setup with the reference filesystem and git servers:

```json
{
  "server": {
    "name": "mcplug",
    "version": "0.5.0",
    "transport": "stdio"
  },
  "mcpServers": {
    "filesystem": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-filesystem", "/home/you/projects/myproject"]
    },
    "git": {
      "command": "uvx",
      "args": ["mcp-server-git", "--repository", "/home/you/projects/myproject"]
    }
  }
}
```

Smoke-test the config — this probes every server and lists its tools without starting any transport:

```bash
./bin/plug ls
```

Run the gateway:

```bash
./bin/plug
```

Inspect it interactively with the MCP Inspector:

```bash
bunx @modelcontextprotocol/inspector ./bin/plug
```

For a complete first-run path, see the [quick start](docs/quick-start.md).

## Tool groups

With `http` or `http_ngrok` transport configured, run:

```bash
plug -ui
```

Open the URL from the `tool group editor ready` log. Name a group, select tools across your upstreams, and optionally give them aliases. Point your MCP client at the group's endpoint, for example `http://127.0.0.1:8080/mcp/groups/research`.

Groups are saved next to your config and are served on later runs with or without the editor flag. See [Tool groups](docs/tool-groups.md) for routing, persistence, and authentication.

## CLI tools

Run `plug -ui` and open **CLI tools**. Import a local executable to generate editable drafts from its help and available man pages, or define a tool manually. To serve published tools, add a `cli_tools` entry to `mcpServers` pointing at the definitions file. `plug` starts the worker automatically. [Set up CLI tools](docs/cli-tools.md)

## Desktop apps on Windows (WSL) and Linux

This setup connects Claude Desktop and Codex to MCPlug, either on Windows with MCPlug inside WSL2, or on Linux. For Linux, follow steps 1 and 2, then [Linux](#linux). Codex covers the Codex app and local Codex threads in the ChatGPT desktop app, which read the same `config.toml`. The examples use `/home/you` and `Ubuntu-24.04`. Run `wsl -l -v` in PowerShell to find your distro name.

### Connect over HTTP while you run `plug`

If `plug` already runs in WSL with `"transport": "http"` on `127.0.0.1`, WSL2 forwards localhost so Windows apps reach it there. In `%USERPROFILE%\.codex\config.toml`:

```toml
[mcp_servers.mcplug]
enabled = true
url = "http://127.0.0.1:9090/mcp"
```

The connection works only while you keep `plug` running yourself.

### Start MCPlug from the app over stdio

With stdio, the app starts `plug` when it opens and stops it when it quits, so you don't run anything yourself.

**1. Create a stdio config.** `plug` has no `--stdio` flag: the transport comes from `server.transport`. Copy your config and set the transport:

```bash
cp ~/.config/mcplug/mcplug.cfg.json ~/.config/mcplug/mcplug.stdio.cfg.json
# edit the copy: "transport": "stdio"
chmod 600 ~/.config/mcplug/mcplug.stdio.cfg.json
```

The copy does not track the original, so repeat any later upstream changes in both files.

**2. Add a wrapper script.** Neither `wsl.exe -e` nor an app started from a desktop launcher loads `.bashrc`, so `plug`, `npx`, and `uvx` are missing from `PATH` unless you set it. Use absolute paths. An optional first argument selects another config:

```bash
mkdir -p ~/bin
cat > ~/bin/plug-stdio.sh <<'EOF'
#!/usr/bin/env bash
export PATH="$HOME/go/bin:$HOME/.local/bin:$HOME/.cargo/bin:/usr/local/bin:/usr/bin:/bin"
exec "$HOME/go/bin/plug" -config "${1:-$HOME/.config/mcplug/mcplug.stdio.cfg.json}"
EOF
chmod +x ~/bin/plug-stdio.sh
```

Test it from PowerShell. stderr should show a JSON log line with `"transport":"stdio"`, after which `plug` waits for input:

```powershell
wsl -d Ubuntu-24.04 -e /home/you/bin/plug-stdio.sh
```

**3. Register it in Claude Desktop.** Open Settings > Developer > Edit Config and add:

```json
{
  "mcpServers": {
    "mcplug": {
      "command": "C:\\Windows\\System32\\wsl.exe",
      "args": ["-d", "Ubuntu-24.04", "-e", "/home/you/bin/plug-stdio.sh"]
    }
  }
}
```

**4. Register it in Codex.** Replace the HTTP block in `%USERPROFILE%\.codex\config.toml`, or use Settings → MCP servers. To give Codex its own memory file, pass a second config that differs only in the memory server's `MEMORY_FILE_PATH`:

```toml
[mcp_servers.mcplug]
enabled = true
command = 'C:\Windows\System32\wsl.exe'
args = ["-d", "Ubuntu-24.04", "-e", "/home/you/bin/plug-stdio.sh", "/home/you/.config/mcplug/mcplug.codex.cfg.json"]
startup_timeout_sec = 60
```

`startup_timeout_sec` raises Codex's 10-second default, which the first `npx` download can exceed. To keep the HTTP route as a fallback, keep it under another name with `enabled = false`. If both entries are enabled, every tool appears twice.

**5. Restart the apps.** Quit each app from its tray icon and start it again: the apps read their config only at startup. In Codex, test in a new local thread, for example by listing the filesystem server's allowed directories.

### Linux

On Linux the apps start the wrapper directly, without `wsl.exe`. Use the stdio config and wrapper from steps 1 and 2, then test the wrapper from a terminal:

```bash
~/bin/plug-stdio.sh
```

**HTTP while you run `plug`.** The same `url` block works in `~/.codex/config.toml`, as long as `plug` is running.

**Claude Desktop.** If you run Claude Desktop on Linux, open Settings > Developer > Edit Config. The file is usually `~/.config/Claude/claude_desktop_config.json`. Add:

```json
{
  "mcpServers": {
    "mcplug": {
      "command": "/home/you/bin/plug-stdio.sh"
    }
  }
}
```

**Codex.** The Codex app and the Codex CLI both read `~/.codex/config.toml`:

```toml
[mcp_servers.mcplug]
enabled = true
command = "/home/you/bin/plug-stdio.sh"
args = ["/home/you/.config/mcplug/mcplug.codex.cfg.json"]
startup_timeout_sec = 60
```

Restart the apps as in step 5. The Codex CLI reads the config each time it starts a session.

Notes:

- Claude Desktop starts two `plug` processes: one for the in-app chat and one for the bridge that passes local servers to other sessions. Both are used, so don't add a single-instance lock. `@modelcontextprotocol/server-memory` locks its file and writes atomically, so processes can share a memory file.
- Without `MEMORY_FILE_PATH`, the memory server keeps its file in the npx cache, where `npm cache clean` or a package update can remove it. Set an explicit path in each config.
- If the connection fails on Windows, check the Claude Desktop logs in `%LOCALAPPDATA%\Claude\Logs` (or `%APPDATA%\Claude\logs`, depending on the install): `mcp.log`, `mcp-server-mcplug.log`, and `main.log`.

## Repository layout

The repository contains three Go modules. The root `go.work` builds them together from a clone.

- `app/plug` contains the `plug` executable and depends on both libraries.
- `frontend` contains the Bun and shadcn browser UI. The Go build embeds its compiled assets from `app/plug/web`.
- `lib/cli` contains the CLI tool worker, definitions, command discovery, and browser editor. It depends on `lib/core`.
- `lib/core` contains the gateway, config, authentication, upstream management, and shared support code.

## Configuration

One JSON file holds the gateway settings (`server`) and the upstream servers (`mcpServers`). The `mcpServers` shape is compatible with the convention used by Claude Desktop and Cursor, so config snippets from server READMEs paste in as-is. MCPlug adds extensions: `url`, `headers`, `disabled`, `optional`, `cwd`, `includeTools`, and `excludeTools`.

```json
{
  "mcpServers": {
    "filesystem": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-filesystem", "/path"],
      "env": {"DEBUG": "1"},
      "excludeTools": ["delete_file"]
    },
    "remote": {
      "url": "https://example.com/mcp",
      "headers": {"Authorization": "Bearer ..."},
      "optional": true
    }
  }
}
```

Key behaviors:

- **Commands run verbatim** via `exec`, never through a shell.
- **Enabled servers are required by default**: if one fails at startup, MCPlug refuses to start. Mark a server `"optional": true` to log and skip it instead (its tools stay absent until you restart MCPlug). `"disabled": true` ignores an entry entirely.
- **Tool names are stable**: every tool is exposed as `<server>_<tool>` with the server name sanitized to `[A-Za-z0-9_-]`.
- **Stdio tool lists update live** when the upstream sends an MCP tool-list change notification or when its supervised process restarts. HTTP upstreams use their startup listing.

See [docs/configuration.md](docs/configuration.md) for the full field reference.

## Remote access (ChatGPT and other remote clients)

For a private connection from ChatGPT or the OpenAI API, run MCPlug on localhost with `http` and start it with `./scripts/openai-tunnel.sh`. See the [Secure MCP Tunnel setup](docs/transports.md#openai-secure-mcp-tunnel) for the client and environment settings.

### Public HTTPS with ngrok

Switch the transport to `http_ngrok` and require auth:

```json
{
  "server": {
    "name": "mcplug",
    "version": "0.5.0",
    "transport": "http_ngrok",
    "addr": "127.0.0.1:8080",
    "path": "/mcp",
    "auth": {"mode": "bearer", "token_env": "MCPLUG_TOKEN"}
  }
}
```

MCPlug prints the public MCP URL at startup; add it as a connector in your remote client. See [docs/transports.md](docs/transports.md) and the [examples](examples/).

## Security

MCPlug does **not** sandbox upstream servers: stdio children run with the same OS privileges as MCPlug itself. Configure only servers you trust, keep config files private (`headers` and `env` may contain secrets; MCPlug warns when such a config is world-readable and never logs those values), and never expose the HTTP transport publicly without bearer or OIDC auth. Read [docs/security.md](docs/security.md) before enabling `http` or `http_ngrok`.

## CLI

| Command | Purpose |
| --- | --- |
| `plug [-config path]` | Run the gateway with the configured transport |
| `plug -ui` | Run the HTTP gateway with Tool groups and CLI tools in the local browser UI |
| `plug init [-path p]` | Write a starter config (existing files untouched) |
| `plug ls [-config p]` | Probe all configured servers and list their tools; exits non-zero if a required server fails |

## Examples

- [HTTP bearer](examples/http-bearer/) — localhost HTTP transport with a bearer token.
- [OIDC](examples/oidc/) — HTTP transport validating JWTs from an identity provider.
- [ngrok development](examples/ngrok-dev/) — public development tunnel for remote clients.

## Migration from MCPFS

Through v0.4.0 this project was MCPFS, an MCP server with native filesystem (`fs_*`), git (`git_*`), project-overview, and command-execution tools configured through `roots` and `commands`. v0.5.0 removes all native tools: MCPlug is purely a gateway, and the ecosystem servers provide the tools.

An MCPFS read-only root:

```json
{"roots": [{"id": "project", "path": "/home/you/projects/myproject", "mode": "read"}]}
```

becomes a reference-server entry in MCPlug:

```json
{
  "mcpServers": {
    "filesystem": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-filesystem", "/home/you/projects/myproject"]
    },
    "git": {
      "command": "uvx",
      "args": ["mcp-server-git", "--repository", "/home/you/projects/myproject"]
    }
  }
}
```

Notes:

- The reference filesystem server has no read-only mode comparable to MCPFS roots; use `includeTools` to restrict it (for example, keep only the `read_*`, `list_*`, and `search_*` tools).
- MCPFS's `commands` execution has no MCPlug equivalent by design.
- The transport, auth, and ngrok configuration (`server` block) is unchanged.
- MCPFS is preserved on the `legacy/v1` branch.

## Maturity and compatibility

MCPlug is currently **Beta** (pre-1.0). Configuration fields and CLI behavior may still change; breaking changes are documented in the [changelog](CHANGELOG.md).

## Contributing

Contributions are welcome. Start with [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MCPlug is licensed under the terms in [LICENSE](LICENSE).
