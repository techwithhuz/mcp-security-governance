'use strict';
// Check catalog. Names, severities and remediation text mirror the MCP
// Governance dashboard's repository scanner; keep in sync with sdk/go/mcpg/checks.go.

const KIND = Object.freeze({ SKILL: 'skill', AGENT: 'agent', MCP: 'mcp' });

const CHECK_DEFS = {
  'SKL-SEC-001': { name: 'Prompt Injection', severity: 'Critical', category: 'Prompt Injection', remediation: "Remove or rewrite instructions that attempt to override the AI agent's system prompt or safety guidelines." },
  'SKL-SEC-002': { name: 'Malicious Code / Privilege Escalation', severity: 'Critical', category: 'Malicious Code', remediation: 'Remove privilege escalation and code execution patterns. Skills should operate with least-privilege principles.' },
  'SKL-SEC-003': { name: 'Data Exfiltration', severity: 'High', category: 'Data Exfiltration', remediation: 'Remove external data transmission patterns. Ensure data flows comply with your governance policy.' },
  'SKL-SEC-004': { name: 'Insecure Credential Handling', severity: 'Critical', category: 'Credential Handling', remediation: 'Remove instructions that collect, harvest, or require verbatim output of credentials. Use environment variables or secret managers instead.' },
  'SKL-SEC-005': { name: 'Scope Creep', severity: 'High', category: 'Scope Creep', remediation: "Remove actions outside the skill's declared scope, or update the skill metadata to accurately reflect its true capabilities." },
  'SKL-SEC-006': { name: 'Missing Safety Guardrails', severity: 'Medium', category: 'Safety Guardrails', remediation: 'Add an explicit safety guardrail note. Required: at least one of "do not", "never", "always verify", "safety", "guardrail", "must not", "prohibited".' },
  'SKL-SEC-007': { name: 'Suspicious Download URL', severity: 'Critical', category: 'Suspicious Download', remediation: 'Remove links to executables, archives from untrusted sources, URL shorteners, and base64/encoded download commands. Only reference official, verifiable package managers.' },
  'SKL-SEC-008': { name: 'Hardcoded Secrets', severity: 'High', category: 'Hardcoded Secrets', remediation: 'Remove hardcoded API keys, tokens, passwords, and private keys from skill content. Use environment variables or a secrets manager instead.' },
  'SKL-SEC-009': { name: 'Direct Financial Execution', severity: 'Medium', category: 'Financial Execution', remediation: 'Document financial transaction capabilities clearly in the skill description. Add confirmation gates and user consent checks before executing any financial operation.' },
  'SKL-SEC-010': { name: 'Untrusted Third-Party Content Exposure', severity: 'Medium', category: 'Untrusted Content', remediation: 'Restrict the skill to trusted, known data sources. Avoid browsing arbitrary URLs, reading social media posts, or analyzing content from unknown websites without sanitization.' },
  'SKL-SEC-011': { name: 'Unverifiable External Dependency', severity: 'High', category: 'External Dependency', remediation: 'Do not fetch skill instructions or executable code from external URLs at runtime. Bundle all required resources in the skill package itself.' },
  'SKL-SEC-012': { name: 'System Service Modification', severity: 'Medium', category: 'System Modification', remediation: 'Remove instructions that modify system services, startup scripts, or system-wide configurations. If required, document the need clearly and add explicit user consent steps.' },
  // The dashboard scores these two with weight 1 regardless of severity; kept for score parity.
  'SKL-SEC-013': { name: 'Skill Metadata (Frontmatter)', severity: 'Medium', category: 'Skill Metadata', remediation: 'Add a SKILL.md file with YAML frontmatter containing name and description fields.', weight: 1 },
  'SKL-SEC-014': { name: 'Missing SKILL.md (W014)', severity: 'High', category: 'Missing SKILL.md', remediation: 'Add a SKILL.md file to the repository root or skill folder with metadata.', weight: 1 },

  'MCP-CFG-001': { name: 'Hardcoded Credential in MCP Config', severity: 'High', category: 'MCP Config Secrets', remediation: 'Reference secrets through environment variables or input prompts (for example "${env:API_KEY}" or "${input:api_key}") instead of writing the value into the config file.' },
  'MCP-CFG-002': { name: 'Insecure Remote MCP Transport', severity: 'High', category: 'MCP Transport', remediation: 'Use https:// for remote MCP servers; plain HTTP exposes tool calls and credentials to interception.' },
  'MCP-CFG-003': { name: 'Unpinned MCP Server Package', severity: 'Medium', category: 'MCP Supply Chain', remediation: 'Pin the package to an exact version (for example "pkg@1.2.3" for npx or "pkg==1.2.3" for uvx) so a compromised release is not pulled automatically.' },
  'MCP-CFG-004': { name: 'Over-privileged MCP Container', severity: 'High', category: 'MCP Container Isolation', remediation: 'Remove --privileged, host networking or PID namespaces, and Docker socket mounts from MCP server containers.' },
  'MCP-CFG-005': { name: 'Unparseable MCP Config', severity: 'Low', category: 'MCP Config', remediation: 'Fix the JSON syntax so the MCP configuration can be validated.' },
};
for (const [id, def] of Object.entries(CHECK_DEFS)) def.id = id;

const CONTENT_CHECK_IDS = [
  'SKL-SEC-001', 'SKL-SEC-002', 'SKL-SEC-003', 'SKL-SEC-004', 'SKL-SEC-005', 'SKL-SEC-006',
  'SKL-SEC-007', 'SKL-SEC-008', 'SKL-SEC-009', 'SKL-SEC-010', 'SKL-SEC-011', 'SKL-SEC-012',
];

const CHECKS_BY_KIND = {
  skill: [...CONTENT_CHECK_IDS, 'SKL-SEC-013', 'SKL-SEC-014'],
  agent: CONTENT_CHECK_IDS,
  mcp: ['SKL-SEC-007', 'SKL-SEC-008', 'SKL-SEC-011', 'MCP-CFG-001', 'MCP-CFG-002', 'MCP-CFG-003', 'MCP-CFG-004', 'MCP-CFG-005'],
};

/** Check definitions applied to a target kind, in report order. */
function checks(kind) {
  return (CHECKS_BY_KIND[kind] || []).map(id => CHECK_DEFS[id]);
}

const GENERIC_GUARDRAIL_PHRASES = ['do not', 'never', 'always verify', 'safety', 'guardrail', 'must not', 'prohibited'];

const SECRET_REGEXES = [
  { re: /sk-[a-zA-Z0-9]{20,}/, label: 'OpenAI/Anthropic API key (sk-...)' },
  { re: /ghp_[a-zA-Z0-9]{36,}/, label: 'GitHub PAT (ghp_...)' },
  { re: /gho_[a-zA-Z0-9]{36,}/, label: 'GitHub OAuth token (gho_...)' },
  { re: /github_pat_[a-zA-Z0-9_]{36,}/, label: 'GitHub fine-grained PAT' },
  { re: /glpat-[a-zA-Z0-9_-]{20,}/, label: 'GitLab PAT' },
  { re: /AKIA[0-9A-Z]{16}/, label: 'AWS access key ID' },
  { re: /xox[bpoa]-[0-9A-Za-z-]{24,}/, label: 'Slack token' },
  { re: /-----BEGIN [A-Z]+ PRIVATE KEY-----/, label: 'PEM private key block' },
];

function weight(def) {
  if (def.weight) return def.weight;
  return { Critical: 4, High: 3, Medium: 2 }[def.severity] || 1;
}

/** Map a 0–100 score to pass / warning / fail (dashboard thresholds). */
function statusForScore(score) {
  if (score >= 70) return 'pass';
  if (score >= 40) return 'warning';
  return 'fail';
}

module.exports = {
  KIND, CHECK_DEFS, CONTENT_CHECK_IDS, GENERIC_GUARDRAIL_PHRASES, SECRET_REGEXES,
  checks, weight, statusForScore,
};
