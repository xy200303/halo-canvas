// Package filelink issues self-authenticating, hour-aligned HMAC-SHA256 URLs for unified `file_id`s.
//
// Core security rules (modeled on Aether PM Hub):
//  1. PostgreSQL ONLY persists `file_id` and pure-ASCII `object_key` — full URLs are NEVER stored in DB.
//  2. Login JWTs NEVER enter URL query strings; preview/download links bind `(scope, file_id, hour-aligned exp)`
//     via HMAC-SHA256 so `<img>`, `<video>`, and PDF viewers work safely and remain HTTP-cache friendly.
package filelink

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ParamExp         = "exp"
	ParamSig         = "sig"
	PathPrefix       = "/api/v1/files/"
	ScopeFilePreview = "file-preview"
	defaultTTL       = 4 * time.Hour
)

type Signer struct {
	mu     sync.RWMutex
	secret []byte
	ttl    time.Duration
}

func NewSigner(master string, valid time.Duration) *Signer {
	s := &Signer{ttl: defaultTTL}
	s.Configure(master, valid)
	return s
}

func (s *Signer) Configure(master string, valid time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	master = strings.TrimSpace(master)
	if master == "" {
		master = "halocanvas-dev-filelink-secret"
	}
	sum := sha256.Sum256([]byte("halocanvas:file-link:v1:" + master))
	s.secret = sum[:]
	if valid > 0 {
		s.ttl = valid
	} else {
		s.ttl = defaultTTL
	}
}

func (s *Signer) Signed(fileID string) string {
	return s.SignedAt(fileID, time.Now())
}

func (s *Signer) SignedAt(fileID string, now time.Time) string {
	fileID = strings.TrimSpace(fileID)
	if fileID == "" {
		return ""
	}
	exp := s.expiryAt(now)
	sig := s.signMaterial(ScopeFilePreview, fileID, exp)
	q := url.Values{}
	q.Set(ParamExp, strconv.FormatInt(exp, 10))
	q.Set(ParamSig, sig)
	return PathPrefix + fileID + "?" + q.Encode()
}

func (s *Signer) Verify(fileID, exp, sig string) bool {
	return s.VerifyAt(ScopeFilePreview, fileID, exp, sig, time.Now())
}

func (s *Signer) VerifyAt(scope, material, exp, sig string, now time.Time) bool {
	s.mu.RLock()
	hasSecret := len(s.secret) > 0
	s.mu.RUnlock()
	if !hasSecret || scope == "" || material == "" || exp == "" || sig == "" {
		return false
	}
	deadline, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || now.Unix() > deadline {
		return false
	}
	want := s.signMaterial(scope, material, deadline)
	return hmac.Equal([]byte(want), []byte(sig))
}

// expiryAt aligns expiry to an hour boundary so repeated renders within the same hour share a stable cacheable URL.
func (s *Signer) expiryAt(now time.Time) int64 {
	s.mu.RLock()
	ttl := s.ttl
	s.mu.RUnlock()
	target := now.UTC().Add(ttl)
	aligned := target.Truncate(time.Hour).Add(time.Hour)
	return aligned.Unix()
}

func (s *Signer) signMaterial(scope, material string, exp int64) string {
	s.mu.RLock()
	key := s.secret
	s.mu.RUnlock()
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(scope + "\n" + material + "\n" + strconv.FormatInt(exp, 10)))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
