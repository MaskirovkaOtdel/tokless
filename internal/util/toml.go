package util

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// TomlValue is string | float64 | bool | []string | map[string]string.
type TomlValue any

// TomlBlock is a single [header] table with scalar/array/inline fields.
type TomlBlock struct {
	Header string
	// Fields preserves insertion order for stable output.
	Keys   []string
	Fields map[string]TomlValue
}

// TomlSingleQuoted returns a TOML literal string (single quotes). Literal
// strings have no escape mechanism, so a value containing an apostrophe
// (e.g. C:\Users\O'Brien\...) falls back to a basic (double-quoted) string.
func TomlSingleQuoted(s string) string {
	if strings.Contains(s, "'") {
		return TomlQuoted(s)
	}
	return "'" + s + "'"
}

// TomlQuoted returns a TOML basic string (double quotes, escaped).
func TomlQuoted(s string) string {
	return `"` + tomlEscapeStr(s) + `"`
}

// TomlDottedTableHeader is the inner name for [prefix.'pathKey'] (no brackets).
func TomlDottedTableHeader(prefix, pathKey string) string {
	return prefix + "." + TomlSingleQuoted(pathKey)
}

// NewTomlBlock builds a block with ordered keys.
func NewTomlBlock(header string) *TomlBlock {
	return &TomlBlock{Header: header, Fields: map[string]TomlValue{}}
}

func (b *TomlBlock) Set(k string, v TomlValue) {
	if _, ok := b.Fields[k]; !ok {
		b.Keys = append(b.Keys, k)
	}
	b.Fields[k] = v
}

func tomlEscapeStr(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f {
				const hex = "0123456789ABCDEF"
				b.WriteString(`\u`)
				b.WriteByte(hex[(r>>12)&0xf])
				b.WriteByte(hex[(r>>8)&0xf])
				b.WriteByte(hex[(r>>4)&0xf])
				b.WriteByte(hex[r&0xf])
			} else {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func fmtTomlValue(v TomlValue) string {
	switch t := v.(type) {
	case string:
		return `"` + tomlEscapeStr(t) + `"`
	case bool:
		return strconv.FormatBool(t)
	case int:
		return strconv.Itoa(t)
	case float64:
		return strconv.FormatFloat(t, 'g', -1, 64)
	case []string:
		parts := make([]string, len(t))
		for i, x := range t {
			parts[i] = `"` + tomlEscapeStr(x) + `"`
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]string:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var parts []string
		for _, k := range keys {
			parts = append(parts, k+` = "`+tomlEscapeStr(t[k])+`"`)
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	}
	return ""
}

// RenderBlock serializes a block; an "env" map field becomes a sub-table.
func RenderBlock(block *TomlBlock) string {
	lines := []string{"[" + block.Header + "]"}
	for _, k := range block.Keys {
		v := block.Fields[k]
		if v == nil {
			continue
		}
		if k == "env" {
			if _, ok := v.(map[string]string); ok {
				continue
			}
		}
		lines = append(lines, k+" = "+fmtTomlValue(v))
	}
	if env, ok := block.Fields["env"].(map[string]string); ok {
		lines = append(lines, "")
		lines = append(lines, "["+block.Header+".env]")
		keys := make([]string, 0, len(env))
		for k := range env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			lines = append(lines, k+` = "`+tomlEscapeStr(env[k])+`"`)
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func escapeRe(s string) string {
	return regexp.QuoteMeta(s)
}

type blockRange struct{ start, end int }

// findBlockRange locates [header] in normalized (LF, no BOM) source and
// returns the slice up to the next header line. With includeChildren the
// range extends through [header.*] child tables; without it, the range is
// the table's direct body only. Header lines may be indented and carry
// trailing whitespace or a comment.
func findBlockRange(src, header string, includeChildren bool) *blockRange {
	reHeader := regexp.MustCompile(`(?m)^[ \t]*\[\s*` + escapeRe(header) + `\s*\][ \t]*(?:#.*)?$`)
	loc := reHeader.FindStringIndex(src)
	if loc == nil {
		return nil
	}
	start := loc[0]
	rest := src[loc[1]:]
	offset := loc[1]
	pos := 0
	for _, line := range strings.SplitAfter(rest, "\n") {
		t := stripTomlComment(strings.TrimSpace(line))
		if isHeaderLine(t) {
			child := strings.HasPrefix(t, "["+header+".") || strings.HasPrefix(t, "[["+header+".")
			if !includeChildren || !child {
				return &blockRange{start: start, end: offset + pos}
			}
		}
		pos += len(line)
	}
	return &blockRange{start: start, end: len(src)}
}

// tomlHeaderVariantExists reports whether a header line names the same table
// in a shape findBlockRange cannot match (quoted segments such as
// [mcp_servers."codegraph"], dotted spacing variants). Editing anyway would
// append a duplicate table, so callers must refuse.
func tomlHeaderVariantExists(src, header string) bool {
	want := strings.ReplaceAll(header, " ", "")
	found := false
	tomlWalk(src, func(l tomlLine) {
		t := stripTomlComment(strings.TrimSpace(l.text))
		if !isHeaderLine(t) || strings.HasPrefix(t, "[[") {
			return
		}
		inner := strings.TrimSpace(t[1 : len(t)-1])
		// Canonical form is handled by findBlockRange.
		if inner == header {
			return
		}
		unquoted := strings.NewReplacer(`"`, "", `'`, "", " ", "", "\t", "").Replace(inner)
		if unquoted == strings.ReplaceAll(want, `"`, "") || unquoted == strings.ReplaceAll(strings.ReplaceAll(want, `"`, ""), `'`, "") {
			found = true
		}
	})
	return found
}

// tomlBlockEditUnsafe reports whether UpsertBlock/RemoveBlock must refuse:
// the shared guard (multi-line strings, ambiguous/inline/dotted shapes),
// quoted-segment header variants, or a multi-line array/inline value in the
// direct body that line-level preservation would orphan.
func tomlBlockEditUnsafe(src, header string) bool {
	if tomlUnsafeReason(src, header) != "" {
		return true
	}
	if tomlHeaderVariantExists(src, header) {
		return true
	}
	if r := findBlockRange(src, header, false); r != nil {
		for _, line := range strings.Split(src[r.start:r.end], "\n")[1:] {
			m := reScalarField.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			raw := strings.TrimSpace(stripTomlComment(m[4]))
			if (strings.HasPrefix(raw, "[") && !strings.HasSuffix(raw, "]")) ||
				(strings.HasPrefix(raw, "{") && !strings.HasSuffix(raw, "}")) {
				return true
			}
		}
	}
	return false
}

// preservedDirectLines returns existing direct-body lines that an upsert
// must keep: comments and key lines whose key the new block does not set.
// Managed keys are overwritten by the rendered block.
func preservedDirectLines(body string, managed map[string]bool) []string {
	var kept []string
	lines := strings.Split(body, "\n")
	for _, line := range lines[1:] { // skip header line
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "#") {
			kept = append(kept, line)
			continue
		}
		m := reScalarField.FindStringSubmatch(line)
		if m == nil {
			kept = append(kept, line)
			continue
		}
		key := m[1]
		if key == "" {
			key = m[2]
		}
		if key == "" {
			key = m[3]
		}
		if !managed[key] {
			kept = append(kept, line)
		}
	}
	return kept
}

// isHeaderLine reports whether a trimmed line is a table or array-table header.
func isHeaderLine(t string) bool {
	t = stripTomlComment(t)
	if strings.HasPrefix(t, "[[") {
		return strings.HasSuffix(t, "]]")
	}
	return strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]")
}

// stripTomlComment cuts a trailing # comment, respecting quoted strings.
func stripTomlComment(t string) string {
	inStr, inLiteral, esc := false, false, false
	for i := 0; i < len(t); i++ {
		c := t[i]
		if inStr {
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if inLiteral {
			if c == '\'' {
				inLiteral = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '\'':
			inLiteral = true
		case '#':
			return strings.TrimRight(t[:i], " \t")
		}
	}
	return t
}

var reScalarField = regexp.MustCompile(`^\s*(?:([A-Za-z0-9_-]+)|'([^']*)'|"([^"]*)")\s*=\s*(.+?)\s*$`)

func parseScalarFields(blockText string) *TomlBlock {
	b := NewTomlBlock("")
	for _, line := range strings.Split(blockText, "\n") {
		m := reScalarField.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		key := m[1]
		if key == "" {
			key = m[2]
		}
		if key == "" {
			key = m[3]
		}
		raw := strings.TrimSpace(stripTomlComment(m[4]))
		if strings.HasPrefix(raw, "[") || strings.HasPrefix(raw, "{") {
			continue
		}
		switch {
		case raw == "true" || raw == "false":
			b.Set(key, raw == "true")
		case regexp.MustCompile(`^-?\d+(\.\d+)?$`).MatchString(raw):
			f, _ := strconv.ParseFloat(raw, 64)
			b.Set(key, f)
		case strings.HasPrefix(raw, `"`) && strings.HasSuffix(raw, `"`):
			if v, err := strconv.Unquote(raw); err == nil {
				b.Set(key, v)
			}
		case strings.HasPrefix(raw, `'`) && strings.HasSuffix(raw, `'`):
			b.Set(key, strings.ReplaceAll(raw[1:len(raw)-1], "''", "'"))
		}
	}
	return b
}

// UpsertBlock inserts or replaces a block's direct body; child tables
// ([header.*], e.g. an MCP env sub-table) and direct keys the block does
// not set are preserved. merge additionally keeps existing scalar fields
// as rendered values. Unsafe shapes (see tomlBlockEditUnsafe) return src
// unchanged rather than risk corrupting the file. BOM/CRLF style is kept.
func UpsertBlock(src string, block *TomlBlock, merge bool) string {
	norm, st := tomlNormalize(src)
	if tomlBlockEditUnsafe(norm, block.Header) {
		return src
	}
	// A rendered env sub-table replaces any existing [header.env]; without
	// one, the existing child table is preserved untouched.
	if _, hasEnv := block.Fields["env"].(map[string]string); hasEnv {
		if r := findBlockRange(norm, block.Header+".env", false); r != nil {
			norm = norm[:r.start] + norm[r.end:]
		}
	}
	effective := block
	r := findBlockRange(norm, block.Header, false)
	if merge && r != nil {
		existing := parseScalarFields(norm[r.start:r.end])
		merged := NewTomlBlock(block.Header)
		for _, k := range existing.Keys {
			merged.Set(k, existing.Fields[k])
		}
		for _, k := range block.Keys {
			merged.Set(k, block.Fields[k])
		}
		effective = merged
	}
	rendered := RenderBlock(effective)
	if r == nil {
		sep := "\n\n"
		switch {
		case len(norm) == 0 || strings.HasSuffix(norm, "\n\n"):
			sep = ""
		case strings.HasSuffix(norm, "\n"):
			sep = "\n"
		}
		return tomlRestore(norm+sep+rendered, st)
	}
	// Preserve unmanaged direct lines (user keys, comments) after the
	// rendered managed fields, before any child table.
	managed := map[string]bool{}
	for _, k := range effective.Keys {
		managed[k] = true
	}
	if kept := preservedDirectLines(norm[r.start:r.end], managed); len(kept) > 0 {
		// Rendered env sub-table must stay after direct keys.
		if i := strings.Index(rendered, "\n["+block.Header+".env]"); i >= 0 {
			rendered = rendered[:i+1] + strings.Join(kept, "\n") + "\n" + rendered[i+1:]
		} else {
			rendered += strings.Join(kept, "\n") + "\n"
		}
	}
	before := norm[:r.start]
	after := norm[r.end:]
	if before != "" && !strings.HasSuffix(before, "\n") {
		before += "\n"
	}
	if after != "" && !strings.HasPrefix(after, "\n") {
		after = "\n" + after
	}
	return tomlRestore(before+rendered+after, st)
}

// RemoveBlock deletes a block's direct body, keeping child tables and
// refusing unsafe shapes (src unchanged).
func RemoveBlock(src, header string) string {
	norm, st := tomlNormalize(src)
	if tomlBlockEditUnsafe(norm, header) {
		return src
	}
	r := findBlockRange(norm, header, false)
	if r == nil {
		return src
	}
	return tomlRestore(norm[:r.start]+norm[r.end:], st)
}

// BlockText returns the raw text of a [header] table including its child
// tables; ok is false when the table is absent.
func BlockText(src, header string) (string, bool) {
	norm, st := tomlNormalize(src)
	r := findBlockRange(norm, header, true)
	if r == nil {
		return "", false
	}
	return tomlRestore(norm[r.start:r.end], st), true
}

func HasBlock(src, header string) bool {
	norm, _ := tomlNormalize(src)
	return findBlockRange(norm, header, false) != nil
}

// TomlBlockField reads one scalar field from a [header] table's direct
// body ("" if absent).
func TomlBlockField(src, header, key string) string {
	norm, _ := tomlNormalize(src)
	r := findBlockRange(norm, header, false)
	if r == nil {
		return ""
	}
	b := parseScalarFields(norm[r.start:r.end])
	if v, ok := b.Fields[key].(string); ok {
		return v
	}
	return ""
}

// tomlTopKeyRegexp matches a root key line (any key quoting).
func tomlTopKeyRegexp(key string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^[ \t]*` + tomlKeyPattern(key) + `[ \t]*=.*$`)
}

// SetTomlTopKey sets/replaces the first root-level string key occurrence,
// scoped to before the first [section]. Keys inside tables or multi-line
// strings are never touched; $-sequences in value are literal.
func SetTomlTopKey(src, key, value string) string {
	norm, st := tomlNormalize(src)
	rootEnd := tomlRootEnd(norm)
	root := norm[:rootEnd]
	if strings.Contains(root, `"""`) || strings.Contains(root, `'''`) {
		return src
	}
	line := key + ` = "` + tomlEscapeStr(value) + `"`
	if loc := tomlTopKeyRegexp(key).FindStringIndex(root); loc != nil {
		return tomlRestore(norm[:loc[0]]+line+norm[loc[1]:], st)
	}
	if norm == "" {
		return tomlRestore(line+"\n", st)
	}
	return tomlRestore(line+"\n"+norm, st)
}

// GetTomlTopKey reads a root-level string key's value ("" if absent).
// Both basic ("...") and literal ('...') values are recognised.
func GetTomlTopKey(src, key string) string {
	norm, _ := tomlNormalize(src)
	root := norm[:tomlRootEnd(norm)]
	if strings.Contains(root, `"""`) || strings.Contains(root, `'''`) {
		return ""
	}
	re := regexp.MustCompile(`(?m)^[ \t]*` + tomlKeyPattern(key) + `[ \t]*=[ \t]*(?:"((?:[^"\\]|\\.)*)"|'([^']*)')`)
	m := re.FindStringSubmatch(root)
	if m == nil {
		return ""
	}
	if m[2] != "" || strings.Contains(m[0], `'`) && m[1] == "" {
		return m[2]
	}
	if v, err := strconv.Unquote(`"` + m[1] + `"`); err == nil {
		return v
	}
	return m[1]
}

// RemoveTomlTopKey deletes the first root-level key line. No-op if absent.
func RemoveTomlTopKey(src, key string) string {
	norm, st := tomlNormalize(src)
	rootEnd := tomlRootEnd(norm)
	root := norm[:rootEnd]
	if strings.Contains(root, `"""`) || strings.Contains(root, `'''`) {
		return src
	}
	loc := tomlTopKeyRegexp(key).FindStringIndex(root)
	if loc == nil {
		return src
	}
	end := loc[1]
	if end < len(norm) && norm[end] == '\n' {
		end++
	}
	return tomlRestore(norm[:loc[0]]+norm[end:], st)
}
