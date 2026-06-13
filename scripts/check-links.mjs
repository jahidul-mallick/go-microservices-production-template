// Quick relative-markdown-link checker. Usage: node scripts/check-links.mjs
import { readFileSync, statSync } from 'node:fs';
import { dirname, resolve, join } from 'node:path';
import { execSync } from 'node:child_process';

const files = execSync('git ls-files "*.md" 2>/dev/null || true', { encoding: 'utf8' })
  .split('\n').filter(Boolean);

// Fallback when not a git repo: walk the tree.
let mdFiles = files;
if (mdFiles.length === 0) {
  const out = execSync('find . -name "*.md" -not -path "./.git/*" -not -path "./node_modules/*"', { encoding: 'utf8' });
  mdFiles = out.split('\n').filter(Boolean);
}

const linkRe = /\]\(([^)]+)\)/g;
let broken = 0, checked = 0;
for (const f of mdFiles) {
  const dir = dirname(f);
  const text = readFileSync(f, 'utf8');
  let m;
  while ((m = linkRe.exec(text)) !== null) {
    let link = m[1].trim();
    if (/^(https?:|mailto:|#)/.test(link)) continue;
    const target = link.split('#')[0];
    if (!target) continue;
    const resolved = target.startsWith('/') ? join('.', target) : resolve(dir, target);
    checked++;
    try { statSync(resolved); }
    catch { console.log(`BROKEN: ${f} -> ${link}`); broken++; }
  }
}
console.log(`\nchecked ${checked} relative links, ${broken} broken`);
process.exit(broken > 0 ? 1 : 0);
