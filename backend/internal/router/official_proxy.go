package router

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/middleware"
	"github.com/halocanvas/halo-canvas/backend/internal/module/generation"
	"github.com/halocanvas/halo-canvas/backend/internal/module/iam"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/response"
	"github.com/shopspring/decimal"
)

func grantWelcomeIfNewUser(ctx context.Context, ct *Container, res *iam.AuthResult) {
	if res == nil || !res.IsNewUser {
		return
	}
	welcome := ct.Admin.GetSystemSettings(ctx).NewUserWelcomeYuan
	if welcome.IsPositive() {
		_, _ = ct.Billing.GrantWelcomeBalanceOnce(ctx, res.User.Phone, welcome)
	}
}

var pluginIndexCache = struct {
	mu        sync.RWMutex
	sourceURL string
	payload   []byte
	expiresAt time.Time
}{}

func resolveRelativeAgainstRegistry(base *url.URL, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || base == nil {
		return trimmed
	}
	ref, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	return base.ResolveReference(ref).String()
}

func handlePluginRegistryIndex(c *gin.Context, ct *Container) {
	emptyIndex := []byte(`{"version":1,"plugins":[]}`)
	regURL := strings.TrimSpace(ct.Admin.GetSystemSettings(c.Request.Context()).PluginRegistryURL)
	if regURL == "" {
		c.Data(http.StatusOK, "application/json; charset=utf-8", emptyIndex)
		return
	}

	now := time.Now()
	pluginIndexCache.mu.RLock()
	cachedURL := pluginIndexCache.sourceURL
	cachedBytes := pluginIndexCache.payload
	cachedExp := pluginIndexCache.expiresAt
	pluginIndexCache.mu.RUnlock()

	if cachedURL == regURL && len(cachedBytes) > 0 && now.Before(cachedExp) {
		c.Data(http.StatusOK, "application/json; charset=utf-8", cachedBytes)
		return
	}

	baseParsed, parseErr := url.Parse(regURL)
	if parseErr != nil {
		c.Data(http.StatusOK, "application/json; charset=utf-8", emptyIndex)
		return
	}

	httpc := &http.Client{Timeout: 5 * time.Second}
	req, reqErr := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, regURL, nil)
	if reqErr == nil {
		if resp, doErr := httpc.Do(req); doErr == nil {
			defer resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
				var parsed map[string]any
				if json.Unmarshal(raw, &parsed) == nil && parsed["version"] != nil {
					if pluginsSlice, ok := parsed["plugins"].([]any); ok {
						filtered := make([]any, 0, len(pluginsSlice))
						for _, item := range pluginsSlice {
							pm, ok := item.(map[string]any)
							if !ok {
								continue
							}
							pName, _ := pm["name"].(string)
							pID, _ := pm["id"].(string)
							if pName == "canvas-plugin-webdav-sync" || pID == "webdav-sync" {
								continue
							}
							if iconStr, ok := pm["icon"].(string); ok && iconStr != "" {
								pm["icon"] = resolveRelativeAgainstRegistry(baseParsed, iconStr)
							}
							if versMap, ok := pm["versions"].(map[string]any); ok {
								for _, vObj := range versMap {
									if vm, ok := vObj.(map[string]any); ok {
										if tb, ok := vm["tarball"].(string); ok && tb != "" {
											vm["tarball"] = resolveRelativeAgainstRegistry(baseParsed, tb)
										}
									}
								}
							}
							filtered = append(filtered, pm)
						}
						parsed["plugins"] = filtered
					}
					if normalized, mErr := json.Marshal(parsed); mErr == nil {
						pluginIndexCache.mu.Lock()
						pluginIndexCache.sourceURL = regURL
						pluginIndexCache.payload = normalized
						pluginIndexCache.expiresAt = now.Add(5 * time.Minute)
						pluginIndexCache.mu.Unlock()
						c.Data(http.StatusOK, "application/json; charset=utf-8", normalized)
						return
					}
				}
			}
		}
	}

	// Graceful fallback to last valid snapshot for this URL or empty valid PluginIndex (zero 60s UI hang)
	if cachedURL == regURL && len(cachedBytes) > 0 {
		c.Data(http.StatusOK, "application/json; charset=utf-8", cachedBytes)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", emptyIndex)
}

func handlePromptFeed(c *gin.Context, ct *Container) {
	items, err := ct.Content.GetPromptFeed(c.Request.Context(), response.Locale(c), c.Query("category"), c.Query("q"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	catSeen := make(map[string]bool)
	tagSeen := make(map[string]bool)
	categories := make([]string, 0, 8)
	tags := make([]string, 0, 16)
	for _, it := range items {
		if it.Category != "" && !catSeen[it.Category] {
			catSeen[it.Category] = true
			categories = append(categories, it.Category)
		}
		for _, tg := range it.Tags {
			if tg != "" && !tagSeen[tg] {
				tagSeen[tg] = true
				tags = append(tags, tg)
			}
		}
	}
	response.OK(c, gin.H{
		"items":      items,
		"categories": categories,
		"tags":       tags,
		"total":      len(items),
	})
}

func serveOfficialDemoMedia(c *gin.Context) {
	name := strings.ToLower(c.Param("name"))
	switch {
	case strings.HasSuffix(name, ".png"):
		img := image.NewRGBA(image.Rect(0, 0, 640, 360))
		for y := 0; y < 360; y++ {
			for x := 0; x < 640; x++ {
				r := uint8(18 + (x*24)/640)
				g := uint8(22 + (y*28)/360)
				b := uint8(34 + ((x+y)*42)/1000)
				// Subtle optical cobalt center frame
				if (x == 64 || x == 576) && y >= 54 && y <= 306 || (y == 54 || y == 306) && x >= 64 && x <= 576 {
					r, g, b = 75, 131, 242
				}
				img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
			}
		}
		var buf bytes.Buffer
		_ = png.Encode(&buf, img)
		c.Data(http.StatusOK, "image/png", buf.Bytes())

	case strings.HasSuffix(name, ".wav") || strings.HasSuffix(name, ".mp3"):
		const sampleRate = 24000
		durMs, _ := strconv.Atoi(c.Query("dur_ms"))
		if durMs < 1200 || durMs > 25000 {
			durMs = 2400
		}
		numSamples := (sampleRate * durMs) / 1000
		dataSize := uint32(numSamples * 2)
		var buf bytes.Buffer
		buf.WriteString("RIFF")
		_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataSize))
		buf.WriteString("WAVEfmt ")
		_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate*2))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
		buf.WriteString("data")
		_ = binary.Write(&buf, binary.LittleEndian, dataSize)
		for i := 0; i < numSamples; i++ {
			t := float64(i) / float64(sampleRate)
			env := 0.5 + 0.5*math.Sin(2*math.Pi*3.6*t)
			amp := int16(math.Sin(2*math.Pi*196*t) * 1600 * env)
			_ = binary.Write(&buf, binary.LittleEndian, amp)
		}
		c.Data(http.StatusOK, "audio/wav", buf.Bytes())

	default:
		// Minimal ISO BMFF ftyp + moov header box placeholder when upstream video key is unconfigured
		ftyp := []byte{
			0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p',
			'i', 's', 'o', 'm', 0x00, 0x00, 0x02, 0x00,
			'i', 's', 'o', 'm', 'i', 's', 'o', '2',
		}
		c.Data(http.StatusOK, "video/mp4", ftyp)
	}
}

func handleOfficialChatCompletion(c *gin.Context, ct *Container) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 4<<20))
	if err != nil || len(rawBody) == 0 {
		response.Fail(c, errs.BadRequest())
		return
	}

	var parsed struct {
		Model               string `json:"model"`
		Stream              bool   `json:"stream"`
		MaxTokens           int    `json:"max_tokens"`
		MaxCompletionTokens int    `json:"max_completion_tokens"`
		Messages            []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}

	modelKey := strings.TrimSpace(parsed.Model)
	if modelKey == "" {
		modelKey = "deepseek-v3-storyboard"
	}

	var lastUserPrompt string
	var fullContextBuilder strings.Builder
	for i := 0; i < len(parsed.Messages); i++ {
		var txt string
		switch v := parsed.Messages[i].Content.(type) {
		case string:
			txt = v
		default:
			b, _ := json.Marshal(v)
			txt = string(b)
		}
		fullContextBuilder.WriteString(txt)
		fullContextBuilder.WriteByte('\n')
		if parsed.Messages[i].Role == "user" {
			lastUserPrompt = txt
		}
	}
	fullContextPrompt := strings.TrimSpace(fullContextBuilder.String())
	if fullContextPrompt == "" {
		fullContextPrompt = lastUserPrompt
	}
	reqMaxTokens := parsed.MaxCompletionTokens
	if reqMaxTokens <= 0 {
		reqMaxTokens = parsed.MaxTokens
	}

	userID := c.GetString(middleware.CtxKeyUserID)
	if err := ct.Content.CheckModeration(c.Request.Context(), userID, lastUserPrompt); err != nil {
		response.Fail(c, err)
		return
	}

	sub, _, _, _ := ct.Billing.GetUserSnapshot(c.Request.Context(), userID)
	tier, planCode, discount := 0, "free", "1.00"
	if sub != nil {
		tier, planCode = sub.TierLevel, sub.PlanCode
		plans, _, _ := ct.Billing.ListCatalog(c.Request.Context(), "zh-CN", true)
		for _, p := range plans {
			if p.Code == sub.PlanCode {
				discount = p.Entitlements.ModelDiscountRate
				break
			}
		}
	}

	est, err := ct.ModelGW.EstimateAndAuthorize(c.Request.Context(), modelgw.UnifiedGenRequest{
		ModelKey:  modelKey,
		MediaType: "text",
		Prompt:    fullContextPrompt,
		MaxTokens: reqMaxTokens,
	}, tier, planCode, discount)
	if err != nil {
		response.Fail(c, err)
		return
	}

	taskID := "chat_" + uuid.NewString()
	routes, routeErr := ct.ModelGW.ResolveChatRoutes(c.Request.Context(), modelKey)
	hasLiveCandidate := false
	for _, rt := range routes {
		if rt.IsLive {
			hasLiveCandidate = true
			break
		}
	}
	if routeErr != nil || !hasLiveCandidate {
		unconfiguredMsg := "官方模型「" + modelKey + "」尚未在运营后台绑定真实上游 API Key，请在运营后台「模型管理 -> 渠道管理」填入密钥，或在客户端切换自有模型渠道。"
		if response.Locale(c) == "en-US" {
			unconfiguredMsg = "Official model '" + modelKey + "' has no live upstream API key configured in Web Admin. Please configure a channel key in Admin or switch to a custom BYOK model."
		}
		ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
			TaskID:           taskID,
			UserID:           userID,
			MediaType:        "text",
			ModelKey:         modelKey,
			Prompt:           lastUserPrompt,
			Status:           "failed",
			ErrorCode:        "MODEL_CHANNEL_UNCONFIGURED",
			ErrorMessage:     unconfiguredMsg,
			EstimatedYuan:    est.FinalYuan,
			ChargedYuan:      decimal.Zero,
			UpstreamCostYuan: decimal.Zero,
			DiscountRate:     discount,
			PricingMode:      est.PricingMode,
		})
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": gin.H{
				"code":    "model_channel_unconfigured",
				"type":    "service_unavailable",
				"message": unconfiguredMsg,
			},
		})
		return
	}

	if _, err := ct.Billing.HoldBalanceForTask(c.Request.Context(), userID, taskID, est.FinalYuan); err != nil {
		response.Fail(c, err)
		return
	}

	promptTokEst := max(1, utf8.RuneCountInString(fullContextPrompt))
	settleChatHold := func(pTok, cTok int, costFactor decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
		charged := est.FinalYuan
		upCost := est.UpstreamCostYuan
		if settled, sErr := ct.ModelGW.SettleTokenCharge(c.Request.Context(), modelKey, discount, pTok, cTok); sErr == nil && settled != nil {
			charged = settled.FinalYuan
			upCost = settled.UpstreamCostYuan
			_ = ct.Billing.CaptureTaskHold(c.Request.Context(), taskID, charged)
		} else {
			_ = ct.Billing.CaptureTaskHold(c.Request.Context(), taskID)
		}
		if costFactor.IsPositive() {
			upCost = upCost.Mul(costFactor).Round(6)
		}
		return charged, upCost
	}

	if routeErr == nil && hasLiveCandidate {
		attempts := make([]modelgw.RouteAttempt, 0, len(routes))
		for _, rt := range routes {
			if !rt.IsLive {
				continue
			}
			started := time.Now()
			if rt.Protocol == "anthropic_messages" || rt.Protocol == "gemini_generate" || rt.Protocol == "openai_responses" {
				var (
					ok          bool
					statusCode  int
					outTxt      string
					pTok, cTok  int
					compatErr   error
				)
				switch rt.Protocol {
				case "anthropic_messages":
					ok, statusCode, outTxt, pTok, cTok, compatErr = invokeAnthropicAsOpenAI(c.Request.Context(), c, rt, modelKey, rawBody, promptTokEst)
				case "gemini_generate":
					ok, statusCode, outTxt, pTok, cTok, compatErr = invokeGeminiAsOpenAI(c.Request.Context(), c, rt, modelKey, rawBody, promptTokEst)
				case "openai_responses":
					ok, statusCode, outTxt, pTok, cTok, compatErr = invokeOpenAIResponsesAsOpenAI(c.Request.Context(), c, rt, modelKey, rawBody, promptTokEst)
				}
				lat := max(1, int(time.Since(started).Milliseconds()))
				if ok {
					ct.ModelGW.RecordRouteOutcome(rt.ChannelID, true, lat)
					attempts = append(attempts, modelgw.RouteAttempt{
						ChannelID:   rt.ChannelID,
						ChannelName: rt.ChannelName,
						Protocol:    rt.Protocol,
						Priority:    rt.Priority,
						Weight:      rt.Weight,
						Status:      "succeeded",
						LatencyMs:   lat,
					})
					charged, upCost := settleChatHold(pTok, cTok, rt.CostFactor)
					ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
						TaskID:           taskID,
						UserID:           userID,
						MediaType:        "text",
						ModelKey:         modelKey,
						Prompt:           lastUserPrompt,
						OutputText:       outTxt,
						Status:           "succeeded",
						ChannelID:        rt.ChannelID,
						ChannelName:      rt.ChannelName,
						Protocol:         rt.Protocol,
						UpstreamModelID:  rt.UpstreamModelID,
						LatencyMs:        lat,
						PromptTokens:     pTok,
						CompletionTokens: cTok,
						EstimatedYuan:    est.FinalYuan,
						ChargedYuan:      charged,
						UpstreamCostYuan: upCost,
						DiscountRate:     discount,
						PricingMode:      est.PricingMode,
						RouteAttempts:    attempts,
					})
					return
				}
				errMsg := "HTTP " + strconv.Itoa(statusCode)
				if compatErr != nil {
					errMsg = compatErr.Error()
				}
				ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
				attempts = append(attempts, modelgw.RouteAttempt{
					ChannelID:   rt.ChannelID,
					ChannelName: rt.ChannelName,
					Protocol:    rt.Protocol,
					Priority:    rt.Priority,
					Weight:      rt.Weight,
					Status:      "failed",
					LatencyMs:   lat,
					Error:       errMsg,
				})
				continue
			}

			var bodyMap map[string]any
			_ = json.Unmarshal(rawBody, &bodyMap)
			bodyMap["model"] = rt.UpstreamModelID
			if parsed.Stream && bodyMap["stream_options"] == nil {
				bodyMap["stream_options"] = map[string]any{"include_usage": true}
			}
			forwarded, _ := json.Marshal(bodyMap)

			endpoint := strings.TrimRight(rt.BaseURL, "/") + "/chat/completions"

			httpReq, reqErr := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, endpoint, bytes.NewReader(forwarded))
			if reqErr == nil {
				httpReq.Header.Set("Content-Type", "application/json")
				httpReq.Header.Set("Authorization", "Bearer "+rt.APIKey)
				httpc := &http.Client{Timeout: 120 * time.Second}
				resp, doErr := httpc.Do(httpReq)
				lat := max(1, int(time.Since(started).Milliseconds()))
				if doErr == nil {
					if resp.StatusCode < 300 {
						outTxt, pTok, cTok := streamAndCaptureHTTPResponse(c, resp, promptTokEst)
						_ = resp.Body.Close()

						ct.ModelGW.RecordRouteOutcome(rt.ChannelID, true, lat)
						attempts = append(attempts, modelgw.RouteAttempt{
							ChannelID:   rt.ChannelID,
							ChannelName: rt.ChannelName,
							Protocol:    rt.Protocol,
							Priority:    rt.Priority,
							Weight:      rt.Weight,
							Status:      "succeeded",
							LatencyMs:   lat,
						})
						charged, upCost := settleChatHold(pTok, cTok, rt.CostFactor)
						ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
							TaskID:           taskID,
							UserID:           userID,
							MediaType:        "text",
							ModelKey:         modelKey,
							Prompt:           lastUserPrompt,
							OutputText:       outTxt,
							Status:           "succeeded",
							ChannelID:        rt.ChannelID,
							ChannelName:      rt.ChannelName,
							Protocol:         rt.Protocol,
							UpstreamModelID:  rt.UpstreamModelID,
							LatencyMs:        lat,
							PromptTokens:     pTok,
							CompletionTokens: cTok,
							EstimatedYuan:    est.FinalYuan,
							ChargedYuan:      charged,
							UpstreamCostYuan: upCost,
							DiscountRate:     discount,
							PricingMode:      est.PricingMode,
							RouteAttempts:    attempts,
						})
						return
					}
					_ = resp.Body.Close()
					ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
					attempts = append(attempts, modelgw.RouteAttempt{
						ChannelID:   rt.ChannelID,
						ChannelName: rt.ChannelName,
						Protocol:    rt.Protocol,
						Priority:    rt.Priority,
						Weight:      rt.Weight,
						Status:      "failed",
						LatencyMs:   lat,
						Error:       "HTTP " + strconv.Itoa(resp.StatusCode),
					})
					continue
				}
				ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
				attempts = append(attempts, modelgw.RouteAttempt{
					ChannelID:   rt.ChannelID,
					ChannelName: rt.ChannelName,
					Protocol:    rt.Protocol,
					Priority:    rt.Priority,
					Weight:      rt.Weight,
					Status:      "failed",
					LatencyMs:   lat,
					Error:       doErr.Error(),
				})
			}
		}

		_ = ct.Billing.ReleaseTaskHold(c.Request.Context(), taskID, "chat upstream error")
		ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
			TaskID:           taskID,
			UserID:           userID,
			MediaType:        "text",
			ModelKey:         modelKey,
			Prompt:           lastUserPrompt,
			Status:           "failed",
			ErrorCode:        "ALL_CHANNELS_FAILED",
			ErrorMessage:     "all load-balanced upstream channels failed",
			EstimatedYuan:    est.FinalYuan,
			ChargedYuan:      decimal.Zero,
			UpstreamCostYuan: decimal.Zero,
			DiscountRate:     discount,
			PricingMode:      est.PricingMode,
			RouteAttempts:    attempts,
		})
		response.Fail(c, errs.New(errs.CodeInternal, http.StatusBadGateway, nil))
		return
	}

	// Release balance hold and return explicit OpenAI-format error when no live upstream API key is configured
	_ = ct.Billing.ReleaseTaskHold(c.Request.Context(), taskID, "model channel unconfigured")
	unconfiguredMsg := "官方模型「" + modelKey + "」尚未在运营后台绑定真实上游 API Key，请在运营后台「模型管理 -> 渠道管理」填入密钥，或在客户端切换自有模型渠道。"
	if response.Locale(c) == "en-US" {
		unconfiguredMsg = "Official model '" + modelKey + "' has no live upstream API key configured in Web Admin. Please configure a channel key in Admin or switch to a custom BYOK model."
	}
	ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
		TaskID:           taskID,
		UserID:           userID,
		MediaType:        "text",
		ModelKey:         modelKey,
		Prompt:           lastUserPrompt,
		Status:           "failed",
		ErrorCode:        "MODEL_CHANNEL_UNCONFIGURED",
		ErrorMessage:     unconfiguredMsg,
		EstimatedYuan:    est.FinalYuan,
		ChargedYuan:      decimal.Zero,
		UpstreamCostYuan: decimal.Zero,
		DiscountRate:     discount,
		PricingMode:      est.PricingMode,
	})
	c.JSON(http.StatusServiceUnavailable, gin.H{
		"error": gin.H{
			"code":    "model_channel_unconfigured",
			"type":    "service_unavailable",
			"message": unconfiguredMsg,
		},
	})
}
