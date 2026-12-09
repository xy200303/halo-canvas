import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import test from 'node:test';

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
