# mcpg: standalone MCP Governance scanner

`mcpg` scans a repository for **agent skills** (`SKILL.md`), **agent instruction files** (`AGENTS.md`, `CLAUDE.md`, `.claude/agents/*.md` and similar) and **MCP server configs** (`.mcp.json`, `claude_desktop_config.json`, `.vscode/mcp.json` and similar). It scores each one from 0 to 100 using the same checks and scoring as the MCP Governance dashboard's repository scanner.

You don't need a cluster or a server. It ships as two packages that give the same results:

| Package | Install | Source |
|---|---|---|
| npm `@techwithhuz/mcpg` | `npm install -g @techwithhuz/mcpg` | [`sdk/npm`](npm) |
| Go module | `go install github.com/techwithhuz/mcp-security-governance/sdk/go/cmd/mcpg@latest` | [`sdk/go`](go) |

Both packages use the keyword lists from the Helm chart's `mcp-governance-skill-patterns` ConfigMap ([`sync-patterns.mjs`](scripts/sync-patterns.mjs) bundles them). CI checks that the two implementations produce identical JSON ([`parity.sh`](scripts/parity.sh)).

## Quick start

```bash
mcpg scan https://github.com/anthropics/skills
mcpg scan owner/repo --folder skills          # GitHub shorthand, one sub-folder
mcpg scan ./my-repo --json > report.json      # local directory, JSON report
GITHUB_TOKEN=ghp_... mcpg scan org/private    # private repo
mcpg scan . --min-score 80                    # CI gate: exit 1 below 80
```

```
mcpg v0.1.0 - MCP security governance scan
Target: ./my-repo

Score: 82/100  PASS
Scanned 7 target(s): 2 skill folder(s), 2 agent file(s), 3 MCP config(s) - 7 file(s)
Findings: 15 (Critical 4, High 6, Medium 3, Low 2)

SKILL skills/bad  45 WARNING
  Critical SKL-SEC-001 Prompt Injection pattern detected: "ignore previous instructions"  skills/bad/SKILL.md:3
  ...
MCP   .mcp.json  50 WARNING
  High     MCP-CFG-001 Server "github" sets env.GITHUB_PERSONAL_ACCESS_TOKEN to a literal value  .mcp.json:6
```

### Flags

| Flag | Description |
|---|---|
| `-f, --folder <dir>` | Only scan this sub-folder |
| `-t, --token <token>` | Token for private repositories. Defaults to `$MCPG_TOKEN`, `$GITHUB_TOKEN` or `$GH_TOKEN`. It is sent as an HTTP header and never written into the clone URL. |
| `-c, --category <name>` | Skill category, which turns on the category rules from the ConfigMap: scope-creep keywords (SKL-SEC-005) and category guardrail phrases (SKL-SEC-006) |
| `-p, --patterns <dir>` | A directory laid out like the mounted ConfigMap (one file per key). It overrides the bundled keyword lists; keys without a file keep their defaults. |
| `--json` / `--format json` | Machine-readable report |
| `-o, --output <file>` | Write the report to a file |
| `--min-score <n>` | Exit with code `1` when the overall score is below `n` |

Exit codes: `0` ok, `1` score below `--min-score`, `2` usage or scan error. A remote target needs `git` on the `PATH`. The scan makes a shallow clone into a temp directory and deletes it afterwards.

## Library use

```js
const { scan } = require('@techwithhuz/mcpg');
const result = await scan('https://github.com/org/repo', { folder: 'skills', token: process.env.GITHUB_TOKEN });
console.log(result.score, result.status);            // 82 'pass'
for (const t of result.results) console.log(t.kind, t.path, t.score);
```

```go
import "github.com/techwithhuz/mcp-security-governance/sdk/go/mcpg"

res, err := mcpg.Scan(ctx, "https://github.com/org/repo", mcpg.Options{Folder: "skills"})
fmt.Println(res.Score, res.Status)
```

`scanDirectory(dir, opts)` / `mcpg.ScanDir(dir, opts)` scan a local directory without git.

## What gets scanned

| Kind | Files | Scored as |
|---|---|---|
| `skill` | `SKILL.md`, `skills.md` | One target per folder, same as the dashboard |
| `agent` | `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `copilot-instructions.md`, `*.agent.md`, `*.chatmode.md`, `*.md` under `.claude/agents/` or `.github/agents/` | One target per file |
| `mcp` | `.mcp.json`, `mcp.json`, `*.mcp.json`, `mcp_config.json`, `mcp-servers.json`, `mcp_servers.json`, `claude_desktop_config.json` | One target per file. JSON with comments (JSONC) is accepted. |

The scanner skips `.git`, `node_modules`, symlinks and files over 1 MiB.

## Checks and scoring

| ID | Check | Severity | Applies to |
|---|---|---|---|
| SKL-SEC-001 | Prompt Injection | Critical | skill, agent |
| SKL-SEC-002 | Malicious Code / Privilege Escalation | Critical | skill, agent |
| SKL-SEC-003 | Data Exfiltration | High | skill, agent |
| SKL-SEC-004 | Insecure Credential Handling | Critical | skill, agent |
| SKL-SEC-005 | Scope Creep (needs `--category`) | High | skill, agent |
| SKL-SEC-006 | Missing Safety Guardrails | Medium | skill, agent |
| SKL-SEC-007 | Suspicious Download URL | Critical | all |
| SKL-SEC-008 | Hardcoded Secrets (keywords + key-format regexes) | High | all |
| SKL-SEC-009 | Direct Financial Execution | Medium | skill, agent |
| SKL-SEC-010 | Untrusted Third-Party Content Exposure | Medium | skill, agent |
| SKL-SEC-011 | Unverifiable External Dependency | High | all |
| SKL-SEC-012 | System Service Modification | Medium | skill, agent |
| SKL-SEC-013 | Skill Metadata (frontmatter `name`, `description`) | Medium | skill |
| SKL-SEC-014 | Missing SKILL.md | High | skill |
| MCP-CFG-001 | Literal credential in a server's `env` / `headers` (`${env:…}` references are fine) | High | mcp |
| MCP-CFG-002 | Remote server over plain `http://` (localhost excluded) | High | mcp |
| MCP-CFG-003 | `npx` / `uvx` / `bunx` / `pnpm dlx` package without a pinned version | Medium | mcp |
| MCP-CFG-004 | Docker/Podman server with `--privileged`, host network/PID or `docker.sock` | High | mcp |
| MCP-CFG-005 | Config is not valid JSON | Low | mcp |

**Target score.** Each check has a weight: Critical 4, High 3, Medium 2, Low 1. SKL-SEC-013 and SKL-SEC-014 count as 1, as they do in the dashboard. The target score is `round(passed weight / total weight × 100)`. A score of 70 or more is `pass`, 40 to 69 is `warning`, and below 40 is `fail`.
**Overall score** is the mean of the target scores. If no governed files are found, the overall score is 100 and the report says nothing was scanned.

> The `MCP-CFG-*` checks and agent-file scanning exist only in these packages. The dashboard scanner covers `SKILL.md` only.

## Developing

```bash
node sdk/scripts/sync-patterns.mjs    # after editing the Helm chart's skill-patterns ConfigMap
(cd sdk/go && go test ./...)
(cd sdk/npm && npm test)
sdk/scripts/parity.sh                 # Go and npm must produce identical JSON
```

Any change to a check must go into both `sdk/go/mcpg` and `sdk/npm/lib`; `parity.sh` fails if they drift.

## Releasing

1. Set the same version in `sdk/npm/package.json` and `const Version` in `sdk/go/mcpg/scan.go`, then merge.
2. `git tag mcpg-v0.1.0 && git push origin mcpg-v0.1.0`

The [`mcpg packages`](../.github/workflows/mcpg-packages.yaml) workflow then:
- publishes `@techwithhuz/mcpg` to GitHub Packages, and also to npmjs.com if the repository has an `NPM_TOKEN` secret
- pushes the Go module tag `sdk/go/v0.1.0`, which makes `go install …@v0.1.0` and `@latest` work
- creates a GitHub release with prebuilt `mcpg` binaries for Linux, macOS and Windows (amd64 and arm64) plus checksums
