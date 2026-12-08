package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const (
	maxTableRows = 50
	maxTableCols = 8
	maxCellChars = 80
)

func note(text string) string { return "\n\n> **Note:** " + text }

func warningsBlock(lines []string) string {
	var sb strings.Builder
	sb.WriteString("\n\n**Warnings**\n")
	for _, l := range lines {
		sb.WriteString("- " + l + "\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

func looksLikeJSON(s string) bool {
	t := strings.TrimSpace(s)
	return t != "" && (t[0] == '{' || t[0] == '[')
}

func fence(s, lang string) string {
	longest, run := 0, 0
	for _, r := range s {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	f := strings.Repeat("`", max(3, longest+1))
	return f + lang + "\n" + s + "\n" + f
}

func jsonFence(s string) string { return fence(s, "json") }

func noticeBlock(notice string) string {
	if strings.HasPrefix(notice, "[") {
		if i := strings.Index(notice, "]"); i > 0 {
			notice = "**" + notice[:i+1] + "**" + notice[i+1:]
		}
	}
	return "\n\n> " + strings.ReplaceAll(notice, "\n", "\n> ")
}

func demoteHeadings(md string, n int) string {
	lines := strings.Split(md, "\n")
	inFence := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.HasPrefix(l, "#") {
			continue
		}
		h := len(l) - len(strings.TrimLeft(l, "#"))
		if h > 6 || h == len(l) || l[h] != ' ' {
			continue
		}
		lines[i] = strings.Repeat("#", min(h+n, 6)) + l[h:]
	}
	return strings.Join(lines, "\n")
}

func renderJSONMarkdown(raw string, lossless bool) string {
	var v any
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return raw
	}
	switch t := v.(type) {
	case []any:
		if md, lossy, ok := renderTable(raw, t); ok && !(lossless && lossy) {
			return md
		}
	case map[string]any:
		if len(t) > 0 {
			if md, lossy := renderKeyValues(t); !(lossless && lossy) {
				return md
			}
		}
	}
	return jsonFence(indentJSON(raw))
}

func indentJSON(raw string) string {
	var buf bytes.Buffer
	if json.Indent(&buf, []byte(raw), "", "  ") != nil {
		return raw
	}
	return buf.String()
}

func objectKeys(raw json.RawMessage) []string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		k, _ := tok.(string)
		keys = append(keys, k)
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			break
		}
	}
	return keys
}

func renderTable(raw string, items []any) (string, bool, bool) {
	if len(items) == 0 {
		return "", false, false
	}
	var rawItems []json.RawMessage
	if json.Unmarshal([]byte(raw), &rawItems) != nil || len(rawItems) != len(items) {
		return "", false, false
	}
	var cols []string
	seen := map[string]bool{}
	rows := make([]map[string]any, 0, len(items))
	for i, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return "", false, false
		}
		rows = append(rows, m)
		for _, k := range objectKeys(rawItems[i]) {
			if !seen[k] {
				seen[k] = true
				cols = append(cols, k)
			}
		}
	}
	lossy := false
	omitted := 0
	if len(cols) > maxTableCols {
		omitted = len(cols) - maxTableCols
		cols = cols[:maxTableCols]
		lossy = true
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "**%d item(s)**\n\n", len(rows))
	sb.WriteString("| " + strings.Join(escapeCells(cols), " | ") + " |\n")
	sb.WriteString("|" + strings.Repeat(" --- |", len(cols)) + "\n")
	for i, r := range rows {
		if i == maxTableRows {
			lossy = true
			break
		}
		cells := make([]string, len(cols))
		for j, c := range cols {
			var cut bool
			cells[j], cut = cell(r[c])
			lossy = lossy || cut
		}
		sb.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	out := strings.TrimRight(sb.String(), "\n")
	if len(rows) > maxTableRows {
		out += fmt.Sprintf("\n\n_Showing the first %d of %d rows; the full data is in structuredContent._", maxTableRows, len(rows))
	}
	if omitted > 0 {
		out += fmt.Sprintf("\n\n_%d more column(s) not shown; the full data is in structuredContent._", omitted)
	}
	return out, lossy, true
}

func renderKeyValues(m map[string]any) (string, bool) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	lossy := false
	for _, k := range keys {
		c, cut := cell(m[k])
		lossy = lossy || cut
		fmt.Fprintf(&sb, "- **%s**: %s\n", k, c)
	}
	return strings.TrimRight(sb.String(), "\n"), lossy
}

func cell(v any) (string, bool) {
	var s string
	switch t := v.(type) {
	case nil:
		s = ""
	case string:
		s = t
	case json.Number:
		s = t.String()
	case bool:
		s = fmt.Sprint(t)
	default:
		b, _ := json.Marshal(t)
		s = string(b)
	}
	r := []rune(s)
	cut := len(r) > maxCellChars
	if cut {
		s = string(r[:maxCellChars-1]) + "…"
	}
	return escapeCell(s), cut
}

func escapeCells(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = escapeCell(s)
	}
	return out
}

func escapeCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\r", "")
	return strings.ReplaceAll(s, "\n", " ")
}
