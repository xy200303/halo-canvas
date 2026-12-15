import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join, resolve } from 'node:path';

const desktopRoot = resolve(import.meta.dirname, '..');
const pluginsRoot = join(desktopRoot, 'vendor', 'infinite-canvas', 'plugins');
const publicPluginsDir = join(desktopRoot, 'vendor', 'infinite-canvas', 'packages', 'workbench', 'public', 'plugins');

const pluginNames = [
  'director-desk',
  'multi-format-renderer',
  'panorama',
  'themes',
  'api-stats',
  'webdav-sync',
  'template',
];

// Clean existing output directory first to avoid Windows EPERM on directory rename when generation hash matches
rmSync(publicPluginsDir, { recursive: true, force: true });

const builtEntries = [];

for (const name of pluginNames) {
  const dir = join(pluginsRoot, name);
  const buildScript = join(dir, 'build.mjs');
  if (!existsSync(buildScript)) continue;

  console.log(`[plugins] Building ${name}...`);
  execFileSync(process.execPath, ['--import', 'tsx', buildScript], {
    cwd: dir,
    stdio: 'inherit',
  });
}

if (existsSync(publicPluginsDir)) {
  for (const entry of readdirSync(publicPluginsDir, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue;
    const devManifest = join(publicPluginsDir, entry.name, 'development.json');
    if (existsSync(devManifest)) {
      builtEntries.push(JSON.parse(readFileSync(devManifest, 'utf8')));
    }
  }
  writeFileSync(join(publicPluginsDir, 'index.json'), JSON.stringify(builtEntries, null, 2), 'utf8');
}

console.log(`[plugins] Built ${builtEntries.length} official canvas extension plugins -> ${publicPluginsDir}`);
