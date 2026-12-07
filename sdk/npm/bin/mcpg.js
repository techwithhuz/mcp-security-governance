#!/usr/bin/env node
'use strict';
const fs = require('node:fs');
const { scan, formatText, VERSION } = require('..');

const USAGE = `mcpg - MCP Governance scanner for agent skills, agent files and MCP configs

Usage:
  mcpg scan <path | git-url | owner/repo> [flags]
  mcpg version

Flags:
  -f, --folder <dir>      Only scan this sub-folder of the repository
  -t, --token <token>     Token for private repos (default: $MCPG_TOKEN, $GITHUB_TOKEN or $GH_TOKEN)
  -c, --category <name>   Skill category for scope-creep/guardrail rules (e.g. data, infra, database)
  -p, --patterns <dir>    ConfigMap-style directory overriding the bundled keyword lists
      --format <fmt>      Output format: text (default) or json
      --json              Same as --format json
  -o, --output <file>     Write the report to a file instead of stdout
      --min-score <n>     Exit with code 1 when the overall score is below n (for CI)
      --no-color          Disable colored output
  -h, --help              Show this help

Exit codes: 0 ok, 1 score below --min-score, 2 usage or scan error.
`;

class UsageError extends Error {}

function parseArgs(argv) {
  const a = {
    format: 'text',
    token: process.env.MCPG_TOKEN || process.env.GITHUB_TOKEN || process.env.GH_TOKEN || '',
  };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    const eq = arg.indexOf('=');
    const name = eq >= 0 ? arg.slice(0, eq) : arg;
    const next = () => {
      if (eq >= 0) return arg.slice(eq + 1);
      if (i + 1 >= argv.length) throw new UsageError(`flag ${name} needs a value`);
      return argv[++i];
    };
    switch (name) {
      case '-h': case '--help': a.help = true; break;
      case '-f': case '--folder': a.folder = next(); break;
      case '-t': case '--token': a.token = next(); break;
      case '-c': case '--category': a.category = next(); break;
      case '-p': case '--patterns': a.patterns = next(); break;
      case '-o': case '--output': a.output = next(); break;
      case '--format': a.format = next(); break;
      case '--json': a.format = 'json'; break;
      case '--no-color': a.noColor = true; break;
      case '--min-score': {
        const v = next();
        if (!/^-?\d+$/.test(v)) throw new UsageError(`--min-score must be a number, got "${v}"`);
        a.minScore = Number(v);
        break;
      }
      default:
        if (arg.startsWith('-')) throw new UsageError(`unknown flag ${arg}`);
        if (a.target) throw new UsageError(`only one target can be scanned at a time (got "${a.target}" and "${arg}")`);
        a.target = arg;
    }
  }
  if (a.help) return a;
  if (!a.target) throw new UsageError('missing target: a local path, git URL, or owner/repo');
  if (a.format !== 'text' && a.format !== 'json') throw new UsageError('--format must be text or json');
  return a;
}

async function main(argv) {
  if (argv.length === 0 || ['-h', '--help', 'help'].includes(argv[0])) {
    process.stdout.write(USAGE);
    return 0;
  }
  if (['version', '-v', '--version'].includes(argv[0])) {
    process.stdout.write(`${VERSION}\n`);
    return 0;
  }
  if (argv[0] === 'scan') argv = argv.slice(1);

  let a;
  try {
    a = parseArgs(argv);
  } catch (e) {
    process.stderr.write(`mcpg: ${e.message}\n\n${USAGE}`);
    return 2;
  }
  if (a.help) {
    process.stdout.write(USAGE);
    return 0;
  }

  let res;
  try {
    res = await scan(a.target, { folder: a.folder, token: a.token, category: a.category, patternsDir: a.patterns });
  } catch (e) {
    process.stderr.write(`mcpg: ${e.message}\n`);
    return 2;
  }

  const color = !a.noColor && !process.env.NO_COLOR && !a.output && process.stdout.isTTY;
  const report = a.format === 'json' ? `${JSON.stringify(res, null, 2)}\n` : formatText(res, { color });
  if (a.output) {
    try {
      fs.writeFileSync(a.output, report);
    } catch (e) {
      process.stderr.write(`mcpg: ${e.message}\n`);
      return 2;
    }
  } else {
    process.stdout.write(report);
  }

  if (a.minScore !== undefined && res.score < a.minScore) {
    process.stderr.write(`mcpg: score ${res.score} is below the minimum of ${a.minScore}\n`);
    return 1;
  }
  return 0;
}

main(process.argv.slice(2)).then(code => { process.exitCode = code; });
