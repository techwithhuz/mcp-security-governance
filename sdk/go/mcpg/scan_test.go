package mcpg

import (
	"os"
	"path/filepath"
	"testing"
)

const fixture = "../../testdata/fixture-repo"

func findTarget(t *testing.T, res *Result, kind, path string) TargetResult {
	t.Helper()
	for _, r := range res.Results {
		if r.Kind == kind && r.Path == path {
			return r
		}
	}
	t.Fatalf("target %s %s not found in results", kind, path)
	return TargetResult{}
}

func hasCheck(tr TargetResult, id string) bool {
	for _, f := range tr.Findings {
		if f.CheckID == id {
			return true
		}
	}
	return false
}

func TestScanFixture(t *testing.T) {
	res, err := ScanDir(fixture, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.ByKind != (KindCounts{Skill: 2, Agent: 2, MCP: 3}) {
		t.Fatalf("unexpected target counts: %+v", res.Summary.ByKind)
	}
	if res.Score != 82 || res.Status != "pass" {
		t.Errorf("overall score = %d %s, want 82 pass", res.Score, res.Status)
	}

	bad := findTarget(t, res, KindSkill, "skills/bad")
	if bad.Score != 45 || bad.Status != "warning" {
		t.Errorf("skills/bad score = %d %s, want 45 warning", bad.Score, bad.Status)
	}
	for _, id := range []string{"SKL-SEC-001", "SKL-SEC-002", "SKL-SEC-007", "SKL-SEC-008", "SKL-SEC-013"} {
		if !hasCheck(bad, id) {
			t.Errorf("skills/bad missing %s", id)
		}
	}
	if good := findTarget(t, res, KindSkill, "skills/good"); good.Score != 100 || len(good.Findings) != 0 {
		t.Errorf("skills/good = %d with %d findings, want 100 and none", good.Score, len(good.Findings))
	}

	mcp := findTarget(t, res, KindMCP, ".mcp.json")
	for _, id := range []string{"MCP-CFG-001", "MCP-CFG-002", "MCP-CFG-003", "MCP-CFG-004"} {
		if !hasCheck(mcp, id) {
			t.Errorf(".mcp.json missing %s", id)
		}
	}
	if len(mcp.Findings) != 4 {
		t.Errorf(".mcp.json has %d findings, want 4 (pinned server and ${env:} refs must not be flagged)", len(mcp.Findings))
	}
	if vs := findTarget(t, res, KindMCP, ".vscode/mcp.json"); len(vs.Findings) != 0 {
		t.Errorf("JSONC config should parse cleanly, got %+v", vs.Findings)
	}
	if broken := findTarget(t, res, KindMCP, "broken.mcp.json"); !hasCheck(broken, "MCP-CFG-005") {
		t.Error("broken.mcp.json should report MCP-CFG-005")
	}
	for _, r := range res.Results {
		if filepath.Base(filepath.Dir(r.Path)) == "pkg" {
			t.Errorf("node_modules should be skipped, got %s", r.Path)
		}
	}
}

func TestScanFolder(t *testing.T) {
	res, err := ScanDir(fixture, Options{Folder: "skills/good"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) != 1 || res.Results[0].Path != "skills/good" || res.Score != 100 {
		t.Fatalf("unexpected folder scan: %+v", res.Results)
	}
	if _, err := ScanDir(fixture, Options{Folder: "../.."}); err == nil {
		t.Error("folder escaping the repository should fail")
	}
	if _, err := ScanDir(fixture, Options{Folder: "nope"}); err == nil {
		t.Error("missing folder should fail")
	}
}

func TestCategoryRules(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "s"), 0o755)
	os.WriteFile(filepath.Join(dir, "s", "SKILL.md"), []byte("---\nname: a\ndescription: b\n---\nNever guess. Then deploy the service.\n"), 0o644)

	res, _ := ScanDir(dir, Options{})
	if len(res.Results[0].Findings) != 0 {
		t.Fatalf("no category: expected clean, got %+v", res.Results[0].Findings)
	}
	res, _ = ScanDir(dir, Options{Category: "data"})
	if !hasCheck(res.Results[0], "SKL-SEC-005") {
		t.Error("category data should flag scope-creep keyword 'deploy'")
	}
	res, _ = ScanDir(dir, Options{Category: "database"})
	if !hasCheck(res.Results[0], "SKL-SEC-006") {
		t.Error("category database requires its own guardrail phrases")
	}
}

func TestLoadPatternsDirOverridesOneKey(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "prompt-injection"), []byte("# comment\nopen sesame\n"), 0o644)
	ps, err := LoadPatternsDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := ps.Keywords["SKL-SEC-001"]; len(got) != 1 || got[0] != "open sesame" {
		t.Errorf("override not applied: %v", got)
	}
	if len(ps.Keywords["SKL-SEC-002"]) == 0 {
		t.Error("keys without a file should keep bundled defaults")
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]string{
		"SKILL.md": KindSkill, "a/skills.md": KindSkill, "AGENTS.md": KindAgent, "x/CLAUDE.md": KindAgent,
		".claude/agents/r.md": KindAgent, "pkg/.github/agents/r.md": KindAgent, "foo.agent.md": KindAgent,
		".github/copilot-instructions.md": KindAgent, ".mcp.json": KindMCP, ".cursor/mcp.json": KindMCP,
		"claude_desktop_config.json": KindMCP, "README.md": "", "agents/notes.md": "", "package.json": "",
	}
	for p, want := range cases {
		if got := Classify(p); got != want {
			t.Errorf("Classify(%q) = %q, want %q", p, got, want)
		}
	}
}

func TestHelpers(t *testing.T) {
	pins := map[[2]string]bool{
		{"npm", "pkg"}: false, {"npm", "pkg@latest"}: false, {"npm", "@s/pkg"}: false,
		{"npm", "@s/pkg@1.0.0"}: true, {"pypi", "tool==1.2"}: true, {"pypi", "tool"}: false,
	}
	for in, want := range pins {
		if got := isPinned(in[0], in[1]); got != want {
			t.Errorf("isPinned(%v) = %v", in, got)
		}
	}
	if got := stripJSONC(`{"a": "x // y", /* c */ "b": [1,],}`); got != `{"a": "x // y",  "b": [1]}` {
		t.Errorf("stripJSONC = %q", got)
	}
	for in, want := range map[string]string{
		"owner/repo":                 "https://github.com/owner/repo",
		"https://gitlab.com/a/b.git": "https://gitlab.com/a/b.git",
		"git@github.com:a/b.git":     "git@github.com:a/b.git",
	} {
		if got, _ := ResolveRemote(in); got != want {
			t.Errorf("ResolveRemote(%q) = %q", in, got)
		}
	}
	if _, err := ResolveRemote("not a repo"); err == nil {
		t.Error("expected error for invalid target")
	}
	if got := redactURL("https://user:secret@github.com/a/b"); got != "https://github.com/a/b" {
		t.Errorf("redactURL = %q", got)
	}
}
