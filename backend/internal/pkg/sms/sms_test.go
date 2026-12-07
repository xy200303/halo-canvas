package sms

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
)

func TestSMSSenderFailClosedAndTC3SignatureAndOTPStore(t *testing.T) {
	// 1. Fail-closed when any field is missing
	disabled := NewSender(config.SMSConfig{Enabled: true, SecretID: "ak"})
	if disabled.Enabled() {
		t.Fatalf("expected fail-closed disabled when 6-tuple is incomplete")
	}

	// 2. TC3-HMAC-SHA256 request signing against mock Tencent SMS gateway
	mockSMS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-TC-Action") != "SendSms" || !strings.HasPrefix(r.Header.Get("Authorization"), "TC3-HMAC-SHA256 ") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"Response":{"RequestId":"req-1","SendStatusSet":[{"Code":"Ok","Message":"send success"}]}}`))
	}))
	defer mockSMS.Close()

	sender := NewSenderWithEndpoint(config.SMSConfig{
		Enabled:    true,
		SecretID:   "AKID_TEST",
		SecretKey:  "SK_TEST",
		SdkAppID:   "1400000000",
		SignName:   "哈喽画布",
		TemplateID: "100001",
		Region:     "ap-guangzhou",
	}, mockSMS.URL)

	if !sender.Enabled() {
		t.Fatalf("expected sender enabled with full 6-tuple")
	}
	code, err := GenerateSecureCode()
	if err != nil || len(code) != 6 {
		t.Fatalf("expected 6-digit secure code, got %q err=%v", code, err)
	}
	if err := sender.SendCode("13800138000", code, 5); err != nil {
		t.Fatalf("send code failed: %v", err)
	}

	// 3. OTPStore cooldown & brute-force cap
	store := NewOTPStore()
	now := time.Now()
	store.Save("13800138000", "654321", now)
	if rem := store.CheckCooldown("13800138000", now.Add(15*time.Second)); rem <= 0 {
		t.Fatalf("expected active cooldown, got %d", rem)
	}
	for i := 0; i < MaxVerifyAttempt; i++ {
		if store.Verify("13800138000", "000000", now.Add(10*time.Second)) {
			t.Fatalf("wrong OTP must not verify")
		}
	}
	// 6th try with right code must fail because brute-force protection invalidated the OTP after 5 misses
	if store.Verify("13800138000", "654321", now.Add(11*time.Second)) {
		t.Fatalf("expected OTP invalidated after MaxVerifyAttempt misses")
	}
}
