// Package sms implements Tencent Cloud SMS (2021-01-11) via pure Go stdlib TC3-HMAC-SHA256
// and provides a Fail-Closed 3-key OTP cooldown + anti-brute-force verification store.
package sms

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/redisstore"
)

const (
	CodeTTL          = 5 * time.Minute
	SendCooldown     = 60 * time.Second
	CodeDigits       = 6
	MaxVerifyAttempt = 5
)

type Sender struct {
	cfg      config.SMSConfig
	endpoint string
	client   *http.Client
}

func NewSender(cfg config.SMSConfig) *Sender {
	return NewSenderWithEndpoint(cfg, "https://sms.tencentcloudapi.com")
}

func NewSenderWithEndpoint(cfg config.SMSConfig, endpoint string) *Sender {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = "https://sms.tencentcloudapi.com"
	}
	return &Sender{
		cfg:      cfg,
		endpoint: endpoint,
		client:   &http.Client{Timeout: 10 * time.Second},
	}
}

// Enabled is strictly fail-closed: if any of the 6 fields is missing, SMS login MUST be disabled
// (never fall back to a static or predictable verification code).
func (s *Sender) Enabled() bool {
	return s != nil && s.cfg.Configured()
}

// GenerateSecureCode generates a cryptographically random 6-digit OTP via crypto/rand.
func GenerateSecureCode() (string, error) {
	max := big.NewInt(1_000_000)
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", fmt.Errorf("sms entropy failure: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func (s *Sender) SendCode(phone, code string, expireMin int) error {
	if !s.Enabled() {
		return fmt.Errorf("sms service is not configured")
	}
	region := s.cfg.Region
	if region == "" {
		region = "ap-guangzhou"
	}
	dialPhone := strings.TrimSpace(phone)
	if !strings.HasPrefix(dialPhone, "+") {
		dialPhone = "+86" + dialPhone
	}
	params := map[string]any{
		"PhoneNumberSet":   []string{dialPhone},
		"SignName":         s.cfg.SignName,
		"TemplateId":       s.cfg.TemplateID,
		"TemplateParamSet": []string{code, strconv.Itoa(expireMin)},
		"SmsSdkAppId":      s.cfg.SdkAppID,
	}
	body, _ := json.Marshal(params)
	return s.callTC3("SendSms", body, region, time.Now().UTC())
}

func (s *Sender) callTC3(action string, body []byte, region string, now time.Time) error {
	const (
		host    = "sms.tencentcloudapi.com"
		service = "sms"
		version = "2021-01-11"
	)
	timestamp := strconv.FormatInt(now.Unix(), 10)
	date := now.Format("2006-01-02")

	payloadHash := sha256Hex(body)
	canonicalRequest := fmt.Sprintf("POST\n/\n\ncontent-type:application/json\nhost:%s\n\ncontent-type;host\n%s", host, payloadHash)

	credentialScope := fmt.Sprintf("%s/%s/tc3_request", date, service)
	stringToSign := fmt.Sprintf("TC3-HMAC-SHA256\n%s\n%s\n%s",
		timestamp, credentialScope, sha256Hex([]byte(canonicalRequest)))

	signDate := hmacSHA256([]byte("TC3"+s.cfg.SecretKey), date)
	signService := hmacSHA256(signDate, service)
	signRequest := hmacSHA256(signService, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(signRequest, stringToSign))

	authHeader := fmt.Sprintf("TC3-HMAC-SHA256 Credential=%s/%s, SignedHeaders=content-type;host, Signature=%s",
		s.cfg.SecretID, credentialScope, signature)

	req, err := http.NewRequest(http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Host", host)
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("X-TC-Action", action)
	req.Header.Set("X-TC-Version", version)
	req.Header.Set("X-TC-Timestamp", timestamp)
	req.Header.Set("X-TC-Region", region)

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("sms HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	var out struct {
		Response struct {
			Error *struct {
				Code    string `json:"Code"`
				Message string `json:"Message"`
			} `json:"Error"`
			SendStatusSet []struct {
				Code    string `json:"Code"`
				Message string `json:"Message"`
			} `json:"SendStatusSet"`
			RequestID string `json:"RequestId"`
		} `json:"Response"`
	}
	if err := json.Unmarshal(respBody, &out); err != nil {
		return fmt.Errorf("sms invalid JSON response: %w", err)
	}
	if out.Response.Error != nil && out.Response.Error.Code != "" {
		return fmt.Errorf("sms error %s: %s", out.Response.Error.Code, out.Response.Error.Message)
	}
	if len(out.Response.SendStatusSet) == 0 {
		return fmt.Errorf("sms missing SendStatusSet (req=%s)", out.Response.RequestID)
	}
	for _, st := range out.Response.SendStatusSet {
		if st.Code != "Ok" {
			return fmt.Errorf("sms send rejected %s: %s", st.Code, st.Message)
		}
	}
	return nil
}

// OTPStore enforces 60s send cooldown, 5-minute code TTL, and 5 max verification attempts per code.
// When Redis is attached, OTP records and cooldowns are shared across all backend instances.
type OTPStore struct {
	mu      sync.Mutex
	redis   *redisstore.Client
	records map[string]*otpEntry
	ops     uint64
}

type otpEntry struct {
	Code         string    `json:"code"`
	SentAt       time.Time `json:"sent_at"`
	ExpiresAt    time.Time `json:"expires_at"`
	AttemptCount int       `json:"attempt_count"`
}

func NewOTPStore() *OTPStore {
	return &OTPStore{records: make(map[string]*otpEntry)}
}

func (st *OTPStore) AttachRedis(cli *redisstore.Client) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.redis = cli
}

func (st *OTPStore) sweepExpiredLocked(now time.Time) {
	for ph, rec := range st.records {
		if rec == nil || (!now.Before(rec.ExpiresAt) && !now.Before(rec.SentAt.Add(SendCooldown))) {
			delete(st.records, ph)
		}
	}
}

func (st *OTPStore) loadEntryLocked(phone string, now time.Time) (*otpEntry, bool) {
	if st.redis != nil && st.redis.Enabled() {
		raw, ok, err := st.redis.Get("halocanvas:otp:" + phone)
		if err != nil || !ok || raw == "" {
			return nil, false
		}
		var parsed otpEntry
		if json.Unmarshal([]byte(raw), &parsed) != nil {
			return nil, false
		}
		return &parsed, true
	}
	st.ops++
	if st.ops%64 == 0 || len(st.records) > 4096 {
		st.sweepExpiredLocked(now)
	}
	rec, ok := st.records[phone]
	return rec, ok
}

func (st *OTPStore) saveEntryLocked(phone string, rec *otpEntry, now time.Time) {
	if st.redis != nil && st.redis.Enabled() {
		delete(st.records, phone)
		if b, err := json.Marshal(rec); err == nil {
			ttl := rec.ExpiresAt.Sub(now)
			if ttl < SendCooldown {
				ttl = CodeTTL
			}
			_ = st.redis.Set("halocanvas:otp:"+phone, string(b), ttl)
		}
		return
	}
	st.ops++
	if st.ops%64 == 0 || len(st.records) > 4096 {
		st.sweepExpiredLocked(now)
	}
	st.records[phone] = rec
}

func (st *OTPStore) deleteEntryLocked(phone string) {
	delete(st.records, phone)
	if st.redis != nil && st.redis.Enabled() {
		_ = st.redis.Del("halocanvas:otp:" + phone)
	}
}

// CheckCooldown returns remaining cooldown seconds (>0) if phone recently requested an OTP.
func (st *OTPStore) CheckCooldown(phone string, now time.Time) int {
	st.mu.Lock()
	defer st.mu.Unlock()
	rec, ok := st.loadEntryLocked(phone, now)
	if !ok {
		return 0
	}
	until := rec.SentAt.Add(SendCooldown)
	if now.Before(until) {
		rem := int(until.Sub(now).Seconds())
		if rem < 1 {
			rem = 1
		}
		return rem
	}
	return 0
}

func (st *OTPStore) Save(phone, code string, now time.Time) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.saveEntryLocked(phone, &otpEntry{
		Code:         code,
		SentAt:       now,
		ExpiresAt:    now.Add(CodeTTL),
		AttemptCount: 0,
	}, now)
}

// Verify consumes the OTP on match and invalidates it after MaxVerifyAttempt failed tries.
func (st *OTPStore) Verify(phone, candidate string, now time.Time) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	rec, ok := st.loadEntryLocked(phone, now)
	if !ok {
		return false
	}
	if !now.Before(rec.ExpiresAt) {
		st.deleteEntryLocked(phone)
		return false
	}
	rec.AttemptCount++
	if subtle.ConstantTimeCompare([]byte(rec.Code), []byte(strings.TrimSpace(candidate))) == 1 {
		st.deleteEntryLocked(phone)
		return true
	}
	if rec.AttemptCount >= MaxVerifyAttempt {
		st.deleteEntryLocked(phone)
	} else {
		st.saveEntryLocked(phone, rec, now)
	}
	return false
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(data))
	return h.Sum(nil)
}
