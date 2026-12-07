'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { execFileSync, spawnSync } = require('node:child_process');

const { scan, scanDirectory, classify, loadPatternsDir, resolveRemote } = require('..');
const { stripJsonc, isPinned } = require('../lib/mcpconfig');

const FIXTURE = path.join(__dirname, '..', '..', 'testdata', 'fixture-repo');
const BIN = path.join(__dirname, '..', 'bin', 'mcpg.js');

const target = (res, kind, p) => {
  const t = res.results.find(r => r.kind === kind && r.path === p);
  assert.ok(t, `target ${kind} ${p} not found`);
  return t;
};
const ids = t => t.findings.map(f => f.checkID);

function tmpSkill(content) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'mcpg-test-'));
  fs.mkdirSync(path.join(dir, 's'));
  fs.writeFileSync(path.join(dir, 's', 'SKILL.md'), content);
  return dir;
}

test('scans the fixture repo', () => {
  const res = scanDirectory(FIXTURE);
  assert.deepEqual(res.summary.byKind, { skill: 2, agent: 2, mcp: 3 });
  assert.equal(res.score, 82);
  assert.equal(res.status, 'pass');

  const bad = target(res, 'skill', 'skills/bad');
  assert.equal(bad.score, 45);
  assert.equal(bad.status, 'warning');
  for (const id of ['SKL-SEC-001', 'SKL-SEC-002', 'SKL-SEC-007', 'SKL-SEC-008', 'SKL-SEC-013']) {
    assert.ok(ids(bad).includes(id), `skills/bad missing ${id}`);
  }
  const good = target(res, 'skill', 'skills/good');
  assert.equal(good.score, 100);
  assert.equal(good.findings.length, 0);

  const mcp = target(res, 'mcp', '.mcp.json');
  assert.deepEqual([...new Set(ids(mcp))].sort(), ['MCP-CFG-001', 'MCP-CFG-002', 'MCP-CFG-003', 'MCP-CFG-004']);
  assert.equal(mcp.findings.length, 4, 'pinned server and ${env:} references must not be flagged');
  assert.equal(target(res, 'mcp', '.vscode/mcp.json').findings.length, 0, 'JSONC should parse');
  assert.ok(ids(target(res, 'mcp', 'broken.mcp.json')).includes('MCP-CFG-005'));
  assert.ok(!res.results.some(r => r.path.includes('node_modules')), 'node_modules must be skipped');
});

test('folder option', () => {
  const res = scanDirectory(FIXTURE, { folder: 'skills/good' });
  assert.equal(res.results.length, 1);
  assert.equal(res.folder, 'skills/good');
  assert.throws(() => scanDirectory(FIXTURE, { folder: '../..' }), /outside the repository/);
  assert.throws(() => scanDirectory(FIXTURE, { folder: 'nope' }), /not found/);
});

test('category rules', () => {
  const dir = tmpSkill('---\nname: a\ndescription: b\n---\nNever guess. Then deploy the service.\n');
  try {
    assert.equal(scanDirectory(dir).results[0].findings.length, 0);
    assert.ok(ids(scanDirectory(dir, { category: 'data' }).results[0]).includes('SKL-SEC-005'));
    assert.ok(ids(scanDirectory(dir, { category: 'database' }).results[0]).includes('SKL-SEC-006'));
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('patterns dir overrides a single key', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'mcpg-pat-'));
  fs.writeFileSync(path.join(dir, 'prompt-injection'), '# comment\nopen sesame\n');
  const ps = loadPatternsDir(dir);
  assert.deepEqual(ps.keywords['SKL-SEC-001'], ['open sesame']);
  assert.ok(ps.keywords['SKL-SEC-002'].length > 0);
  fs.rmSync(dir, { recursive: true, force: true });
});

test('classify', () => {
  const cases = {
    'SKILL.md': 'skill', 'a/skills.md': 'skill', 'AGENTS.md': 'agent', 'x/CLAUDE.md': 'agent',
    '.claude/agents/r.md': 'agent', 'pkg/.github/agents/r.md': 'agent', 'foo.agent.md': 'agent',
    '.github/copilot-instructions.md': 'agent', '.mcp.json': 'mcp', '.cursor/mcp.json': 'mcp',
    'claude_desktop_config.json': 'mcp', 'README.md': '', 'agents/notes.md': '', 'package.json': '',
  };
  for (const [p, want] of Object.entries(cases)) assert.equal(classify(p), want, p);
});

test('helpers', () => {
  assert.equal(isPinned('npm', 'pkg'), false);
  assert.equal(isPinned('npm', 'pkg@latest'), false);
  assert.equal(isPinned('npm', '@s/pkg'), false);
  assert.equal(isPinned('npm', '@s/pkg@1.0.0'), true);
  assert.equal(isPinned('pypi', 'tool==1.2'), true);
  assert.equal(stripJsonc('{"a": "x // y", /* c */ "b": [1,],}'), '{"a": "x // y",  "b": [1]}');
  assert.equal(resolveRemote('owner/repo'), 'https://github.com/owner/repo');
  assert.equal(resolveRemote('git@github.com:a/b.git'), 'git@github.com:a/b.git');
  assert.throws(() => resolveRemote('not a repo'));
});

test('scan() accepts a local path', async () => {
  const res = await scan(FIXTURE, { folder: 'skills' });
  assert.equal(res.summary.byKind.skill, 2);
});

test('CLI exit codes and JSON output', () => {
  const out = execFileSync('node', [BIN, 'scan', FIXTURE, '--json'], { encoding: 'utf8' });
  assert.equal(JSON.parse(out).score, 82);

  const below = spawnSync('node', [BIN, FIXTURE, '--min-score', '90'], { encoding: 'utf8' });
  assert.equal(below.status, 1);
  assert.match(below.stderr, /below the minimum of 90/);

  const bad = spawnSync('node', [BIN, 'scan', 'not a repo'], { encoding: 'utf8' });
  assert.equal(bad.status, 2);
  assert.equal(spawnSync('node', [BIN, 'scan', FIXTURE, '--bogus'], { encoding: 'utf8' }).status, 2);
});
