# Using the tools

The server exposes these tools:

| Tool | Purpose |
| --- | --- |
| `pnpSearchCmdlets` | Search installed PnP.PowerShell cmdlets by keyword, optionally filtering by verb or noun. Results include related cmdlets. |
| `pnpGetCmdletDocs` | Fetch current documentation for a cmdlet, falling back to local `Get-Help` when online docs are unavailable. |
| `pnpRunCmdlet` | Run a PowerShell expression. PnP cmdlet and parameter names are checked before execution; risky operations require confirmation. |
| `pnpRefreshCmdlets` | Rebuild the local cmdlet catalog. Setting `update: true` installs the latest module first and requires confirmation. |
| `pnpGetModuleInfo` | Report the installed PnP.PowerShell version and catalog status. |
| `pnpTestConnection` | Connect to a site and verify access by reading its title and URL. Uses the configured `--url`, or accepts `siteUrl` with a client ID or persisted connection profile. It never returns tokens or credentials. |

When `--url` is not configured, call `pnpTestConnection` with a SharePoint `siteUrl` and either `clientId` or `profile`. The check uses interactive authentication and reads the site's web title and URL; it does not modify SharePoint data.

## Recommended workflow

Ask the assistant to **search, read docs, then run**. For example, instead of guessing syntax, have it find a suitable cmdlet with `pnpSearchCmdlets`, check it with `pnpGetCmdletDocs`, and only then call `pnpRunCmdlet`.

Expressions run in a fresh `pwsh` process and `$ErrorActionPreference` is set to `Stop`. Keep expressions focused, select only the properties needed, and convert results to JSON when structured output is useful:

```powershell
Get-PnPList | Select-Object Title, Id, ItemCount | ConvertTo-Json -Depth 3
```

Valid JSON is compacted automatically. Large responses may be truncated; the result explains how to continue with `offset`, but narrowing the query with cmdlet parameters such as `-First`, `-Query`, or `-Identity` is usually more efficient.

## Resources and prompts

- The `pnp://best-practices` resource provides the repository's [best-practices guide](https://github.com/14096/pnp-powershell-mcp-server/blob/main/best-practices.md).
- Read-only prompt starting points are `pnpAuditSitePermissions`, `pnpInventoryLists`, `pnpFindCmdlet`, and `pnpTeamsOverview`. Clients may expose prompts as slash commands.

Tool results include a Markdown text block alongside structured content. The text is formatted the same way in every client: JSON arrays of objects become tables (up to 50 rows and 8 columns, in JSON key order), JSON objects become `key: value` lists, other JSON is shown in a fenced block, and warnings and notices are lists and blockquotes.

Structured results have an `ok` flag; for example, `pnpGetCmdletDocs` includes the source and module version, while `pnpRunCmdlet` can return parsed JSON data, truncation status, and confirmation details. The structured content does not repeat the text.

If your client shows the structured JSON instead of the Markdown text, start the server with `--no-structured-output` (or set `PNP_MCP_NO_STRUCTURED_OUTPUT=1`) to return only the text block. In that mode, JSON that a table would shorten (more than 50 rows or 8 columns, or long values) is returned in full in a fenced block instead.
