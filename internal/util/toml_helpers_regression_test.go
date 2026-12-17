package util

import (
	"strings"
	"testing"
)

func mcpBlock() *TomlBlock {
	b := NewTomlBlock("mcp_servers.codegraph")
	b.Set("command", "codegraph")
	b.Set("args", []string{"serve", "--mcp"})
	b.Set("enabled", true)
	return b
}

// (1) CRLF / trailing space / indented / BOM headers must be found, not
// duplicated, and the file style preserved.
func TestUpsertBlockHeaderShapes(t *testing.T) {
	cases := map[string]string{
		"crlf":     "[mcp_servers.codegraph]\r\ncommand = \"old\"\r\n",
		"trailing": "[mcp_servers.codegraph]  \ncommand = \"old\"\n",
		"indented": "  [mcp_servers.codegraph]\ncommand = \"old\"\n",
		"comment":  "[mcp_servers.codegraph] # mine\ncommand = \"old\"\n",
		"bom":      "\uFEFF[mcp_servers.codegraph]\ncommand = \"old\"\n",
		"bom-crlf": "\uFEFF[mcp_servers.codegraph]\r\ncommand = \"old\"\r\n",
	}
	for name, src := range cases {
		out := UpsertBlock(src, mcpBlock(), false)
		if n := strings.Count(out, "[mcp_servers.codegraph]"); n != 1 {
			t.Errorf("%s: %d headers, want 1:\n%q", name, n, out)
		}
		if strings.Contains(out, `"old"`) {
			t.Errorf("%s: stale command kept:\n%q", name, out)
		}
		if !strings.Contains(out, `command = "codegraph"`) {
			t.Errorf("%s: new command missing:\n%q", name, out)
		}
		if strings.Contains(src, "\r\n") && !strings.Contains(out, "\r\n") {
			t.Errorf("%s: CRLF style lost:\n%q", name, out)
		}
		if strings.HasPrefix(src, "\uFEFF") && !strings.HasPrefix(out, "\uFEFF") {
			t.Errorf("%s: BOM lost:\n%q", name, out)
		}
		if out2 := UpsertBlock(out, mcpBlock(), false); out != out2 {
			t.Errorf("%s: not idempotent:\n1:%q\n2:%q", name, out, out2)
		}
	}
}

// (2) Child tables and unmanaged direct keys survive upsert and remove.
func TestUpsertRemovePreserveChildAndUserKeys(t *testing.T) {
	src := "[mcp_servers.codegraph]\ncommand = \"old\"\nstartup_timeout_sec = 30\n# my note\n\n[mcp_servers.codegraph.env]\nTOKEN = \"secret\"\n\n[other]\nx = 1\n"
	out := UpsertBlock(src, mcpBlock(), false)
	for _, want := range []string{"startup_timeout_sec = 30", "# my note", "[mcp_servers.codegraph.env]", `TOKEN = "secret"`, "[other]"} {
		if !strings.Contains(out, want) {
			t.Errorf("upsert dropped %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "startup_timeout_sec") > strings.Index(out, "[mcp_servers.codegraph.env]") {
		t.Errorf("user key landed inside env table:\n%s", out)
	}
	if out2 := UpsertBlock(out, mcpBlock(), false); out != out2 {
		t.Errorf("not idempotent:\n1:%q\n2:%q", out, out2)
	}
	removed := RemoveBlock(out, "mcp_servers.codegraph")
	if strings.Contains(removed, "[mcp_servers.codegraph]\n") {
		t.Errorf("direct table not removed:\n%s", removed)
	}
	if !strings.Contains(removed, "[mcp_servers.codegraph.env]") || !strings.Contains(removed, `TOKEN = "secret"`) {
		t.Errorf("remove deleted child env table:\n%s", removed)
	}
}

// (2b) A rendered env map replaces the existing env child exactly once.
func TestUpsertBlockEnvReplacesChildOnce(t *testing.T) {
	src := "[mcp_servers.codegraph]\ncommand = \"old\"\nuser_key = 1\n\n[mcp_servers.codegraph.env]\nOLD = \"x\"\n"
	b := mcpBlock()
	b.Set("env", map[string]string{"NEW": "y"})
	out := UpsertBlock(src, b, false)
	if n := strings.Count(out, "[mcp_servers.codegraph.env]"); n != 1 {
		t.Fatalf("%d env tables:\n%s", n, out)
	}
	if strings.Contains(out, `OLD = "x"`) || !strings.Contains(out, `NEW = "y"`) || !strings.Contains(out, "user_key = 1") {
		t.Fatalf("env replacement wrong:\n%s", out)
	}
	if strings.Index(out, "user_key") > strings.Index(out, "[mcp_servers.codegraph.env]") {
		t.Fatalf("user key inside env table:\n%s", out)
	}
}

// (3) Top-key helpers are root-scoped, first-occurrence, literal $.
func TestTomlTopKeyRootScoped(t *testing.T) {
	src := "approval_policy = 'never'\n[features]\napproval_policy = \"table\"\n"
	if got := GetTomlTopKey(src, "approval_policy"); got != "never" {
		t.Errorf("literal root value = %q, want never", got)
	}
	out := SetTomlTopKey(src, "approval_policy", "on-$1-request")
	if !strings.Contains(out, `approval_policy = "on-$1-request"`) {
		t.Errorf("$1 mangled or root not set:\n%s", out)
	}
	if !strings.Contains(out, "[features]\napproval_policy = \"table\"") {
		t.Errorf("table key touched:\n%s", out)
	}
	// Key only inside a table: get is empty, set inserts at root, remove
	// leaves the table key alone.
	src2 := "[features]\napproval_policy = \"table\"\n"
	if got := GetTomlTopKey(src2, "approval_policy"); got != "" {
		t.Errorf("table value leaked as root: %q", got)
	}
	out2 := SetTomlTopKey(src2, "approval_policy", "on-request")
	if !strings.HasPrefix(out2, "approval_policy = \"on-request\"\n[features]") {
		t.Errorf("root insert wrong:\n%s", out2)
	}
	if got := RemoveTomlTopKey(src2, "approval_policy"); got != src2 {
		t.Errorf("remove touched table key:\n%q", got)
	}
	removed := RemoveTomlTopKey(out, "approval_policy")
	if strings.Contains(removed, "on-$1-request") || !strings.Contains(removed, `approval_policy = "table"`) {
		t.Errorf("remove root wrong:\n%s", removed)
	}
}

// (4) Apostrophe paths produce valid TOML (basic string), plain paths stay
// literal.
func TestTomlSingleQuotedApostrophe(t *testing.T) {
	hdr := TomlDottedTableHeader("hooks.state", `C:\Users\O'Brien\.codex\hooks.json:pre:0:0`)
	want := `hooks.state."C:\\Users\\O'Brien\\.codex\\hooks.json:pre:0:0"`
	if hdr != want {
		t.Errorf("header = %q, want %q", hdr, want)
	}
	if strings.Contains(hdr, "''") {
		t.Errorf("invalid '' escape kept: %q", hdr)
	}
	plain := TomlDottedTableHeader("hooks.state", `C:\Users\user\hooks.json:pre:0:0`)
	if !strings.Contains(plain, `'C:\Users\user\hooks.json:pre:0:0'`) {
		t.Errorf("plain path should stay literal: %q", plain)
	}
	// Round-trip: upsert + has + remove with the apostrophe header.
	b := NewTomlBlock(hdr)
	b.Set("trusted_hash", "abc")
	out := UpsertBlock("", b, false)
	if !HasBlock(out, hdr) {
		t.Fatalf("apostrophe block not found:\n%s", out)
	}
	if out2 := UpsertBlock(out, b, false); out != out2 {
		t.Fatalf("apostrophe upsert not idempotent:\n1:%q\n2:%q", out, out2)
	}
}

// (5) Unsafe shapes refuse the edit instead of corrupting/duplicating.
func TestUpsertRemoveRefuseUnsafeShapes(t *testing.T) {
	cases := map[string]string{
		"multiline":     "note = \"\"\"\n[mcp_servers.codegraph]\n\"\"\"\n",
		"quoted-seg":    "[mcp_servers.\"codegraph\"]\ncommand = \"old\"\n",
		"dotted-spaced": "[mcp_servers . codegraph]\ncommand = \"old\"\n",
		"inline":        "mcp_servers.codegraph = { command = \"old\" }\n",
		"dotted":        "mcp_servers.codegraph.command = \"old\"\n",
		"array-table":   "[[mcp_servers.codegraph]]\ncommand = \"old\"\n",
		"duplicate":     "[mcp_servers.codegraph]\ncommand = \"a\"\n[mcp_servers.codegraph]\ncommand = \"b\"\n",
		"multiline-arr": "[mcp_servers.codegraph]\nargs = [\n  \"serve\",\n]\n",
	}
	for name, src := range cases {
		if out := UpsertBlock(src, mcpBlock(), false); out != src {
			t.Errorf("%s: upsert should refuse:\n%q", name, out)
		}
		if out := RemoveBlock(src, "mcp_servers.codegraph"); out != src {
			t.Errorf("%s: remove should refuse:\n%q", name, out)
		}
	}
}
