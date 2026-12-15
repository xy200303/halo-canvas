import { execFileSync } from 'node:child_process';
import { chmodSync, mkdirSync } from 'node:fs';
import { join, resolve } from 'node:path';

/**
 * Compiles the zero-dependency Go `halo` CLI (`../cli`) into `../cli/dist/<os>-<arch>/halo[.exe]`
 * for bundling into the Electron installer's `extraResources/bin` (aligned with agent-anchor).
 */
const cliDir = resolve(import.meta.dirname, '../../cli');
const targetArg = process.argv[2] || '';

const platformMap = {
  'windows-amd64': { goos: 'windows', goarch: 'amd64', folder: 'win-x64', bin: 'halo.exe' },
  'darwin-arm64': { goos: 'darwin', goarch: 'arm64', folder: 'mac-arm64', bin: 'halo' },
  'darwin-amd64': { goos: 'darwin', goarch: 'amd64', folder: 'mac-x64', bin: 'halo' },
  'linux-amd64': { goos: 'linux', goarch: 'amd64', folder: 'linux-x64', bin: 'halo' },
};

const currentKey =
  targetArg && platformMap[targetArg]
    ? targetArg
    : process.platform === 'win32'
      ? 'windows-amd64'
      : process.platform === 'darwin'
        ? process.arch === 'x64'
          ? 'darwin-amd64'
          : 'darwin-arm64'
        : 'linux-amd64';

const target = platformMap[currentKey];
const outDir = join(cliDir, 'dist', target.folder);
mkdirSync(outDir, { recursive: true });
const outBin = join(outDir, target.bin);

execFileSync('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', outBin, './cmd/halo'], {
  cwd: cliDir,
  stdio: 'inherit',
  env: {
    ...process.env,
    CGO_ENABLED: '0',
    GOOS: target.goos,
    GOARCH: target.goarch,
  },
});

if (target.goos !== 'windows') {
  try {
    chmodSync(outBin, 0o755);
  } catch {
    // Ignore on platforms without POSIX chmod
  }
}

console.log(`Built zero-dependency native halo CLI -> ${outBin}`);
