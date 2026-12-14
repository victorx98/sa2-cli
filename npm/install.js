const { createHash } = require('node:crypto');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { releaseAsset } = require('./platform');
const { installMissing } = require('./skills');

const { version } = require('../package.json');
const releaseBase = `https://github.com/victorx98/sa2-cli/releases/download/v${version}`;

function expectedHash(checksums, asset) {
  const line = checksums.split(/\r?\n/).find((entry) => entry.endsWith(`  ${asset}`));
  const hash = line?.split(/\s+/)[0];
  if (!hash || !/^[a-f0-9]{64}$/i.test(hash)) {
    throw new Error(`No SHA-256 checksum for ${asset}`);
  }
  return hash.toLowerCase();
}

async function download(url) {
  const response = await fetch(url, { signal: AbortSignal.timeout(120000) });
  if (!response.ok) throw new Error(`Download failed (${response.status}): ${url}`);
  return Buffer.from(await response.arrayBuffer());
}

async function install() {
  const asset = releaseAsset(version);
  const binaryName = process.platform === 'win32' ? 'sa2.exe' : 'sa2';
  const binDir = path.join(__dirname, 'bin');
  const bundled = path.join(binDir, binaryName);
  if (fs.existsSync(bundled)) {
    try {
      const installedVersion = execFileSync(bundled, ['--version'], { encoding: 'utf8' }).trim();
      if (installedVersion === `v${version}`) return;
    } catch {
      // A binary bundled for another platform cannot run here.
    }
  }
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'sa2-cli-'));
  try {
    const [checksums, archive] = await Promise.all([
      download(`${releaseBase}/checksums.txt`).then((data) => data.toString('utf8')),
      download(`${releaseBase}/${asset}`),
    ]);
    const actual = createHash('sha256').update(archive).digest('hex');
    if (actual !== expectedHash(checksums, asset)) {
      throw new Error(`SHA-256 mismatch for ${asset}`);
    }
    const archivePath = path.join(tmpDir, asset);
    fs.writeFileSync(archivePath, archive);
    execFileSync('tar', ['-xzf', archivePath, '-C', tmpDir]);
    const extracted = path.join(tmpDir, binaryName);
    if (!fs.existsSync(extracted)) throw new Error(`${asset} does not contain ${binaryName}`);
    fs.mkdirSync(binDir, { recursive: true });
    fs.copyFileSync(extracted, path.join(binDir, binaryName));
    if (process.platform !== 'win32') fs.chmodSync(path.join(binDir, binaryName), 0o755);
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
}

if (require.main === module) {
  install().then(() => {
    if (process.env.INIT_CWD && process.env.npm_config_global !== 'true') {
      installMissing(path.join(process.env.INIT_CWD, '.agents', 'skills'));
    }
  }).catch((error) => {
    console.error(`Unable to install sa2: ${error.message}`);
    process.exitCode = 1;
  });
}

module.exports = { expectedHash };
