#!/usr/bin/env node
const { spawnSync } = require('node:child_process');
const { existsSync } = require('node:fs');
const path = require('node:path');

const binary = path.join(__dirname, 'bin', process.platform === 'win32' ? 'sa2.exe' : 'sa2');
if (!existsSync(binary)) {
  console.error('sa2 binary is missing; reinstall @mentorx/sa2-cli with install scripts enabled.');
  process.exit(1);
}
const result = spawnSync(binary, process.argv.slice(2), { stdio: 'inherit' });
if (result.error) {
  console.error(result.error.message);
  process.exit(1);
}
if (result.signal) {
  process.kill(process.pid, result.signal);
} else {
  process.exit(result.status ?? 1);
}
