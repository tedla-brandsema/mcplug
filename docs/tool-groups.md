# Tool groups

A tool group is a named MCP endpoint that exposes a selection of tools from one or more upstreams. Each entry can keep its existing name or publish under an alias.

1. Configure the gateway with `server.transport` set to `http` or `http_ngrok`.
2. Start `plug -ui` and open the URL in the `tool group editor ready` log. Add `-config path/to/mcplug.cfg.json` to use a custom config.
3. Enter a group name, check the tools to include, and enter any alias suffixes. Select **Create group**.
4. Append the displayed endpoint path to the origin of your gateway. With the default HTTP address and MCP path, a group named `research` is at `http://127.0.0.1:8080/mcp/groups/research`. With ngrok, use the public origin printed at startup.

Group names are stable URL segments. They start with a lowercase ASCII letter and use up to 48 lowercase letters, digits, or hyphens. A blank alias preserves the aggregate name, such as `filesystem_read_file`. An alias of `read` in the `research` group publishes `research_read`. Aliases use letters, digits, dots, underscores, or hyphens. Names within one endpoint must be unique.

## Updating a group

Select a group in the sidebar to change its selection, edit aliases, disable its endpoint, or delete the group. Saves take effect on the next MCP request. Clients that cache the tool list may need to refresh it. A disabled or deleted group returns HTTP 404 to authenticated requests.

The editor uses the filtered catalog. Stdio upstreams that send MCP tool-list changes, including the [bundled CLI worker](cli-tools.md), update it live. HTTP upstreams use their startup listing. Selections refer to the upstream's config key and its original tool name. If a source disappears, the editor marks it unavailable and the group omits it. The selection is retained in the file so the tool can reappear when the source returns.

## Persistence and access

MCPlug saves group definitions in `<config path>.groups.json` with mode 0600. For example, `mcplug.cfg.json` uses `mcplug.cfg.json.groups.json`. Use one editor process per group file. Later HTTP runs read the saved groups even when the editor flag is absent.

The aggregate stays at the configured MCP path and groups are available at `<MCP path>/groups/<group name>`. Both use the same HTTP authentication settings. To grant access to a group without granting access to the aggregate, restrict the client's route at your reverse proxy and prevent direct access to the gateway. The editor is served on its own loopback port. See [Security](security.md) for the trust boundaries.
