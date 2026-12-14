# Changelog

All notable changes to this project are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [0.2.1] - 2026-12-14

- fix: confirmation requests no longer fail when a client sends the `command` or `reason` of an action as an array of strings instead of a single string. Arrays are accepted, and when there are several items each is quoted (`"a", "b"`) so they can't be confused with one command containing a comma.

## [0.2.0] - 2026-12-08

- Tool output is now Markdown so it looks the same in every client: JSON arrays of objects become tables (up to 50 rows, 8 columns), objects become `key: value` lists, other JSON is fenced, and warnings and notes are a list and blockquotes. Docs, search, module status and connection results use a consistent `###` title and list layout. Text blocks carry `audience` annotations.
- `structuredContent` no longer repeats the text: the `output` field of `pnpRunCmdlet` and the `markdown` field of `pnpGetCmdletDocs` were removed.
- New `--no-structured-output` flag (`PNP_MCP_NO_STRUCTURED_OUTPUT=1`) returns only the Markdown text, without `structuredContent` or output schemas, for clients that show the structured JSON instead of the text.
- The module info tool now returns a Markdown list instead of JSON text.
- The `[NOTE]`, `[WARNINGS]` and `[TRUNCATED]` markers are now Markdown blockquotes and lists (`> **Note:**`, `**Warnings**`, `> **[TRUNCATED]**`). Table columns keep the JSON key order, and with `--no-structured-output` output that a table would shorten is returned as full JSON instead.

## [0.1.0] - 2026-12-07

- PnP.PowerShell cmdlets that read or write the local filesystem now require confirmation, like `Get-Content` and `Set-Content` already did. This covers parameters such as `-Path`, `-Out`, `-OutPath`, `-LiteralPath`, `-AsFile` and `-CertificatePath` (including abbreviations, positional arguments, splatting and values bound from the pipeline), for example `Get-PnPFile -AsFile`, `Add-PnPFile -Path` and `Get-PnPSiteTemplate -Out`. `-Path` on SharePoint-path cmdlets such as `Set-PnPList` and the `*-PnPEntraIDAppFilePermission` cmdlets is exempt.
- fix: `Format-Table`, `Format-List`, `Format-Wide` and `Format-Custom` no longer ask for confirmation. `Format` was on the destructive verb list (meant for `Format-Volume`), which took precedence over the safe-command list. Other `Format-*` commands still require confirmation because they are not on the safe list.

## [0.0.12] - 2026-12-03

- fix: `pnpRunCmdlet` no longer fails on Windows. The embedded `run.ps1` script (about 35,000 characters once encoded) exceeded the Windows command-line limit of 32,767 characters when passed via `-EncodedCommand`. All scripts are now sent to `pwsh` on stdin (read as UTF-8) through a small bootstrap command, so script size no longer matters on any platform. The expression is still passed through an environment variable.

## [0.0.11] - 2026-11-12

- New read-only tool `pnpTestConnection`: connects to a SharePoint site and reads its title and URL to verify access, without returning tokens or credentials. It uses the configured `--url` automatic connection, or takes `siteUrl` with either `clientId` or a persisted-connection `profile`.
- Catalog rebuilds are now serialized, and the catalog cache file is written atomically (temporary file, then rename), so concurrent rebuilds no longer duplicate work or leave a partially written cache.

## [0.0.10] - 2026-10-25

- The risky-operation check now works as an allowlist: any command that is not a PnP.PowerShell cmdlet or a known-safe formatting cmdlet, any static .NET member call outside a small safe set (e.g. `[System.IO.File]::...`, `[Diagnostics.Process]::Start`), dynamic or code-running method calls (`[scriptblock]::Create(...)`, `.Invoke()`), `$env:` reads and `$ExecutionContext` access now require confirmation.
- Privilege-changing cmdlets (`Grant-PnP*`, `Register-PnP*`, `Set-PnPTenant*`, `*Permission*`, site collection admin and owner changes, app deployment) and sharing parameters such as `-SharingCapability` now require confirmation.
- PowerShell only inherits a safe subset of the environment (PATH, HOME, proxy and certificate settings, managed identity variables, ...). Use `--pass-env` (or `PNP_MCP_PASS_ENV`) with a comma-separated list of names to pass more, e.g. `AZURE_CLIENT_ID,AZURE_CLIENT_SECRET`.
- `pnpRefreshCmdlets` with `update=true` now requires confirmation, like risky expressions.
- Cache files are written with owner-only permissions (`0600`, directories `0700`). Cache files created by earlier versions keep their old mode until deleted or `chmod 600`.
- Commands outside the safe list that used to run silently (for example `Get-Content`, `Get-ChildItem`, `Import-Module`, `Export-Csv`) now ask for confirmation first.

## [0.0.9] - 2026-10-25

- Persisted connections: `--persisted-connections` (or `PNP_MCP_PERSISTED_CONNECTIONS`) takes a JSON array of `{"tenant","clientId"}` (or `@file`). When an expression runs `Connect-PnPOnline -Url` for a listed tenant without `-ClientId`, the server adds the configured client ID and `-Interactive` to reuse the persisted login. Unlisted tenants behave as before.
- Persisted connections accept an optional `name`, and `pnpRunCmdlet` takes a `profile` argument to select one explicitly (unknown profiles fail with `[UNKNOWN_PROFILE]`).
- `--strict-connections` (or `PNP_MCP_STRICT_CONNECTIONS=1`) refuses `Connect-PnPOnline -Url` to a tenant that is not in the persisted connections (`[TENANT_NOT_CONFIGURED]`). It only has an effect together with `--persisted-connections`.

## [0.0.8] - 2026-10-22

- Optional automatic connection: `--url`, `--client-id` and `--tenant` (or `PNP_MCP_URL`, `PNP_MCP_CLIENTID`, `PNP_MCP_TENANT`) make `pnpRunCmdlet` connect to the site before every run, reusing a login persisted with `Connect-PnPOnline -PersistLogin`. Without `--url` behaviour is unchanged.
- A failed automatic connection returns a message with the command to sign in again.
- `Get-PnPAccessToken` and `Get-PnPConnection` now require confirmation; with automatic connection enabled, so does `Connect-PnPOnline` to another site.
- Added the `version` subcommand (`--version` still works).

## [0.0.7] - 2026-10-21

- fix: warning message

## [0.0.6] - 2026-10-21

- `pnpRunCmdlet` returns PowerShell warnings from successful runs (`[WARNINGS]` block and `warnings` field) instead of dropping them.
- Long-running `pnpRunCmdlet` calls send MCP progress notifications every 5 s when the client supplies a progress token.
- Added a `Dockerfile` (with PowerShell and PnP.PowerShell), `make docker` / `make docker-run`, and a README section on testing with Docker.

## [0.0.5] - 2026-10-21

- Added the `pnp://best-practices` resource and the prompts `pnpAuditSitePermissions`, `pnpInventoryLists`, `pnpFindCmdlet` and `pnpTeamsOverview`.
- `pnpRunCmdlet` accepts `offset` to page through truncated output (item index for JSON arrays, character offset otherwise); the `[TRUNCATED]` notice names the next offset.
- `pnpSearchCmdlets` ranks exact verb/noun matches first, also matches parameter names, accepts `verb`/`noun` filters and returns related cmdlets.
- Docs: fixed stale references in best-practices.md and documented the variable-assignment pitfall, paging and search.

## [0.0.4] - 2026-10-21

- Tools now return structured content with a published output schema (`ok` flag, parsed JSON in `data`, `truncated`, confirmation fields, etc.); the text output is unchanged.
- Added human-readable titles and refined annotations for all tools.
- Narrowed the network error detection to avoid false positives.
- `pnpRunCmdlet` notes when `timeoutSec` or `maxChars` was capped at its maximum.
- `pnpGetCmdletDocs` returns a clear error when a cmdlet does not exist.

## [0.0.3] - 2026-10-20

- Management of destructive actions.
- Performance optimizations.

## [0.0.2] - 2026-10-20

- Release pipeline fixes.

## [0.0.1] - 2026-10-20

- Initial release: PnP PowerShell MCP server.
