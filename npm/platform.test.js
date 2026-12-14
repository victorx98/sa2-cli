const assert = require('node:assert/strict');
const test = require('node:test');
const { releaseAsset } = require('./platform');
const { expectedHash } = require('./install');

test('selects a matching release archive', () => {
  assert.equal(releaseAsset('0.1.0-rc.2', 'darwin', 'arm64'), 'sa2_v0.1.0-rc.2_darwin-arm64.tar.gz');
  assert.equal(releaseAsset('0.1.0-rc.2', 'darwin', 'x64'), 'sa2_v0.1.0-rc.2_darwin-amd64.tar.gz');
  assert.equal(releaseAsset('0.1.0-rc.2', 'win32', 'x64'), 'sa2_v0.1.0-rc.2_windows-amd64.tar.gz');
  assert.throws(() => releaseAsset('0.1.0-rc.2', 'linux', 'arm64'), /Unsupported platform/);
});

test('requires a matching SHA-256 entry', () => {
  const hash = 'a'.repeat(64);
  assert.equal(expectedHash(`${hash}  sa2_v1_darwin-arm64.tar.gz\n`, 'sa2_v1_darwin-arm64.tar.gz'), hash);
  assert.throws(() => expectedHash('', 'sa2_v1_darwin-arm64.tar.gz'), /No SHA-256/);
});
