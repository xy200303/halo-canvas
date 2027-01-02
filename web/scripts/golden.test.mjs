import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import test from 'node:test';
import { bestTextOn, contrastRatio, generateTheme } from 'shise-engine';

test('Admin Menu Chinese labels strictly follow 4-character standard across 5 top-level domains', () => {
  const zh = JSON.parse(readFileSync(resolve(import.meta.dirname, '../src/i18n/locales/zh-CN.json'), 'utf8'));
  const menuLabels = Object.values(zh.menu);
  assert.ok(menuLabels.length >= 21, 'expected 5 top-level + 17 sub-menus');
  for (const label of menuLabels) {
    assert.equal([...String(label)].length, 4, `Admin zh-CN menu label "${label}" must be strictly 4 Chinese characters`);
  }
});

test('Shared golden decimal CNY upgrade-quote & entitlement fixtures parse cleanly for Web Admin console', () => {
  const quote = JSON.parse(readFileSync(resolve(import.meta.dirname, '../../contracts/golden/upgrade-quote.golden.json'), 'utf8'));
  assert.equal(quote.original_yuan, '499.00');
  assert.equal(quote.prorated_credit_yuan, '86.00');
  assert.equal(quote.payable_yuan, '413.00');
  assert.equal(quote.immediate_grant_yuan, '25.00');
  const claims = JSON.parse(readFileSync(resolve(import.meta.dirname, '../../contracts/golden/entitlement-claims.golden.json'), 'utf8'));
  assert.equal(claims.plan_code, 'lifetime');
  assert.equal(claims.subscription_expires_at, null);
});

test('Shise Oriental 5 palettes pass WCAG AA contrast in both light and dark modes', () => {
  const seeds = [
    ['blue', '#2e59a7'],
    ['pine', '#057748'],
    ['amber', '#ca6924'],
    ['rouge', '#b0436f'],
    ['violet', '#b0a4e3'],
  ];
  for (const [id, hex] of seeds) {
    const theme = generateTheme(hex);
    for (const mode of ['light', 'dark']) {
      const dark = mode === 'dark';
      const t = theme.tokens[mode];
      const steps = dark ? theme.darkColors : theme.colors;
      const background = t['--td-bg-color-container'];
      const canvas = t['--td-bg-color-page'];
      const accent = t['--td-brand-color-light'];
      const popover = dark ? t['--td-bg-color-secondarycontainer'] : background;

      const start = steps.indexOf(t['--td-text-color-brand']);
      const primary =
        steps.slice(Math.max(0, start)).find((color) =>
          [background, canvas, accent].every((bg) => contrastRatio(color, bg) >= 4.5),
        ) ?? steps[steps.length - 1];
      const primaryFg = bestTextOn(primary);
      const fieldFocus =
        steps.find((color) => [background, canvas, popover].every((bg) => contrastRatio(color, bg) >= 3)) ?? primary;

      assert.ok(
        contrastRatio(primary, background) >= 4.5,
        `${id} (${mode}) primary on background contrast must be >= 4.5`,
      );
      assert.ok(
        contrastRatio(primary, accent) >= 4.5,
        `${id} (${mode}) primary on selection/accent contrast must be >= 4.5`,
      );
      assert.ok(
        contrastRatio(primary, primaryFg) >= 4.5,
        `${id} (${mode}) primary button foreground contrast must be >= 4.5`,
      );
      assert.ok(
        contrastRatio(fieldFocus, background) >= 3.0,
        `${id} (${mode}) fieldFocus contrast must be >= 3.0`,
      );
    }
  }
});
