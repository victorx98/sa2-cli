const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const test = require('node:test');
const { main } = require('./skills');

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
