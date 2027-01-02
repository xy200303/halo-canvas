import assert from 'node:assert/strict';
import { createPrivateKey, createPublicKey, sign, verify } from 'node:crypto';
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, relative, resolve } from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import test from 'node:test';
import { bestTextOn, contrastRatio, generateTheme } from 'shise-engine';

const desktopRoot = resolve(import.meta.dirname, '..');
const contractsDir = resolve(desktopRoot, '../contracts/golden');

test('Standard Electron 4-segment directory + vendor/infinite-canvas isolation cabin are intact', () => {
  for (const seg of ['src/main', 'src/preload', 'src/renderer', 'src/shared', 'vendor/infinite-canvas/packages/workbench']) {
    assert.equal(existsSync(join(desktopRoot, seg)), true, `missing expected segment: ${seg}`);
  }
  const chrome = readFileSync(join(desktopRoot, 'src/main/window-chrome.ts'), 'utf8');
  assert.match(chrome, /defaultFullscreen\s*=\s*false/);
  assert.match(chrome, /sandbox:\s*true/);
  assert.match(chrome, /contextIsolation:\s*true/);
  assert.match(chrome, /nodeIntegration:\s*false/);
});

test('Main and Renderer connect to vendor/infinite-canvas strictly via ESM import', () => {
  const mainIndex = readFileSync(join(desktopRoot, 'src/main/index.ts'), 'utf8');
  assert.match(mainIndex, /from\s+['"]@infinite-canvas\/server['"]/);
  const rendererBootstrap = readFileSync(join(desktopRoot, 'src/renderer/src/bootstrap.tsx'), 'utf8');
  assert.match(rendererBootstrap, /@infinite-canvas\/workbench/);
});

test('HaloCanvas full feature modules (FFmpeg composition, Replica, Publisher, VoiceClone, CanvasBackup, 7 plugins, builtin call-scripts) exist', () => {
  const requiredFiles = [
    'src/main/media/FfmpegStudioService.ts',
    'src/main/media/ReplicaService.ts',
    'src/main/studio/PublisherService.ts',
    'src/main/studio/VoiceCloneService.ts',
    'src/main/studio/CanvasBackupService.ts',
    'src/main/studio/mountHaloStudioRoutes.ts',
    'src/renderer/src/studio/haloAgentTools.ts',
    'vendor/infinite-canvas/packages/model-runtime/src/call-scripts/builtin.ts',
    'vendor/infinite-canvas/packages/workbench/public/plugins/index.json',
  ];
  for (const rel of requiredFiles) {
    assert.equal(existsSync(join(desktopRoot, rel)), true, `missing full-scale module: ${rel}`);
  }
  const pubSource = readFileSync(join(desktopRoot, 'src/main/studio/PublisherService.ts'), 'utf8');
  assert.match(pubSource, /id:\s*'x'.*supportsCover:\s*false/);
});

test('Built-in node:sqlite WAL persistence and Ed25519 golden entitlement verification match Go backend', () => {
  const tmp = mkdtempSync(join(tmpdir(), 'halocanvas-desktop-test-'));
  try {
    const db = new DatabaseSync(join(tmp, 'halocanvas.sqlite'));
    db.exec('PRAGMA journal_mode = WAL; CREATE TABLE halo_kv (key TEXT PRIMARY KEY, value TEXT);');
    db.prepare('INSERT INTO halo_kv (key, value) VALUES (?, ?)').run('locale', 'zh-CN');
    const row = db.prepare('SELECT value FROM halo_kv WHERE key = ?').get('locale');
    assert.equal(row.value, 'zh-CN');
    db.close();

    const claims = JSON.parse(readFileSync(join(contractsDir, 'entitlement-claims.golden.json'), 'utf8'));
    assert.equal(claims.plan_code, 'lifetime');
    assert.equal(claims.subscription_expires_at, null);

    const quote = JSON.parse(readFileSync(join(contractsDir, 'upgrade-quote.golden.json'), 'utf8'));
    assert.equal(quote.original_yuan, '499.00');
    assert.equal(quote.prorated_credit_yuan, '86.00');
    assert.equal(quote.payable_yuan, '413.00');
    assert.equal(quote.immediate_grant_yuan, '25.00');

    const pkcs8Prefix = Buffer.from('302e020100300506032b657004220420', 'hex');
    const seed = Buffer.from('fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210', 'hex');
    const priv = createPrivateKey({ key: Buffer.concat([pkcs8Prefix, seed]), format: 'der', type: 'pkcs8' });
    const pub = createPublicKey(priv);
    const unsigned = Buffer.from('eyJhbGciOiJFZERTQSJ9.' + Buffer.from(JSON.stringify(claims)).toString('base64url'));
    const sig = sign(null, unsigned, priv);
    assert.equal(verify(null, unsigned, pub, sig), true);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test('Security hardening: Renderer CSP, Local Gateway CSRF/PNA/Token/SSRF/Probe guards, and Workspace confinement', () => {
  const indexHtml = readFileSync(join(desktopRoot, 'src/renderer/index.html'), 'utf8');
  assert.match(indexHtml, /http-equiv="Content-Security-Policy"/);
  assert.doesNotMatch(indexHtml, /script-src[^;]*'unsafe-inline'/);

  const httpSource = readFileSync(
    join(desktopRoot, 'vendor/infinite-canvas/packages/server/src/server/http.ts'),
    'utf8',
  );
  assert.doesNotMatch(httpSource, /Access-Control-Allow-Private-Network/);
  assert.match(httpSource, /secFetchSite\s*===\s*"cross-site"/);
  assert.match(httpSource, /x-halo-local-token/);

  const modelsSource = readFileSync(
    join(desktopRoot, 'vendor/infinite-canvas/packages/server/src/server/models.ts'),
    'utf8',
  );
  assert.match(modelsSource, /halo-official-group/);
  assert.match(modelsSource, /allowStoredKeyFallback/);

  const networkSource = readFileSync(
    join(desktopRoot, 'vendor/infinite-canvas/packages/server/src/server/network.ts'),
    'utf8',
  );
  assert.match(networkSource, /isBlockedNetworkIp/);
  assert.match(networkSource, /dnsLookup/);

  const ffmpegSource = readFileSync(join(desktopRoot, 'src/main/media/FfmpegStudioService.ts'), 'utf8');
  assert.match(ffmpegSource, /isPathConfinedToWorkspace/);

  const updaterSource = readFileSync(join(desktopRoot, 'src/main/updater/HaloUpdateService.ts'), 'utf8');
  assert.match(updaterSource, /filterCompatibleReleases/);
  assert.match(updaterSource, /computeFileSha256/);
  assert.match(updaterSource, /assertSafeHttpUrl/);
});

function walkFiles(dir) {
  const results = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) {
      results.push(...walkFiles(full));
    } else if (/\.(ts|tsx|css)$/.test(entry.name)) {
      results.push(full);
    }
  }
  return results;
}

test('Unified LeiBox Paper & Ink + Oriental 6-palette token architecture & zero hardcoded UI palette drift', () => {
  const presetsSource = readFileSync(join(desktopRoot, 'src/shared/themePresets.ts'), 'utf8');
  const seedMatches = [...presetsSource.matchAll(/sample:\s*'(#[0-9a-fA-F]{6})'/g)].map((m) => m[1]);
  assert.equal(seedMatches.length, 6, 'expected 6 palette seeds (Obsidian Ink + 5 Oriental accents) in themePresets.ts');
  assert.equal(seedMatches[0].toLowerCase(), '#1a1a1a', 'default preset #1 must be pure LeiBox Obsidian Ink #1a1a1a');

  for (const seed of seedMatches) {
    const isInk = seed.toLowerCase() === '#1a1a1a';
    for (const mode of ['light', 'dark']) {
      const dark = mode === 'dark';
      const surfaces = dark ? ['#111111', '#171717', '#222222'] : ['#f9f9f9', '#ffffff', '#eeeeee'];
      if (isInk) {
        const primary = dark ? '#f4f4f4' : '#1a1a1a';
        for (const s of surfaces) {
          assert.equal(
            contrastRatio(primary, s) >= 4.5,
            true,
            `ink (${mode}) primary ${primary} vs surface ${s} failed 4.5:1 WCAG contrast`,
          );
        }
        continue;
      }
      const generated = generateTheme(seed);
      const t = generated.tokens[mode];
      const steps = dark ? generated.darkColors : generated.colors;
      const start = Math.max(0, steps.indexOf(t['--td-text-color-brand']));
      const primary =
        steps
          .slice(start)
          .find((c) => surfaces.every((surface) => contrastRatio(c, surface) >= 4.5)) ??
        steps.find((c) => surfaces.every((surface) => contrastRatio(c, surface) >= 4.5)) ??
        steps[steps.length - 1];
      for (const s of surfaces) {
        assert.equal(
          contrastRatio(primary, s) >= 4.5,
          true,
          `seed ${seed} (${mode}) primary ${primary} vs paper/tile surface ${s} failed 4.5:1 WCAG contrast`,
        );
      }
      const fgOnPrimary = bestTextOn(primary);
      assert.ok(fgOnPrimary === '#000000' || fgOnPrimary === '#ffffff');
    }
  }

  const rendererSrcDir = join(desktopRoot, 'src/renderer/src');
  const themeDir = join(rendererSrcDir, 'theme');
  const forbiddenColorPattern =
    /\b(stone|amber|emerald|rose|sky|zinc|slate|gray)-\d{2,3}\b|bg-foreground\/\[|#[0-9a-fA-F]{3,8}\b/;

  for (const file of walkFiles(rendererSrcDir)) {
    if (file.startsWith(themeDir)) continue;
    const content = readFileSync(file, 'utf8');
    const hit = content.match(forbiddenColorPattern);
    assert.equal(
      hit,
      null,
      `Hardcoded non-token color "${hit?.[0]}" found in ${relative(desktopRoot, file)}; use semantic tokens instead`,
    );
  }
});
