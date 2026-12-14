#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');

const source = path.join(__dirname, '..', 'skills');

function packagedSkills() {
  return fs.readdirSync(source, { withFileTypes: true })
    .filter((entry) => entry.isDirectory() && fs.existsSync(path.join(source, entry.name, 'SKILL.md')))
    .map((entry) => entry.name);
}

function installMissing(target) {
  const destination = path.resolve(target);
  const names = packagedSkills();
  const missing = names.filter((name) => !fs.existsSync(path.join(destination, name)));
  if (missing.length) fs.mkdirSync(destination, { recursive: true });
  for (const name of missing) {
    fs.cpSync(path.join(source, name), path.join(destination, name), { recursive: true, force: false });
  }
  console.log(`Installed ${missing.length} SA2 skills to ${destination}; kept ${names.length - missing.length} existing skills`);
  return { installed: missing.length, kept: names.length - missing.length };
}

function main(args) {
  if (args[0] !== 'install' || !args.includes('--target')) {
    console.error('Usage: sa2-skills install --target <agent-skills-directory> [--force]');
    return 2;
  }
  const index = args.indexOf('--target');
  const target = args[index + 1];
  if (!target || target.startsWith('--')) {
    console.error('--target requires a directory');
    return 2;
  }
  const skillDirs = packagedSkills();
  const destination = path.resolve(target);
  const existing = skillDirs.filter((name) => fs.existsSync(path.join(destination, name)));
  if (existing.length && !args.includes('--force')) {
    console.error(`Existing skills: ${existing.join(', ')}. Use --force to replace them.`);
    return 1;
  }
  fs.mkdirSync(destination, { recursive: true });
  for (const name of skillDirs) {
    fs.cpSync(path.join(source, name), path.join(destination, name), {
      recursive: true,
      force: args.includes('--force'),
    });
  }
  console.log(`Installed ${skillDirs.length} SA2 skills to ${destination}`);
  return 0;
}

if (require.main === module) process.exitCode = main(process.argv.slice(2));
module.exports = { main, installMissing };
