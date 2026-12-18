package agents

import (
	"strings"
	"testing"

	"github.com/HoangP8/tokless/internal/util"
)

// MCP config rewrites go through TryParseJsonc + StringifyJSON, which
// silently drops every comment. Pi/Kilo/ZCode-BYOK refuse comment-bearing
// configs; the OMP, Kimi, ZCode and Amp MCP write paths must refuse too
// instead of destroying user comments.

func TestConfigureOmpMcpRefusesComments(t *testing.T) {
	setOmpTestHome(t)
	_ = util.EnsureDir(ompAgentDir())
	raw := "{ // my omp mcp config - do not lose\n \"mcpServers\": {} }"
	if err := util.WriteFile(ompMcpFile(), raw); err != nil {
		t.Fatal(err)
	}
	if changed, _ := ConfigureOmpMcp("codegraph"); changed {
		t.Fatal("configure rewrote a comment-bearing config")
	}
	got, _ := util.ReadFileSafe(ompMcpFile())
	if got != raw {
		t.Fatalf("config changed:\n%s", got)
	}
}

func TestRemoveOmpMcpRefusesComments(t *testing.T) {
	setOmpTestHome(t)
	_ = util.EnsureDir(ompAgentDir())
	if changed, _ := ConfigureOmpMcp("codegraph"); !changed {
		t.Fatal("codegraph not configured")
	}
	raw, _ := util.ReadFileSafe(ompMcpFile())
	raw = "// user note\n" + raw
	if err := util.WriteFile(ompMcpFile(), raw); err != nil {
		t.Fatal(err)
	}
	if RemoveOmpMcp("codegraph") {
		t.Fatal("remove rewrote a comment-bearing config")
	}
	got, _ := util.ReadFileSafe(ompMcpFile())
	if got != raw {
		t.Fatalf("config changed:\n%s", got)
	}
}

func TestKimiMcpRefusesComments(t *testing.T) {
	setTestHome(t)
	path := util.KimiPathsResolved().McpConfig
	raw := "{ // kimi notes\n \"mcpServers\": {} }"
	if err := util.WriteFile(path, raw); err != nil {
		t.Fatal(err)
	}
	reply := kimiMcpAdapter.ConfigureMcp("codegraph")
	if reply.Err == nil || !strings.Contains(reply.Err.Error(), "JSONC comments") {
		t.Fatalf("configure reply = %+v, want JSONC comment refusal", reply)
	}
	got, _ := util.ReadFileSafe(path)
	if got != raw {
		t.Fatalf("config changed:\n%s", got)
	}
}

func TestZcodeMcpRefusesComments(t *testing.T) {
	setTestHome(t)
	path := util.ZcodePathsResolved().McpConfig
	raw := "{ // zcode notes\n \"mcp\": {\"servers\": {}} }"
	if err := util.WriteFile(path, raw); err != nil {
		t.Fatal(err)
	}
	reply := zcodeMcpAdapter.ConfigureMcp("codegraph")
	if reply.Err == nil || !strings.Contains(reply.Err.Error(), "JSONC comments") {
		t.Fatalf("configure reply = %+v, want JSONC comment refusal", reply)
	}
	got, _ := util.ReadFileSafe(path)
	if got != raw {
		t.Fatalf("config changed:\n%s", got)
	}
}

func TestKimiMcpRemoveRefusesComments(t *testing.T) {
	setTestHome(t)
	path := util.KimiPathsResolved().McpConfig
	if reply := kimiMcpAdapter.ConfigureMcp("codegraph"); reply.Err != nil || !reply.Changed {
		t.Fatalf("configure reply = %+v", reply)
	}
	raw, _ := util.ReadFileSafe(path)
	raw = "/* keep me */\n" + raw
	if err := util.WriteFile(path, raw); err != nil {
		t.Fatal(err)
	}
	reply := kimiMcpAdapter.RemoveMcp("codegraph")
	if reply.Err == nil || !strings.Contains(reply.Err.Error(), "JSONC comments") {
		t.Fatalf("remove reply = %+v, want JSONC comment refusal", reply)
	}
	got, _ := util.ReadFileSafe(path)
	if got != raw {
		t.Fatalf("config changed:\n%s", got)
	}
}

func TestConfigureAmpMcpRefusesComments(t *testing.T) {
	setTestHome(t)
	t.Setenv("AMP_CONFIG_DIR", "")
	p := util.AmpPathsResolved()
	raw := "{ // amp settings, annotated\n \"amp.mcpServers\": {} }"
	if err := util.WriteFile(p.Config, raw); err != nil {
		t.Fatal(err)
	}
	if changed, _ := ConfigureAmpMcp("codegraph"); changed {
		t.Fatal("configure rewrote a comment-bearing config")
	}
	got, _ := util.ReadFileSafe(p.Config)
	if got != raw {
		t.Fatalf("config changed:\n%s", got)
	}
}

func TestRemoveAmpMcpRefusesComments(t *testing.T) {
	setTestHome(t)
	t.Setenv("AMP_CONFIG_DIR", "")
	p := util.AmpPathsResolved()
	if changed, _ := ConfigureAmpMcp("codegraph"); !changed {
		t.Fatal("codegraph not configured")
	}
	raw, _ := util.ReadFileSafe(p.Config)
	raw = "// user note\n" + raw
	if err := util.WriteFile(p.Config, raw); err != nil {
		t.Fatal(err)
	}
	if removeAmpMcp("codegraph") {
		t.Fatal("remove rewrote a comment-bearing config")
	}
	got, _ := util.ReadFileSafe(p.Config)
	if got != raw {
		t.Fatalf("config changed:\n%s", got)
	}
}
