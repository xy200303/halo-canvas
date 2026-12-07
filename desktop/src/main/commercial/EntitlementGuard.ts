import { createHash, createPublicKey, verify } from 'node:crypto';
import os from 'node:os';

const ED25519_SPKI_PREFIX = Buffer.from('302a300506032b6570032100', 'hex');

export interface HaloEntitlementSet {
  byok_enabled: boolean;
  mcp_enabled: boolean;
  cli_enabled: boolean;
  watermark_free: boolean;
  max_byok_muse_slots: number;
  max_byok_doubao_slots: number;
  max_publish_per_platform: number;
  max_devices: number;
  max_device_rebinds: number;
  max_concurrency: number;
  cloud_sync_mb: number;
  model_discount_rate: string;
}

export interface HaloEntitlementClaims {
  sub: string;
  plan_code: 'free' | 'trial_26h' | 'monthly' | 'quarterly' | 'yearly' | 'lifetime';
  tier_level: number;
  device_fingerprint: string;
  issued_at: number;
  token_expires_at: number;
  subscription_expires_at: string | null;
  entitlements: HaloEntitlementSet;
}

export const FREE_DEFAULT_ENTITLEMENTS: HaloEntitlementSet = {
  byok_enabled: false,
  mcp_enabled: true,
  cli_enabled: true,
  watermark_free: false,
  max_byok_muse_slots: 0,
  max_byok_doubao_slots: 0,
  max_publish_per_platform: 1,
  max_devices: 1,
  max_device_rebinds: 0,
  max_concurrency: 1,
  cloud_sync_mb: 128,
  model_discount_rate: '1.00',
};

export function deriveDeviceFingerprint(): string {
  const raw = `halocanvas:${os.platform()}:${os.arch()}:${os.hostname()}:${os.homedir()}`;
  return `fp_${createHash('sha256').update(raw).digest('hex').slice(0, 32)}`;
}

export function verifyEntitlementJwt(
  token: string,
  publicKeyHex: string,
  expectedDeviceFp: string,
  nowSec = Math.floor(Date.now() / 1000),
): HaloEntitlementClaims {
  const parts = token.split('.');
  if (parts.length !== 3) throw new Error('ENTITLEMENT_INVALID_TOKEN');
  const unsigned = `${parts[0]}.${parts[1]}`;
  const sig = Buffer.from(parts[2], 'base64url');
  const rawPub = Buffer.from(publicKeyHex, 'hex');
  if (rawPub.length !== 32) throw new Error('ENTITLEMENT_INVALID_PUBKEY');
  const pubKey = createPublicKey({
    key: Buffer.concat([ED25519_SPKI_PREFIX, rawPub]),
    format: 'der',
    type: 'spki',
  });
  if (!verify(null, Buffer.from(unsigned, 'utf8'), pubKey, sig)) {
    throw new Error('ENTITLEMENT_BAD_SIGNATURE');
  }
  const claims = JSON.parse(Buffer.from(parts[1], 'base64url').toString('utf8')) as HaloEntitlementClaims;
  if (claims.token_expires_at <= nowSec) throw new Error('ENTITLEMENT_EXPIRED');
  if (expectedDeviceFp && claims.device_fingerprint !== expectedDeviceFp) {
    throw new Error('ENTITLEMENT_DEVICE_MISMATCH');
  }
  return claims;
}
