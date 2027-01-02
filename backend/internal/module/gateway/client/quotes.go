package client

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	gatewayservice "halo-canvas/internal/module/gateway/service"
	"halo-canvas/internal/shared/netguard"
)

// QuotesClient 实现 gatewayservice.QuoteClient，拉取公开模型成本基准（models.dev / BerriAI LiteLLM / 自定义 New API）并支持缓存命中单价解析。
type QuotesClient struct{}

func NewQuotesClient() *QuotesClient {
	return &QuotesClient{}
}

func (c *QuotesClient) safeClient() (*http.Client, bool) {
	allowPrivate := netguard.AllowPrivateFromEnv()
	return netguard.NewSafeNoRedirectHTTPClient(8*time.Second, allowPrivate), allowPrivate
}

func (c *QuotesClient) FetchBenchmarks(ctx context.Context, source, customURL string, usdToCny decimal.Decimal) ([]gatewayservice.PublicModelBenchmark, error) {
	if !usdToCny.IsPositive() {
		usdToCny = decimal.RequireFromString("7.25")
	}
	src := strings.ToLower(strings.TrimSpace(source))
	var out []gatewayservice.PublicModelBenchmark

	switch src {
	case "models_dev", "models.dev":
		return c.fetchModelsDev(ctx, usdToCny)
	case "litellm":
		return c.fetchLiteLLM(ctx, usdToCny)
	case "custom_newapi", "newapi":
		return c.fetchCustomNewAPI(ctx, customURL, usdToCny)
	default: // hybrid
		if mList, err := c.fetchModelsDev(ctx, usdToCny); err == nil {
			out = append(out, mList...)
		}
		if lList, err := c.fetchLiteLLM(ctx, usdToCny); err == nil {
			out = append(out, lList...)
		}
		if strings.TrimSpace(customURL) != "" {
			if nList, err := c.fetchCustomNewAPI(ctx, customURL, usdToCny); err == nil {
				out = append(out, nList...)
			}
		}
		return out, nil
	}
}

func (c *QuotesClient) fetchModelsDev(ctx context.Context, usdToCny decimal.Decimal) ([]gatewayservice.PublicModelBenchmark, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://models.dev/api.json", nil)
	if err != nil {
		return nil, err
	}
	httpClient, _ := c.safeClient()
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, io.EOF
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	root, err := decodeNumberMap(raw)
	if err != nil {
		return nil, err
	}

	out := make([]gatewayservice.PublicModelBenchmark, 0, 128)
	for provID, provRaw := range root {
		provMap, ok := provRaw.(map[string]any)
		if !ok {
			continue
		}
		vendorName, _ := provMap["name"].(string)
		if vendorName == "" {
			vendorName = provID
		}
		modelsMap, ok := provMap["models"].(map[string]any)
		if !ok {
			continue
		}
		for modID, modRaw := range modelsMap {
			mObj, ok := modRaw.(map[string]any)
			if !ok {
				continue
			}
			costMap, ok := mObj["cost"].(map[string]any)
			if !ok {
				continue
			}
			inUSD, okIn := parseDecimalField(costMap, "input")
			outUSD, okOut := parseDecimalField(costMap, "output")
			if !okIn || !okOut || (!inUSD.IsPositive() && !outUSD.IsPositive()) {
				continue
			}
			var cachedCNYPtr *decimal.Decimal
			if cacheUSD, okCache := parseDecimalField(costMap, "cache_read"); okCache && !cacheUSD.IsNegative() {
				v := cacheUSD.Mul(usdToCny).Round(4)
				cachedCNYPtr = &v
			}
			disp, _ := mObj["name"].(string)
			if disp == "" {
				disp = modID
			}
			proto := "openai_chat"
			if strings.Contains(strings.ToLower(provID), "anthropic") {
				proto = "anthropic_messages"
			} else if strings.Contains(strings.ToLower(provID), "google") {
				proto = "gemini_generate"
			}
			var ctxWin int
			var maxOut int
			if limitMap, ok := mObj["limit"].(map[string]any); ok {
				if cw, okCW := parseDecimalField(limitMap, "context"); okCW && cw.IsPositive() {
					ctxWin = int(cw.IntPart())
				}
				if mo, okMO := parseDecimalField(limitMap, "output"); okMO && mo.IsPositive() {
					maxOut = int(mo.IntPart())
				}
			}
			out = append(out, gatewayservice.PublicModelBenchmark{
				ModelKey:                   strings.ToLower(strings.TrimSpace(modID)),
				Aliases:                    []string{strings.ToLower(provID + "/" + modID)},
				DisplayName:                disp,
				Modality:                   "text",
				Vendor:                     vendorName,
				DefaultProtocol:            proto,
				PricingMode:                "token",
				ContextWindowTokens:        ctxWin,
				MaxOutputTokensCap:         maxOut,
				UpstreamInputCostPerMYuan:  inUSD.Mul(usdToCny).Round(4),
				UpstreamOutputCostPerMYuan: outUSD.Mul(usdToCny).Round(4),
				UpstreamCachedCostPerMYuan: cachedCNYPtr,
				Source:                     "models.dev",
			})
		}
	}
	return out, nil
}

func (c *QuotesClient) fetchLiteLLM(ctx context.Context, usdToCny decimal.Decimal) ([]gatewayservice.PublicModelBenchmark, error) {
	const litellmURL = "https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, litellmURL, nil)
	if err != nil {
		return nil, err
	}
	httpClient, _ := c.safeClient()
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, io.EOF
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, err
	}
	root, err := decodeNumberMap(raw)
	if err != nil {
		return nil, err
	}

	million := decimal.NewFromInt(1_000_000)
	thousand := decimal.NewFromInt(1_000)
	out := make([]gatewayservice.PublicModelBenchmark, 0, 128)

	for modKey, entryRaw := range root {
		if modKey == "sample_spec" {
			continue
		}
		em, ok := entryRaw.(map[string]any)
		if !ok {
			continue
		}
		modeStr, _ := em["mode"].(string)
		vendor, _ := em["litellm_provider"].(string)
		switch modeStr {
		case "image_generation":
			imgUSD, okImg := parseDecimalField(em, "input_cost_per_image")
			if !okImg || !imgUSD.IsPositive() {
				imgUSD, okImg = parseDecimalField(em, "output_cost_per_image")
			}
			if okImg && imgUSD.IsPositive() {
				out = append(out, gatewayservice.PublicModelBenchmark{
					ModelKey:         strings.ToLower(strings.TrimSpace(modKey)),
					DisplayName:      modKey,
					Modality:         "image",
					Vendor:           vendor,
					DefaultProtocol:  "openai_images",
					PricingMode:      "fixed",
					UpstreamCostYuan: imgUSD.Mul(usdToCny).Round(4),
					Source:           "litellm",
				})
			}
		case "audio_speech":
			if chUSD, okCh := parseDecimalField(em, "input_cost_per_character"); okCh && chUSD.IsPositive() {
				perK := chUSD.Mul(thousand).Mul(usdToCny).Round(4)
				out = append(out, gatewayservice.PublicModelBenchmark{
					ModelKey:                  strings.ToLower(strings.TrimSpace(modKey)),
					DisplayName:               modKey,
					Modality:                  "tts",
					Vendor:                    vendor,
					DefaultProtocol:           "openai_speech",
					PricingMode:               "char",
					UpstreamCostPerKCharsYuan: perK,
					UpstreamCostYuan:          perK.Div(decimal.NewFromInt(10)).Round(4),
					Source:                    "litellm",
				})
			}
		case "chat", "":
			inPerTok, okIn := parseDecimalField(em, "input_cost_per_token")
			outPerTok, okOut := parseDecimalField(em, "output_cost_per_token")
			if okIn && okOut && (inPerTok.IsPositive() || outPerTok.IsPositive()) {
				var cachedPtr *decimal.Decimal
				if cTok, okC := parseDecimalField(em, "cache_read_input_token_cost"); okC && !cTok.IsNegative() {
					v := cTok.Mul(million).Mul(usdToCny).Round(4)
					cachedPtr = &v
				}
				var ctxWin int
				var maxOut int
				if cw, okCW := parseDecimalField(em, "max_input_tokens"); okCW && cw.IsPositive() {
					ctxWin = int(cw.IntPart())
				} else if cw, okCW := parseDecimalField(em, "max_tokens"); okCW && cw.IsPositive() {
					ctxWin = int(cw.IntPart())
				}
				if mo, okMO := parseDecimalField(em, "max_output_tokens"); okMO && mo.IsPositive() {
					maxOut = int(mo.IntPart())
				}
				out = append(out, gatewayservice.PublicModelBenchmark{
					ModelKey:                   strings.ToLower(strings.TrimSpace(modKey)),
					DisplayName:                modKey,
					Modality:                   "text",
					Vendor:                     vendor,
					DefaultProtocol:            "openai_chat",
					PricingMode:                "token",
					ContextWindowTokens:        ctxWin,
					MaxOutputTokensCap:         maxOut,
					UpstreamInputCostPerMYuan:  inPerTok.Mul(million).Mul(usdToCny).Round(4),
					UpstreamOutputCostPerMYuan: outPerTok.Mul(million).Mul(usdToCny).Round(4),
					UpstreamCachedCostPerMYuan: cachedPtr,
					Source:                     "litellm",
				})
			}
		}
	}
	return out, nil
}

func (c *QuotesClient) fetchCustomNewAPI(ctx context.Context, pricingURL string, usdToCny decimal.Decimal) ([]gatewayservice.PublicModelBenchmark, error) {
	u := strings.TrimSpace(pricingURL)
	if u == "" {
		return nil, io.EOF
	}
	httpClient, allowPrivate := c.safeClient()
	if err := netguard.ValidateExternalURL(u, allowPrivate); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, io.EOF
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	root, err := decodeNumberMap(raw)
	if err != nil {
		return nil, err
	}
	dataArr, ok := root["data"].([]any)
	if !ok {
		return nil, io.EOF
	}

	groupRatio := decimal.NewFromInt(1)
	if grMap, ok := root["group_ratio"].(map[string]any); ok {
		if defR, hasDef := parseDecimalField(grMap, "default"); hasDef && defR.IsPositive() {
			groupRatio = defR
		}
	}
	basePerMUSD := decimal.NewFromInt(2)
	out := make([]gatewayservice.PublicModelBenchmark, 0, len(dataArr))

	for _, rawItem := range dataArr {
		im, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		mName, _ := im["model_name"].(string)
		if mName == "" {
			continue
		}
		quotaType, _ := parseDecimalField(im, "quota_type")
		modelPrice, hasPrice := parseDecimalField(im, "model_price")
		modelRatio, hasRatio := parseDecimalField(im, "model_ratio")
		compRatio, hasComp := parseDecimalField(im, "completion_ratio")
		if !hasComp || !compRatio.IsPositive() {
			compRatio = decimal.NewFromInt(1)
		}

		if quotaType.Equal(decimal.NewFromInt(1)) && hasPrice && modelPrice.IsPositive() {
			out = append(out, gatewayservice.PublicModelBenchmark{
				ModelKey:         strings.ToLower(strings.TrimSpace(mName)),
				DisplayName:      mName,
				Modality:         "image",
				Vendor:           "NewAPI",
				DefaultProtocol:  "openai_images",
				PricingMode:      "fixed",
				UpstreamCostYuan: modelPrice.Mul(groupRatio).Mul(usdToCny).Round(4),
				Source:           "custom_newapi",
			})
			continue
		}
		if hasRatio && modelRatio.IsPositive() {
			inCNY := modelRatio.Mul(basePerMUSD).Mul(groupRatio).Mul(usdToCny).Round(4)
			outCNY := inCNY.Mul(compRatio).Round(4)
			var cachePtr *decimal.Decimal
			if cacheRatio, hasCache := parseDecimalField(im, "cache_ratio"); hasCache && !cacheRatio.IsNegative() {
				v := inCNY.Mul(cacheRatio).Round(4)
				cachePtr = &v
			}
			out = append(out, gatewayservice.PublicModelBenchmark{
				ModelKey:                   strings.ToLower(strings.TrimSpace(mName)),
				DisplayName:                mName,
				Modality:                   "text",
				Vendor:                     "NewAPI",
				DefaultProtocol:            "openai_chat",
				PricingMode:                "token",
				UpstreamInputCostPerMYuan:  inCNY,
				UpstreamOutputCostPerMYuan: outCNY,
				UpstreamCachedCostPerMYuan: cachePtr,
				Source:                     "custom_newapi",
			})
		}
	}
	return out, nil
}

func decodeNumberMap(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func parseDecimalField(m map[string]any, key string) (decimal.Decimal, bool) {
	raw, ok := m[key]
	if !ok || raw == nil {
		return decimal.Zero, false
	}
	switch v := raw.(type) {
	case json.Number:
		d, err := decimal.NewFromString(v.String())
		return d, err == nil
	case string:
		d, err := decimal.NewFromString(strings.TrimSpace(v))
		return d, err == nil
	default:
		return decimal.Zero, false
	}
}
