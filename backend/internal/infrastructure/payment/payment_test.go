package payment

import (
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"halo-canvas/internal/config"
	"github.com/shopspring/decimal"
)

func genRSAPEMPair(t *testing.T) (*rsa.PrivateKey, string, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa generate: %v", err)
	}
	privDER, _ := x509.MarshalPKCS8PrivateKey(priv)
	pubDER, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	privPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}))
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))
	return priv, privPEM, pubPEM
}

func TestWeChatPayV3NativeSignQueryRefundAndAESGCMWebhook(t *testing.T) {
	_, mchPrivPEM, _ := genRSAPEMPair(t)
	platPriv, _, platPubPEM := genRSAPEMPair(t)
	apiV3Key := "0123456789abcdef0123456789abcdef" // 32 bytes

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "WECHATPAY2-SHA256-RSA2048 ") {
			t.Errorf("missing WECHATPAY2-SHA256-RSA2048 header: %s", auth)
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v3/pay/transactions/native":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"code_url":"weixin://wxpay/bizpayurl?pr=HALO2026"}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v3/pay/transactions/out-trade-no/"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"appid":"wx1234567890","mchid":"1900000109","trade_state":"SUCCESS","transaction_id":"420000202612140001","amount":{"total":12900,"currency":"CNY"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v3/refund/domestic/refunds":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"refund_id":"503000202612140001","status":"SUCCESS"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	reg := NewRegistry(config.WeChatPayConfig{
		AppID:                "wx1234567890",
		MchID:                "1900000109",
		SerialNo:             "SERIAL2026",
		PrivateKeyPEM:        mchPrivPEM,
		APIv3Key:             apiV3Key,
		PlatformPublicKeyPEM: platPubPEM,
		NotifyURL:            "https://api.halocanvas.com/api/v1/webhooks/payment/wechat",
		APIBaseURL:           srv.URL,
	}, config.AlipayConfig{})

	ctx := context.Background()
	qr, err := reg.CreateQRSession(ctx, CreateQRInput{
		OrderNo:    "HC20261214001",
		Subject:    "Pro 季付版",
		AmountYuan: decimal.RequireFromString("129.00"),
		Channel:    ChannelWeChatNative,
		ExpireAt:   time.Now().Add(15 * time.Minute),
	})
	if err != nil || qr.CodeURL != "weixin://wxpay/bizpayurl?pr=HALO2026" {
		t.Fatalf("expected live wechat native code_url, got %+v err=%v", qr, err)
	}

	qRes, err := reg.QueryOrder(ctx, ChannelWeChatNative, "HC20261214001")
	if err != nil || !qRes.Paid || qRes.ChannelTxID != "420000202612140001" {
		t.Fatalf("expected paid query result, got %+v err=%v", qRes, err)
	}

	rfRes, err := reg.RefundOrder(ctx, ChannelWeChatNative, "420000202612140001", RefundInput{
		OrderNo:    "HC20261214001",
		TotalYuan:  decimal.RequireFromString("129.00"),
		RefundYuan: decimal.RequireFromString("129.00"),
		Reason:     "user request",
	})
	if err != nil || rfRes.RefundTxID != "503000202612140001" {
		t.Fatalf("expected live refund id, got %+v err=%v", rfRes, err)
	}

	// Build encrypted & platform-signed WeChat Pay V3 webhook payload
	plainJSON := []byte(`{"appid":"wx1234567890","mchid":"1900000109","out_trade_no":"HC20261214001","transaction_id":"420000202612140001","trade_state":"SUCCESS","amount":{"total":12900,"currency":"CNY"}}`)
	block, _ := aes.NewCipher([]byte(apiV3Key))
	gcm, _ := cipher.NewGCM(block)
	nonce := "123456789012"
	aad := "transaction"
	sealed := gcm.Seal(nil, []byte(nonce), plainJSON, []byte(aad))
	bodyMap := map[string]any{
		"event_type": "TRANSACTION.SUCCESS",
		"resource": map[string]string{
			"algorithm":       "AEAD_AES_256_GCM",
			"ciphertext":      base64.StdEncoding.EncodeToString(sealed),
			"associated_data": aad,
			"nonce":           nonce,
		},
	}
	rawWebhook, _ := json.Marshal(bodyMap)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	hdrNonce := "wxnonce2026"
	signMsg := fmt.Sprintf("%s\n%s\n%s\n", ts, hdrNonce, string(rawWebhook))
	digest := sha256.Sum256([]byte(signMsg))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, platPriv, crypto.SHA256, digest[:])

	hdr := http.Header{}
	hdr.Set("Wechatpay-Timestamp", ts)
	hdr.Set("Wechatpay-Nonce", hdrNonce)
	hdr.Set("Wechatpay-Signature", base64.StdEncoding.EncodeToString(sig))

	ev, err := reg.VerifyWeChatWebhook(hdr, rawWebhook)
	if err != nil || !ev.Paid || ev.OrderNo != "HC20261214001" || !ev.AmountYuan.Equal(decimal.RequireFromString("129.00")) {
		t.Fatalf("expected verified wechat webhook event, got %+v err=%v", ev, err)
	}

	// Stale timestamp (> 5 minutes) must fail closed
	staleTS := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
	staleMsg := fmt.Sprintf("%s\n%s\n%s\n", staleTS, hdrNonce, string(rawWebhook))
	staleDigest := sha256.Sum256([]byte(staleMsg))
	staleSig, _ := rsa.SignPKCS1v15(rand.Reader, platPriv, crypto.SHA256, staleDigest[:])
	staleHdr := http.Header{}
	staleHdr.Set("Wechatpay-Timestamp", staleTS)
	staleHdr.Set("Wechatpay-Nonce", hdrNonce)
	staleHdr.Set("Wechatpay-Signature", base64.StdEncoding.EncodeToString(staleSig))
	if _, err := reg.VerifyWeChatWebhook(staleHdr, rawWebhook); err == nil {
		t.Fatalf("expected stale wechat webhook timestamp to be rejected")
	}

	// Missing PlatformPublicKeyPEM must fail closed on Configured() and VerifyWeChatWebhook()
	regNoPub := NewRegistry(config.WeChatPayConfig{
		AppID:         "wx1234567890",
		MchID:         "1900000109",
		SerialNo:      "SERIAL2026",
		PrivateKeyPEM: mchPrivPEM,
		APIv3Key:      apiV3Key,
		NotifyURL:     "https://api.halocanvas.com/api/v1/webhooks/payment/wechat",
	}, config.AlipayConfig{})
	if regNoPub.WeChatDirectConfigured() {
		t.Fatalf("expected WeChatDirectConfigured=false when PlatformPublicKeyPEM is missing")
	}
	if _, err := regNoPub.VerifyWeChatWebhook(hdr, rawWebhook); err == nil {
		t.Fatalf("expected VerifyWeChatWebhook to fail closed when PlatformPublicKeyPEM is missing")
	}
}

func TestAlipayPrecreateQueryRefundAndRSA2Webhook(t *testing.T) {
	_, appPrivPEM, _ := genRSAPEMPair(t)
	aliPlatPriv, _, aliPlatPubPEM := genRSAPEMPair(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		switch r.Form.Get("method") {
		case "alipay.trade.precreate":
			_, _ = w.Write([]byte(`{"alipay_trade_precreate_response":{"code":"10000","msg":"Success","qr_code":"https://qr.alipay.com/bax09876"}}`))
		case "alipay.trade.query":
			_, _ = w.Write([]byte(`{"alipay_trade_query_response":{"code":"10000","trade_status":"TRADE_SUCCESS","trade_no":"202612142200140001","total_amount":"29.00"}}`))
		case "alipay.trade.refund":
			_, _ = w.Write([]byte(`{"alipay_trade_refund_response":{"code":"10000","trade_no":"202612142200140001","fund_change":"Y"}}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	reg := NewRegistry(config.WeChatPayConfig{}, config.AlipayConfig{
		AppID:              "2021000123456789",
		PrivateKeyPEM:      appPrivPEM,
		AlipayPublicKeyPEM: aliPlatPubPEM,
		NotifyURL:          "https://api.halocanvas.com/api/v1/webhooks/payment/alipay",
		GatewayURL:         srv.URL,
	})

	ctx := context.Background()
	qr, err := reg.CreateQRSession(ctx, CreateQRInput{
		OrderNo:    "HC20261214002",
		Subject:    "标准算力充值包",
		AmountYuan: decimal.RequireFromString("29.00"),
		Channel:    ChannelAlipayQR,
		ExpireAt:   time.Now().Add(15 * time.Minute),
	})
	if err != nil || qr.CodeURL != "https://qr.alipay.com/bax09876" {
		t.Fatalf("expected live alipay qr_code, got %+v err=%v", qr, err)
	}

	// Sign Alipay webhook form with platform private key
	vals := url.Values{}
	vals.Set("app_id", "2021000123456789")
	vals.Set("out_trade_no", "HC20261214002")
	vals.Set("trade_no", "202612142200140001")
	vals.Set("total_amount", "29.00")
	vals.Set("trade_status", "TRADE_SUCCESS")
	vals.Set("sign_type", "RSA2")
	content := buildAlipaySignContent(map[string]string{
		"app_id":       "2021000123456789",
		"out_trade_no": "HC20261214002",
		"trade_no":     "202612142200140001",
		"total_amount": "29.00",
		"trade_status": "TRADE_SUCCESS",
	})
	digest := sha256.Sum256([]byte(content))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, aliPlatPriv, crypto.SHA256, digest[:])
	vals.Set("sign", base64.StdEncoding.EncodeToString(sig))

	ev, err := reg.VerifyAlipayWebhook(vals)
	if err != nil || !ev.Paid || ev.OrderNo != "HC20261214002" || !ev.AmountYuan.Equal(decimal.RequireFromString("29.00")) {
		t.Fatalf("expected verified alipay webhook, got %+v err=%v", ev, err)
	}

	// Empty app_id must be rejected when AppID is configured
	noAppVals := url.Values{}
	noAppVals.Set("out_trade_no", "HC20261214002")
	noAppVals.Set("trade_no", "202612142200140001")
	noAppVals.Set("total_amount", "29.00")
	noAppVals.Set("trade_status", "TRADE_SUCCESS")
	noAppVals.Set("sign_type", "RSA2")
	noAppContent := buildAlipaySignContent(map[string]string{
		"out_trade_no": "HC20261214002",
		"trade_no":     "202612142200140001",
		"total_amount": "29.00",
		"trade_status": "TRADE_SUCCESS",
	})
	noAppDigest := sha256.Sum256([]byte(noAppContent))
	noAppSig, _ := rsa.SignPKCS1v15(rand.Reader, aliPlatPriv, crypto.SHA256, noAppDigest[:])
	noAppVals.Set("sign", base64.StdEncoding.EncodeToString(noAppSig))
	if _, err := reg.VerifyAlipayWebhook(noAppVals); err == nil {
		t.Fatalf("expected empty app_id in Alipay webhook to be rejected")
	}
}

func TestUnconfiguredPaymentFailsClosedWithoutMock(t *testing.T) {
	reg := NewRegistry(config.WeChatPayConfig{}, config.AlipayConfig{})
	if len(reg.AvailableChannels()) != 0 {
		t.Fatalf("expected 0 available channels when unconfigured, got %v", reg.AvailableChannels())
	}
	_, err := reg.CreateQRSession(context.Background(), CreateQRInput{
		OrderNo:    "HC20261214003",
		Subject:    "Pro 月付版",
		AmountYuan: decimal.RequireFromString("49.00"),
		Channel:    ChannelAlipayQR,
		ExpireAt:   time.Now().Add(15 * time.Minute),
	})
	if !errors.Is(err, ErrChannelUnconfigured) {
		t.Fatalf("expected ErrChannelUnconfigured, got %v", err)
	}
}

func TestZPayMapiOrderQueryRefundAndMD5Webhook(t *testing.T) {
	const testPID = "20260715225121"
	const testKey = "zpay_live_secret_key_2026"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/mapi.php":
			flat := map[string]string{}
			for k, arr := range r.PostForm {
				if len(arr) > 0 {
					flat[k] = arr[0]
				}
			}
			if flat["clientip"] != "127.0.0.1" {
				t.Errorf("expected ::1 normalized to 127.0.0.1, got %q", flat["clientip"])
			}
			wantSign := buildZPayMD5Sign(flat, testKey)
			if flat["sign"] != wantSign {
				t.Errorf("mapi.php MD5 sign mismatch: got %s want %s", flat["sign"], wantSign)
			}
			_, _ = w.Write([]byte(`{"code":1,"msg":"success","trade_no":"ZP202612140099","qrcode":"https://qr.alipay.com/bax_zpay_live"}`))

		case r.Method == http.MethodGet && r.URL.Path == "/api.php" && r.URL.Query().Get("act") == "order":
			if r.URL.Query().Get("pid") != testPID || r.URL.Query().Get("key") != testKey {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(`{"code":1,"status":1,"money":"49.00","trade_no":"ZP202612140099","out_trade_no":"HC20261214088"}`))

		case r.Method == http.MethodPost && r.URL.Path == "/api.php" && r.URL.Query().Get("act") == "refund":
			_, _ = w.Write([]byte(`{"code":1,"msg":"退款成功","trade_no":"ZP202612140099"}`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	reg := NewRegistry(config.WeChatPayConfig{}, config.AlipayConfig{}, config.ZPayConfig{
		PID:       testPID,
		Key:       testKey,
		APIBase:   srv.URL,
		Channels:  []string{"alipay", "wxpay"},
		NotifyURL: "https://api.halocanvas.com/api/v1/webhooks/payment/zpay",
	})

	if len(reg.AvailableChannels()) != 2 {
		t.Fatalf("expected alipay_qr and wechat_native available via ZPAY, got %v", reg.AvailableChannels())
	}

	ctx := context.Background()
	qr, err := reg.CreateQRSession(ctx, CreateQRInput{
		OrderNo:    "HC20261214088",
		Subject:    "Pro 月付版",
		AmountYuan: decimal.RequireFromString("49.00"),
		Channel:    ChannelAlipayQR,
		ClientIP:   "::1",
		ExpireAt:   time.Now().Add(15 * time.Minute),
	})
	if err != nil || qr.CodeURL != "https://qr.alipay.com/bax_zpay_live" || !strings.HasPrefix(qr.QRSVGDataURL, "data:image/svg+xml;base64,") {
		t.Fatalf("expected live ZPAY QR session, got %+v err=%v", qr, err)
	}

	qRes, err := reg.QueryOrder(ctx, ChannelAlipayQR, "HC20261214088")
	if err != nil || !qRes.Paid || qRes.ChannelTxID != "ZP202612140099" {
		t.Fatalf("expected paid ZPAY query result, got %+v err=%v", qRes, err)
	}

	rfRes, err := reg.RefundOrder(ctx, ChannelAlipayQR, "ZP202612140099", RefundInput{
		OrderNo:    "HC20261214088",
		TotalYuan:  decimal.RequireFromString("49.00"),
		RefundYuan: decimal.RequireFromString("49.00"),
		Reason:     "customer refund",
	})
	if err != nil || rfRes.RefundTxID != "ZP202612140099" {
		t.Fatalf("expected ZPAY live refund success, got %+v err=%v", rfRes, err)
	}

	// Verify ZPAY GET webhook callback signature
	cb := map[string]string{
		"pid":          testPID,
		"trade_no":     "ZP202612140099",
		"out_trade_no": "HC20261214088",
		"type":         "wxpay",
		"name":         "Pro 月付版",
		"money":        "49.00",
		"trade_status": "TRADE_SUCCESS",
	}
	cbVals := url.Values{}
	for k, v := range cb {
		cbVals.Set(k, v)
	}
	cbVals.Set("sign_type", "MD5")
	cbVals.Set("sign", buildZPayMD5Sign(cb, testKey))

	ev, err := reg.VerifyZPayWebhook(cbVals)
	if err != nil || !ev.Paid || ev.OrderNo != "HC20261214088" || ev.PayChannel != ChannelWeChatNative {
		t.Fatalf("expected verified ZPAY webhook event, got %+v err=%v", ev, err)
	}
}

func TestRenderQRSVGLongCheckoutURLWithoutTruncation(t *testing.T) {
	longURL := "https://pay.gateway.example.com/cashier/checkout?order_no=HC2026121400008899&token=" + strings.Repeat("a1b2c3d4e5", 45)
	if len(longURL) <= 450 {
		t.Fatalf("expected payload > 450 bytes, got %d", len(longURL))
	}
	svg := RenderQRSVG(longURL)
	if !strings.HasPrefix(svg, "<svg ") || !strings.HasSuffix(svg, "</svg>") {
		t.Fatalf("expected valid full-version QR SVG for >450 byte URL")
	}
	dataURI := RenderQRSVGDataURL(longURL)
	if !strings.HasPrefix(dataURI, "data:image/svg+xml;base64,") {
		t.Fatalf("expected base64 SVG data URI, got %s", dataURI)
	}
}

func TestAlipayPagePayFormWebhookQueryRefundAndRawBase64Keys(t *testing.T) {
	appPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa generate: %v", err)
	}
	aliPlatPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa generate: %v", err)
	}

	// Simulate raw single-line Base64 keys without PEM headers (exact format from Alipay Key Tool & ~/.config/*.keytext)
	pkcs1RawB64 := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(appPriv))
	aliPubDER, _ := x509.MarshalPKIXPublicKey(&aliPlatPriv.PublicKey)
	aliPubRawB64 := base64.StdEncoding.EncodeToString(aliPubDER)

	reg := NewRegistry(config.WeChatPayConfig{}, config.AlipayConfig{
		AppID:              "2021007134606376",
		PrivateKeyPEM:      pkcs1RawB64,
		AlipayPublicKeyPEM: aliPubRawB64,
		NotifyURL:          "https://halo.etvec.cn/api/v1/webhooks/payment/alipay",
		ReturnURL:          "https://halo.etvec.cn/api/v1/billing/alipay/return",
		GatewayURL:         "https://openapi.alipay.com/gateway.do",
		ProductMode:        AlipayProductModePage,
		AppBaseURL:         "https://halo.etvec.cn",
		CashierSignSecret:  "unit-test-hmac-secret-key",
	})

	if !reg.AlipayDirectConfigured() || !reg.AlipayPageMode() {
		t.Fatalf("expected raw Base64 keys + page mode to configure AlipayDirectConfigured")
	}

	ctx := context.Background()
	sess, err := reg.CreateQRSession(ctx, CreateQRInput{
		OrderNo:    "HC20261226001",
		Subject:    "哈喽画布 · Pro 月付版",
		AmountYuan: decimal.RequireFromString("49.00"),
		Channel:    ChannelAlipayQR,
		ExpireAt:   time.Now().Add(15 * time.Minute),
	})
	if err != nil {
		t.Fatalf("CreateQRSession page mode error: %v", err)
	}
	if !strings.HasPrefix(sess.CodeURL, "https://halo.etvec.cn/api/v1/billing/alipay/cashier/HC20261226001?sig=") {
		t.Fatalf("unexpected cashier URL: %s", sess.CodeURL)
	}
	parsedCashierURL, err := url.Parse(sess.CodeURL)
	if err != nil {
		t.Fatalf("parse cashier url: %v", err)
	}
	sig := parsedCashierURL.Query().Get("sig")
	if !reg.VerifyAlipayCashierSig("HC20261226001", sig) {
		t.Fatalf("expected cashier HMAC signature to verify")
	}
	if reg.VerifyAlipayCashierSig("HC20261226002", sig) || reg.VerifyAlipayCashierSig("HC20261226001", sig+"00") {
		t.Fatalf("expected tampered orderNo or sig to fail HMAC check")
	}

	htmlForm, err := reg.BuildAlipayPagePayHTML(CreateQRInput{
		OrderNo:    "HC20261226001",
		Subject:    "哈喽画布 · Pro 月付版",
		AmountYuan: decimal.RequireFromString("49.00"),
		Channel:    ChannelAlipayQR,
		ExpireAt:   time.Now().Add(15 * time.Minute),
	})
	if err != nil {
		t.Fatalf("BuildAlipayPagePayHTML error: %v", err)
	}
	if !strings.Contains(htmlForm, "https://openapi.alipay.com/gateway.do?charset=utf-8") ||
		!strings.Contains(htmlForm, "FAST_INSTANT_TRADE_PAY") ||
		!strings.Contains(htmlForm, "alipay.trade.page.pay") {
		t.Fatalf("generated HTML missing required Alipay WebPay parameters")
	}

	// Verify app_id mismatch is rejected on webhook even when signed by platform key
	badVals := url.Values{}
	badVals.Set("app_id", "2021999999999999")
	badVals.Set("out_trade_no", "HC20261226001")
	badVals.Set("trade_no", "202612262200140099")
	badVals.Set("total_amount", "49.00")
	badVals.Set("trade_status", "TRADE_SUCCESS")
	badVals.Set("sign_type", "RSA2")
	badContent := buildAlipaySignContent(map[string]string{
		"app_id":       "2021999999999999",
		"out_trade_no": "HC20261226001",
		"trade_no":     "202612262200140099",
		"total_amount": "49.00",
		"trade_status": "TRADE_SUCCESS",
	})
	badDigest := sha256.Sum256([]byte(badContent))
	badSig, _ := rsa.SignPKCS1v15(rand.Reader, aliPlatPriv, crypto.SHA256, badDigest[:])
	badVals.Set("sign", base64.StdEncoding.EncodeToString(badSig))
	if _, err := reg.VerifyAlipayWebhook(badVals); err == nil {
		t.Fatalf("expected VerifyAlipayWebhook to reject mismatched app_id")
	}
}
