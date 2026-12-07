'use strict';
const { execFile } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const SHORTHAND_RE = /^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/;

/** Turn a git URL or GitHub "owner/repo" shorthand into a clone URL. */
function resolveRemote(target) {
  const t = String(target).trim();
  if (['https://', 'http://', 'ssh://', 'git@'].some(p => t.startsWith(p))) return t;
  if (SHORTHAND_RE.test(t)) return `https://github.com/${t.replace(/\.git$/, '')}`;
  throw new Error(`"${target}" is not a local directory or a repository URL`);
}

/** Remove credentials embedded in a URL. */
function redactUrl(raw) {
  try {
    const u = new URL(raw);
    if (!u.username && !u.password) return raw;
    u.username = '';
    u.password = '';
    return u.toString();
  } catch {
    return raw;
  }
}

/**
 * Shallow-clone remote into a temp directory. The token, if any, is sent as an
 * HTTP header for this command only: never in the URL, git config or errors.
 */
function cloneRepo(remote, token) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'mcpg-scan-'));
  const cleanup = () => fs.rmSync(dir, { recursive: true, force: true });

  const args = [];
  if (token && remote.toLowerCase().startsWith('https://')) {
    const basic = Buffer.from(`x-access-token:${token}`).toString('base64');
    args.push('-c', `http.extraHeader=Authorization: Basic ${basic}`);
  }
  args.push('clone', '--depth', '1', '--quiet', '--', remote, dir);

  const env = { ...process.env, GIT_TERMINAL_PROMPT: '0', GIT_ASKPASS: 'echo', GCM_INTERACTIVE: 'never' };
  return new Promise((resolve, reject) => {
    execFile('git', args, { env, timeout: 5 * 60 * 1000, maxBuffer: 10 * 1024 * 1024 }, (err, stdout, stderr) => {
      if (!err) return resolve({ dir, cleanup });
      cleanup();
      if (err.code === 'ENOENT') {
        return reject(new Error('git is required to scan a remote repository; install git or pass a local path'));
      }
      let msg = `${stderr || ''}${stdout || ''}` || err.message;
      if (token) msg = msg.split(token).join('***');
      const lower = msg.toLowerCase();
      const shown = redactUrl(remote);
      if (err.killed) return reject(new Error(`clone of ${shown} timed out`));
      if (lower.includes('authentication failed') || lower.includes('could not read username')) {
        return reject(new Error(`authentication failed for ${shown}: pass a token with --token or GITHUB_TOKEN for private repositories`));
      }
      if (lower.includes('not found') || lower.includes('does not exist')) {
        return reject(new Error(`repository ${shown} not found (private repositories need a token)`));
      }
      reject(new Error(`clone of ${shown} failed: ${msg.trim().slice(0, 300)}`));
    });
  });
}

module.exports = { resolveRemote, redactUrl, cloneRepo };
