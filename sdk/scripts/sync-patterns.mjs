#!/usr/bin/env node
// Regenerates the pattern files bundled with the mcpg packages from the Helm
// chart's skill-patterns ConfigMap, so the standalone scanners use exactly the
// same keyword lists as a deployed MCP Governance install.
//
//   node sdk/scripts/sync-patterns.mjs          # write sdk/go/mcpg/patterns.json + sdk/npm/patterns.json
//   node sdk/scripts/sync-patterns.mjs --check  # exit 1 if the bundled files are stale (used in CI)

import { readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');
const SOURCE = 'charts/mcp-governance/templates/skill-patterns-configmap.yaml';
const TARGETS = ['sdk/go/mcpg/patterns.json', 'sdk/npm/patterns.json'];

/** Minimal parser for the ConfigMap's `data:` block of `key: |` literal scalars. */
function parseConfigMapData(yaml) {
  const lines = yaml.split(/\r?\n/);
  const start = lines.findIndex(l => /^data:\s*$/.test(l));
  if (start < 0) throw new Error(`no "data:" block found in ${SOURCE}`);

  const out = {};
  let key = null;
  for (const line of lines.slice(start + 1)) {
    const keyMatch = line.match(/^ {2}([A-Za-z0-9._-]+):\s*\|\s*$/);
    if (keyMatch) {
      key = keyMatch[1];
      out[key] = [];
      continue;
    }
    if (/^\S/.test(line)) break; // end of data block
    if (!key || !line.startsWith('    ')) continue; // comment/blank between keys
    const value = line.trim();
    if (value && !value.startsWith('#')) out[key].push(value);
  }
  return out;
}

const patterns = parseConfigMapData(readFileSync(path.join(repoRoot, SOURCE), 'utf8'));
const body = JSON.stringify({ source: SOURCE, patterns }, null, 2) + '\n';

let stale = false;
for (const rel of TARGETS) {
  const abs = path.join(repoRoot, rel);
  if (process.argv.includes('--check')) {
    let current = '';
    try { current = readFileSync(abs, 'utf8'); } catch { /* missing counts as stale */ }
    if (current !== body) {
      console.error(`${rel} is out of date with ${SOURCE}; run: node sdk/scripts/sync-patterns.mjs`);
      stale = true;
    }
  } else {
    writeFileSync(abs, body);
    console.log(`wrote ${rel} (${Object.keys(patterns).length} pattern groups)`);
  }
}
process.exit(stale ? 1 : 0);
