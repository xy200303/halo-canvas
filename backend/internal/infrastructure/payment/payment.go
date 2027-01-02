// Package payment implements WeChat Pay V3 Native QR and Alipay Face-to-Face QR收单,
// active order queries, original-route refunds, and cryptographic webhook verification
// using pure Go standard library crypto (RSA-SHA256 + AES-256-GCM, zero bloated external SDKs).
package payment

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"halo-canvas/internal/config"
	"github.com/shopspring/decimal"
)

const (
	ChannelWeChatNative = "wechat_native"
	ChannelAlipayQR     = "alipay_qr"

	AlipayProductModePage      = "page"
	AlipayProductModePrecreate = "precreate"
)

var ErrChannelUnconfigured = errors.New("payment channel not configured")

type CreateQRInput struct {
	OrderNo       string
	Subject       string
	AmountYuan    decimal.Decimal
	Channel       string
	ClientIP      string
	StrictChannel bool
	ExpireAt      time.Time
}

type QRSession struct {
	OrderNo           string   `json:"order_no"`
	PayChannel        string   `json:"pay_channel"`
	CodeURL           string   `json:"code_url"`
	QRSVGDataURL      string   `json:"qr_svg_data_url"`
	AvailableChannels []string `json:"available_channels"`
}

type QueryResult struct {
	Paid        bool
	ChannelTxID string
	RawState    string
	AmountYuan  decimal.Decimal
}

type RefundInput struct {
	OrderNo    string
	RefundNo   string
	TotalYuan  decimal.Decimal
	RefundYuan decimal.Decimal
	Reason     string
}

type RefundResult struct {
	RefundTxID string
	Status     string
}

type WebhookEvent struct {
	OrderNo     string
	PayChannel  string
	ChannelTxID string
	Paid        bool
	AmountYuan  decimal.Decimal
}

type Registry struct {
	wechatCfg  config.WeChatPayConfig
	alipayCfg  config.AlipayConfig
	zpayCfg    config.ZPayConfig
	wxPrivKey  *rsa.PrivateKey
	wxPlatPub  *rsa.PublicKey
	aliPrivKey *rsa.PrivateKey
	aliPubKey  *rsa.PublicKey
	httpClient *http.Client
}

func NewRegistry(wx config.WeChatPayConfig, ali config.AlipayConfig, zpay ...config.ZPayConfig) *Registry {
	var zp config.ZPayConfig
	if len(zpay) > 0 {
		zp = zpay[0]
	}
	reg := &Registry{
		wechatCfg:  wx,
		alipayCfg:  ali,
		zpayCfg:    zp,
		httpClient: &http.Client{Timeout: 12 * time.Second},
	}
	if wx.PrivateKeyPEM != "" {
		if k, err := parseRSAPrivateKey(wx.PrivateKeyPEM); err == nil {
			reg.wxPrivKey = k
		}
	}
	if wx.PlatformPublicKeyPEM != "" {
		if k, err := parseRSAPublicKeyOrCert(wx.PlatformPublicKeyPEM); err == nil {
			reg.wxPlatPub = k
		}
	}
	if ali.PrivateKeyPEM != "" {
		if k, err := parseRSAPrivateKey(ali.PrivateKeyPEM); err == nil {
			reg.aliPrivKey = k
		} else {
			log.Printf("[payment] failed to parse ALIPAY_PRIVATE_KEY_PEM: %v", err)
		}
	}
	if ali.AlipayPublicKeyPEM != "" {
		if k, err := parseRSAPublicKeyOrCert(ali.AlipayPublicKeyPEM); err == nil {
			reg.aliPubKey = k
		} else {
			log.Printf("[payment] failed to parse ALIPAY_PUBLIC_KEY_PEM: %v", err)
		}
	}
	return reg
}

func (r *Registry) WeChatDirectConfigured() bool {
	return r != nil && r.wechatCfg.Configured() && r.wxPrivKey != nil && r.wxPlatPub != nil
}

func (r *Registry) AlipayDirectConfigured() bool {
	return r != nil && r.alipayCfg.Configured() && r.aliPrivKey != nil && r.aliPubKey != nil
}

func (r *Registry) AlipayPageMode() bool {
	return r != nil && strings.EqualFold(strings.TrimSpace(r.alipayCfg.ProductMode), AlipayProductModePage)
}

func (r *Registry) alipayCashierHMAC(orderNo string) []byte {
	secret := strings.TrimSpace(r.alipayCfg.CashierSignSecret)
	if secret == "" {
		secret = "halocanvas-alipay-cashier:" + strings.TrimSpace(r.alipayCfg.AppID)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("alipay-cashier:"))
	mac.Write([]byte(strings.TrimSpace(orderNo)))
	sum := mac.Sum(nil)
	return sum[:16]
}

// SignAlipayCashierURL returns an HMAC-authenticated public cashier entry URL that serves
// an auto-submitting alipay.trade.page.pay form for both mobile Alipay QR scans and PC browsers.
func (r *Registry) SignAlipayCashierURL(orderNo string) string {
	cleanNo := strings.TrimSpace(orderNo)
	base := strings.TrimRight(strings.TrimSpace(r.alipayCfg.AppBaseURL), "/")
	if base == "" {
		if u, err := url.Parse(strings.TrimSpace(r.alipayCfg.NotifyURL)); err == nil && u.Scheme != "" && u.Host != "" {
			base = u.Scheme + "://" + u.Host
		} else {
			base = "http://127.0.0.1:8080"
		}
	}
	sigHex := hex.EncodeToString(r.alipayCashierHMAC(cleanNo))
	return fmt.Sprintf("%s/api/v1/billing/alipay/cashier/%s?sig=%s", base, url.PathEscape(cleanNo), sigHex)
}

func (r *Registry) VerifyAlipayCashierSig(orderNo, sigHex string) bool {
	if r == nil || strings.TrimSpace(orderNo) == "" || strings.TrimSpace(sigHex) == "" {
		return false
	}
	got, err := hex.DecodeString(strings.TrimSpace(sigHex))
	if err != nil {
		return false
	}
	return hmac.Equal(got, r.alipayCashierHMAC(orderNo))
}

func (r *Registry) ZPayConfigured() bool {
	return r != nil && r.zpayCfg.Configured()
}

func (r *Registry) WeChatConfigured() bool {
	return r.WeChatDirectConfigured() || (r != nil && r.zpayCfg.SupportsType("wxpay"))
}

func (r *Registry) AlipayConfigured() bool {
	return r.AlipayDirectConfigured() || (r != nil && r.zpayCfg.SupportsType("alipay"))
}

func RenderQRImageDataURL(codeURL string) string {
	trimmed := strings.TrimSpace(codeURL)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "data:image/") {
		return trimmed
	}
	return RenderQRSVGDataURL(trimmed)
}

func (r *Registry) AvailableChannels() []string {
	out := make([]string, 0, 2)
	if r.AlipayConfigured() {
		out = append(out, ChannelAlipayQR)
	}
	if r.WeChatConfigured() {
		out = append(out, ChannelWeChatNative)
	}
	return out
}

func NormalizeChannel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "wechat", ChannelWeChatNative:
		return ChannelWeChatNative
	default:
		return ChannelAlipayQR
	}
}

func decimalYuanToFen(amountYuan decimal.Decimal) (int64, error) {
	if amountYuan.LessThanOrEqual(decimal.Zero) {
		return 0, errors.New("payment amount must be positive")
	}
	fenDec := amountYuan.Mul(decimal.NewFromInt(100)).Round(0)
	fen := fenDec.IntPart()
	if fen <= 0 {
		return 0, errors.New("payment amount in fen must be >= 1")
	}
	return fen, nil
}

func (r *Registry) CreateQRSession(ctx context.Context, in CreateQRInput) (*QRSession, error) {
	ch := NormalizeChannel(in.Channel)
	if !in.StrictChannel {
		if ch == ChannelWeChatNative && !r.WeChatConfigured() && r.AlipayConfigured() {
			ch = ChannelAlipayQR
		} else if ch == ChannelAlipayQR && !r.AlipayConfigured() && r.WeChatConfigured() {
			ch = ChannelWeChatNative
		}
	}

	avail := r.AvailableChannels()
	switch ch {
	case ChannelWeChatNative:
		if !r.WeChatConfigured() {
			return nil, fmt.Errorf("%w: %s", ErrChannelUnconfigured, ch)
		}
		var (
			codeURL string
			err     error
		)
		if r.WeChatDirectConfigured() {
			codeURL, err = r.wechatCreateNative(ctx, in)
		} else {
			codeURL, err = r.zpayCreateQR(ctx, in, "wxpay")
		}
		if err != nil {
			return nil, err
		}
		return &QRSession{
			OrderNo:           in.OrderNo,
			PayChannel:        ChannelWeChatNative,
			CodeURL:           codeURL,
			QRSVGDataURL:      RenderQRImageDataURL(codeURL),
			AvailableChannels: avail,
		}, nil
	case ChannelAlipayQR:
		if !r.AlipayConfigured() {
			return nil, fmt.Errorf("%w: %s", ErrChannelUnconfigured, ch)
		}
		var (
			codeURL string
			err     error
		)
		if r.AlipayDirectConfigured() {
			if r.AlipayPageMode() {
				codeURL = r.SignAlipayCashierURL(in.OrderNo)
			} else {
				codeURL, err = r.alipayPrecreate(ctx, in)
			}
		} else {
			codeURL, err = r.zpayCreateQR(ctx, in, "alipay")
		}
		if err != nil {
			return nil, err
		}
		return &QRSession{
			OrderNo:           in.OrderNo,
			PayChannel:        ChannelAlipayQR,
			CodeURL:           codeURL,
			QRSVGDataURL:      RenderQRImageDataURL(codeURL),
			AvailableChannels: avail,
		}, nil
	default:
		return nil, fmt.Errorf("%w: %s", ErrChannelUnconfigured, ch)
	}
}

// QueryOrder actively polls the live upstream payment gateway to heal missed/delayed webhooks.
func (r *Registry) QueryOrder(ctx context.Context, payChannel, orderNo string) (*QueryResult, error) {
	ch := NormalizeChannel(payChannel)
	switch ch {
	case ChannelWeChatNative:
		if r.WeChatDirectConfigured() {
			return r.wechatQueryOrder(ctx, orderNo)
		}
		if r.ZPayConfigured() && r.zpayCfg.SupportsType("wxpay") {
			return r.zpayQueryOrder(ctx, orderNo)
		}
		return &QueryResult{Paid: false, RawState: "UNCONFIGURED"}, nil
	case ChannelAlipayQR:
		if r.AlipayDirectConfigured() {
			return r.alipayQueryOrder(ctx, orderNo)
		}
		if r.ZPayConfigured() && r.zpayCfg.SupportsType("alipay") {
			return r.zpayQueryOrder(ctx, orderNo)
		}
		return &QueryResult{Paid: false, RawState: "UNCONFIGURED"}, nil
	default:
		return &QueryResult{Paid: false, RawState: "UNKNOWN"}, nil
	}
}

// CloseOrder closes a pending upstream trade best-effort when an unpaid order is cancelled.
func (r *Registry) CloseOrder(ctx context.Context, payChannel, orderNo string) error {
	ch := NormalizeChannel(payChannel)
	if ch == ChannelAlipayQR && r.AlipayDirectConfigured() {
		return r.alipayCloseOrder(ctx, orderNo)
	}
	return nil
}

// RefundOrder executes an original-route refund on WeChat Pay V3, Alipay, or ZPAY.
func (r *Registry) RefundOrder(ctx context.Context, payChannel, channelTxID string, in RefundInput) (*RefundResult, error) {
	if strings.TrimSpace(channelTxID) == "" {
		return nil, errors.New("missing upstream channel transaction id for live refund")
	}
	ch := NormalizeChannel(payChannel)
	switch ch {
	case ChannelWeChatNative:
		if r.WeChatDirectConfigured() {
			return r.wechatRefundOrder(ctx, in)
		}
		if r.ZPayConfigured() && r.zpayCfg.SupportsType("wxpay") {
			return r.zpayRefundOrder(ctx, channelTxID, in)
		}
		return nil, errors.New("wechat pay credentials required for live refund")
	case ChannelAlipayQR:
		if r.AlipayDirectConfigured() {
			return r.alipayRefundOrder(ctx, in)
		}
		if r.ZPayConfigured() && r.zpayCfg.SupportsType("alipay") {
			return r.zpayRefundOrder(ctx, channelTxID, in)
		}
		return nil, errors.New("alipay credentials required for live refund")
	default:
		return nil, errors.New("unsupported refund channel: " + ch)
	}
}

// ---------------- 1. WeChat Pay V3 Native (RSA-SHA256 + AES-256-GCM) ----------------

func randomHexNonce(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (r *Registry) buildWeChatV3AuthHeader(method, canonicalPath string, body []byte, now time.Time) (string, error) {
	if r.wxPrivKey == nil {
		return "", errors.New("wechat private key not loaded")
	}
	ts := strconv.FormatInt(now.Unix(), 10)
	nonce := randomHexNonce(16)
	msg := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n", method, canonicalPath, ts, nonce, string(body))
	digest := sha256.Sum256([]byte(msg))
	sigBytes, err := rsa.SignPKCS1v15(rand.Reader, r.wxPrivKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	sigB64 := base64.StdEncoding.EncodeToString(sigBytes)
	return fmt.Sprintf(
		`WECHATPAY2-SHA256-RSA2048 mchid="%s",nonce_str="%s",timestamp="%s",serial_no="%s",signature="%s"`,
		r.wechatCfg.MchID,
		nonce,
		ts,
		r.wechatCfg.SerialNo,
		sigB64,
	), nil
}

func (r *Registry) wechatDoV3(ctx context.Context, method, pathWithQuery string, payload any) ([]byte, int, error) {
	var bodyBytes []byte
	if payload != nil {
		var err error
		bodyBytes, err = json.Marshal(payload)
		if err != nil {
			return nil, 0, err
		}
	}
	authHeader, err := r.buildWeChatV3AuthHeader(method, pathWithQuery, bodyBytes, time.Now())
	if err != nil {
		return nil, 0, err
	}
	apiBase := strings.TrimRight(r.wechatCfg.APIBaseURL, "/")
	if apiBase == "" {
		apiBase = "https://api.mch.weixin.qq.com"
	}
	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequestWithContext(ctx, method, apiBase+pathWithQuery, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authHeader)

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return raw, resp.StatusCode, nil
}

func (r *Registry) wechatCreateNative(ctx context.Context, in CreateQRInput) (string, error) {
	fen, err := decimalYuanToFen(in.AmountYuan)
	if err != nil {
		return "", err
	}
	desc := strings.TrimSpace(in.Subject)
	if desc == "" {
		desc = "哈喽画布会员与算力服务"
	}
	body := map[string]any{
		"appid":        r.wechatCfg.AppID,
		"mchid":        r.wechatCfg.MchID,
		"description":  desc,
		"out_trade_no": in.OrderNo,
		"time_expire":  in.ExpireAt.UTC().Format(time.RFC3339),
		"notify_url":   r.wechatCfg.NotifyURL,
		"amount": map[string]any{
			"total":    fen,
			"currency": "CNY",
		},
	}
	raw, status, err := r.wechatDoV3(ctx, http.MethodPost, "/v3/pay/transactions/native", body)
	if err != nil {
		return "", err
	}
	if status >= 300 {
		return "", fmt.Errorf("wechat native HTTP %d: %s", status, string(raw))
	}
	var parsed struct {
		CodeURL string `json:"code_url"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || strings.TrimSpace(parsed.CodeURL) == "" {
		return "", fmt.Errorf("wechat native missing code_url: %s", string(raw))
	}
	return strings.TrimSpace(parsed.CodeURL), nil
}

func (r *Registry) wechatQueryOrder(ctx context.Context, orderNo string) (*QueryResult, error) {
	path := fmt.Sprintf("/v3/pay/transactions/out-trade-no/%s?mchid=%s",
		url.PathEscape(orderNo), url.QueryEscape(r.wechatCfg.MchID))
	raw, status, err := r.wechatDoV3(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("wechat query HTTP %d: %s", status, string(raw))
	}
	var parsed struct {
		AppID         string `json:"appid"`
		MchID         string `json:"mchid"`
		TradeState    string `json:"trade_state"`
		TransactionID string `json:"transaction_id"`
		Amount        struct {
			Total    int64  `json:"total"`
			Currency string `json:"currency"`
		} `json:"amount"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	if expectedAppID := strings.TrimSpace(r.wechatCfg.AppID); expectedAppID != "" && strings.TrimSpace(parsed.AppID) != expectedAppID {
		return nil, fmt.Errorf("wechat query appid mismatch: %s", strings.TrimSpace(parsed.AppID))
	}
	if expectedMchID := strings.TrimSpace(r.wechatCfg.MchID); expectedMchID != "" && strings.TrimSpace(parsed.MchID) != expectedMchID {
		return nil, fmt.Errorf("wechat query mchid mismatch: %s", strings.TrimSpace(parsed.MchID))
	}
	paid := parsed.TradeState == "SUCCESS"
	amtYuan := decimal.NewFromInt(parsed.Amount.Total).Div(decimal.NewFromInt(100))
	if paid && !amtYuan.IsPositive() {
		return nil, errors.New("wechat query paid order missing positive amount.total")
	}
	return &QueryResult{
		Paid:        paid,
		ChannelTxID: parsed.TransactionID,
		RawState:    parsed.TradeState,
		AmountYuan:  amtYuan,
	}, nil
}

func (r *Registry) wechatRefundOrder(ctx context.Context, in RefundInput) (*RefundResult, error) {
	totalFen, err := decimalYuanToFen(in.TotalYuan)
	if err != nil {
		return nil, err
	}
	refundFen, err := decimalYuanToFen(in.RefundYuan)
	if err != nil {
		return nil, err
	}
	refundNo := strings.TrimSpace(in.RefundNo)
	if refundNo == "" {
		refundNo = "RF" + in.OrderNo
	}
	payload := map[string]any{
		"out_trade_no":  in.OrderNo,
		"out_refund_no": refundNo,
		"reason":        strings.TrimSpace(in.Reason),
		"amount": map[string]any{
			"refund":   refundFen,
			"total":    totalFen,
			"currency": "CNY",
		},
	}
	raw, status, err := r.wechatDoV3(ctx, http.MethodPost, "/v3/refund/domestic/refunds", payload)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("wechat refund HTTP %d: %s", status, string(raw))
	}
	var parsed struct {
		RefundID string `json:"refund_id"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	return &RefundResult{
		RefundTxID: parsed.RefundID,
		Status:     parsed.Status,
	}, nil
}

// VerifyWeChatWebhook verifies the WeChat Pay V3 RSA-SHA256 header signature (failing closed if PlatformPublicKeyPEM is absent),
// checks timestamp freshness within ±5 minutes, decrypts the AES-256-GCM ciphertext, and validates appid, mchid, and amount.total.
func (r *Registry) VerifyWeChatWebhook(headers http.Header, rawBody []byte) (*WebhookEvent, error) {
	if r == nil || len(strings.TrimSpace(r.wechatCfg.APIv3Key)) != 32 {
		return nil, errors.New("wechat pay APIv3Key not configured")
	}
	if r.wxPlatPub == nil {
		return nil, errors.New("wechat pay platform public key not configured")
	}
	ts := strings.TrimSpace(headers.Get("Wechatpay-Timestamp"))
	nonce := strings.TrimSpace(headers.Get("Wechatpay-Nonce"))
	sigB64 := strings.TrimSpace(headers.Get("Wechatpay-Signature"))
	if ts == "" || nonce == "" || sigB64 == "" {
		return nil, errors.New("missing wechatpay signature headers")
	}
	tsUnix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid wechatpay timestamp: %w", err)
	}
	skewSec := time.Now().Unix() - tsUnix
	if skewSec < -300 || skewSec > 300 {
		return nil, errors.New("wechatpay timestamp outside 5-minute window")
	}
	sigBytes, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return nil, fmt.Errorf("decode wechatpay signature: %w", err)
	}
	signMsg := fmt.Sprintf("%s\n%s\n%s\n", ts, nonce, string(rawBody))
	digest := sha256.Sum256([]byte(signMsg))
	if err := rsa.VerifyPKCS1v15(r.wxPlatPub, crypto.SHA256, digest[:], sigBytes); err != nil {
		return nil, fmt.Errorf("wechatpay signature verification failed: %w", err)
	}

	var env struct {
		EventType string `json:"event_type"`
		Resource  struct {
			Algorithm      string `json:"algorithm"`
			Ciphertext     string `json:"ciphertext"`
			AssociatedData string `json:"associated_data"`
			Nonce          string `json:"nonce"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(rawBody, &env); err != nil {
		return nil, err
	}
	cipherBytes, err := base64.StdEncoding.DecodeString(env.Resource.Ciphertext)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher([]byte(strings.TrimSpace(r.wechatCfg.APIv3Key)))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(env.Resource.Nonce) != gcm.NonceSize() {
		return nil, errors.New("invalid wechatpay resource nonce size")
	}
	plain, err := gcm.Open(nil, []byte(env.Resource.Nonce), cipherBytes, []byte(env.Resource.AssociatedData))
	if err != nil {
		return nil, fmt.Errorf("decrypt wechatpay AES-256-GCM payload: %w", err)
	}

	var tx struct {
		AppID         string `json:"appid"`
		MchID         string `json:"mchid"`
		OutTradeNo    string `json:"out_trade_no"`
		TransactionID string `json:"transaction_id"`
		TradeState    string `json:"trade_state"`
		Amount        struct {
			Total    int64  `json:"total"`
			Currency string `json:"currency"`
		} `json:"amount"`
	}
	if err := json.Unmarshal(plain, &tx); err != nil {
		return nil, err
	}
	if strings.TrimSpace(tx.OutTradeNo) == "" {
		return nil, errors.New("wechatpay payload missing out_trade_no")
	}
	if expectedAppID := strings.TrimSpace(r.wechatCfg.AppID); expectedAppID != "" && strings.TrimSpace(tx.AppID) != expectedAppID {
		return nil, fmt.Errorf("wechatpay webhook appid mismatch: %s", strings.TrimSpace(tx.AppID))
	}
	if expectedMchID := strings.TrimSpace(r.wechatCfg.MchID); expectedMchID != "" && strings.TrimSpace(tx.MchID) != expectedMchID {
		return nil, fmt.Errorf("wechatpay webhook mchid mismatch: %s", strings.TrimSpace(tx.MchID))
	}
	paid := tx.TradeState == "SUCCESS"
	amtYuan := decimal.NewFromInt(tx.Amount.Total).Div(decimal.NewFromInt(100))
	if paid && !amtYuan.IsPositive() {
		return nil, errors.New("wechatpay paid webhook missing positive amount.total")
	}
	return &WebhookEvent{
		OrderNo:     strings.TrimSpace(tx.OutTradeNo),
		PayChannel:  ChannelWeChatNative,
		ChannelTxID: strings.TrimSpace(tx.TransactionID),
		Paid:        paid,
		AmountYuan:  amtYuan,
	}, nil
}

// ---------------- 2. Alipay Face-to-Face OpenAPI (RSA2 SHA256WithRSA) ----------------

func buildAlipaySignContent(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(params[k])
	}
	return b.String()
}

func (r *Registry) alipayCall(ctx context.Context, method string, bizContent map[string]any, withNotify bool) ([]byte, error) {
	if r.aliPrivKey == nil {
		return nil, errors.New("alipay private key not loaded")
	}
	bizBytes, err := json.Marshal(bizContent)
	if err != nil {
		return nil, err
	}
	params := map[string]string{
		"app_id":      r.alipayCfg.AppID,
		"method":      method,
		"format":      "JSON",
		"charset":     "utf-8",
		"sign_type":   "RSA2",
		"timestamp":   time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05"),
		"version":     "1.0",
		"biz_content": string(bizBytes),
	}
	if withNotify && strings.TrimSpace(r.alipayCfg.NotifyURL) != "" {
		params["notify_url"] = strings.TrimSpace(r.alipayCfg.NotifyURL)
	}
	signStr := buildAlipaySignContent(params)
	digest := sha256.Sum256([]byte(signStr))
	sigBytes, err := rsa.SignPKCS1v15(rand.Reader, r.aliPrivKey, crypto.SHA256, digest[:])
	if err != nil {
		return nil, err
	}
	params["sign"] = base64.StdEncoding.EncodeToString(sigBytes)

	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}
	gw := strings.TrimSpace(r.alipayCfg.GatewayURL)
	if gw == "" {
		gw = "https://openapi.alipay.com/gateway.do"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, gw, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=utf-8")

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("alipay HTTP %d: %s", resp.StatusCode, string(raw))
	}
	return raw, nil
}

func (r *Registry) alipayPrecreate(ctx context.Context, in CreateQRInput) (string, error) {
	subj := strings.TrimSpace(in.Subject)
	if subj == "" {
		subj = "哈喽画布会员与算力服务"
	}
	raw, err := r.alipayCall(ctx, "alipay.trade.precreate", map[string]any{
		"out_trade_no":    in.OrderNo,
		"total_amount":    in.AmountYuan.StringFixed(2),
		"subject":         subj,
		"timeout_express": "15m",
	}, true)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Resp struct {
			Code   string `json:"code"`
			Msg    string `json:"msg"`
			SubMsg string `json:"sub_msg"`
			QRCode string `json:"qr_code"`
		} `json:"alipay_trade_precreate_response"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	if parsed.Resp.Code != "10000" || strings.TrimSpace(parsed.Resp.QRCode) == "" {
		return "", fmt.Errorf("alipay precreate error %s: %s %s", parsed.Resp.Code, parsed.Resp.Msg, parsed.Resp.SubMsg)
	}
	return strings.TrimSpace(parsed.Resp.QRCode), nil
}

// BuildAlipayPagePayHTML constructs a signed HTML auto-submit POST form for Alipay WebPay
// (alipay.trade.page.pay, product_code=FAST_INSTANT_TRADE_PAY).
func (r *Registry) BuildAlipayPagePayHTML(in CreateQRInput) (string, error) {
	if !r.AlipayDirectConfigured() {
		return "", ErrChannelUnconfigured
	}
	if in.AmountYuan.LessThanOrEqual(decimal.Zero) {
		return "", errors.New("payment amount must be positive")
	}
	subj := strings.TrimSpace(in.Subject)
	if subj == "" {
		subj = "哈喽画布会员与算力服务"
	}
	timeoutExpr := "15m"
	if !in.ExpireAt.IsZero() {
		remMin := int(time.Until(in.ExpireAt).Minutes())
		if remMin < 1 {
			remMin = 1
		} else if remMin > 120 {
			remMin = 120
		}
		timeoutExpr = strconv.Itoa(remMin) + "m"
	}
	bizBytes, err := json.Marshal(map[string]any{
		"out_trade_no":    strings.TrimSpace(in.OrderNo),
		"product_code":    "FAST_INSTANT_TRADE_PAY",
		"total_amount":    in.AmountYuan.StringFixed(2),
		"subject":         subj,
		"timeout_express": timeoutExpr,
	})
	if err != nil {
		return "", err
	}
	params := map[string]string{
		"app_id":      strings.TrimSpace(r.alipayCfg.AppID),
		"method":      "alipay.trade.page.pay",
		"format":      "JSON",
		"charset":     "utf-8",
		"sign_type":   "RSA2",
		"timestamp":   time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05"),
		"version":     "1.0",
		"biz_content": string(bizBytes),
	}
	if notifyURL := strings.TrimSpace(r.alipayCfg.NotifyURL); notifyURL != "" {
		params["notify_url"] = notifyURL
	}
	if returnURL := strings.TrimSpace(r.alipayCfg.ReturnURL); returnURL != "" {
		params["return_url"] = returnURL
	}
	signStr := buildAlipaySignContent(params)
	digest := sha256.Sum256([]byte(signStr))
	sigBytes, err := rsa.SignPKCS1v15(rand.Reader, r.aliPrivKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	params["sign"] = base64.StdEncoding.EncodeToString(sigBytes)

	gw := strings.TrimSpace(r.alipayCfg.GatewayURL)
	if gw == "" {
		gw = "https://openapi.alipay.com/gateway.do"
	}
	sep := "?"
	if strings.Contains(gw, "?") {
		sep = "&"
	}
	actionURL := gw + sep + "charset=utf-8"

	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>正在跳转支付宝收银台 · 哈喽画布</title>`)
	b.WriteString(`<style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#0c0c0e;color:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif}.card{max-width:400px;padding:32px 28px;border-radius:18px;background:#16161a;border:1px solid rgba(255,255,255,.08);text-align:center;box-shadow:0 24px 60px rgba(0,0,0,.55)}h1{margin:0 0 10px;font-size:17px;font-weight:600}p{margin:0 0 20px;font-size:13px;color:#a1a1aa;line-height:1.6}button{appearance:none;border:0;border-radius:10px;padding:10px 20px;background:#1677ff;color:#fff;font-size:13px;font-weight:500;cursor:pointer}</style></head><body>`)
	b.WriteString(`<div class="card"><h1>正在连接支付宝安全收银台…</h1><p>订单号：`)
	b.WriteString(html.EscapeString(strings.TrimSpace(in.OrderNo)))
	b.WriteString(` · 应付金额 ¥`)
	b.WriteString(html.EscapeString(in.AmountYuan.StringFixed(2)))
	b.WriteString(`</p><form id="alipay_page_form" name="alipay_page_form" action="`)
	b.WriteString(html.EscapeString(actionURL))
	b.WriteString(`" method="POST">`)
	for _, k := range keys {
		b.WriteString(`<input type="hidden" name="`)
		b.WriteString(html.EscapeString(k))
		b.WriteString(`" value="`)
		b.WriteString(html.EscapeString(params[k]))
		b.WriteString(`"/>`)
	}
	b.WriteString(`<button type="submit">立即前往支付宝付款</button></form></div>`)
	b.WriteString(`<script>document.forms['alipay_page_form'].submit();</script></body></html>`)
	return b.String(), nil
}

func (r *Registry) alipayCloseOrder(ctx context.Context, orderNo string) error {
	raw, err := r.alipayCall(ctx, "alipay.trade.close", map[string]any{
		"out_trade_no": strings.TrimSpace(orderNo),
	}, false)
	if err != nil {
		return err
	}
	var parsed struct {
		Resp struct {
			Code    string `json:"code"`
			SubCode string `json:"sub_code"`
			Msg     string `json:"msg"`
		} `json:"alipay_trade_close_response"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return err
	}
	if parsed.Resp.Code == "10000" || parsed.Resp.SubCode == "ACQ.TRADE_NOT_EXIST" {
		return nil
	}
	return fmt.Errorf("alipay close error %s (%s): %s", parsed.Resp.Code, parsed.Resp.SubCode, parsed.Resp.Msg)
}

func (r *Registry) alipayQueryOrder(ctx context.Context, orderNo string) (*QueryResult, error) {
	raw, err := r.alipayCall(ctx, "alipay.trade.query", map[string]any{
		"out_trade_no": orderNo,
	}, false)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Resp struct {
			Code        string `json:"code"`
			TradeStatus string `json:"trade_status"`
			TradeNo     string `json:"trade_no"`
			TotalAmount string `json:"total_amount"`
		} `json:"alipay_trade_query_response"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	paid := parsed.Resp.Code == "10000" && (parsed.Resp.TradeStatus == "TRADE_SUCCESS" || parsed.Resp.TradeStatus == "TRADE_FINISHED")
	amt, amtErr := decimal.NewFromString(strings.TrimSpace(parsed.Resp.TotalAmount))
	if paid && (amtErr != nil || !amt.IsPositive()) {
		return nil, errors.New("alipay query paid order missing positive total_amount")
	}
	return &QueryResult{
		Paid:        paid,
		ChannelTxID: parsed.Resp.TradeNo,
		RawState:    parsed.Resp.TradeStatus,
		AmountYuan:  amt,
	}, nil
}

func (r *Registry) alipayRefundOrder(ctx context.Context, in RefundInput) (*RefundResult, error) {
	refundNo := strings.TrimSpace(in.RefundNo)
	if refundNo == "" {
		refundNo = "RF" + in.OrderNo
	}
	raw, err := r.alipayCall(ctx, "alipay.trade.refund", map[string]any{
		"out_trade_no":   in.OrderNo,
		"refund_amount":  in.RefundYuan.StringFixed(2),
		"refund_reason":  strings.TrimSpace(in.Reason),
		"out_request_no": refundNo,
	}, false)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Resp struct {
			Code       string `json:"code"`
			Msg        string `json:"msg"`
			SubMsg     string `json:"sub_msg"`
			TradeNo    string `json:"trade_no"`
			FundChange string `json:"fund_change"`
		} `json:"alipay_trade_refund_response"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	if parsed.Resp.Code != "10000" {
		return nil, fmt.Errorf("alipay refund error %s: %s %s", parsed.Resp.Code, parsed.Resp.Msg, parsed.Resp.SubMsg)
	}
	return &RefundResult{
		RefundTxID: parsed.Resp.TradeNo,
		Status:     parsed.Resp.FundChange,
	}, nil
}

// VerifyAlipayWebhook verifies an incoming Alipay asynchronous form notification using RSA2 SHA256WithRSA.
func (r *Registry) VerifyAlipayWebhook(values url.Values) (*WebhookEvent, error) {
	if r == nil || r.aliPubKey == nil {
		return nil, errors.New("alipay public key not configured")
	}
	sigB64 := strings.TrimSpace(values.Get("sign"))
	if sigB64 == "" {
		return nil, errors.New("missing alipay sign field")
	}
	flat := make(map[string]string, len(values))
	for k, arr := range values {
		if k == "sign" || k == "sign_type" || len(arr) == 0 {
			continue
		}
		if arr[0] != "" {
			flat[k] = arr[0]
		}
	}
	content := buildAlipaySignContent(flat)
	sigBytes, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(content))
	if err := rsa.VerifyPKCS1v15(r.aliPubKey, crypto.SHA256, digest[:], sigBytes); err != nil {
		return nil, fmt.Errorf("alipay RSA2 signature verification failed: %w", err)
	}
	orderNo := strings.TrimSpace(values.Get("out_trade_no"))
	if orderNo == "" {
		return nil, errors.New("alipay webhook missing out_trade_no")
	}
	if expectedAppID := strings.TrimSpace(r.alipayCfg.AppID); expectedAppID != "" {
		notifyAppID := strings.TrimSpace(values.Get("app_id"))
		if notifyAppID == "" || notifyAppID != expectedAppID {
			return nil, fmt.Errorf("alipay webhook app_id mismatch: %s", notifyAppID)
		}
	}
	amt, amtErr := decimal.NewFromString(strings.TrimSpace(values.Get("total_amount")))
	tradeStatus := strings.TrimSpace(values.Get("trade_status"))
	paid := tradeStatus == "TRADE_SUCCESS" || tradeStatus == "TRADE_FINISHED"
	if paid && (amtErr != nil || !amt.IsPositive()) {
		return nil, errors.New("alipay webhook invalid or non-positive total_amount")
	}
	return &WebhookEvent{
		OrderNo:     orderNo,
		PayChannel:  ChannelAlipayQR,
		ChannelTxID: strings.TrimSpace(values.Get("trade_no")),
		Paid:        paid,
		AmountYuan:  amt,
	}, nil
}

// ---------------- PEM Key Parsing Helpers ----------------

func wrapBase64PEM(raw, header string) string {
	trimmed := strings.Trim(strings.TrimSpace(raw), `"'`)
	if idx := strings.Index(trimmed, "-----BEGIN"); idx >= 0 {
		// Normalize single-line pasted PEM ("-----BEGIN XXX----- MII... -----END XXX-----")
		endIdx := strings.LastIndex(trimmed, "-----END")
		if endIdx > idx {
			firstDashEnd := strings.Index(trimmed[idx+10:], "-----")
			if firstDashEnd >= 0 {
				hdrEnd := idx + 10 + firstDashEnd + 5
				hdr := trimmed[idx:hdrEnd]
				ftr := trimmed[endIdx:]
				body := strings.NewReplacer(" ", "", "\t", "", "\r", "", "\n", "").Replace(trimmed[hdrEnd:endIdx])
				return hdr + "\n" + body + "\n" + ftr
			}
		}
		return trimmed
	}
	cleanBody := strings.NewReplacer(" ", "", "\t", "", "\r", "", "\n", "").Replace(trimmed)
	var wrapped strings.Builder
	for i := 0; i < len(cleanBody); i += 64 {
		end := i + 64
		if end > len(cleanBody) {
			end = len(cleanBody)
		}
		if i > 0 {
			wrapped.WriteByte('\n')
		}
		wrapped.WriteString(cleanBody[i:end])
	}
	return fmt.Sprintf("-----BEGIN %s-----\n%s\n-----END %s-----", header, wrapped.String(), header)
}

func parseRSAPrivateKey(raw string) (*rsa.PrivateKey, error) {
	pemText := wrapBase64PEM(raw, "PRIVATE KEY")
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, errors.New("invalid RSA private key PEM")
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rk, ok := key.(*rsa.PrivateKey); ok {
			return rk, nil
		}
	}
	if rk, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return rk, nil
	}
	return nil, errors.New("unsupported RSA private key format")
}

func parseRSAPublicKeyOrCert(raw string) (*rsa.PublicKey, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.Contains(trimmed, "BEGIN CERTIFICATE") {
		block, _ := pem.Decode([]byte(trimmed))
		if block == nil {
			return nil, errors.New("invalid certificate PEM")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, err
		}
		if rk, ok := cert.PublicKey.(*rsa.PublicKey); ok {
			return rk, nil
		}
		return nil, errors.New("certificate does not contain RSA public key")
	}
	pemText := wrapBase64PEM(trimmed, "PUBLIC KEY")
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, errors.New("invalid RSA public key PEM")
	}
	if pub, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		if rk, ok := pub.(*rsa.PublicKey); ok {
			return rk, nil
		}
	}
	if rk, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return rk, nil
	}
	return nil, errors.New("unsupported RSA public key format")
}
