package payment

import (
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/shopspring/decimal"
)

func buildZPayMD5Sign(params map[string]string, secretKey string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || k == "sign_type" || v == "" {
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
	b.WriteString(strings.TrimSpace(secretKey))

	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func normalizeClientIPForZPay(rawIP string) string {
	ip := strings.TrimSpace(rawIP)
	if ip == "" || ip == "::1" || ip == "[::1]" {
		return "127.0.0.1"
	}
	return ip
}

func jsonScalarString(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	return strings.Trim(trimmed, `"`)
}

func channelToZPayType(ch string) string {
	if NormalizeChannel(ch) == ChannelWeChatNative {
		return "wxpay"
	}
	return "alipay"
}

func zpayTypeToChannel(rawType string) string {
	switch strings.ToLower(strings.TrimSpace(rawType)) {
	case "wxpay", "wechat", ChannelWeChatNative:
		return ChannelWeChatNative
	default:
		return ChannelAlipayQR
	}
}

func (r *Registry) zpayAPIBase() string {
	base := strings.TrimRight(strings.TrimSpace(r.zpayCfg.APIBase), "/")
	if base == "" {
		return "https://zpayz.cn"
	}
	return base
}

func (r *Registry) zpayCreateQR(ctx context.Context, in CreateQRInput, payType string) (string, error) {
	if !r.ZPayConfigured() {
		return "", ErrChannelUnconfigured
	}
	subj := strings.TrimSpace(in.Subject)
	if subj == "" {
		subj = "哈喽画布会员与算力服务"
	}
	params := map[string]string{
		"pid":          strings.TrimSpace(r.zpayCfg.PID),
		"type":         payType,
		"out_trade_no": strings.TrimSpace(in.OrderNo),
		"notify_url":   strings.TrimSpace(r.zpayCfg.NotifyURL),
		"name":         subj,
		"money":        in.AmountYuan.StringFixed(2),
		"clientip":     normalizeClientIPForZPay(in.ClientIP),
		"device":       "pc",
	}
	if cid := strings.TrimSpace(r.zpayCfg.CID); cid != "" {
		params["cid"] = cid
	}
	params["sign"] = buildZPayMD5Sign(params, r.zpayCfg.Key)
	params["sign_type"] = "MD5"

	form := url.Values{}
	for k, v := range params {
		if v != "" {
			form.Set(k, v)
		}
	}

	endpoint := r.zpayAPIBase() + "/mapi.php"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=utf-8")

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("zpay mapi HTTP %d: %s", resp.StatusCode, string(raw))
	}

	var parsed struct {
		Code      json.RawMessage `json:"code"`
		Msg       string          `json:"msg"`
		TradeNo   string          `json:"trade_no"`
		QRCode    string          `json:"qrcode"`
		URLScheme string          `json:"urlscheme"`
		PayURL    string          `json:"payurl"`
		PayURL2   string          `json:"payurl2"`
		URL       string          `json:"url"`
		Img       string          `json:"img"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("zpay mapi invalid JSON: %w (%s)", err, string(raw))
	}
	if jsonScalarString(parsed.Code) != "1" {
		return "", fmt.Errorf("zpay precreate failed (code=%s): %s", jsonScalarString(parsed.Code), strings.TrimSpace(parsed.Msg))
	}

	for _, candidate := range []string{parsed.QRCode, parsed.PayURL, parsed.PayURL2, parsed.URL, parsed.URLScheme, parsed.Img} {
		if clean := strings.TrimSpace(candidate); clean != "" {
			return clean, nil
		}
	}
	return "", fmt.Errorf("zpay precreate missing qrcode/payurl: %s", string(raw))
}

func (r *Registry) zpayQueryOrder(ctx context.Context, orderNo string) (*QueryResult, error) {
	if !r.ZPayConfigured() {
		return &QueryResult{Paid: false, RawState: "UNCONFIGURED"}, nil
	}
	qs := url.Values{}
	qs.Set("act", "order")
	qs.Set("pid", strings.TrimSpace(r.zpayCfg.PID))
	qs.Set("key", strings.TrimSpace(r.zpayCfg.Key))
	qs.Set("out_trade_no", strings.TrimSpace(orderNo))

	endpoint := r.zpayAPIBase() + "/api.php?" + qs.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("zpay query HTTP %d: %s", resp.StatusCode, string(raw))
	}

	var parsed struct {
		Code        json.RawMessage `json:"code"`
		Status      json.RawMessage `json:"status"`
		TradeStatus string          `json:"trade_status"`
		TradeNo     string          `json:"trade_no"`
		Money       json.RawMessage `json:"money"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	codeStr := jsonScalarString(parsed.Code)
	statusStr := jsonScalarString(parsed.Status)
	ts := strings.ToUpper(strings.TrimSpace(parsed.TradeStatus))

	paid := codeStr == "1" && (statusStr == "1" || ts == "TRADE_SUCCESS" || ts == "TRADE_FINISHED")
	amt, amtErr := decimal.NewFromString(jsonScalarString(parsed.Money))
	if paid && (amtErr != nil || !amt.IsPositive()) {
		return nil, errors.New("zpay query paid order missing positive money")
	}
	rawState := statusStr
	if ts != "" {
		rawState = ts
	}
	return &QueryResult{
		Paid:        paid,
		ChannelTxID: strings.TrimSpace(parsed.TradeNo),
		RawState:    rawState,
		AmountYuan:  amt,
	}, nil
}

func (r *Registry) zpayRefundOrder(ctx context.Context, channelTxID string, in RefundInput) (*RefundResult, error) {
	if !r.ZPayConfigured() {
		return nil, errors.New("zpay credentials required for live refund")
	}
	params := map[string]string{
		"act":          "refund",
		"pid":          strings.TrimSpace(r.zpayCfg.PID),
		"key":          strings.TrimSpace(r.zpayCfg.Key),
		"out_trade_no": strings.TrimSpace(in.OrderNo),
		"money":        in.RefundYuan.StringFixed(2),
	}
	if cleanTx := strings.TrimSpace(channelTxID); cleanTx != "" {
		params["trade_no"] = cleanTx
	}
	params["sign"] = buildZPayMD5Sign(params, r.zpayCfg.Key)
	params["sign_type"] = "MD5"

	form := url.Values{}
	for k, v := range params {
		if v != "" {
			form.Set(k, v)
		}
	}

	endpoint := r.zpayAPIBase() + "/api.php?act=refund"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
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
		return nil, fmt.Errorf("zpay refund HTTP %d: %s", resp.StatusCode, string(raw))
	}

	var parsed struct {
		Code    json.RawMessage `json:"code"`
		Msg     string          `json:"msg"`
		TradeNo string          `json:"trade_no"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	if jsonScalarString(parsed.Code) != "1" {
		return nil, fmt.Errorf("zpay refund error (code=%s): %s", jsonScalarString(parsed.Code), strings.TrimSpace(parsed.Msg))
	}
	txID := strings.TrimSpace(parsed.TradeNo)
	if txID == "" {
		txID = strings.TrimSpace(channelTxID)
	}
	return &RefundResult{
		RefundTxID: txID,
		Status:     "SUCCESS",
	}, nil
}

// VerifyZPayWebhook verifies an incoming ZPAY / E-Pay GET or POST asynchronous notification using constant-time MD5.
func (r *Registry) VerifyZPayWebhook(values url.Values) (*WebhookEvent, error) {
	if !r.ZPayConfigured() {
		return nil, errors.New("zpay credentials not configured")
	}
	gotSign := strings.ToLower(strings.TrimSpace(values.Get("sign")))
	if gotSign == "" {
		return nil, errors.New("missing zpay sign parameter")
	}
	if expectedPID := strings.TrimSpace(r.zpayCfg.PID); expectedPID != "" {
		if strings.TrimSpace(values.Get("pid")) != expectedPID {
			return nil, errors.New("zpay webhook pid mismatch")
		}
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
	expectedSign := buildZPayMD5Sign(flat, r.zpayCfg.Key)
	if subtle.ConstantTimeCompare([]byte(gotSign), []byte(expectedSign)) != 1 {
		return nil, errors.New("zpay MD5 signature verification failed")
	}

	orderNo := strings.TrimSpace(values.Get("out_trade_no"))
	if orderNo == "" {
		return nil, errors.New("zpay webhook missing out_trade_no")
	}
	ts := strings.ToUpper(strings.TrimSpace(values.Get("trade_status")))
	paid := ts == "TRADE_SUCCESS" || ts == "TRADE_FINISHED"
	amt, amtErr := decimal.NewFromString(strings.TrimSpace(values.Get("money")))
	if paid && (amtErr != nil || !amt.IsPositive()) {
		return nil, errors.New("zpay webhook invalid or non-positive money")
	}

	return &WebhookEvent{
		OrderNo:     orderNo,
		PayChannel:  zpayTypeToChannel(values.Get("type")),
		ChannelTxID: strings.TrimSpace(values.Get("trade_no")),
		Paid:        paid,
		AmountYuan:  amt,
	}, nil
}
