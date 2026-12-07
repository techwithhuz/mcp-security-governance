# @techwithhuz/mcpg

`mcpg` scans a repository's **agent skills** (`SKILL.md`), **agent instruction files** (`AGENTS.md`, `CLAUDE.md`, `.claude/agents/*.md`, and others) and **MCP server configs** (`.mcp.json`, `claude_desktop_config.json`, `.vscode/mcp.json`, and others). It scores them with the same checks as [MCP Governance](https://github.com/techwithhuz/mcp-security-governance).

It has no dependencies and needs Node 18 or later. To scan remote repositories, `git` must be on the `PATH`.

## Install

The package is published to **GitHub Packages**. npm needs to know the `@techwithhuz` scope lives there, and GitHub requires a token to install from it, even for public packages. Use a classic PAT with `read:packages`:

```bash
echo "@techwithhuz:registry=https://npm.pkg.github.com" >> ~/.npmrc
echo "//npm.pkg.github.com/:_authToken=YOUR_GITHUB_TOKEN" >> ~/.npmrc
npm install -g @techwithhuz/mcpg        # CLI
npm install @techwithhuz/mcpg           # library
```

## CLI

```bash
mcpg scan https://github.com/anthropics/skills
mcpg scan owner/repo --folder skills
mcpg scan . --json --output mcpg-report.json
GITHUB_TOKEN=... mcpg scan org/private-repo
mcpg scan . --min-score 80              # exit 1 if the score is below 80
```

Run `mcpg --help` for all flags. Exit codes: `0` ok, `1` score below `--min-score`, `2` error.

### GitHub Actions

```yaml
- uses: actions/setup-node@v4
  with:
    node-version: 20
    registry-url: https://npm.pkg.github.com
    scope: "@techwithhuz"
- run: npx @techwithhuz/mcpg scan . --min-score 80
  env:
    NODE_AUTH_TOKEN: ${{ secrets.GITHUB_TOKEN }}
```

## Library

```js
const { scan, scanDirectory, formatText } = require('@techwithhuz/mcpg');

const result = await scan('https://github.com/org/repo', {
  folder: 'skills',                 // optional sub-folder
  token: process.env.GITHUB_TOKEN,  // optional, for private repos
  category: 'data',                 // optional, turns on scope-creep / category guardrail rules
});

console.log(result.score, result.status);   // e.g. 82 'pass'
for (const t of result.results) {
  console.log(t.kind, t.path, t.score, t.findings.length);
}
console.log(formatText(result));
```

TypeScript types are included. The full list of checks, the scoring model and the files that get scanned are documented in the [mcpg README](https://github.com/techwithhuz/mcp-security-governance/tree/main/sdk#readme).
