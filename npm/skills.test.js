const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const test = require('node:test');
const { main, installMissing } = require('./skills');

test('installs packaged skills only on explicit request', () => {
  const target = fs.mkdtempSync(path.join(os.tmpdir(), 'sa2-skills-test-'));
  try {
    assert.equal(main(['install', '--target', target]), 0);
    assert.equal(fs.existsSync(path.join(target, 'sa2-shared', 'SKILL.md')), true);
    assert.equal(main(['install', '--target', target]), 1);
    assert.equal(main(['install', '--target', target, '--force']), 0);
  } finally {
    fs.rmSync(target, { recursive: true, force: true });
  }
});

test('automatic install adds missing skills without changing existing ones', () => {
  const target = fs.mkdtempSync(path.join(os.tmpdir(), 'sa2-skills-auto-test-'));
  try {
    const existing = path.join(target, 'sa2-shared');
    fs.mkdirSync(existing);
    fs.writeFileSync(path.join(existing, 'SKILL.md'), 'user version');
    const result = installMissing(target);
    assert.ok(result.installed > 0);
    assert.equal(result.kept, 1);
    assert.equal(fs.readFileSync(path.join(existing, 'SKILL.md'), 'utf8'), 'user version');
    assert.equal(fs.existsSync(path.join(target, 'sa2-manage-mentors', 'SKILL.md')), true);
    const second = installMissing(target);
    assert.equal(second.installed, 0);
  } finally {
    fs.rmSync(target, { recursive: true, force: true });
  }
});
