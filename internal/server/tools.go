package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/14096/pnp-powershell-mcp-server/internal/catalog"
	"github.com/14096/pnp-powershell-mcp-server/internal/docs"
	"github.com/14096/pnp-powershell-mcp-server/internal/pwsh"
)

const (
	maxSearchLimit = 100
	defaultTimeout = 120 * time.Second
	maxTimeout     = 900 * time.Second
)

var (
	cmdletNameRe = regexp.MustCompile(`(?i)^[A-Za-z]+-PnP[A-Za-z0-9]+$`)
	cmdletUseRe  = regexp.MustCompile(`\b([A-Za-z]+-PnP[A-Za-z0-9]+)\b`)
)

const (
	tagError     = "[ERROR] "
	tagCancelled = "[CANCELLED] The user declined. Nothing was executed."
)

func ok(text string) (*mcp.CallToolResult, any, error) { return result(text, false) }

func fail(format string, args ...any) (*mcp.CallToolResult, any, error) {
	return result(tagError+fmt.Sprintf(format, args...), true)
}

func resultWith(text string, out any) (*mcp.CallToolResult, any, error) {
	r, _, _ := ok(text)
	return r, out, nil
}

func resultWithError(text string, out any) (*mcp.CallToolResult, any, error) {
	r, _, _ := result(text, true)
	return r, out, nil
}

func result(text string, isError bool) (*mcp.CallToolResult, any, error) {
	tc := &mcp.TextContent{Text: text, Annotations: &mcp.Annotations{Audience: []mcp.Role{"user", "assistant"}}}
	return &mcp.CallToolResult{Content: []mcp.Content{tc}, IsError: isError}, nil, nil
}

type runOut struct {
	Ok                   bool     `json:"ok" jsonschema:"true when the expression ran successfully"`
	Data                 any      `json:"data,omitempty" jsonschema:"parsed JSON when the output is complete, valid JSON"`
	Truncated            bool     `json:"truncated,omitempty" jsonschema:"true when the output was cut"`
	ConfirmationRequired bool     `json:"confirmationRequired,omitempty" jsonschema:"true when nothing ran because the user must confirm risky operations"`
	ConfirmationToken    string   `json:"confirmationToken,omitempty" jsonschema:"single-use token to pass after the user approved"`
	Cancelled            bool     `json:"cancelled,omitempty" jsonschema:"true when the user declined"`
	UndocumentedCmdlets  []string `json:"undocumentedCmdlets,omitempty" jsonschema:"cmdlets used without consulting pnpGetCmdletDocs this session"`
	Warnings             []string `json:"warnings,omitempty" jsonschema:"warnings and other stderr output from a successful run"`
}

type docsOut struct {
	Ok            bool   `json:"ok"`
	Cmdlet        string `json:"cmdlet,omitempty"`
	ModuleVersion string `json:"moduleVersion,omitempty"`
	Source        string `json:"source,omitempty" jsonschema:"online or local"`
}

type searchResult struct {
	Name     string `json:"name"`
	Synopsis string `json:"synopsis,omitempty"`
}

type searchOut struct {
	Ok          bool           `json:"ok"`
	Version     string         `json:"version,omitempty"`
	CmdletCount int            `json:"cmdletCount,omitempty"`
	Query       string         `json:"query,omitempty"`
	Results     []searchResult `json:"results,omitempty"`
	Related     []string       `json:"related,omitempty" jsonschema:"other cmdlets on the same noun as the top result"`
}

type refreshOut struct {
	Ok              bool   `json:"ok"`
	Updated         bool   `json:"updated,omitempty" jsonschema:"true when the module was updated from PSGallery"`
	Version         string `json:"version,omitempty"`
	PreviousVersion string `json:"previousVersion,omitempty"`
	CmdletCount     int    `json:"cmdletCount,omitempty"`

	ConfirmationRequired bool   `json:"confirmationRequired,omitempty" jsonschema:"true when nothing ran because the user must confirm the update"`
	ConfirmationToken    string `json:"confirmationToken,omitempty" jsonschema:"single-use token to pass after the user approved"`
	Cancelled            bool   `json:"cancelled,omitempty" jsonschema:"true when the user declined"`
}

type moduleOut struct {
	Ok                bool      `json:"ok"`
	PowerShellVersion string    `json:"powershellVersion,omitempty"`
	Healthy           bool      `json:"healthy"`
	Problems          []string  `json:"problems,omitempty"`
	InstalledVersion  string    `json:"installedVersion,omitempty"`
	CmdletCount       int       `json:"cmdletCount,omitempty"`
	CatalogUpdatedAt  time.Time `json:"catalogUpdatedAt,omitempty"`
	CatalogError      string    `json:"catalogError,omitempty"`
}

type connectionOut struct {
	Ok        bool   `json:"ok" jsonschema:"true when the connection and site check succeeded"`
	Connected bool   `json:"connected" jsonschema:"true when the site was reached successfully"`
	SiteTitle string `json:"siteTitle,omitempty"`
	SiteURL   string `json:"siteUrl,omitempty"`
}

type connectionArgs struct {
	SiteURL  string `json:"siteUrl,omitempty" jsonschema:"HTTPS SharePoint site URL; optional when the server has --url configured"`
	ClientID string `json:"clientId,omitempty" jsonschema:"Entra ID app client ID for interactive sign-in; omit when using a configured persisted connection or --url"`
	Profile  string `json:"profile,omitempty" jsonschema:"configured persisted connection profile to use when connecting to siteUrl"`
}

type runArgs struct {
	Expression        string `json:"expression" jsonschema:"PowerShell expression using PnP.PowerShell cmdlets, e.g. Get-PnPList | Select-Object Title,Id | ConvertTo-Json"`
	TimeoutSec        int    `json:"timeoutSec,omitempty" jsonschema:"timeout in seconds (default 120, max 900)"`
	MaxChars          int    `json:"maxChars,omitempty" jsonschema:"max characters of output to return (default 30000, max 200000); longer output is truncated with a notice"`
	Offset            int    `json:"offset,omitempty" jsonschema:"page start: item index for JSON array output, character offset otherwise. Use the offset named in a [TRUNCATED] notice to fetch the next page; the expression is re-run"`
	Profile           string `json:"profile,omitempty" jsonschema:"name of a configured persisted connection to use for Connect-PnPOnline calls without -ClientId (default: matched by the site URL tenant)"`
	ConfirmationToken string `json:"confirmationToken,omitempty" jsonschema:"token from a previous [CONFIRMATION REQUIRED] response; only pass it after the user explicitly approved"`
}

func (s *Server) runCmdlet(ctx context.Context, req *mcp.CallToolRequest, a runArgs) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(a.Expression) == "" {
		return fail("expression is required")
	}
	timeout := time.Duration(a.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	var limitNotes []string
	if timeout > maxTimeout {
		timeout = maxTimeout
		limitNotes = append(limitNotes, fmt.Sprintf("timeoutSec was limited to the maximum of %d", int(maxTimeout.Seconds())))
	}
	if a.MaxChars > maxMaxChars {
		limitNotes = append(limitNotes, fmt.Sprintf("maxChars was limited to the maximum of %d", maxMaxChars))
	}

	answer := s.userDecision(req, a.Expression)
	if answer == declined {
		return resultWith(tagCancelled, runOut{Cancelled: true})
	}
	confirmed := answer == approved || (a.ConfirmationToken != "" && s.tokens.redeem(a.ConfirmationToken, a.Expression))
	s.log.Debug("running expression", "expression", a.Expression, "confirmed", confirmed, "timeout", timeout)
	res, err := s.exec(ctx, req, a.Expression, a.Profile, confirmed, timeout)
	if err != nil {
		return s.execFailure(err, timeout)
	}

	if res.ExitCode == pwsh.ExitConfirmationRequired {
		creq, perr := parseConfirmationRequest(res.Stdout)
		if perr != nil || len(creq.Actions) == 0 {
			return fail("could not interpret the confirmation request: %v", perr)
		}
		summary := describe(creq.Actions)
		if s.canElicit(req) && !s.elicitationDisabled(req) {
			if s.useMultiRoundTrip(req) {
				return &mcp.CallToolResult{
					InputRequests: mcp.InputRequestMap{elicitKey: confirmationPrompt(summary, a.Expression)},
					RequestState:  s.sign(a.Expression),
				}, nil, nil
			}
			switch s.askUser(ctx, req, confirmationPrompt(summary, a.Expression)) {
			case declined:
				return resultWith(tagCancelled, runOut{Cancelled: true})
			case approved:
				if res, err = s.exec(ctx, req, a.Expression, a.Profile, true, timeout); err != nil {
					return s.execFailure(err, timeout)
				}
			}
		}
		if res.ExitCode == pwsh.ExitConfirmationRequired {
			token := s.tokens.issue(a.Expression)
			r, _, _ := ok(fmt.Sprintf("[CONFIRMATION REQUIRED] Nothing was executed. This expression contains risky operations:\n%s\n\n"+
				"Show this to the user and ask for an explicit yes/no in the conversation. Only if they clearly approve, call pnpRunCmdlet again "+
				"with the identical expression and confirmationToken %q (valid %d minutes, single use).",
				summary, token, int(confirmationTTL.Minutes())))
			return r, runOut{ConfirmationRequired: true, ConfirmationToken: token}, nil
		}
	}
	missing := s.undocumented(a.Expression)

	if res.ExitCode != 0 {
		if strings.Contains(res.Stderr, "UNKNOWN_CMDLET") {
			go func() { _ = s.store.Rebuild(context.WithoutCancel(ctx)) }()
		}
		msg := prettyError(res.ExitCode, res.Stderr)
		if len(missing) > 0 {
			msg += "\nHint: documentation was not consulted for " + strings.Join(missing, ", ") + "; call pnpGetCmdletDocs."
		}
		return result(msg, true)
	}

	out, notice := formatOutputParts(res.Stdout, clampMaxChars(a.MaxChars), a.Offset)
	if looksLikeJSON(out) {
		if notice == "" && !res.Truncated {
			out = renderJSONMarkdown(out, s.noStructured)
		} else {
			out = fence(out, "json")
		}
	}
	truncatedPage := strings.HasPrefix(notice, "[TRUNCATED]")
	if notice != "" {
		out += noticeBlock(notice)
	}
	if res.Truncated {
		out += "\n\n> **[TRUNCATED]** Output exceeded the server's capture limit and was cut. " + narrowHint
	}
	if len(missing) > 0 {
		out += note("Docs not consulted this session for: " + strings.Join(missing, ", ") +
			". Verify with pnpGetCmdletDocs before relying on or repeating this.")
	}
	if len(limitNotes) > 0 {
		out += note(strings.Join(limitNotes, "; ") + ".")
	}
	var warnings []string
	for _, l := range strings.Split(strings.TrimSpace(res.Stderr), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			warnings = append(warnings, l)
		}
	}
	if len(warnings) > 0 {
		out += warningsBlock(warnings)
	}
	data := runOut{Ok: true, Truncated: res.Truncated || truncatedPage, UndocumentedCmdlets: missing, Warnings: warnings}
	if trimmed := strings.TrimSpace(res.Stdout); trimmed != "" && (trimmed[0] == '{' || trimmed[0] == '[') && !data.Truncated && a.Offset <= 0 {
		var v any
		if json.Unmarshal([]byte(trimmed), &v) == nil {
			data.Data = v
		}
	}
	r, _, _ := ok(out)
	return r, data, nil
}

type docsArgs struct {
	Cmdlet string `json:"cmdlet" jsonschema:"exact cmdlet name, e.g. Get-PnPList"`
}

func (s *Server) getCmdletDocs(ctx context.Context, _ *mcp.CallToolRequest, a docsArgs) (*mcp.CallToolResult, any, error) {
	name := strings.TrimSpace(a.Cmdlet)
	if !cmdletNameRe.MatchString(name) {
		return fail("invalid cmdlet name; expected e.g. Get-PnPList")
	}

	var sb strings.Builder
	var version, source string
	if cat, _ := s.store.Wait(ctx); cat != nil {
		version = cat.Version
		c := cat.Find(name)
		if c == nil {
			_, noun, _ := strings.Cut(name, "-")
			var similar []string
			for _, x := range cat.Search(strings.TrimPrefix(strings.ToLower(noun), "pnp"), 8) {
				similar = append(similar, x.Name)
			}
			if len(similar) == 0 {
				return fail("%s does not exist in installed PnP.PowerShell %s. Use pnpSearchCmdlets to find the right cmdlet.", name, cat.Version)
			}
			return fail("%s does not exist in installed PnP.PowerShell %s. Similar: %s", name, cat.Version, strings.Join(similar, ", "))
		}
		name = c.Name
		fmt.Fprintf(&sb, "### %s\n\n- **Module version**: PnP.PowerShell %s\n", name, cat.Version)
	}

	md, err := s.docs.Fetch(ctx, name, version)
	if err == nil {
		source = "online"
		fmt.Fprintf(&sb, "- **Source**: online docs (%s%s)\n\n%s", docs.SiteURL, name, demoteHeadings(md, 3))
	} else {
		r, localErr := s.runner.Run(ctx, pwsh.HelpScript, map[string]string{pwsh.EnvCmdlet: name}, 90*time.Second)
		if localErr != nil || r.ExitCode != 0 {
			return fail("could not get docs (online: %v; local: %v %s)", err, localErr, strings.TrimSpace(r.Stderr))
		}
		source = "local"
		fmt.Fprintf(&sb, "- **Source**: local Get-Help (online unavailable: %v)\n\n%s", err, fence(strings.TrimRight(r.Stdout, "\r\n"), "text"))
	}
	s.markConsulted(name)
	return resultWith(sb.String(), docsOut{Ok: true, Cmdlet: name, ModuleVersion: version, Source: source})
}

type searchArgs struct {
	Query string `json:"query" jsonschema:"keywords, e.g. 'list item add' or 'teams channel'; may be empty when verb or noun is given"`
	Verb  string `json:"verb,omitempty" jsonschema:"only cmdlets with this verb, e.g. Get, Add, Set, Remove"`
	Noun  string `json:"noun,omitempty" jsonschema:"only cmdlets with this noun, e.g. List or PnPList"`
	Limit int    `json:"limit,omitempty" jsonschema:"max results (default 20, max 100)"`
}

func (s *Server) searchCmdlets(ctx context.Context, _ *mcp.CallToolRequest, a searchArgs) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(a.Query) == "" && strings.TrimSpace(a.Verb) == "" && strings.TrimSpace(a.Noun) == "" {
		return fail("query is required, e.g. 'list item add' or 'teams channel' (or filter by verb/noun)")
	}
	cat, err := s.store.Wait(ctx)
	if err != nil {
		return fail("%v", err)
	}
	limit := a.Limit
	if limit <= 0 {
		limit = 20
	}
	limit = min(limit, maxSearchLimit)
	found := cat.SearchWith(catalog.SearchOptions{Query: a.Query, Verb: a.Verb, Noun: a.Noun, Limit: limit})
	var sb strings.Builder
	fmt.Fprintf(&sb, "### Cmdlet search\n\nPnP.PowerShell %s (%d cmdlets)\n\n", cat.Version, len(cat.Commands))
	out := searchOut{Ok: true, Version: cat.Version, CmdletCount: len(cat.Commands), Query: a.Query}
	if len(found) == 0 {
		fmt.Fprintf(&sb, "No cmdlets matched %q. Try fewer or broader keywords (e.g. a noun like 'list' or 'site').", a.Query)
		return resultWith(sb.String(), out)
	}
	for _, c := range found {
		fmt.Fprintf(&sb, "- `%s`: %s\n", c.Name, c.Synopsis)
		out.Results = append(out.Results, searchResult{Name: c.Name, Synopsis: c.Synopsis})
	}
	shown := map[string]bool{}
	for _, c := range found {
		shown[c.Name] = true
	}
	for _, r := range cat.Related(found[0].Name, 8) {
		if !shown[r] {
			out.Related = append(out.Related, r)
		}
	}
	if len(out.Related) > 0 {
		fmt.Fprintf(&sb, "\n**Related to `%s`**: %s\n", found[0].Name, "`"+strings.Join(out.Related, "`, `")+"`")
	}
	sb.WriteString("\n> **Next:** pnpGetCmdletDocs for the cmdlet you need, then pnpRunCmdlet.")
	return resultWith(sb.String(), out)
}

type refreshArgs struct {
	Update            bool   `json:"update,omitempty" jsonschema:"also install the latest PnP.PowerShell from PSGallery before refreshing; requires the user's confirmation"`
	ConfirmationToken string `json:"confirmationToken,omitempty" jsonschema:"token from a previous [CONFIRMATION REQUIRED] response; only pass it after the user explicitly approved"`
}

const (
	updateKey     = "pnpRefreshCmdlets update=true"
	updateSummary = "- Install PnP.PowerShell from PSGallery: downloads and installs the latest module version, third-party code that then runs with your permissions"
)

func (s *Server) confirmUpdate(ctx context.Context, req *mcp.CallToolRequest, token string) (r *mcp.CallToolResult, out any, proceed bool) {
	switch s.userDecision(req, updateKey) {
	case declined:
		r, out, _ = resultWith(tagCancelled, refreshOut{Cancelled: true})
		return r, out, false
	case approved:
		return nil, nil, true
	}
	if token != "" && s.tokens.redeem(token, updateKey) {
		return nil, nil, true
	}
	if s.canElicit(req) && !s.elicitationDisabled(req) {
		prompt := confirmationPrompt(updateSummary, updateKey)
		if s.useMultiRoundTrip(req) {
			return &mcp.CallToolResult{InputRequests: mcp.InputRequestMap{elicitKey: prompt}, RequestState: s.sign(updateKey)}, nil, false
		}
		switch s.askUser(ctx, req, prompt) {
		case declined:
			r, out, _ = resultWith(tagCancelled, refreshOut{Cancelled: true})
			return r, out, false
		case approved:
			return nil, nil, true
		}
	}
	tok := s.tokens.issue(updateKey)
	r, _, _ = ok(fmt.Sprintf("[CONFIRMATION REQUIRED] Nothing was executed. Updating installs code from PSGallery:\n%s\n\n"+
		"Show this to the user and ask for an explicit yes/no in the conversation. Only if they clearly approve, call pnpRefreshCmdlets again "+
		"with update=true and confirmationToken %q (valid %d minutes, single use).", updateSummary, tok, int(confirmationTTL.Minutes())))
	return r, refreshOut{ConfirmationRequired: true, ConfirmationToken: tok}, false
}

func (s *Server) refreshCmdlets(ctx context.Context, req *mcp.CallToolRequest, a refreshArgs) (*mcp.CallToolResult, any, error) {
	if a.Update {
		if r, out, proceed := s.confirmUpdate(ctx, req, a.ConfirmationToken); !proceed {
			return r, out, nil
		}
	}
	var oldVersion string
	if c := s.store.Current(); c != nil {
		oldVersion = c.Version
	}
	var sb strings.Builder
	if a.Update {
		r, err := s.runner.Run(ctx, pwsh.UpdateScript, nil, 10*time.Minute)
		if err != nil {
			return fail("update failed: %v", err)
		}
		if r.ExitCode != 0 {
			return fail("update failed: %s", strings.TrimSpace(r.Stderr))
		}
		sb.WriteString("Module update completed.\n")
	}
	if err := s.store.Rebuild(ctx); err != nil {
		return fail("%v", err)
	}
	c := s.store.Current()
	switch {
	case oldVersion == "":
		fmt.Fprintf(&sb, "Catalog built: PnP.PowerShell %s, %d cmdlets.", c.Version, len(c.Commands))
	case oldVersion == c.Version:
		fmt.Fprintf(&sb, "Catalog rebuilt: PnP.PowerShell %s (version unchanged), %d cmdlets.", c.Version, len(c.Commands))
	default:
		fmt.Fprintf(&sb, "Catalog rebuilt: PnP.PowerShell %s (was %s), %d cmdlets.", c.Version, oldVersion, len(c.Commands))
	}
	return resultWith(sb.String(), refreshOut{Ok: true, Updated: a.Update, Version: c.Version, PreviousVersion: oldVersion, CmdletCount: len(c.Commands)})
}

func (s *Server) moduleInfo(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	diag := pwsh.Diagnose(ctx, s.runner)
	info := moduleOut{Ok: true, PowerShellVersion: diag.PSVersion, Healthy: diag.OK(), Problems: diag.Problems}
	if c, err := s.store.Wait(ctx); err == nil {
		info.InstalledVersion = c.Version
		info.CmdletCount = len(c.Commands)
		info.CatalogUpdatedAt = c.UpdatedAt
	} else {
		info.CatalogError = err.Error()
	}
	var sb strings.Builder
	sb.WriteString("### PnP.PowerShell module status\n\n")
	fmt.Fprintf(&sb, "- **Healthy**: %t\n- **PowerShell**: %s\n", info.Healthy, info.PowerShellVersion)
	if info.InstalledVersion != "" {
		fmt.Fprintf(&sb, "- **PnP.PowerShell**: %s (%d cmdlets)\n", info.InstalledVersion, info.CmdletCount)
		fmt.Fprintf(&sb, "- **Catalog updated**: %s\n", info.CatalogUpdatedAt.Format(time.RFC3339))
	}
	if info.CatalogError != "" {
		fmt.Fprintf(&sb, "- **Catalog error**: %s\n", info.CatalogError)
	}
	if len(info.Problems) > 0 {
		sb.WriteString("\n**Problems**\n")
		for _, p := range info.Problems {
			sb.WriteString("- " + p + "\n")
		}
	}
	return resultWith(strings.TrimRight(sb.String(), "\n"), info)
}

const connectionProbe = `$web = Get-PnPWeb -Includes Title, Url
[pscustomobject]@{
  connected = $true
  siteUrl = [string]$web.Url
  siteTitle = [string]$web.Title
} | ConvertTo-Json -Compress`

func (s *Server) testConnection(ctx context.Context, req *mcp.CallToolRequest, a connectionArgs) (*mcp.CallToolResult, any, error) {
	siteURL := strings.TrimSpace(a.SiteURL)
	automatic := s.conn.URL != ""
	if automatic {
		if siteURL != "" && !sameSiteURL(siteURL, s.conn.URL) {
			return resultWithError(tagError+"pnpTestConnection can only check the server's configured automatic connection; the requested site does not match --url.", connectionOut{})
		}
		if strings.TrimSpace(a.ClientID) != "" || strings.TrimSpace(a.Profile) != "" {
			return resultWithError(tagError+"clientId and profile are not used with the server's automatic connection; omit them or unset --url.", connectionOut{})
		}
		siteURL = s.conn.URL
	} else if siteURL == "" {
		return resultWithError(tagError+"siteUrl is required unless the server was started with --url.", connectionOut{})
	}
	if !automatic && strings.TrimSpace(a.ClientID) != "" && strings.TrimSpace(a.Profile) != "" {
		return resultWithError(tagError+"specify either clientId or profile, not both.", connectionOut{})
	}
	if err := validateSiteURL(siteURL); err != nil {
		return resultWithError(tagError+err.Error(), connectionOut{})
	}

	expr := connectionProbe
	if !automatic {
		expr = "Connect-PnPOnline -Url " + psStringLiteral(siteURL) + " -Interactive"
		if clientID := strings.TrimSpace(a.ClientID); clientID != "" {
			expr += " -ClientId " + psStringLiteral(clientID)
		}
		expr += "\n" + connectionProbe
	}

	res, err := s.exec(ctx, req, expr, a.Profile, false, defaultTimeout)
	if err != nil {
		r, _, callErr := s.execFailure(err, defaultTimeout)
		return r, connectionOut{}, callErr
	}
	if res.ExitCode != 0 {
		return resultWithError(prettyError(res.ExitCode, res.Stderr), connectionOut{})
	}
	var out connectionOut
	if err := json.Unmarshal([]byte(strings.TrimSpace(res.Stdout)), &out); err != nil {
		return resultWithError(tagError+"connection check returned unexpected output: "+err.Error(), connectionOut{})
	}
	if !out.Connected || strings.TrimSpace(out.SiteURL) == "" {
		return resultWithError(tagError+"PowerShell completed without confirming a SharePoint site connection.", connectionOut{})
	}
	out.Ok = true
	message := fmt.Sprintf("### Connected to SharePoint site\n\n- **Title**: %s\n- **URL**: %s", out.SiteTitle, out.SiteURL)
	return resultWith(message, out)
}

func validateSiteURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return fmt.Errorf("siteUrl must be an absolute HTTPS SharePoint URL without credentials, query, or fragment")
	}
	return nil
}

func sameSiteURL(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) &&
		strings.EqualFold(ua.Host, ub.Host) &&
		strings.TrimRight(ua.EscapedPath(), "/") == strings.TrimRight(ub.EscapedPath(), "/")
}

func psStringLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func (s *Server) execFailure(err error, timeout time.Duration) (*mcp.CallToolResult, any, error) {
	s.log.Warn("PowerShell run failed", "error", err)
	switch {
	case errors.Is(err, pwsh.ErrNotFound):
		return fail("%v.\n%s", pwsh.ErrNotFound, pwsh.InstallPwshHint)
	case strings.Contains(err.Error(), "timed out"):
		return fail("The command did not finish within %s and was stopped (including any processes it started). "+
			"Narrow the query, or raise timeoutSec (max %d).", timeout, int(maxTimeout.Seconds()))
	}
	return fail("%v", err)
}

func (s *Server) exec(ctx context.Context, req *mcp.CallToolRequest, expr, profile string, confirmed bool, timeout time.Duration) (pwsh.Result, error) {
	env := map[string]string{pwsh.EnvExpression: expr}
	if confirmed {
		env[pwsh.EnvConfirmed] = "1"
	}
	if profile = strings.TrimSpace(profile); profile != "" {
		env[pwsh.EnvProfile] = strings.ToLower(profile)
	}
	if s.strict {
		env[pwsh.EnvStrict] = "1"
	}
	env[pwsh.EnvConnectURL] = s.conn.URL
	env[pwsh.EnvConnectClientID] = s.conn.ClientID
	env[pwsh.EnvConnectTenant] = s.conn.Tenant
	if len(s.persisted) > 0 {
		if b, err := json.Marshal(s.persisted); err == nil {
			env[pwsh.EnvPersisted] = string(b)
		}
	}
	defer s.reportProgress(ctx, req, timeout)()
	return s.runner.Run(ctx, pwsh.RunScript, env, timeout)
}

const progressInterval = 5 * time.Second

func (s *Server) reportProgress(ctx context.Context, req *mcp.CallToolRequest, timeout time.Duration) func() {
	if req == nil || req.Session == nil || req.Params == nil || req.Params.GetProgressToken() == nil {
		return func() {}
	}
	token := req.Params.GetProgressToken()
	interval := s.progressInterval
	if interval <= 0 {
		interval = progressInterval
	}
	done := make(chan struct{})
	go func() {
		start := time.Now()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				elapsed := time.Since(start).Round(time.Second)
				_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
					ProgressToken: token,
					Progress:      elapsed.Seconds(),
					Total:         timeout.Seconds(),
					Message:       fmt.Sprintf("PowerShell still running (%s of max %s)", elapsed, timeout),
				})
			}
		}
	}()
	return func() { close(done) }
}
