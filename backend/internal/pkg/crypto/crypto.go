package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

var (
	ErrInvalidToken     = errors.New("invalid token format or signature")
	ErrTokenExpired     = errors.New("token expired")
	ErrDeviceMismatched = errors.New("device fingerprint mismatch")
)

type EntitlementSet struct {
	ByokEnabled           bool   `json:"byok_enabled"`
	McpEnabled            bool   `json:"mcp_enabled"`
	CliEnabled            bool   `json:"cli_enabled"`
	WatermarkFree         bool   `json:"watermark_free"`
	MaxByokMuseSlots      int    `json:"max_byok_muse_slots"`
	MaxByokDoubaoSlots    int    `json:"max_byok_doubao_slots"`
	MaxPublishPerPlatform int    `json:"max_publish_per_platform"`
	MaxDevices            int    `json:"max_devices"`
	MaxDeviceRebinds      int    `json:"max_device_rebinds"`
	MaxConcurrency        int    `json:"max_concurrency"`
	CloudSyncMB           int    `json:"cloud_sync_mb"`
	ModelDiscountRate     string `json:"model_discount_rate"`
}

type EntitlementClaims struct {
	Sub                   string         `json:"sub"`
	PlanCode              string         `json:"plan_code"`
	TierLevel             int            `json:"tier_level"`
	DeviceFingerprint     string         `json:"device_fingerprint"`
	IssuedAt              int64          `json:"issued_at"`
	TokenExpiresAt        int64          `json:"token_expires_at"`
	SubscriptionExpiresAt *string        `json:"subscription_expires_at"`
	Entitlements          EntitlementSet `json:"entitlements"`
}

type EntitlementSigner struct {
	priv ed25519.PrivateKey
	pub  ed25519.PublicKey
}

func NewEntitlementSignerFromHexSeed(hexSeed string) (*EntitlementSigner, error) {
	seed, err := hex.DecodeString(strings.TrimSpace(hexSeed))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("ed25519 seed must be %d hex bytes", ed25519.SeedSize)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	return &EntitlementSigner{priv: priv, pub: pub}, nil
}

func (s *EntitlementSigner) PublicKeyHex() string {
	return hex.EncodeToString(s.pub)
}

func (s *EntitlementSigner) SignEntitlement(claims EntitlementClaims) (string, error) {
	headerJSON := `{"alg":"EdDSA","typ":"JWT"}`
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	unsigned := base64.RawURLEncoding.EncodeToString([]byte(headerJSON)) + "." +
		base64.RawURLEncoding.EncodeToString(payloadBytes)
	sig := ed25519.Sign(s.priv, []byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func (s *EntitlementSigner) VerifyEntitlement(token, expectedDevice string, now time.Time) (*EntitlementClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}
	unsigned := parts[0] + "." + parts[1]
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, ErrInvalidToken
	}
	if !ed25519.Verify(s.pub, []byte(unsigned), sig) {
		return nil, ErrInvalidToken
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var claims EntitlementClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, ErrInvalidToken
	}
	if claims.TokenExpiresAt <= now.Unix() {
		return nil, ErrTokenExpired
	}
	if expectedDevice != "" && claims.DeviceFingerprint != expectedDevice {
		return nil, ErrDeviceMismatched
	}
	return &claims, nil
}

// SessionClaims represents user or admin authentication tokens.
type SessionClaims struct {
	UserID   string `json:"uid"`
	Role     string `json:"role"` // "user" | "super_admin" | "operator" | "finance"
	IssuedAt int64  `json:"iat"`
	Exp      int64  `json:"exp"`
}

func SignHS256(secret string, claims SessionClaims) (string, error) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	bodyRaw, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	unsigned := header + "." + base64.RawURLEncoding.EncodeToString(bodyRaw)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return unsigned + "." + sig, nil
}

func VerifyHS256(secret, token string, now time.Time) (*SessionClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}
	unsigned := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	expectedSig := mac.Sum(nil)
	gotSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(expectedSig, gotSig) {
		return nil, ErrInvalidToken
	}
	bodyRaw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var claims SessionClaims
	if err := json.Unmarshal(bodyRaw, &claims); err != nil {
		return nil, ErrInvalidToken
	}
	if claims.Exp <= now.Unix() {
		return nil, ErrTokenExpired
	}
	return &claims, nil
}

// AESVault encrypts and decrypts upstream master API keys with AES-256-GCM.
type AESVault struct {
	aead cipher.AEAD
}

func NewAESVaultFromHex(hexKey string) (*AESVault, error) {
	key, err := hex.DecodeString(strings.TrimSpace(hexKey))
	if err != nil || len(key) != 32 {
		return nil, errors.New("AES-256 key must be 32 bytes (64 hex chars)")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &AESVault{aead: aead}, nil
}

func (v *AESVault) Encrypt(plaintext string) (string, error) {
	nonce := make([]byte, v.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := v.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func (v *AESVault) Decrypt(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	ns := v.aead.NonceSize()
	if len(raw) < ns {
		return "", errors.New("ciphertext too short")
	}
	plain, err := v.aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
