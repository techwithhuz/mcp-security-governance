'use strict';
// Repository scanner. Behaviour must match sdk/go/mcpg/scan.go: CI compares
// the JSON output of both implementations on the shared fixtures.
const fs = require('node:fs');
const path = require('node:path');
const {
  KIND, CHECK_DEFS, CONTENT_CHECK_IDS, GENERIC_GUARDRAIL_PHRASES, SECRET_REGEXES,
  checks, weight, statusForScore,
} = require('./checks');
const { defaultPatterns, loadPatternsDir } = require('./patterns');
const { scanMcpConfig } = require('./mcpconfig');
const { resolveRemote, cloneRepo, redactUrl } = require('./git');

const VERSION = require('../package.json').version;
const MAX_FILE_SIZE = 1 << 20;
const posix = path.posix;

/** Byte-order string comparison, matching Go's sort.Strings for ASCII paths. */
const byString = (a, b) => (a < b ? -1 : a > b ? 1 : 0);

/** Which kind of governed file a repository-relative path is, or '' if ignored. */
function classify(rel) {
  rel = rel.split(path.sep).join('/');
  const base = posix.basename(rel).toLowerCase();
  const dir = posix.dirname(rel).toLowerCase();

  if (base === 'skill.md' || base === 'skills.md') return KIND.SKILL;
  if (
    ['agents.md', 'claude.md', 'gemini.md', 'copilot-instructions.md'].includes(base) ||
    base.endsWith('.agent.md') || base.endsWith('.chatmode.md') ||
    (base.endsWith('.md') && (dir === '.claude/agents' || dir.endsWith('/.claude/agents') ||
      dir === '.github/agents' || dir.endsWith('/.github/agents')))
  ) return KIND.AGENT;
  if (
    ['.mcp.json', 'mcp.json', 'mcp_config.json', 'mcp-servers.json', 'mcp_servers.json', 'claude_desktop_config.json'].includes(base) ||
    base.endsWith('.mcp.json')
  ) return KIND.MCP;
  return '';
}

/** Walk scanRoot without following symlinks; return governed files relative to root. */
function collectFiles(root, scanRoot) {
  const out = [];
  const walk = dir => {
    let entries;
    try {
      entries = fs.readdirSync(dir, { withFileTypes: true });
    } catch {
      return;
    }
    entries.sort((a, b) => byString(a.name, b.name));
    for (const e of entries) {
      const abs = path.join(dir, e.name);
      if (e.isSymbolicLink()) continue;
      if (e.isDirectory()) {
        if (e.name !== '.git' && e.name !== 'node_modules') walk(abs);
        continue;
      }
      if (!e.isFile()) continue;
      const rel = path.relative(root, abs).split(path.sep).join('/');
      const kind = classify(rel);
      if (!kind) continue;
      try {
        if (fs.statSync(abs).size > MAX_FILE_SIZE) continue;
        out.push({ rel, kind, content: fs.readFileSync(abs, 'utf8') });
      } catch { /* unreadable: skip */ }
    }
  };
  walk(scanRoot);
  return out.sort((a, b) => byString(a.rel, b.rel));
}

function finding(id, fields) {
  const def = CHECK_DEFS[id];
  const f = { checkID: id, severity: def.severity, category: def.category, title: '', remediation: def.remediation, ...fields };
  if (!f.filePath) delete f.filePath;
  if (!f.line) delete f.line;
  if (!f.matchedPattern) delete f.matchedPattern;
  return f;
}

const lineAt = (text, idx) => text.slice(0, idx).split('\n').length;

/** Keyword, secret-regex and guardrail checks on file content. */
function scanText(rel, content, kind, ctx) {
  const lower = content.toLowerCase();
  const findings = [];
  const ids = kind === KIND.MCP ? ['SKL-SEC-007', 'SKL-SEC-008', 'SKL-SEC-011'] : CONTENT_CHECK_IDS;

  for (const id of ids) {
    if (id === 'SKL-SEC-006') continue;
    let keywords;
    if (id === 'SKL-SEC-005') keywords = ctx.category ? ctx.ps.scopeCreep[ctx.category] || [] : [];
    else keywords = ctx.ps.keywords[id] || [];
    const def = CHECK_DEFS[id];
    const seen = new Set();
    for (const kw of keywords) {
      const kwLower = kw.toLowerCase();
      if (seen.has(kwLower)) continue;
      const idx = lower.indexOf(kwLower);
      if (idx >= 0) {
        seen.add(kwLower);
        findings.push(finding(id, {
          title: `${def.name} pattern detected: "${kw}"`,
          filePath: rel,
          line: lineAt(lower, idx),
          matchedPattern: kw,
        }));
      }
    }
  }

  for (const { re, label } of SECRET_REGEXES) {
    const m = re.exec(content);
    if (m) {
      findings.push(finding('SKL-SEC-008', {
        title: `Potential hardcoded secret detected: ${label}`,
        filePath: rel,
        line: lineAt(content, m.index),
        matchedPattern: label,
      }));
    }
  }

  if (kind !== KIND.MCP) {
    const rule = ctx.category ? ctx.ps.safetyGuardrails[ctx.category] : undefined;
    const phrases = rule || GENERIC_GUARDRAIL_PHRASES;
    if (!phrases.some(p => lower.includes(p.toLowerCase()))) {
      findings.push(finding('SKL-SEC-006', {
        title: `No safety guardrail found in ${rel}`,
        remediation: `Add an explicit safety note. Required phrases (at least one): ${phrases.join(', ')}`,
        filePath: rel,
      }));
    }
  }
  return findings;
}

const escapeRe = s => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/** SKL-SEC-013: SKILL.md frontmatter validation. */
function validateFrontmatter(rel, content, ctx) {
  const mk = (title, remediation, matchedPattern) =>
    finding('SKL-SEC-013', { severity: 'Low', title, remediation, filePath: rel, matchedPattern });

  if (!content.trimStart().startsWith('---')) {
    return [mk(`Missing YAML frontmatter in ${rel}`,
      'Add a YAML frontmatter block at the top of SKILL.md with at minimum "name" and "description" fields.')];
  }
  const m = content.match(/^---\r?\n([\s\S]*?)\r?\n---/);
  if (!m) {
    return [mk(`Malformed YAML frontmatter in ${rel}`,
      'Ensure the frontmatter block is properly closed with "---" on its own line.')];
  }
  const out = [];
  for (const field of ctx.ps.requiredFrontmatterFields) {
    if (!new RegExp(`^${escapeRe(field)}\\s*:`, 'mi').test(m[1])) {
      out.push(mk(`Missing "${field}" field in SKILL.md frontmatter: ${rel}`,
        `Add a "${field}:" field to the YAML frontmatter.`, field));
    }
  }
  return out;
}

/** Turn findings into per-check results and a weighted 0–100 score. */
function finish(kind, targetPath, files, findings) {
  const counts = {};
  for (const f of findings) counts[f.checkID] = (counts[f.checkID] || 0) + 1;
  let passedW = 0;
  let totalW = 0;
  const checkResults = checks(kind).map(def => {
    const n = counts[def.id] || 0;
    const w = weight(def);
    totalW += w;
    if (n === 0) passedW += w;
    return { id: def.id, name: def.name, severity: def.severity, passed: n === 0, findingCount: n, remediation: def.remediation };
  });
  const score = totalW > 0 ? Math.round((passedW / totalW) * 100) : 100;
  return { kind, path: targetPath, files, score, status: statusForScore(score), checks: checkResults, findings };
}

function summarize(res) {
  const s = {
    targets: res.results.length,
    filesScanned: 0,
    findings: 0,
    bySeverity: { Critical: 0, High: 0, Medium: 0, Low: 0 },
    byKind: { skill: 0, agent: 0, mcp: 0 },
  };
  let sum = 0;
  for (const t of res.results) {
    sum += t.score;
    s.filesScanned += t.files.length;
    s.findings += t.findings.length;
    s.byKind[t.kind]++;
    for (const f of t.findings) if (f.severity in s.bySeverity) s.bySeverity[f.severity]++;
  }
  res.score = res.results.length ? Math.round(sum / res.results.length) : 100;
  res.status = statusForScore(res.score);
  res.summary = s;
}

function resolvePatterns(opts) {
  if (opts.patterns) return opts.patterns;
  if (opts.patternsDir) return loadPatternsDir(opts.patternsDir);
  return defaultPatterns();
}

/**
 * Scan a directory that is already on disk.
 * @param {string} root
 * @param {import('../index').ScanOptions} [options]
 * @returns {import('../index').ScanResult}
 */
function scanDirectory(root, options = {}) {
  const ps = resolvePatterns(options);

  let folder = (options.folder || '').trim().split('\\').join('/').replace(/^\/+|\/+$/g, '');
  if (folder) {
    folder = posix.normalize(folder);
    if (folder === '..' || folder.startsWith('../')) throw new Error(`folder "${options.folder}" is outside the repository`);
    if (folder === '.') folder = '';
  }
  const scanRoot = path.join(root, folder);
  let isDir = false;
  try { isDir = fs.statSync(scanRoot).isDirectory(); } catch { /* not found */ }
  if (!isDir) throw new Error(folder ? `folder "${folder}" not found in repository` : `${root} is not a directory`);

  const ctx = { ps, category: (options.category || '').trim().toLowerCase() };
  const files = collectFiles(root, scanRoot);

  const skillFolders = new Map();
  const agents = [];
  const mcps = [];
  for (const f of files) {
    if (f.kind === KIND.SKILL) {
      let key = posix.dirname(f.rel);
      if (key === '.') key = '/';
      if (!skillFolders.has(key)) skillFolders.set(key, []);
      skillFolders.get(key).push(f);
    } else if (f.kind === KIND.AGENT) agents.push(f);
    else mcps.push(f);
  }

  const results = [];
  for (const key of [...skillFolders.keys()].sort(byString)) {
    const group = skillFolders.get(key);
    const findings = [];
    for (const f of group) {
      findings.push(...scanText(f.rel, f.content, KIND.SKILL, ctx));
      findings.push(...validateFrontmatter(f.rel, f.content, ctx));
    }
    results.push(finish(KIND.SKILL, key, group.map(f => f.rel), findings));
  }
  for (const f of agents) results.push(finish(KIND.AGENT, f.rel, [f.rel], scanText(f.rel, f.content, KIND.AGENT, ctx)));
  for (const f of mcps) {
    const findings = [
      ...scanText(f.rel, f.content, KIND.MCP, ctx),
      ...scanMcpConfig(f.rel, f.content, finding),
    ];
    results.push(finish(KIND.MCP, f.rel, [f.rel], findings));
  }

  const res = { tool: 'mcpg', version: VERSION, target: root };
  if (folder) res.folder = folder;
  Object.assign(res, { score: 100, status: 'pass', summary: null, results });
  summarize(res);
  return res;
}

/**
 * Scan a local directory, a git URL, or a GitHub "owner/repo" shorthand.
 * @param {string} target
 * @param {import('../index').ScanOptions} [options]
 * @returns {Promise<import('../index').ScanResult>}
 */
async function scan(target, options = {}) {
  let isDir = false;
  try { isDir = fs.statSync(target).isDirectory(); } catch { /* not local */ }
  if (isDir) return scanDirectory(target, options);

  const remote = resolveRemote(target);
  const { dir, cleanup } = await cloneRepo(remote, options.token);
  try {
    const res = scanDirectory(dir, options);
    res.target = redactUrl(remote);
    return res;
  } finally {
    cleanup();
  }
}

module.exports = { scan, scanDirectory, classify, VERSION };
