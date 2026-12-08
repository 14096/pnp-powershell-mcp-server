# PnP.PowerShell MCP Server

<div align="center">
  <img src="./assets/logo.png" alt="logo" width="200" height="200">
</div>

</br>
</br>

An [MCP](https://modelcontextprotocol.io) server that lets AI assistants
run [PnP.PowerShell](https://pnp.github.io/powershell/) cmdlets against
SharePoint and Microsoft 365.

- **Always current:** the cmdlet list is read from the installed module and
  refreshed when the module changes.
- **Docs-first:** current documentation is one tool call away, and unchecked
  cmdlets are flagged.
- **Validated:** PnP cmdlet and parameter names are checked before anything runs.
- **Readable errors:** connection, sign-in and permission problems come back with
  clear next steps.

See [best-practices.md](best-practices.md) for usage guidance.

## Prerequisites

To use the server:

- PowerShell 7+ (`pwsh`) in PATH
- `Install-Module PnP.PowerShell -Scope CurrentUser`
- An Entra ID app registration: https://pnp.github.io/powershell/articles/registerapplication.html

To build from source, additionally: Go (see `go.mod`).

## Install

```sh
git clone https://github.com/14096/pnp-powershell-mcp-server.git
cd pnp-powershell-mcp-server
make build        # -> bin/pnp-powershell-mcp-server
bin/pnp-powershell-mcp-server version   # print the version, e.g. v0.2.0
```

Or install straight from GitHub with Go (the binary lands in `$(go env GOPATH)/bin`):

```sh
go install github.com/14096/pnp-powershell-mcp-server@latest
```

Or download a prebuilt binary (Linux, macOS, Windows; amd64/arm64) from the
[Releases](https://github.com/14096/pnp-powershell-mcp-server/releases) page and
verify it against `checksums.txt`.

Use the **absolute path** to the binary in the client configs below
(`/path/to/pnp-powershell-mcp-server/bin/pnp-powershell-mcp-server`). On
Windows build with `go build -o bin/pnp-powershell-mcp-server.exe .` and use the
`.exe` path.

## Client setup

The server speaks MCP over **stdio**, so every client just needs the command to
start it. Restart the client after editing its config.

### OpenCode

`opencode.json` (project) or `~/.config/opencode/opencode.json` (global):

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "pnp-powershell": {
      "type": "local",
      "command": [
        "/path/to/pnp-powershell-mcp-server/bin/pnp-powershell-mcp-server"
      ],
      "enabled": true
    }
  }
}
```

### Claude Code

```sh
claude mcp add pnp-powershell -- /path/to/pnp-powershell-mcp-server/bin/pnp-powershell-mcp-server
# or share with the team through the repo's .mcp.json:
claude mcp add --scope project pnp-powershell -- /path/to/pnp-powershell-mcp-server/bin/pnp-powershell-mcp-server
```

Check with `claude mcp list` or `/mcp` inside Claude Code.

### Cursor

`~/.cursor/mcp.json` (global) or `.cursor/mcp.json` (project):

```json
{
  "mcpServers": {
    "pnp-powershell": {
      "command": "/path/to/pnp-powershell-mcp-server/bin/pnp-powershell-mcp-server"
    }
  }
}
```

Enable it under _Settings -> MCP_.

### VS Code (GitHub Copilot Chat)

`.vscode/mcp.json` in the workspace (or run _MCP: Open User Configuration_):

```json
{
  "servers": {
    "pnp-powershell": {
      "type": "stdio",
      "command": "/path/to/pnp-powershell-mcp-server/bin/pnp-powershell-mcp-server"
    }
  }
}
```

Open Copilot Chat in **Agent** mode and enable the server's tools in the tools picker.

### GitHub Copilot CLI

`~/.copilot/mcp-config.json` (or use `/mcp add` inside the CLI):

```json
{
  "mcpServers": {
    "pnp-powershell": {
      "type": "local",
      "command": "/path/to/pnp-powershell-mcp-server/bin/pnp-powershell-mcp-server",
      "args": [],
      "tools": ["*"]
    }
  }
}
```

Config locations and field names change between client versions; if something
doesn't match, check the client's MCP documentation.

### First use

1. Connect once in a separate PowerShell 7 session (the token cache is reused):
   `Connect-PnPOnline -Url "https://<tenant>.sharepoint.com" -Interactive -ClientId "<app-id>"`
2. Ask the assistant to check the connection (`pnpTestConnection`), then something
   like "list the lists on my site". It will use
   `pnpSearchCmdlets` -> `pnpGetCmdletDocs` -> `pnpRunCmdlet`.

## Local development

```sh
make build     # compile to bin/
make test      # unit tests (integration tests skip without pwsh + PnP.PowerShell)
make vet fmt   # static checks / formatting
```

**Point a client at your working copy.** Use the `bin/` binary in the client
config, run `make build` after each change, then restart or reload the MCP
server in the client. To skip the manual build, run from source instead:

```json
{
  "command": "sh",
  "args": ["-c", "cd /path/to/pnp-powershell-mcp-server && exec go run ."]
}
```

(In OpenCode: `"command": ["sh", "-c", "cd /path/... && exec go run ."]`.)

**Try tools without an AI client** using the MCP Inspector:

```sh
npx @modelcontextprotocol/inspector ./bin/pnp-powershell-mcp-server
```

**Test in Docker.** The `Dockerfile` builds the server and bundles PowerShell 7
with `PnP.PowerShell`, so you can try it without installing anything locally:

```sh
make docker        # docker build -t pnp-powershell-mcp-server .
make docker-run    # run on stdio (docker run -i --rm)
npx @modelcontextprotocol/inspector docker run -i --rm pnp-powershell-mcp-server
```

To use it from a client, set the command to `docker` with args
`["run", "-i", "--rm", "pnp-powershell-mcp-server"]`. Keep `-i` and omit `-t`
(stdio transport). Interactive browser login (`Connect-PnPOnline -Interactive`)
does not work inside a container, so use it to check startup, tool listing,
cmdlet search and docs; for real tenant access use the local binary.

**Debugging tips**

- Logs go to **stderr**; stdout is reserved for the MCP protocol, so never
  print to stdout in server code.
- The catalog cache is `~/.cache/pnp-powershell-mcp-server/catalog.json`;
  delete it to force a rebuild.
- PowerShell scripts live in `internal/pwsh/scripts/*.ps1` and are embedded at
  build time, so rebuild after editing them.

## Flags

All flags also have an environment variable where listed. Run with `--help` for
the full text.

| Flag                               | Env var                                             | Purpose                                                                                               |
| ---------------------------------- | --------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `--url`, `--client-id`, `--tenant` | `PNP_MCP_URL`, `PNP_MCP_CLIENTID`, `PNP_MCP_TENANT` | Connect automatically to one site before every run                                                    |
| `--persisted-connections`          | `PNP_MCP_PERSISTED_CONNECTIONS`                     | JSON array (or `@file`) of tenants and client IDs whose persisted login is reused                     |
| `--strict-connections`             | `PNP_MCP_STRICT_CONNECTIONS=1`                      | Refuse `Connect-PnPOnline` to tenants not in `--persisted-connections`                                |
| `--no-structured-output`           | `PNP_MCP_NO_STRUCTURED_OUTPUT=1`                    | Return only the Markdown text, no `structuredContent`/output schemas (for clients that show raw JSON) |
| `--pass-env`                       | `PNP_MCP_PASS_ENV`                                  | Extra environment variable names to pass to PowerShell                                                |
| `--elicitation`                    |                                                     | Use the client's native confirmation prompt                                                           |
| `--debug`                          |                                                     | Verbose logging to stderr (includes executed expressions)                                             |
| `--version`, `version`             |                                                     | Print the version and exit                                                                            |

## Tools

| Tool                | Purpose                                                                                                                                                  |
| ------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `pnpSearchCmdlets`  | Ranked keyword search over installed cmdlets, optional `verb`/`noun` filters, related cmdlets                                                            |
| `pnpGetCmdletDocs`  | Current docs for a cmdlet (online, falls back to local `Get-Help`)                                                                                       |
| `pnpRunCmdlet`      | Run an expression in a fresh `pwsh`; names are validated and risky operations need your confirmation (optional `profile` selects a persisted connection) |
| `pnpRefreshCmdlets` | Rebuild the catalog; `update: true` installs the latest module first and needs your confirmation                                                         |
| `pnpGetModuleInfo`  | Installed version, catalog status                                                                                                                        |
| `pnpTestConnection` | Verify site access and report its title and URL; uses `--url` or accepts `siteUrl` with either a client ID or persisted profile                          |

Recommended flow: search -> docs -> run.

### Resources and prompts

- Resource `pnp://best-practices`: the [best-practices.md](best-practices.md)
  guide, embedded in the binary.
- Prompts (read-only starting points): `pnpAuditSitePermissions`,
  `pnpInventoryLists`, `pnpFindCmdlet`, `pnpTeamsOverview`.

Every tool also returns **structured content** with a published output schema,
next to the text block, which is formatted as Markdown (see
[Output and performance](#output-and-performance)). Each result has an `ok` flag (`false`
on errors). Highlights: `pnpSearchCmdlets` returns `results[{name, synopsis}]`;
`pnpRunCmdlet` returns the parsed JSON in `data` when the output is
complete valid JSON, plus `truncated`, `confirmationRequired`, `confirmationToken`,
`cancelled` and `undocumentedCmdlets`; `pnpGetCmdletDocs` returns `source` and
`moduleVersion` (the documentation itself is in the text block); `pnpGetModuleInfo` and `pnpRefreshCmdlets` return
versions and counts.

`pnpRunCmdlet` runs each expression in a fresh `pwsh` process with
`$ErrorActionPreference = 'Stop'`. Before executing, it parses the expression and
rejects unknown `*-PnP*` cmdlets and parameters. The expression is passed via an
environment variable, never interpolated into a script. If a cmdlet's docs were
not fetched in the session, the result carries a note.

## Security and confirmation of risky operations

`pnpRunCmdlet` executes PowerShell with your user's privileges and the
permissions of your `Connect-PnPOnline` session. Before running anything, the
expression is analysed and **risky operations require your confirmation**. No
configuration or environment variable is needed; the confirmation happens in the
conversation.

What counts as risky:

- Anything that is not a PnP.PowerShell cmdlet or a known-safe formatting
  command (`Select-Object`, `Where-Object`, `ForEach-Object`, `Sort-Object`,
  `ConvertTo-Json`, `Get-Date`, `Write-*`, ...). This covers local file access
  (`Get-Content`, `Get-ChildItem`), `Import-Module`, `Set-Alias`, `New-Object`,
  `Export-*` and similar
- Static .NET calls outside a small safe set (`[math]`, `[string]`, `[guid]`,
  `[uri]`, `[regex]`, ...), for example `[System.IO.File]::WriteAllText(...)` or
  `[Diagnostics.Process]::Start(...)`, and method calls that run code or reach
  outside SharePoint (`[scriptblock]::Create(...)`, `.Invoke()`, `.Download*()`)
- Reading environment variables (`$env:...`) and `$ExecutionContext` / `$Host`
- Privilege changes: `Grant-PnP*`, `Register-PnP*`, `Set-PnPTenant*`,
  `Set-PnP*Permission*`, `Add-PnPSiteCollectionAdmin`, `Add-PnP*GroupOwner`,
  app deployment (`Add-`/`Publish-`/`Install-PnPApp`) and sharing parameters such
  as `-SharingCapability`
- `pnpRefreshCmdlets` with `update: true` (installs code from PSGallery)
- Destructive verbs: `Remove-*`, `Clear-*`, `Reset-*`, `Revoke-*`, `Unpublish-*`,
  `Uninstall-*`, `Unregister-*`, `Disable-*`, `Deny-*`, `Stop-*`, `Restart-*`
  (aliases like `rm`/`del` are resolved)
- PnP cmdlets that read or write the local filesystem, detected by their
  parameters: `-Path`, `-LiteralPath`, `-Out`, `-OutPath`, `-AsFile`,
  `-CertificatePath` and similar (also when abbreviated, positional, splatted or
  piped), for example `Get-PnPFile -AsFile`, `Add-PnPFile -Path` or
  `Get-PnPSiteTemplate -Out`. `-Path` on cmdlets where it is a SharePoint path
  (`Set-PnPList`, `*-PnPEntraIDAppFilePermission`) is not affected
- Write calls through `Invoke-PnPSPRestMethod` / `Invoke-PnPGraphMethod`
  (any `-Method` other than `Get`) and `Invoke-PnPBatch`
- Method calls such as `.Delete()`, `.DeleteObject()`, `.Recycle()`
- Exposing credentials: `Get-PnPAccessToken`, `Get-PnPConnection`
- With automatic connection enabled: `Connect-PnPOnline` to any site other than
  the configured `--url` (or with a non-literal URL)
- Arbitrary code or side effects: `Invoke-Expression`, `Invoke-Command`,
  `Start-Process`, `Invoke-WebRequest`, `Invoke-RestMethod`, file writes,
  external programs, and dynamic invocation like `& $cmd`

How confirmation works:

1. The call returns without executing anything and lists exactly what would happen.
2. **Default - confirmation in the conversation (works in every client):** the
   assistant is told to show you the operations and ask for an explicit yes/no.
   Only after you say yes does it retry with a single-use, 5-minute token bound
   to that exact expression. This relies on the assistant following its
   instructions, so also keep your client's own tool approval enabled for
   `pnpRunCmdlet`.
3. **Optional - native client prompt:** start the server with `--elicitation` and
   clients that support MCP elicitation show a confirmation dialog themselves,
   which the model cannot answer. It is off by default because some clients
   (OpenCode, for example) accept the request but only display the dialog later,
   such as after a restart, which leaves the call stuck. Enable it only for
   clients where it works (add `"--elicitation"` to the command arguments). If a
   prompt goes unanswered for 45 s, the server falls back to the conversation.

Declined requests never reach PowerShell. Read-only expressions run without any prompt.

Approved expressions run with your full permissions. This is a safety net, not
a sandbox: the check is an allowlist over the parsed expression, but static
analysis can never be complete. Also:

- The default conversational confirmation relies on the assistant following its
  instructions, so content it reads (list items, files) could try to talk it into
  approving. Prefer `--elicitation` where your client supports it.
- **Environment:** PowerShell only inherits a safe subset of the server's
  environment (`PATH`, `HOME`, temp, proxy and certificate settings, locale,
  `XDG_*`, `DOTNET_*`, managed identity variables), so ambient secrets such as
  cloud or API tokens are not readable by expressions. To pass more on purpose,
  for example for `-EnvironmentVariable` authentication, use
  `--pass-env AZURE_CLIENT_ID,AZURE_CLIENT_SECRET` (or `PNP_MCP_PASS_ENV`).
- **Cache files** are written with owner-only permissions.
- Use an Entra ID app with least-privilege permissions.
- Don't run it against production tenants unattended.

## Output and performance

- **Markdown text:** the text block is Markdown so it reads the same in any
  client. A JSON array of objects becomes a table (up to 50 rows and 8 columns,
  cells cut at 80 characters, columns in JSON key order), a JSON object becomes a `- **key**: value` list,
  and other JSON is shown in a fenced `json` block. Warnings are a bullet list
  and notices are `> **Note:**` blockquotes. Docs, search, module status and
  connection results share the same `###` title plus list layout. Text blocks
  carry `audience: ["user", "assistant"]` annotations.
- **Structured content only for data:** `structuredContent` holds the typed
  result and does not repeat the text. If a client shows that JSON instead of
  the Markdown, start the server with `--no-structured-output` (or
  `PNP_MCP_NO_STRUCTURED_OUTPUT=1`) to return only the text block. In that mode
  JSON that a table would shorten (more than 50 rows or 8 columns, or long
  values) is returned in full as a fenced `json` block instead.
- **Compact output:** valid JSON (for example from `ConvertTo-Json`) is compacted
  before it is returned, which saves tokens.
- **Paging:** pass `offset` to `pnpRunCmdlet` to continue after a truncated
  result. It is an item index for JSON arrays and a character offset otherwise;
  the `[TRUNCATED]` notice names the next `offset`. The expression is re-run for
  each page.
- **Size limit:** output over `maxChars` (default 30,000, max 200,000; set per
  call) is truncated with a notice. JSON arrays are cut at item boundaries, so
  the result stays valid JSON, and the notice says how many items were shown
  (`Showing 120 of 4,300 items`) and how to narrow the query (`-First`,
  `-Query`, `Select-Object`). Capture is also capped at 16 MB per command.
- **Docs cache:** documentation pages are cached on disk
  (`~/.cache/pnp-powershell-mcp-server/docs/<module version>/`) for 24 hours and
  re-fetched after a module update. If you are offline, stale cached pages are
  still served.
- **Instant start:** the server answers immediately and loads or rebuilds the
  cmdlet catalog in the background (a first-ever start takes ~4 s to build it;
  tools that need the catalog wait for it).
- **Fresh process per call:** each call starts a new `pwsh` (about 0.8 s
  including the module import). This is deliberate: no state leaks between calls
  and a hung command can be killed cleanly, so a persistent session is not used.

## Authentication

By default the server does **not** manage authentication. You can optionally let
it connect for you (see below).

### Default: the expression connects

Sign in once with a persisted login:

```powershell
Connect-PnPOnline -Url "https://<tenant>.sharepoint.com" -Interactive -ClientId "<app-id>" -PersistLogin
```

Each `pnpRunCmdlet` call runs in a fresh `pwsh`, so a connection is not shared
between calls; only the token cache is. Name the site in your prompt and the
assistant includes a `Connect-PnPOnline` in the expression, which reuses the
cached token. Nothing needs to be configured.

### Optional: automatic connection

To avoid naming the site and client ID every time, start the server with `--url`
and `--client-id` (and `--tenant` if you use one), or set the env vars
`PNP_MCP_URL`, `PNP_MCP_CLIENTID`, `PNP_MCP_TENANT`. Use the same values as the
persisted login: the cached token belongs to that app. `--url` must be an `https`
URL.

```json
"command": ["/path/to/pnp-powershell-mcp-server", "--url", "https://<tenant>.sharepoint.com", "--client-id", "<app-id>"]
```

- Before every `pnpRunCmdlet` call the server runs
  `Connect-PnPOnline -Interactive` for that site, which reuses the persisted
  token, and the assistant is told not to ask you to connect.
- An expression with its own `Connect-PnPOnline` skips the automatic connection.
  If it targets another site, you are asked to confirm first.
- If the persisted login is missing or expired, the call fails with a message
  showing the command to run again. Risky operations are still confirmed first.
- Without `--url`, nothing changes.
- The persisted token is a standing credential for anything running as your
  user, so register the app with least-privilege permissions.
- Whether `-PersistLogin` survives across processes depends on your
  PnP.PowerShell version and OS.

### Optional: persisted connections

If you work with multiple tenants, list them with their client IDs using
`--persisted-connections`. The value is a JSON array, provided in one of three ways.

**1. Inline**, as the value of `--persisted-connections` (quotes must be escaped
inside the client's JSON config):

```json
"command": ["/path/to/pnp-powershell-mcp-server", "--persisted-connections", "[{\"name\":\"contoso-prod\",\"tenant\":\"contoso\",\"clientId\":\"<app-id>\"}]"]
```

**2. From a file**, by prefixing the path with `@`. This is easier to read and
edit, and avoids escaping. Create a file, for example
`~/.config/pnp-powershell-mcp-server/connections.json`:

```json
[
  { "tenant": "contoso", "clientId": "<app-id>" },
  {
    "name": "fabrikam-prod",
    "tenant": "fabrikam",
    "clientId": "<other-app-id>"
  }
]
```

and point the server to it:

```json
"command": ["/path/to/pnp-powershell-mcp-server", "--persisted-connections", "@/home/me/.config/pnp-powershell-mcp-server/connections.json"]
```

Use an absolute path; the file is read when the server starts, so restart the
server after editing it.

**3. Environment variable:** set `PNP_MCP_PERSISTED_CONNECTIONS` to either the
inline JSON or the `@/path/to/file.json` form.

Each entry uses the tenant name only (`contoso`, not a URL) and the client ID of
the app used for `-PersistLogin`.

- When an expression runs `Connect-PnPOnline -Url <site>` without `-ClientId`,
  and the site's tenant is in the list (`contoso.sharepoint.com`,
  `contoso-admin.sharepoint.com` and `contoso-my.sharepoint.com` all match
  `contoso`; `https` only), the server adds the configured `-ClientId` and
  `-Interactive` so the persisted login is reused.
- The injection happens without a notice in the result.
- No match, an explicit `-ClientId`, or another auth method (certificate, managed
  identity, ...) leaves the command untouched, so the normal flow applies and you
  are asked to connect if there is no valid login.
- The list holds no secrets, only tenant names and client IDs.
- Entries may have an optional `name` (default: the tenant). Pass it as the
  `profile` argument of `pnpRunCmdlet` to pick that connection explicitly. The
  profile takes precedence over the tenant match: it applies to any
  `Connect-PnPOnline` call without `-ClientId`, whatever the site URL. An unknown
  profile fails with `[UNKNOWN_PROFILE]`.
- A tenant that is not listed still works (PnP.PowerShell may reuse a login from
  its own token cache). Use `--strict-connections` (or
  `PNP_MCP_STRICT_CONNECTIONS=1`) to refuse such connections with
  `[TENANT_NOT_CONFIGURED]`. Strict mode only has an effect when
  `--persisted-connections` is set.
- This applies to connections made by your expressions. The automatic connection
  (`--url`) is made before the expression runs and is not affected.

Authentication that reads secrets from environment variables needs those names in
`--pass-env` (see Security). See [best-practices.md](best-practices.md) for device
login, certificate and managed identity options. Never put credentials in expressions.

## Error messages

Common failures are translated into short, actionable messages:

| Situation                                | Message                                            |
| ---------------------------------------- | -------------------------------------------------- |
| Not signed in                            | "Not connected" + how to run `Connect-PnPOnline`   |
| Token expired / re-auth needed           | Asks you to reconnect                              |
| Access denied / missing permission       | Points to required app permissions                 |
| Module missing                           | Shows the `Install-Module` command                 |
| Network problem                          | Suggests checking connection/proxy                 |
| Unknown cmdlet / parameter, syntax error | Names the problem and points to `pnpGetCmdletDocs` |

Anything else is returned with the PowerShell error ID and details.

## Keeping cmdlets up to date

- The catalog is built from `Get-Command -Module PnP.PowerShell` and cached in
  the user cache dir (`~/.cache/pnp-powershell-mcp-server/catalog.json`). It is
  rebuilt when the installed module version changes.
- To pick up a newer module, call `pnpRefreshCmdlets` with `update: true` (you are asked to confirm, since it installs code from PSGallery).
- Unknown-cmdlet errors trigger a background catalog rebuild.
- Docs come from the `dev` branch of the PnP repo, so they may differ slightly
  from the installed version.
