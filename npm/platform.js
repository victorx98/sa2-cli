const platforms = { darwin: 'darwin', linux: 'linux', win32: 'windows' };
const architectures = { x64: 'amd64', arm64: 'arm64' };

function releaseAsset(version, platform = process.platform, architecture = process.arch) {
  const os = platforms[platform];
  const arch = architectures[architecture];
  if (!os || !arch || (os !== 'darwin' && arch !== 'amd64')) {
    throw new Error(`Unsupported platform: ${platform}-${architecture}`);
  }
  return `sa2_v${version}_${os}-${arch}.tar.gz`;
}

module.exports = { releaseAsset };
