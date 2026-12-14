const assert = require('node:assert/strict');
const test = require('node:test');
const { releaseAsset } = require('./platform');
const { expectedHash } = require('./install');
const { version } = require('../package.json');

test('selects a matching release archive', () => {
  assert.equal(releaseAsset(version, 'darwin', 'arm64'), `sa2_v${version}_darwin-arm64.tar.gz`);
  assert.equal(releaseAsset(version, 'darwin', 'x64'), `sa2_v${version}_darwin-amd64.tar.gz`);
  assert.equal(releaseAsset(version, 'win32', 'x64'), `sa2_v${version}_windows-amd64.tar.gz`);
  assert.throws(() => releaseAsset(version, 'linux', 'arm64'), /Unsupported platform/);
});

test('requires a matching SHA-256 entry', () => {
  const hash = 'a'.repeat(64);
  assert.equal(expectedHash(`${hash}  sa2_v1_darwin-arm64.tar.gz\n`, 'sa2_v1_darwin-arm64.tar.gz'), hash);
  assert.throws(() => expectedHash('', 'sa2_v1_darwin-arm64.tar.gz'), /No SHA-256/);
});
