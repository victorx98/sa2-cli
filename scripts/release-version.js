#!/usr/bin/env node
const fs = require('node:fs');
const { execFileSync } = require('node:child_process');

const tags = execFileSync('git', ['tag', '--list', 'v*'], { encoding: 'utf8' }).split('\n');
const versions = tags.map(tag => /^v(\d+)\.(\d+)\.(\d+)$/.exec(tag)).filter(Boolean);
versions.sort((a, b) => Number(b[1]) - Number(a[1]) || Number(b[2]) - Number(a[2]) || Number(b[3]) - Number(a[3]));
const current = /^([0-9]+)\.([0-9]+)\.([0-9]+)$/.exec(require('../package.json').version);
if (!current) throw new Error('package.json must contain a stable semantic version');
const latest = versions[0] || current;
const newer = [1, 2, 3].find(i => Number(current[i]) !== Number(latest[i]));
const baseVersion = newer && Number(current[newer]) > Number(latest[newer]) ? current : latest;
const base = [1, 2, 3].map(i => Number(baseVersion[i]));
const version = `${base[0]}.${base[1]}.${base[2] + 1}`;
const packageText = fs.readFileSync('package.json', 'utf8');
fs.writeFileSync('package.json', packageText.replace(/("version"\s*:\s*")[^"]+("\s*,)/, `$1${version}$2`));
const installer = fs.readFileSync('install.sh', 'utf8').replace(/version=\$\{SA2_VERSION:-v[^}]+\}/, `version=\${SA2_VERSION:-v${version}}`);
fs.writeFileSync('install.sh', installer);
process.stdout.write(`v${version}\n`);
