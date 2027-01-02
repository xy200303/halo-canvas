import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, unlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, extname, join, resolve } from 'node:path';

const desktopRoot = resolve(import.meta.dirname, '..');
const vendorRoot = join(desktopRoot, 'vendor', 'infinite-canvas');
const revisionFile = join(vendorRoot, '.upstream-revision');
const defaultUpstreamUrl = 'https://github.com/basketikun/infinite-canvas.git';

const SPONSOR_SKIP_PATTERNS = [
  /^packages\/workbench\/public\/sponsors\//,
  /^packages\/workbench\/src\/constant\/channel-sponsors\.ts$/,
];

const BINARY_EXTS = new Set([
  '.png',
  '.jpg',
  '.jpeg',
  '.gif',
  '.webp',
  '.avif',
  '.ico',
  '.woff',
  '.woff2',
  '.ttf',
  '.otf',
  '.mp4',
  '.webm',
  '.mp3',
  '.wav',
  '.tgz',
]);

function isTextFile(relPath) {
  return !BINARY_EXTS.has(extname(relPath).toLowerCase());
}

function normalizeTextToLf(buf) {
  return Buffer.from(buf.toString('utf8').replace(/\r\n/g, '\n'), 'utf8');
}

function parseArgs(argv) {
  const opts = {
    repo: '',
    target: 'HEAD',
    dryRun: false,
  };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--repo' && argv[i + 1]) {
      opts.repo = resolve(argv[++i]);
    } else if (arg === '--target' && argv[i + 1]) {
      opts.target = argv[++i];
    } else if (arg === '--dry-run') {
      opts.dryRun = true;
    }
  }
  return opts;
}

function git(cwd, args) {
  return execFileSync('git', args, {
    cwd,
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'pipe'],
    maxBuffer: 32 * 1024 * 1024,
  });
}

function gitBuffer(cwd, args) {
  return execFileSync('git', args, {
    cwd,
    stdio: ['ignore', 'pipe', 'pipe'],
    maxBuffer: 64 * 1024 * 1024,
  });
}

function shouldSkipPath(relPath) {
  return SPONSOR_SKIP_PATTERNS.some((re) => re.test(relPath));
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  if (!existsSync(revisionFile)) {
    throw new Error(`Missing upstream revision file: ${revisionFile}`);
  }
  const baseRef = readFileSync(revisionFile, 'utf8').trim();
  if (!baseRef) {
    throw new Error(`Empty upstream revision in ${revisionFile}`);
  }

  let tempCloneDir = '';
  let upstreamDir = opts.repo;

  try {
    if (!upstreamDir) {
      tempCloneDir = mkdtempSync(join(tmpdir(), 'halo-upstream-canvas-'));
      console.log(`[vendor:sync] Cloning ${defaultUpstreamUrl} -> ${tempCloneDir}`);
      git(desktopRoot, ['clone', '--depth', '200', defaultUpstreamUrl, tempCloneDir]);
      upstreamDir = tempCloneDir;
    }

    const baseSha = git(upstreamDir, ['rev-parse', '--verify', `${baseRef}^{commit}`]).trim();
    const targetSha = git(upstreamDir, ['rev-parse', '--verify', `${opts.target}^{commit}`]).trim();

    if (baseSha === targetSha) {
      console.log(`[vendor:sync] Already up to date at ${targetSha}`);
      return;
    }

    console.log(
      `[vendor:sync] Syncing upstream ${baseSha.slice(0, 7)} -> ${targetSha.slice(0, 7)}${opts.dryRun ? ' (dry-run)' : ''}`,
    );

    const rawDiff = git(upstreamDir, [
      'diff',
      '--name-status',
      '--no-renames',
      `${baseSha}..${targetSha}`,
      '--',
      'packages',
      'plugins',
    ]);

    const entries = rawDiff
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter(Boolean)
      .map((line) => {
        const tabIdx = line.indexOf('\t');
        return {
          status: line.slice(0, tabIdx).trim(),
          relPath: line.slice(tabIdx + 1).trim(),
        };
      });

    const workTmp = mkdtempSync(join(tmpdir(), 'halo-merge3-'));
    let fastForwarded = 0;
    let mergedCleanly = 0;
    let skippedSponsors = 0;
    const conflicts = [];

    try {
      for (const { status, relPath } of entries) {
        if (shouldSkipPath(relPath)) {
          skippedSponsors += 1;
          continue;
        }

        const localFile = join(vendorRoot, relPath);
        const textMode = isTextFile(relPath);

        if (status === 'A') {
          const rawTheirs = gitBuffer(upstreamDir, ['show', `${targetSha}:${relPath}`]);
          const theirsBytes = textMode ? normalizeTextToLf(rawTheirs) : rawTheirs;
          if (!existsSync(localFile)) {
            if (!opts.dryRun) {
              mkdirSync(dirname(localFile), { recursive: true });
              writeFileSync(localFile, theirsBytes);
            }
            fastForwarded += 1;
          } else {
            const rawLocal = readFileSync(localFile);
            const localBytes = textMode ? normalizeTextToLf(rawLocal) : rawLocal;
            if (Buffer.compare(localBytes, theirsBytes) === 0) {
              fastForwarded += 1;
            } else {
              conflicts.push(relPath);
            }
          }
          continue;
        }

        if (status === 'D') {
          if (!existsSync(localFile)) {
            fastForwarded += 1;
            continue;
          }
          const rawBase = gitBuffer(upstreamDir, ['show', `${baseSha}:${relPath}`]);
          const rawLocal = readFileSync(localFile);
          const baseBytes = textMode ? normalizeTextToLf(rawBase) : rawBase;
          const localBytes = textMode ? normalizeTextToLf(rawLocal) : rawLocal;
          if (Buffer.compare(localBytes, baseBytes) === 0) {
            if (!opts.dryRun) unlinkSync(localFile);
            fastForwarded += 1;
          } else {
            conflicts.push(relPath);
          }
          continue;
        }

        // Modified ('M')
        const rawTheirs = gitBuffer(upstreamDir, ['show', `${targetSha}:${relPath}`]);
        const theirsBytes = textMode ? normalizeTextToLf(rawTheirs) : rawTheirs;

        if (!existsSync(localFile)) {
          if (!opts.dryRun) {
            mkdirSync(dirname(localFile), { recursive: true });
            writeFileSync(localFile, theirsBytes);
          }
          fastForwarded += 1;
          continue;
        }

        const rawBase = gitBuffer(upstreamDir, ['show', `${baseSha}:${relPath}`]);
        const rawOurs = readFileSync(localFile);
        const baseBytes = textMode ? normalizeTextToLf(rawBase) : rawBase;
        const oursBytes = textMode ? normalizeTextToLf(rawOurs) : rawOurs;

        if (Buffer.compare(oursBytes, baseBytes) === 0 || Buffer.compare(oursBytes, theirsBytes) === 0) {
          if (!opts.dryRun) {
            writeFileSync(localFile, theirsBytes);
          }
          fastForwarded += 1;
          continue;
        }

        if (!textMode) {
          conflicts.push(relPath);
          continue;
        }

        // 3-way merge on LF-normalized text via git merge-file
        const fOurs = join(workTmp, 'ours');
        const fBase = join(workTmp, 'base');
        const fTheirs = join(workTmp, 'theirs');
        writeFileSync(fOurs, oursBytes);
        writeFileSync(fBase, baseBytes);
        writeFileSync(fTheirs, theirsBytes);

        let hadConflict = false;
        try {
          execFileSync(
            'git',
            ['merge-file', '-L', 'halocanvas', '-L', 'upstream-base', '-L', 'upstream-target', fOurs, fBase, fTheirs],
            {
              cwd: desktopRoot,
              stdio: ['ignore', 'pipe', 'pipe'],
            },
          );
        } catch (err) {
          if (typeof err.status === 'number' && err.status > 0) {
            hadConflict = true;
          } else {
            throw err;
          }
        }

        const mergedBytes = readFileSync(fOurs);
        if (!opts.dryRun) {
          writeFileSync(localFile, mergedBytes);
        }

        if (hadConflict) {
          conflicts.push(relPath);
        } else {
          mergedCleanly += 1;
        }
      }
    } finally {
      rmSync(workTmp, { recursive: true, force: true });
    }

    if (!opts.dryRun) {
      writeFileSync(revisionFile, `${targetSha}\n`, 'utf8');
    }

    console.log(
      `[vendor:sync] Fast-forwarded: ${fastForwarded} | 3-way auto-merged: ${mergedCleanly} | Skipped sponsors: ${skippedSponsors} | Conflicts: ${conflicts.length}`,
    );

    if (conflicts.length > 0) {
      console.log('[vendor:sync] Files with 3-way conflict markers to resolve:');
      for (const c of conflicts) {
        console.log(`  - ${c}`);
      }
      process.exitCode = 2;
    }
  } finally {
    if (tempCloneDir) {
      rmSync(tempCloneDir, { recursive: true, force: true });
    }
  }
}

main();
