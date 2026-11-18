# CLI tools

`plug-cli` is a stdio MCP server for configured command-line operations. Each published operation becomes a named tool and can be added to a MCPlug tool group.

## Start the editor

Build both executables from the repository:

```bash
go build -o ./bin/plug ./cmd/plug
go build -o ./bin/plug-cli ./cmd/plug-cli
```

Set `server.transport` to `http` for local use. Add an entry under `mcpServers` in your MCPlug config, using absolute paths for the executable and definitions file.

```json
{
  "mcpServers": {
    "cli": {
      "command": "/path/to/mcplug/bin/plug-cli",
      "args": ["-config", "/path/to/cli-tools.json"]
    }
  }
}
```

Run the gateway with the same definitions file:

```bash
./bin/plug -config ./mcplug.cfg.json -manage-cli-tools /path/to/cli-tools.json
```

Open the URL in the `tool group editor ready` log and select **CLI tools**. The editor uses the `cli` upstream key by default. If you configured a different key, pass `-cli-tools-upstream <key>` so the editor can show the relevant groups. The definitions file can be absent at startup. Its parent directory must exist. Use one editor process per definitions file.

## Define and publish a tool

For a tool named `say_hello`, enter `/usr/bin/printf` as the executable, `["Hello %s\\n", "${name}"]` as the arguments, and `[{"name":"name","type":"string"}]` as the typed inputs. Use a whole argument such as `${name}` for each required input. The supported types are string, integer, number, and boolean. Integer inputs use whole-number JSON tokens. Set a working directory when the command needs one.

Select **Save draft**, then **Publish saved draft**. The tool appears as `cli_say_hello` on the aggregate and in the **Tool groups** tab after the catalog refreshes. You can add it to a group and give it an alias. Commands run directly as argv with a default timeout of 30 seconds and a combined stdout/stderr limit of 64 KiB. Tool results include output, exit status, timeout, and truncation.

Saving a draft keeps the current published behavior. Publishing validates the draft before replacing the published definitions. An invalid draft leaves the last published tool active. The editor lists groups that reference the tool so you can see which groups will pick up a change. Unpublishing removes the tool from discovery and stops new calls after the refresh. Saved groups retain the selection and pick it up again if you republish.

The published definitions persist across restarts. A running gateway usually picks up changes within a short delay. Clients that cache a tool list may need to refresh it. See [Security](security.md) for the permissions granted when you publish a command.
