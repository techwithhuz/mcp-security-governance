// Package mcpg scans a repository for AI agent skills (SKILL.md), agent
// instruction files and MCP server configs, and scores them with the same
// checks MCP Governance (mcpg) applies in its dashboard repository scanner.
//
//	res, err := mcpg.Scan(ctx, "https://github.com/org/repo", mcpg.Options{})
//	fmt.Println(res.Score, res.Status)
package mcpg

import (
	"context"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Version is the mcpg package version.
const Version = "0.1.0"

// maxFileSize is the largest file the scanner reads; bigger files are skipped.
const maxFileSize = 1 << 20

// Options configure a scan.
type Options struct {
	// Folder limits the scan to a sub-directory of the repository.
	Folder string
	// Token authenticates clones of private repositories (GitHub/GitLab PAT).
	Token string
	// Category is the skill category used by the scope-creep and category
	// guardrail checks (e.g. "data", "infra"). Empty uses the generic guardrails.
	Category string
	// Patterns overrides the bundled keyword lists.
	Patterns *PatternSet
	// PatternsDir loads keyword lists from a ConfigMap-style directory.
	PatternsDir string
}

// Finding is one issue found in a file.
type Finding struct {
	CheckID        string `json:"checkID"`
	Severity       string `json:"severity"`
	Category       string `json:"category"`
	Title          string `json:"title"`
	Remediation    string `json:"remediation"`
	FilePath       string `json:"filePath,omitempty"`
	Line           int    `json:"line,omitempty"`
	MatchedPattern string `json:"matchedPattern,omitempty"`
}

// Check is the pass/fail outcome of one check for a target.
type Check struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Severity     string `json:"severity"`
	Passed       bool   `json:"passed"`
	FindingCount int    `json:"findingCount"`
	Remediation  string `json:"remediation"`
}

// TargetResult is the score for one skill folder, agent file or MCP config.
type TargetResult struct {
	Kind     string    `json:"kind"`
	Path     string    `json:"path"`
	Files    []string  `json:"files"`
	Score    int       `json:"score"`
	Status   string    `json:"status"`
	Checks   []Check   `json:"checks"`
	Findings []Finding `json:"findings"`
}

// SeverityCounts counts findings per severity.
type SeverityCounts struct {
	Critical int `json:"Critical"`
	High     int `json:"High"`
	Medium   int `json:"Medium"`
	Low      int `json:"Low"`
}

// KindCounts counts targets per kind.
type KindCounts struct {
	Skill int `json:"skill"`
	Agent int `json:"agent"`
	MCP   int `json:"mcp"`
}

// Summary aggregates a scan.
type Summary struct {
	Targets      int            `json:"targets"`
	FilesScanned int            `json:"filesScanned"`
	Findings     int            `json:"findings"`
	BySeverity   SeverityCounts `json:"bySeverity"`
	ByKind       KindCounts     `json:"byKind"`
}

// Result is the outcome of a scan. Score is the mean of the target scores
// (100 when nothing was found to scan).
type Result struct {
	Tool    string         `json:"tool"`
	Version string         `json:"version"`
	Target  string         `json:"target"`
	Folder  string         `json:"folder,omitempty"`
	Score   int            `json:"score"`
	Status  string         `json:"status"`
	Summary Summary        `json:"summary"`
	Results []TargetResult `json:"results"`
}

// Scan scans a local directory, a git URL or a GitHub "owner/repo" shorthand.
func Scan(ctx context.Context, target string, opts Options) (*Result, error) {
	if info, err := os.Stat(target); err == nil && info.IsDir() {
		return ScanDir(target, opts)
	}
	remote, err := ResolveRemote(target)
	if err != nil {
		return nil, err
	}
	dir, cleanup, err := Clone(ctx, remote, opts.Token)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	res, err := ScanDir(dir, opts)
	if err != nil {
		return nil, err
	}
	res.Target = redactURL(remote)
	return res, nil
}

// ScanDir scans a directory already on disk.
func ScanDir(root string, opts Options) (*Result, error) {
	ps, err := resolvePatterns(opts)
	if err != nil {
		return nil, err
	}

	folder := strings.Trim(strings.ReplaceAll(strings.TrimSpace(opts.Folder), `\`, "/"), "/")
	if folder != "" {
		clean := path.Clean(folder)
		if clean == ".." || strings.HasPrefix(clean, "../") {
			return nil, fmt.Errorf("folder \"%s\" is outside the repository", opts.Folder)
		}
		folder = clean
		if folder == "." {
			folder = ""
		}
	}
	scanRoot := filepath.Join(root, filepath.FromSlash(folder))
	if info, err := os.Stat(scanRoot); err != nil || !info.IsDir() {
		if folder != "" {
			return nil, fmt.Errorf("folder \"%s\" not found in repository", folder)
		}
		return nil, fmt.Errorf("%s is not a directory", root)
	}

	files := collectFiles(root, scanRoot)
	s := &scanner{ps: ps, category: strings.ToLower(strings.TrimSpace(opts.Category))}

	res := &Result{Tool: "mcpg", Version: Version, Target: root, Folder: folder, Results: []TargetResult{}}

	skillFolders := map[string][]sourceFile{}
	var agents, mcps []sourceFile
	for _, f := range files {
		switch f.kind {
		case KindSkill:
			key := path.Dir(f.rel)
			if key == "." {
				key = "/"
			}
			skillFolders[key] = append(skillFolders[key], f)
		case KindAgent:
			agents = append(agents, f)
		case KindMCP:
			mcps = append(mcps, f)
		}
	}

	folderKeys := make([]string, 0, len(skillFolders))
	for k := range skillFolders {
		folderKeys = append(folderKeys, k)
	}
	sort.Strings(folderKeys)
	for _, k := range folderKeys {
		res.Results = append(res.Results, s.scanSkillFolder(k, skillFolders[k]))
	}
	for _, f := range agents {
		res.Results = append(res.Results, s.finish(KindAgent, f.rel, []string{f.rel}, s.scanText(f.rel, f.content, KindAgent)))
	}
	for _, f := range mcps {
		res.Results = append(res.Results, s.finish(KindMCP, f.rel, []string{f.rel}, s.scanMCPConfig(f.rel, f.content)))
	}

	summarize(res)
	return res, nil
}

func resolvePatterns(opts Options) (*PatternSet, error) {
	if opts.Patterns != nil {
		return opts.Patterns, nil
	}
	if opts.PatternsDir != "" {
		return LoadPatternsDir(opts.PatternsDir)
	}
	return DefaultPatterns(), nil
}

type sourceFile struct {
	rel     string
	kind    string
	content string
}

// Classify reports which kind of governed file a repository-relative path is
// ("skill", "agent", "mcp"), or "" if the scanner ignores it.
func Classify(rel string) string {
	rel = filepath.ToSlash(rel)
	base := strings.ToLower(path.Base(rel))
	dir := strings.ToLower(path.Dir(rel))

	switch {
	case base == "skill.md" || base == "skills.md":
		return KindSkill
	case base == "agents.md" || base == "claude.md" || base == "gemini.md" || base == "copilot-instructions.md",
		strings.HasSuffix(base, ".agent.md") || strings.HasSuffix(base, ".chatmode.md"),
		strings.HasSuffix(base, ".md") && (dir == ".claude/agents" || strings.HasSuffix(dir, "/.claude/agents") ||
			dir == ".github/agents" || strings.HasSuffix(dir, "/.github/agents")):
		return KindAgent
	case base == ".mcp.json" || base == "mcp.json" || base == "mcp_config.json" || base == "mcp-servers.json" ||
		base == "mcp_servers.json" || base == "claude_desktop_config.json" || strings.HasSuffix(base, ".mcp.json"):
		return KindMCP
	}
	return ""
}

// collectFiles walks scanRoot (without following symlinks) and returns the
// governed files with paths relative to root, in lexical order.
func collectFiles(root, scanRoot string) []sourceFile {
	var out []sourceFile
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir) // sorted by name
		if err != nil {
			return
		}
		for _, e := range entries {
			abs := filepath.Join(dir, e.Name())
			if e.Type()&os.ModeSymlink != 0 {
				continue
			}
			if e.IsDir() {
				if e.Name() != ".git" && e.Name() != "node_modules" {
					walk(abs)
				}
				continue
			}
			if !e.Type().IsRegular() {
				continue
			}
			relOS, err := filepath.Rel(root, abs)
			if err != nil {
				continue
			}
			rel := filepath.ToSlash(relOS)
			kind := Classify(rel)
			if kind == "" {
				continue
			}
			info, err := e.Info()
			if err != nil || info.Size() > maxFileSize {
				continue
			}
			data, err := os.ReadFile(abs)
			if err != nil {
				continue
			}
			out = append(out, sourceFile{rel: rel, kind: kind, content: string(data)})
		}
	}
	walk(scanRoot)
	sort.SliceStable(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out
}

type scanner struct {
	ps       *PatternSet
	category string
}

func (s *scanner) scanSkillFolder(key string, files []sourceFile) TargetResult {
	var findings []Finding
	var names []string
	for _, f := range files {
		names = append(names, f.rel)
		findings = append(findings, s.scanText(f.rel, f.content, KindSkill)...)
		findings = append(findings, s.validateFrontmatter(f.rel, f.content)...)
	}
	return s.finish(KindSkill, key, names, findings)
}

// scanText runs the keyword, secret-regex and guardrail checks on Markdown content.
func (s *scanner) scanText(rel, content, kind string) []Finding {
	lower := strings.ToLower(content)
	var findings []Finding

	ids := contentCheckIDs
	if kind == KindMCP {
		ids = []string{"SKL-SEC-007", "SKL-SEC-008", "SKL-SEC-011"}
	}
	for _, id := range ids {
		var keywords []string
		switch id {
		case "SKL-SEC-006":
			continue
		case "SKL-SEC-005":
			if s.category != "" {
				keywords = s.ps.ScopeCreep[s.category]
			}
		default:
			keywords = s.ps.Keywords[id]
		}
		def := checkDefs[id]
		seen := map[string]bool{}
		for _, kw := range keywords {
			kwLower := strings.ToLower(kw)
			if seen[kwLower] {
				continue
			}
			if idx := strings.Index(lower, kwLower); idx >= 0 {
				seen[kwLower] = true
				findings = append(findings, Finding{
					CheckID:        id,
					Severity:       def.Severity,
					Category:       def.Category,
					Title:          fmt.Sprintf("%s pattern detected: \"%s\"", def.Name, kw),
					Remediation:    def.Remediation,
					FilePath:       rel,
					Line:           strings.Count(lower[:idx], "\n") + 1,
					MatchedPattern: kw,
				})
			}
		}
	}

	for _, sr := range secretRegexes {
		if loc := sr.re.FindStringIndex(content); loc != nil {
			def := checkDefs["SKL-SEC-008"]
			findings = append(findings, Finding{
				CheckID:        def.ID,
				Severity:       def.Severity,
				Category:       def.Category,
				Title:          "Potential hardcoded secret detected: " + sr.label,
				Remediation:    def.Remediation,
				FilePath:       rel,
				Line:           strings.Count(content[:loc[0]], "\n") + 1,
				MatchedPattern: sr.label,
			})
		}
	}

	if kind != KindMCP {
		phrases := genericGuardrailPhrases
		if rule, ok := s.ps.SafetyGuardrails[s.category]; ok && s.category != "" {
			phrases = rule
		}
		found := false
		for _, p := range phrases {
			if strings.Contains(lower, strings.ToLower(p)) {
				found = true
				break
			}
		}
		if !found {
			def := checkDefs["SKL-SEC-006"]
			findings = append(findings, Finding{
				CheckID:     def.ID,
				Severity:    def.Severity,
				Category:    def.Category,
				Title:       "No safety guardrail found in " + rel,
				Remediation: "Add an explicit safety note. Required phrases (at least one): " + strings.Join(phrases, ", "),
				FilePath:    rel,
			})
		}
	}
	return findings
}

var frontmatterRe = regexp.MustCompile(`(?s)^---\r?\n(.*?)\r?\n---`)

// validateFrontmatter implements SKL-SEC-013 for SKILL.md files.
func (s *scanner) validateFrontmatter(rel, content string) []Finding {
	mk := func(title, remediation, pattern string) Finding {
		return Finding{CheckID: "SKL-SEC-013", Severity: SeverityLow, Category: "Skill Metadata", Title: title, Remediation: remediation, FilePath: rel, MatchedPattern: pattern}
	}
	trimmed := strings.TrimLeftFunc(content, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' })
	if !strings.HasPrefix(trimmed, "---") {
		return []Finding{mk("Missing YAML frontmatter in "+rel,
			"Add a YAML frontmatter block at the top of SKILL.md with at minimum \"name\" and \"description\" fields.", "")}
	}
	m := frontmatterRe.FindStringSubmatch(content)
	if m == nil {
		return []Finding{mk("Malformed YAML frontmatter in "+rel,
			"Ensure the frontmatter block is properly closed with \"---\" on its own line.", "")}
	}
	var findings []Finding
	for _, field := range s.ps.RequiredFrontmatterFields {
		re := regexp.MustCompile(`(?mi)^` + regexp.QuoteMeta(field) + `\s*:`)
		if !re.MatchString(m[1]) {
			findings = append(findings, mk(
				fmt.Sprintf("Missing \"%s\" field in SKILL.md frontmatter: %s", field, rel),
				fmt.Sprintf("Add a \"%s\" field to the YAML frontmatter.", field+":"), field))
		}
	}
	return findings
}

// finish turns findings into checks and a weighted score.
func (s *scanner) finish(kind, p string, files []string, findings []Finding) TargetResult {
	if findings == nil {
		findings = []Finding{}
	}
	counts := map[string]int{}
	for _, f := range findings {
		counts[f.CheckID]++
	}
	var checks []Check
	passedW, totalW := 0, 0
	for _, def := range Checks(kind) {
		n := counts[def.ID]
		checks = append(checks, Check{ID: def.ID, Name: def.Name, Severity: def.Severity, Passed: n == 0, FindingCount: n, Remediation: def.Remediation})
		w := weight(def)
		totalW += w
		if n == 0 {
			passedW += w
		}
	}
	score := 100
	if totalW > 0 {
		score = int(math.Round(float64(passedW) / float64(totalW) * 100))
	}
	return TargetResult{Kind: kind, Path: p, Files: files, Score: score, Status: StatusForScore(score), Checks: checks, Findings: findings}
}

func summarize(res *Result) {
	sum := 0
	for _, t := range res.Results {
		sum += t.Score
		res.Summary.FilesScanned += len(t.Files)
		res.Summary.Findings += len(t.Findings)
		switch t.Kind {
		case KindSkill:
			res.Summary.ByKind.Skill++
		case KindAgent:
			res.Summary.ByKind.Agent++
		case KindMCP:
			res.Summary.ByKind.MCP++
		}
		for _, f := range t.Findings {
			switch f.Severity {
			case SeverityCritical:
				res.Summary.BySeverity.Critical++
			case SeverityHigh:
				res.Summary.BySeverity.High++
			case SeverityMedium:
				res.Summary.BySeverity.Medium++
			case SeverityLow:
				res.Summary.BySeverity.Low++
			}
		}
	}
	res.Summary.Targets = len(res.Results)
	res.Score = 100
	if n := len(res.Results); n > 0 {
		res.Score = int(math.Round(float64(sum) / float64(n)))
	}
	res.Status = StatusForScore(res.Score)
}
