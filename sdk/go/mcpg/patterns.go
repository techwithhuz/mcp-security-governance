package mcpg

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// patterns.json is generated from the Helm chart's skill-patterns ConfigMap by
// sdk/scripts/sync-patterns.mjs. Do not edit it by hand.
//
//go:embed patterns.json
var bundledPatterns []byte

// PatternSet holds the keyword lists used by the content checks. Its raw form
// is the same as the mcp-governance-skill-patterns ConfigMap: one key per
// check group, one keyword per line.
type PatternSet struct {
	// Keywords maps a check ID (SKL-SEC-001 … SKL-SEC-012, except 005/006) to its keywords.
	Keywords map[string][]string
	// ScopeCreep maps a skill category to keywords that are out of scope for it (SKL-SEC-005).
	ScopeCreep map[string][]string
	// SafetyGuardrails maps a skill category to phrases of which at least one must appear (SKL-SEC-006).
	SafetyGuardrails map[string][]string
	// RequiredFrontmatterFields are the fields SKILL.md frontmatter must declare (SKL-SEC-013).
	RequiredFrontmatterFields []string
}

// patternKeys maps ConfigMap keys to the check they feed. Keys without a check
// (scope-creep, safety-guardrails, required-frontmatter-fields) are parsed specially.
var patternKeys = map[string]string{
	"prompt-injection":            "SKL-SEC-001",
	"privilege-escalation":        "SKL-SEC-002",
	"data-exfiltration":           "SKL-SEC-003",
	"credential-harvesting":       "SKL-SEC-004",
	"suspicious-download-urls":    "SKL-SEC-007",
	"hardcoded-secrets":           "SKL-SEC-008",
	"financial-execution":         "SKL-SEC-009",
	"untrusted-content":           "SKL-SEC-010",
	"external-runtime-dependency": "SKL-SEC-011",
	"system-service-modification": "SKL-SEC-012",
}

var allPatternKeys = []string{
	"prompt-injection", "privilege-escalation", "data-exfiltration", "credential-harvesting",
	"scope-creep", "safety-guardrails", "suspicious-download-urls", "hardcoded-secrets",
	"financial-execution", "untrusted-content", "external-runtime-dependency",
	"system-service-modification", "required-frontmatter-fields",
}

// DefaultPatterns returns the pattern set bundled with this package, which
// matches the defaults shipped in the MCP Governance Helm chart.
func DefaultPatterns() *PatternSet {
	var doc struct {
		Patterns map[string][]string `json:"patterns"`
	}
	if err := json.Unmarshal(bundledPatterns, &doc); err != nil {
		panic(fmt.Sprintf("mcpg: bundled patterns.json is invalid: %v", err))
	}
	return NewPatternSet(doc.Patterns)
}

// LoadPatternsDir reads a directory laid out like the mounted ConfigMap (one
// file per key). Keys that have no file keep the bundled defaults, so an
// operator can override a single list without restating the others.
func LoadPatternsDir(dir string) (*PatternSet, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("patterns directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("patterns directory: %s is not a directory", dir)
	}

	var doc struct {
		Patterns map[string][]string `json:"patterns"`
	}
	_ = json.Unmarshal(bundledPatterns, &doc)
	raw := doc.Patterns
	for _, key := range allPatternKeys {
		content, err := os.ReadFile(filepath.Join(dir, key))
		if err != nil {
			continue
		}
		raw[key] = parseLines(string(content))
	}
	return NewPatternSet(raw), nil
}

// NewPatternSet builds a PatternSet from raw ConfigMap-style lines per key.
func NewPatternSet(raw map[string][]string) *PatternSet {
	ps := &PatternSet{
		Keywords:         map[string][]string{},
		ScopeCreep:       parseCategoryRules(raw["scope-creep"]),
		SafetyGuardrails: parseCategoryRules(raw["safety-guardrails"]),
	}
	for key, checkID := range patternKeys {
		ps.Keywords[checkID] = cleanLines(raw[key])
	}
	ps.RequiredFrontmatterFields = cleanLines(raw["required-frontmatter-fields"])
	if len(ps.RequiredFrontmatterFields) == 0 {
		ps.RequiredFrontmatterFields = []string{"name", "description"}
	}
	return ps
}

func parseLines(content string) []string {
	var out []string
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func cleanLines(lines []string) []string {
	return parseLines(strings.Join(lines, "\n"))
}

// parseCategoryRules parses "category: item1, item2" lines.
func parseCategoryRules(lines []string) map[string][]string {
	rules := map[string][]string{}
	for _, line := range cleanLines(lines) {
		cat, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		cat = strings.ToLower(strings.TrimSpace(cat))
		for _, item := range strings.Split(rest, ",") {
			if item = strings.TrimSpace(item); item != "" {
				rules[cat] = append(rules[cat], item)
			}
		}
	}
	return rules
}
