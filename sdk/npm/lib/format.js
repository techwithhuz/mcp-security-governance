'use strict';
// Human-readable report. Same layout as sdk/go/cmd/mcpg/format.go.

const STATUS_COLOR = { pass: '32', warning: '33', fail: '31' };
const SEV_COLOR = { Critical: '31;1', High: '31', Medium: '33', Low: '36' };
const KIND_LABEL = { skill: 'SKILL', agent: 'AGENT', mcp: 'MCP  ' };

/**
 * @param {import('../index').ScanResult} res
 * @param {{ color?: boolean }} [opts]
 */
function formatText(res, opts = {}) {
  const paint = (code, s) => (opts.color ? `\x1b[${code}m${s}\x1b[0m` : s);
  const sc = STATUS_COLOR[res.status];
  const s = res.summary;
  let out = `${paint('1', 'mcpg')} v${res.version} - MCP security governance scan\n`;
  out += `Target: ${res.target}${res.folder ? ` (folder: ${res.folder})` : ''}\n\n`;
  out += `Score: ${paint(`1;${sc}`, `${res.score}/100`)}  ${paint(sc, res.status.toUpperCase())}\n`;
  out += `Scanned ${s.targets} target(s): ${s.byKind.skill} skill folder(s), ${s.byKind.agent} agent file(s), ${s.byKind.mcp} MCP config(s) - ${s.filesScanned} file(s)\n`;
  out += `Findings: ${s.findings} (Critical ${s.bySeverity.Critical}, High ${s.bySeverity.High}, Medium ${s.bySeverity.Medium}, Low ${s.bySeverity.Low})\n`;

  if (s.targets === 0) {
    return out + '\nNo SKILL.md, agent instruction files or MCP configs were found to scan.\n';
  }

  for (const t of res.results) {
    const tc = STATUS_COLOR[t.status];
    out += `\n${paint('1', KIND_LABEL[t.kind])} ${t.path}  ${paint(`1;${tc}`, String(t.score))} ${paint(tc, t.status.toUpperCase())}\n`;
    if (t.findings.length === 0) {
      out += `  ${paint('32', '✓ all checks passed')}\n`;
      continue;
    }
    for (const f of t.findings) {
      const loc = f.line ? `${f.filePath}:${f.line}` : f.filePath;
      out += `  ${paint(SEV_COLOR[f.severity], f.severity.padEnd(8))} ${f.checkID} ${f.title}  ${paint('2', loc)}\n`;
    }
  }
  return out;
}

module.exports = { formatText };
