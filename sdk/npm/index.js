'use strict';
/**
 * mcpg - scan a repository's agent skills (SKILL.md), agent instruction files
 * and MCP server configs, and score them with MCP Governance's checks.
 *
 *   const { scan } = require('@techwithhuz/mcpg');
 *   const result = await scan('https://github.com/org/repo');
 *   console.log(result.score, result.status);
 */
const { scan, scanDirectory, classify, VERSION } = require('./lib/scan');
const { defaultPatterns, loadPatternsDir, createPatternSet } = require('./lib/patterns');
const { checks, statusForScore } = require('./lib/checks');
const { formatText } = require('./lib/format');
const { resolveRemote } = require('./lib/git');

module.exports = {
  scan,
  scanDirectory,
  classify,
  checks,
  statusForScore,
  defaultPatterns,
  loadPatternsDir,
  createPatternSet,
  formatText,
  resolveRemote,
  VERSION,
};
