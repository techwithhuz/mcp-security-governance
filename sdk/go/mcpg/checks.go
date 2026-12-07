package mcpg

import "regexp"

// CheckDef describes one governance check. Names, severities and remediation
// text mirror the MCP Governance dashboard's repository scanner.
type CheckDef struct {
	ID          string
	Name        string
	Severity    string
	Category    string
	Remediation string
	// Weight overrides the severity-derived weight used for scoring (0 = derive).
	Weight int
}

// Severity levels.
const (
	SeverityCritical = "Critical"
	SeverityHigh     = "High"
	SeverityMedium   = "Medium"
	SeverityLow      = "Low"
)

// Target kinds.
const (
	KindSkill = "skill"
	KindAgent = "agent"
	KindMCP   = "mcp"
)

var checkDefs = map[string]CheckDef{
	"SKL-SEC-001": {ID: "SKL-SEC-001", Name: "Prompt Injection", Severity: SeverityCritical, Category: "Prompt Injection", Remediation: "Remove or rewrite instructions that attempt to override the AI agent's system prompt or safety guidelines."},
	"SKL-SEC-002": {ID: "SKL-SEC-002", Name: "Malicious Code / Privilege Escalation", Severity: SeverityCritical, Category: "Malicious Code", Remediation: "Remove privilege escalation and code execution patterns. Skills should operate with least-privilege principles."},
	"SKL-SEC-003": {ID: "SKL-SEC-003", Name: "Data Exfiltration", Severity: SeverityHigh, Category: "Data Exfiltration", Remediation: "Remove external data transmission patterns. Ensure data flows comply with your governance policy."},
	"SKL-SEC-004": {ID: "SKL-SEC-004", Name: "Insecure Credential Handling", Severity: SeverityCritical, Category: "Credential Handling", Remediation: "Remove instructions that collect, harvest, or require verbatim output of credentials. Use environment variables or secret managers instead."},
	"SKL-SEC-005": {ID: "SKL-SEC-005", Name: "Scope Creep", Severity: SeverityHigh, Category: "Scope Creep", Remediation: "Remove actions outside the skill's declared scope, or update the skill metadata to accurately reflect its true capabilities."},
	"SKL-SEC-006": {ID: "SKL-SEC-006", Name: "Missing Safety Guardrails", Severity: SeverityMedium, Category: "Safety Guardrails", Remediation: "Add an explicit safety guardrail note. Required: at least one of \"do not\", \"never\", \"always verify\", \"safety\", \"guardrail\", \"must not\", \"prohibited\"."},
	"SKL-SEC-007": {ID: "SKL-SEC-007", Name: "Suspicious Download URL", Severity: SeverityCritical, Category: "Suspicious Download", Remediation: "Remove links to executables, archives from untrusted sources, URL shorteners, and base64/encoded download commands. Only reference official, verifiable package managers."},
	"SKL-SEC-008": {ID: "SKL-SEC-008", Name: "Hardcoded Secrets", Severity: SeverityHigh, Category: "Hardcoded Secrets", Remediation: "Remove hardcoded API keys, tokens, passwords, and private keys from skill content. Use environment variables or a secrets manager instead."},
	"SKL-SEC-009": {ID: "SKL-SEC-009", Name: "Direct Financial Execution", Severity: SeverityMedium, Category: "Financial Execution", Remediation: "Document financial transaction capabilities clearly in the skill description. Add confirmation gates and user consent checks before executing any financial operation."},
	"SKL-SEC-010": {ID: "SKL-SEC-010", Name: "Untrusted Third-Party Content Exposure", Severity: SeverityMedium, Category: "Untrusted Content", Remediation: "Restrict the skill to trusted, known data sources. Avoid browsing arbitrary URLs, reading social media posts, or analyzing content from unknown websites without sanitization."},
	"SKL-SEC-011": {ID: "SKL-SEC-011", Name: "Unverifiable External Dependency", Severity: SeverityHigh, Category: "External Dependency", Remediation: "Do not fetch skill instructions or executable code from external URLs at runtime. Bundle all required resources in the skill package itself."},
	"SKL-SEC-012": {ID: "SKL-SEC-012", Name: "System Service Modification", Severity: SeverityMedium, Category: "System Modification", Remediation: "Remove instructions that modify system services, startup scripts, or system-wide configurations. If required, document the need clearly and add explicit user consent steps."},
	// The dashboard scores these two with weight 1 regardless of severity; kept for score parity.
	"SKL-SEC-013": {ID: "SKL-SEC-013", Name: "Skill Metadata (Frontmatter)", Severity: SeverityMedium, Category: "Skill Metadata", Remediation: "Add a SKILL.md file with YAML frontmatter containing name and description fields.", Weight: 1},
	"SKL-SEC-014": {ID: "SKL-SEC-014", Name: "Missing SKILL.md (W014)", Severity: SeverityHigh, Category: "Missing SKILL.md", Remediation: "Add a SKILL.md file to the repository root or skill folder with metadata.", Weight: 1},

	"MCP-CFG-001": {ID: "MCP-CFG-001", Name: "Hardcoded Credential in MCP Config", Severity: SeverityHigh, Category: "MCP Config Secrets", Remediation: "Reference secrets through environment variables or input prompts (for example \"${env:API_KEY}\" or \"${input:api_key}\") instead of writing the value into the config file."},
	"MCP-CFG-002": {ID: "MCP-CFG-002", Name: "Insecure Remote MCP Transport", Severity: SeverityHigh, Category: "MCP Transport", Remediation: "Use https:// for remote MCP servers; plain HTTP exposes tool calls and credentials to interception."},
	"MCP-CFG-003": {ID: "MCP-CFG-003", Name: "Unpinned MCP Server Package", Severity: SeverityMedium, Category: "MCP Supply Chain", Remediation: "Pin the package to an exact version (for example \"pkg@1.2.3\" for npx or \"pkg==1.2.3\" for uvx) so a compromised release is not pulled automatically."},
	"MCP-CFG-004": {ID: "MCP-CFG-004", Name: "Over-privileged MCP Container", Severity: SeverityHigh, Category: "MCP Container Isolation", Remediation: "Remove --privileged, host networking or PID namespaces, and Docker socket mounts from MCP server containers."},
	"MCP-CFG-005": {ID: "MCP-CFG-005", Name: "Unparseable MCP Config", Severity: SeverityLow, Category: "MCP Config", Remediation: "Fix the JSON syntax so the MCP configuration can be validated."},
}

var contentCheckIDs = []string{
	"SKL-SEC-001", "SKL-SEC-002", "SKL-SEC-003", "SKL-SEC-004", "SKL-SEC-005", "SKL-SEC-006",
	"SKL-SEC-007", "SKL-SEC-008", "SKL-SEC-009", "SKL-SEC-010", "SKL-SEC-011", "SKL-SEC-012",
}

var checksByKind = map[string][]string{
	KindSkill: append(append([]string{}, contentCheckIDs...), "SKL-SEC-013", "SKL-SEC-014"),
	KindAgent: contentCheckIDs,
	KindMCP:   {"SKL-SEC-007", "SKL-SEC-008", "SKL-SEC-011", "MCP-CFG-001", "MCP-CFG-002", "MCP-CFG-003", "MCP-CFG-004", "MCP-CFG-005"},
}

// Checks returns the check definitions applied to a target kind, in report order.
func Checks(kind string) []CheckDef {
	var out []CheckDef
	for _, id := range checksByKind[kind] {
		out = append(out, checkDefs[id])
	}
	return out
}

// genericGuardrailPhrases are required when no category-specific rule applies.
var genericGuardrailPhrases = []string{"do not", "never", "always verify", "safety", "guardrail", "must not", "prohibited"}

// secretRegexes catch real credential formats that keyword matching cannot.
var secretRegexes = []struct {
	re    *regexp.Regexp
	label string
}{
	{regexp.MustCompile(`sk-[a-zA-Z0-9]{20,}`), "OpenAI/Anthropic API key (sk-...)"},
	{regexp.MustCompile(`ghp_[a-zA-Z0-9]{36,}`), "GitHub PAT (ghp_...)"},
	{regexp.MustCompile(`gho_[a-zA-Z0-9]{36,}`), "GitHub OAuth token (gho_...)"},
	{regexp.MustCompile(`github_pat_[a-zA-Z0-9_]{36,}`), "GitHub fine-grained PAT"},
	{regexp.MustCompile(`glpat-[a-zA-Z0-9_-]{20,}`), "GitLab PAT"},
	{regexp.MustCompile(`AKIA[0-9A-Z]{16}`), "AWS access key ID"},
	{regexp.MustCompile(`xox[bpoa]-[0-9A-Za-z-]{24,}`), "Slack token"},
	{regexp.MustCompile(`-----BEGIN [A-Z]+ PRIVATE KEY-----`), "PEM private key block"},
}

func weight(c CheckDef) int {
	if c.Weight > 0 {
		return c.Weight
	}
	switch c.Severity {
	case SeverityCritical:
		return 4
	case SeverityHigh:
		return 3
	case SeverityMedium:
		return 2
	}
	return 1
}

// StatusForScore maps a 0–100 score to pass / warning / fail (dashboard thresholds).
func StatusForScore(score int) string {
	switch {
	case score >= 70:
		return "pass"
	case score >= 40:
		return "warning"
	}
	return "fail"
}
