# CLI tools

MCPlug can expose configured command-line operations as MCP tools. The `plug` executable starts its bundled CLI worker as a supervised stdio upstream. Each published operation becomes a named tool you can add to a tool group.

## Start the editor

Set `server.transport` to `http` for local use, then run `plug -ui`. Open the URL in the `tool group editor ready` log and select **CLI tools**.

You can import executables, create drafts, and edit definitions from the browser. Before you configure a CLI upstream, the editor saves definitions next to the gateway config at `<config path>.cli-tools.json`.

## Serve published tools

Build `plug` from the repository:

```bash
go build -o ./bin/plug ./app/plug
```

Add an entry under `mcpServers` in your MCPlug config. Use the editor's displayed definitions path to keep using the definitions you have already saved.

```json
{
  "mcpServers": {
    "cli": {
      "cli_tools": "/path/to/cli-tools.json"
    }
  }
}
```

Start the gateway with `./bin/plug -ui`. The editor and worker share the `cli_tools` definitions file. A relative path is resolved from the upstream's working directory. If you configure multiple CLI upstreams, use the key `cli` for the one the browser should edit. The definitions file can be absent at startup. Its parent directory must exist. Use one editor process per definitions file.

Existing upstream entries that run `plug-cli -config <path>` start the bundled worker with the same file and upstream key. To update the entry, replace `command` and `args` with `"cli_tools": "<path>"`.

## Import an executable

Select **Import a CLI**, enter an executable name on MCPlug's PATH or its absolute path, and select **Discover commands**. Set the working directory when help or invocation depends on it. MCPlug probes the executable's help, follows recognized subcommand lists, and checks for matching installed man pages. The results show the discovered commands, source help, and inferred inputs.

Choose the commands to import and adjust their proposed tool names. **Save selected drafts** creates drafts together. For very large catalogs, import in batches if the form exceeds its size limit. Existing tools keep their names and contents. Open each draft to edit the executable, working directory, descriptions, inputs, and arguments. Use **Preview argv** to check the call before publishing. Imported drafts are private to the editor until you publish them.

Help formats vary across CLIs. Discovery depends on what the executable documents in recognized formats and reports when its inspection is partial. Verify inferred arguments against the source help, especially for variadic arguments, alternatives, and command-specific conventions. You can add tools for commands the executable did not list.

## Define and publish a tool

For a tool named `say_hello`, enter `/usr/bin/printf` as the executable. Add a string input named `name`. Add two arguments in order. Set the first to the fixed value `Hello %s\n` and select **Input: name** for the second. Set a working directory when the command needs one.

Use **Preview a call** to enter sample values. **Preview argv** shows the executable and each argument as an array. The preview uses the same argument binding as a real MCP call. It displays the result of binding, while **Save draft** and **Publish saved draft** control persistence and activation.

The input types are string, integer, number, and boolean. Integer values use whole-number JSON tokens. In **Argument binding**, set an optional input, a separate-value flag such as `--format json`, an equals-value flag such as `--format=json`, or a presence-only switch such as `--verbose`. A switch is an optional boolean and emits its flag when true. A boolean value used without switch binding passes the literal `true` or `false`. Optional positional inputs can be omitted from the end of the positional sequence so later values keep their intended meaning. Use **Edit JSON** to edit the argument and input arrays directly. A whole argument such as `${name}` references an input and expands to its configured argv entries.

Select **Save draft**, then **Publish saved draft**. The tool appears as `cli_say_hello` on the aggregate and in the **Tool groups** tab after the catalog refreshes. You can add it to a group and give it an alias. Commands run directly as argv with a default timeout of 30 seconds and a combined stdout/stderr limit of 64 KiB. Tool results include output, exit status, timeout, and truncation.

Saving a draft keeps the current published behavior. Publishing validates the draft before replacing the published definitions. An invalid draft leaves the last published tool active. The editor lists groups that reference the tool so you can see which groups will pick up a change. Unpublishing removes the tool from discovery and stops new calls after the refresh. Saved groups retain the selection and pick it up again if you republish.

The published definitions persist across restarts. A running gateway usually picks up changes within a short delay. Clients that cache a tool list may need to refresh it. See [Security](security.md) for the permissions granted when you publish a command.
