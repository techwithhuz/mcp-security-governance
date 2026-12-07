'use strict';
// MCP client config checks (Claude Desktop, Claude Code .mcp.json, Cursor,
// VS Code). Keep in sync with sdk/go/mcpg/mcpconfig.go.
const path = require('node:path');

const SECRET_KEY_RE = /(token|secret|password|passwd|api[_-]?key|apikey|auth|credential|private[_-]?key|access[_-]?key)/i;
const PLACEHOLDER_RE = /(your[_-]|xxx|changeme|placeholder|replace[_-]?me|^<.*>$)/i;
const HOST_FLAGS = [' --privileged ', 'docker.sock', '--network=host', '--net=host', ' --network host ', ' --net host ', '--pid=host', ' --pid host '];

const isObject = v => v !== null && typeof v === 'object' && !Array.isArray(v);
const byString = (a, b) => (a < b ? -1 : a > b ? 1 : 0);
const sortedKeys = obj => Object.keys(obj || {}).sort(byString);

/** Remove // and block comments and trailing commas, leaving strings untouched. */
function stripJsonc(src) {
  let out = '';
  let inStr = false;
  let esc = false;
  for (let i = 0; i < src.length; i++) {
    const c = src[i];
    if (inStr) {
      out += c;
      if (esc) esc = false;
      else if (c === '\\') esc = true;
      else if (c === '"') inStr = false;
      continue;
    }
    if (c === '"') {
      inStr = true;
      out += c;
    } else if (c === '/' && src[i + 1] === '/') {
      while (i < src.length && src[i] !== '\n') i++;
      if (i < src.length) out += '\n';
    } else if (c === '/' && src[i + 1] === '*') {
      i += 2;
      while (i + 1 < src.length && !(src[i] === '*' && src[i + 1] === '/')) {
        if (src[i] === '\n') out += '\n';
        i++;
      }
      i++;
    } else if (c === ',') {
      let j = i + 1;
      while (j < src.length && ' \t\r\n'.includes(src[j])) j++;
      if (j < src.length && (src[j] === '}' || src[j] === ']')) continue;
      out += c;
    } else {
      out += c;
    }
  }
  return out;
}

function mcpServers(root) {
  if (!isObject(root)) return [];
  const sections = [];
  if (isObject(root.mcpServers)) sections.push(root.mcpServers);
  if (isObject(root.servers)) sections.push(root.servers);
  if (isObject(root.mcp) && isObject(root.mcp.servers)) sections.push(root.mcp.servers);
  const out = [];
  for (const sec of sections) {
    for (const name of sortedKeys(sec)) if (isObject(sec[name])) out.push({ name, cfg: sec[name] });
  }
  return out;
}

function looksLiteral(v) {
  v = v.trim();
  return v !== '' && !v.includes('${') && !v.startsWith('$') && !v.startsWith('{{') && !PLACEHOLDER_RE.test(v);
}

function insecureHost(u) {
  const lower = (typeof u === 'string' ? u : '').trim().toLowerCase();
  if (!lower.startsWith('http://')) return null;
  let host = lower.slice('http://'.length);
  const cut = host.search(/[/?#]/);
  if (cut >= 0) host = host.slice(0, cut);
  const at = host.lastIndexOf('@');
  if (at >= 0) host = host.slice(at + 1);
  if (['localhost', '127.', '[::1]', '0.0.0.0', 'host.docker.internal'].some(l => host.startsWith(l))) return null;
  return host;
}

function runnerPackage(base, args) {
  const firstPositional = a => {
    for (let i = 0; i < a.length; i++) {
      if (a[i] === '--from' && i + 1 < a.length) return a[i + 1];
      if (!a[i].startsWith('-')) return a[i];
    }
    return '';
  };
  let pkg = '';
  let runner = '';
  if (['npx', 'bunx', 'pnpx'].includes(base)) [pkg, runner] = [firstPositional(args), 'npm'];
  else if ((base === 'pnpm' || base === 'yarn') && args[0] === 'dlx') [pkg, runner] = [firstPositional(args.slice(1)), 'npm'];
  else if (base === 'uvx') [pkg, runner] = [firstPositional(args), 'pypi'];
  if (!pkg || pkg.startsWith('.') || pkg.startsWith('/') || pkg.includes('://') || pkg.startsWith('git+')) return null;
  return { pkg, runner };
}

function isPinned(runner, pkg) {
  if (runner === 'pypi' && pkg.includes('==')) return true;
  const at = pkg.lastIndexOf('@');
  if (at <= 0) return false;
  const v = pkg.slice(at + 1).toLowerCase();
  return v !== '' && v !== 'latest' && v !== 'next';
}

/**
 * MCP-CFG-001..005 for one config file.
 * @param {string} rel
 * @param {string} content
 * @param {(id: string, fields: object) => object} finding  finding factory from scan.js
 */
function scanMcpConfig(rel, content, finding) {
  const lineOf = needle => {
    const idx = needle ? content.indexOf(needle) : -1;
    return idx >= 0 ? content.slice(0, idx).split('\n').length : 0;
  };
  const mk = (id, title, matchedPattern, needle) => finding(id, { title, filePath: rel, line: lineOf(needle), matchedPattern });

  let root;
  try {
    root = JSON.parse(stripJsonc(content));
  } catch {
    return [mk('MCP-CFG-005', `MCP config ${rel} is not valid JSON`, '', '')];
  }

  const findings = [];
  for (const { name, cfg } of mcpServers(root)) {
    const quoted = `"${name}"`;

    for (const field of ['env', 'headers']) {
      const m = isObject(cfg[field]) ? cfg[field] : {};
      for (const k of sortedKeys(m)) {
        if (typeof m[k] === 'string' && SECRET_KEY_RE.test(k) && looksLiteral(m[k])) {
          findings.push(mk('MCP-CFG-001', `Server "${name}" sets ${field}.${k} to a literal value`, k, `"${k}"`));
        }
      }
    }

    for (const key of ['url', 'serverUrl']) {
      const host = insecureHost(cfg[key]);
      if (host !== null) findings.push(mk('MCP-CFG-002', `Server "${name}" connects over plain HTTP (${host})`, 'http://', quoted));
    }

    const cmd = typeof cfg.command === 'string' ? cfg.command : '';
    const args = Array.isArray(cfg.args) ? cfg.args.filter(a => typeof a === 'string') : [];
    let base = path.posix.basename(cmd.split('\\').join('/')).toLowerCase();
    base = base.replace(/\.exe$/, '').replace(/\.cmd$/, '');

    const run = runnerPackage(base, args);
    if (run && !isPinned(run.runner, run.pkg)) {
      findings.push(mk('MCP-CFG-003', `Server "${name}" runs unpinned package "${run.pkg}" via ${base}`, run.pkg, quoted));
    }

    if (base === 'docker' || base === 'podman') {
      const joined = ` ${args.join(' ')} `;
      const flag = HOST_FLAGS.find(f => joined.includes(f));
      if (flag) {
        findings.push(mk('MCP-CFG-004', `Server "${name}" runs a container with host-level access (${flag.trim()})`, flag.trim(), quoted));
      }
    }
  }
  return findings;
}

module.exports = { scanMcpConfig, stripJsonc, isPinned };
