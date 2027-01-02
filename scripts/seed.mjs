// Writes internal/release/seed.json: GitHub's answers about every entry of the
// catalogue, built into the installer for when GitHub does not answer. Needs gh.
//
//   node scripts/seed.mjs
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
const items = JSON.parse(readFileSync('internal/catalog/catalog.json', 'utf8'));
const repos = new Set(['mycrew-online/installer', ...items.filter((i) => i.source === 'github').map((i) => i.repo)]);
const ask = (path) => { try { return JSON.parse(execFileSync('gh', ['api', path], { encoding: 'utf8', maxBuffer: 1 << 28, stdio: ['ignore', 'pipe', 'pipe'] })); } catch (e) { if (String(e.stderr).includes('404')) return null; throw e; } };
const slim = (r) => ({ tag_name: r.tag_name, prerelease: r.prerelease, assets: r.assets.map((a) => ({ name: a.name, browser_download_url: a.browser_download_url, digest: a.digest, size: a.size })) });
const at = new Date().toISOString(), out = {};
for (const repo of [...repos].sort()) {
  const latest = ask(`repos/${repo}/releases/latest`), all = ask(`repos/${repo}/releases?per_page=50`) || [];
  if (latest) out[`https://api.github.com/repos/${repo}/releases/latest`] = { at, body: slim(latest) };
  // The newest few are enough to start from.
  out[`https://api.github.com/repos/${repo}/releases?per_page=50`] = { at, body: all.filter((r) => !r.draft && r.assets.length).slice(0, 10).map(slim) };
}
writeFileSync('internal/release/seed.json', JSON.stringify(out, null, 1) + '\n');
console.log(Object.keys(out).length, 'answers about', repos.size, 'repositories');
