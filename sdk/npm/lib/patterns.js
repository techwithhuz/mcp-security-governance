'use strict';
const fs = require('node:fs');
const path = require('node:path');

// patterns.json is generated from the Helm chart's skill-patterns ConfigMap by
// sdk/scripts/sync-patterns.mjs. Do not edit it by hand.
const BUNDLED = require('../patterns.json').patterns;

const PATTERN_KEYS = {
  'prompt-injection': 'SKL-SEC-001',
  'privilege-escalation': 'SKL-SEC-002',
  'data-exfiltration': 'SKL-SEC-003',
  'credential-harvesting': 'SKL-SEC-004',
  'suspicious-download-urls': 'SKL-SEC-007',
  'hardcoded-secrets': 'SKL-SEC-008',
  'financial-execution': 'SKL-SEC-009',
  'untrusted-content': 'SKL-SEC-010',
  'external-runtime-dependency': 'SKL-SEC-011',
  'system-service-modification': 'SKL-SEC-012',
};

const ALL_KEYS = [
  'prompt-injection', 'privilege-escalation', 'data-exfiltration', 'credential-harvesting',
  'scope-creep', 'safety-guardrails', 'suspicious-download-urls', 'hardcoded-secrets',
  'financial-execution', 'untrusted-content', 'external-runtime-dependency',
  'system-service-modification', 'required-frontmatter-fields',
];

function parseLines(content) {
  return content.split('\n').map(l => l.trim()).filter(l => l && !l.startsWith('#'));
}

/** Parse "category: item1, item2" lines into { category: [items] }. */
function parseCategoryRules(lines) {
  const rules = {};
  for (const line of parseLines((lines || []).join('\n'))) {
    const i = line.indexOf(':');
    if (i < 0) continue;
    const cat = line.slice(0, i).trim().toLowerCase();
    for (const item of line.slice(i + 1).split(',')) {
      const t = item.trim();
      if (t) (rules[cat] = rules[cat] || []).push(t);
    }
  }
  return rules;
}

/** Build a pattern set from raw ConfigMap-style lines per key. */
function createPatternSet(raw) {
  const keywords = {};
  for (const [key, id] of Object.entries(PATTERN_KEYS)) {
    keywords[id] = parseLines((raw[key] || []).join('\n'));
  }
  let fields = parseLines((raw['required-frontmatter-fields'] || []).join('\n'));
  if (fields.length === 0) fields = ['name', 'description'];
  return {
    keywords,
    scopeCreep: parseCategoryRules(raw['scope-creep']),
    safetyGuardrails: parseCategoryRules(raw['safety-guardrails']),
    requiredFrontmatterFields: fields,
  };
}

/** The pattern set bundled with the package (matches the Helm chart defaults). */
function defaultPatterns() {
  return createPatternSet(BUNDLED);
}

/**
 * Load a ConfigMap-style directory (one file per key). Keys without a file
 * keep the bundled defaults, so a single list can be overridden on its own.
 */
function loadPatternsDir(dir) {
  let stat;
  try {
    stat = fs.statSync(dir);
  } catch (e) {
    throw new Error(`patterns directory: ${e.message}`);
  }
  if (!stat.isDirectory()) throw new Error(`patterns directory: ${dir} is not a directory`);
  const raw = { ...BUNDLED };
  for (const key of ALL_KEYS) {
    try {
      raw[key] = parseLines(fs.readFileSync(path.join(dir, key), 'utf8'));
    } catch { /* missing key: keep default */ }
  }
  return createPatternSet(raw);
}

module.exports = { defaultPatterns, loadPatternsDir, createPatternSet };
