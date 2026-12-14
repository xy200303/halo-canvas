package router

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/middleware"
	"github.com/halocanvas/halo-canvas/backend/internal/module/generation"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/response"
	"github.com/shopspring/decimal"
)

// handleNativeLLMProxy is HaloCanvas's thin, zero-translation native LLM pass-through billing gateway.
// Infinite Canvas's local Vercel AI SDK agent natively speaks all 4 vendor protocols:
//   - openai_chat        -> POST /api/v1/chat/completions
//   - openai_responses   -> POST /api/v1/responses
//   - anthropic_messages -> POST /api/v1/messages
//   - gemini_generate    -> POST /api/v1/models/*modelAction & POST /api/v1beta/models/*modelAction
//
// The backend performs ONLY authentication, moderation, CNY wallet pre-hold, same-protocol weighted
// multi-channel failover, real-time byte-for-byte HTTP/SSE streaming, and usage-based CNY settlement.
func handleNativeLLMProxy(c *gin.Context, ct *Container, protocol string) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 8<<20))
	if err != nil || len(rawBody) == 0 {
		response.Fail(c, errs.BadRequest())
		return
	}

	meta, err := parseNativeLLMRequestMeta(protocol, c, rawBody)
	if err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}

	userID := c.GetString(middleware.CtxKeyUserID)
	if err := ct.Content.CheckModeration(c.Request.Context(), userID, meta.lastUserPrompt); err != nil {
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
		ModelKey:  meta.modelKey,
		MediaType: "text",
		Prompt:    meta.fullPromptText,
		MaxTokens: meta.maxOutTokens,
	}, tier, planCode, discount)
	if err != nil {
		response.Fail(c, err)
		return
	}

	taskID := "chat_" + uuid.NewString()
	routes, routeErr := ct.ModelGW.ResolveChatRoutes(c.Request.Context(), meta.modelKey)
	liveRoutes := make([]modelgw.ChatRouteCandidate, 0, len(routes))
	if routeErr == nil {
		for _, rt := range routes {
			if !rt.IsLive {
				continue
			}
			rtProto := strings.TrimSpace(rt.Protocol)
			if rtProto == "" {
				rtProto = "openai_chat"
			}
			if rtProto == protocol {
				liveRoutes = append(liveRoutes, rt)
			}
		}
	}

	if len(liveRoutes) == 0 {
		unconfiguredMsg := "官方模型「" + meta.modelKey + "」尚未在运营后台绑定协议为「" + protocol + "」的真实上游 API Key，请在运营后台「模型管理 -> 渠道管理」配置密钥，或在客户端切换自有模型渠道。"
		if response.Locale(c) == "en-US" {
			unconfiguredMsg = "Official model '" + meta.modelKey + "' has no live upstream channel for protocol '" + protocol + "'. Configure a channel key in Admin or switch to a BYOK model."
		}
		ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
			TaskID:           taskID,
			UserID:           userID,
			MediaType:        "text",
			ModelKey:         meta.modelKey,
			Prompt:           meta.lastUserPrompt,
			Status:           "failed",
			ErrorCode:        "MODEL_CHANNEL_UNCONFIGURED",
			ErrorMessage:     unconfiguredMsg,
			EstimatedYuan:    est.FinalYuan,
			ChargedYuan:      decimal.Zero,
			UpstreamCostYuan: decimal.Zero,
			DiscountRate:     discount,
			PricingMode:      est.PricingMode,
		})
		writeNativeProtocolError(c, protocol, http.StatusServiceUnavailable, "model_channel_unconfigured", unconfiguredMsg)
		return
	}

	if _, err := ct.Billing.HoldBalanceForTask(c.Request.Context(), userID, taskID, est.FinalYuan); err != nil {
		response.Fail(c, err)
		return
	}

	promptTokEst := max(1, utf8.RuneCountInString(meta.fullPromptText))
	settleHold := func(pTok, cTok int, costFactor decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
		charged := est.FinalYuan
		upCost := est.UpstreamCostYuan
		if settled, sErr := ct.ModelGW.SettleTokenCharge(c.Request.Context(), meta.modelKey, discount, pTok, cTok); sErr == nil && settled != nil {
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

	httpc := &http.Client{Timeout: 180 * time.Second}
	attempts := make([]modelgw.RouteAttempt, 0, len(liveRoutes))
	var lastUpstreamStatus int
	var lastUpstreamBody []byte
	var lastUpstreamContentType string

	for _, rt := range liveRoutes {
		started := time.Now()
		forwardedBody := rewriteNativeRequestBody(protocol, rawBody, meta.bodyMap, rt.UpstreamModelID, meta.isStream)
		httpReq, reqErr := buildNativeUpstreamHTTPRequest(c, protocol, rt, meta.geminiAction, forwardedBody)
		if reqErr != nil {
			attempts = append(attempts, modelgw.RouteAttempt{
				ChannelID:   rt.ChannelID,
				ChannelName: rt.ChannelName,
				Protocol:    rt.Protocol,
				Priority:    rt.Priority,
				Weight:      rt.Weight,
				Status:      "failed",
				LatencyMs:   1,
				Error:       reqErr.Error(),
			})
			continue
		}

		resp, doErr := httpc.Do(httpReq)
		lat := max(1, int(time.Since(started).Milliseconds()))
		if doErr != nil {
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
			continue
		}

		if resp.StatusCode >= 300 {
			errBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
			_ = resp.Body.Close()
			lastUpstreamStatus = resp.StatusCode
			lastUpstreamBody = errBytes
			lastUpstreamContentType = resp.Header.Get("Content-Type")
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

		outTxt, pTok, cTok := relayAndSniffNativeResponse(c, resp, protocol, promptTokEst)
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
		charged, upCost := settleHold(pTok, cTok, rt.CostFactor)
		ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
			TaskID:           taskID,
			UserID:           userID,
			MediaType:        "text",
			ModelKey:         meta.modelKey,
			Prompt:           meta.lastUserPrompt,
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

	_ = ct.Billing.ReleaseTaskHold(c.Request.Context(), taskID, "native llm upstream error")
	ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
		TaskID:           taskID,
		UserID:           userID,
		MediaType:        "text",
		ModelKey:         meta.modelKey,
		Prompt:           meta.lastUserPrompt,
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
	if lastUpstreamStatus >= 400 && len(lastUpstreamBody) > 0 {
		ctHeader := lastUpstreamContentType
		if strings.TrimSpace(ctHeader) == "" {
			ctHeader = "application/json; charset=utf-8"
		}
		c.Data(lastUpstreamStatus, ctHeader, lastUpstreamBody)
		return
	}
	writeNativeProtocolError(c, protocol, http.StatusBadGateway, "upstream_unavailable", "all load-balanced upstream channels failed")
}

type nativeLLMRequestMeta struct {
	modelKey       string
	geminiAction   string
	isStream       bool
	maxOutTokens   int
	lastUserPrompt string
	fullPromptText string
	bodyMap        map[string]any
}

func parseNativeLLMRequestMeta(protocol string, c *gin.Context, rawBody []byte) (nativeLLMRequestMeta, error) {
	var bodyMap map[string]any
	if err := json.Unmarshal(rawBody, &bodyMap); err != nil {
		return nativeLLMRequestMeta{}, err
	}

	meta := nativeLLMRequestMeta{bodyMap: bodyMap}

	if protocol == "gemini_generate" {
		rawAction := strings.TrimPrefix(strings.TrimSpace(c.Param("modelAction")), "/")
		if idx := strings.LastIndexByte(rawAction, ':'); idx > 0 {
			meta.modelKey = strings.TrimPrefix(rawAction[:idx], "models/")
			meta.geminiAction = rawAction[idx+1:]
		} else {
			meta.modelKey = strings.TrimPrefix(rawAction, "models/")
			meta.geminiAction = "generateContent"
		}
		meta.isStream = strings.EqualFold(meta.geminiAction, "streamGenerateContent") || strings.EqualFold(c.Query("alt"), "sse")
		if genCfg, ok := bodyMap["generationConfig"].(map[string]any); ok {
			meta.maxOutTokens = asInt(genCfg["maxOutputTokens"])
		}
	} else {
		if mk, ok := bodyMap["model"].(string); ok {
			meta.modelKey = strings.TrimSpace(mk)
		}
		meta.isStream, _ = bodyMap["stream"].(bool)
		for _, k := range []string{"max_completion_tokens", "max_output_tokens", "max_tokens"} {
			if v := asInt(bodyMap[k]); v > 0 {
				meta.maxOutTokens = v
				break
			}
		}
	}
	if meta.modelKey == "" {
		meta.modelKey = "deepseek-v3-storyboard"
	}

	meta.lastUserPrompt, meta.fullPromptText = extractPromptTextsFromNativeBody(bodyMap)
	return meta, nil
}

func extractPromptTextsFromNativeBody(bodyMap map[string]any) (lastUser string, full string) {
	var sb strings.Builder
	appendLine := func(s string) {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			return
		}
		if sb.Len() > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(trimmed)
	}

	// System / Instructions (OpenAI Responses, Anthropic, Gemini)
	if inst, ok := bodyMap["instructions"].(string); ok {
		appendLine(inst)
	}
	appendLine(flattenAnyText(bodyMap["system"]))
	appendLine(flattenAnyText(bodyMap["systemInstruction"]))

	// OpenAI Chat & Anthropic Messages: "messages"
	if msgs, ok := bodyMap["messages"].([]any); ok {
		for _, m := range msgs {
			mm, ok := m.(map[string]any)
			if !ok {
				continue
			}
			role, _ := mm["role"].(string)
			txt := flattenAnyText(mm["content"])
			appendLine(txt)
			if role == "user" && strings.TrimSpace(txt) != "" {
				lastUser = strings.TrimSpace(txt)
			}
		}
	}

	// OpenAI Responses: "input" (string or array of items)
	if inputVal, exists := bodyMap["input"]; exists {
		switch v := inputVal.(type) {
		case string:
			appendLine(v)
			if strings.TrimSpace(v) != "" {
				lastUser = strings.TrimSpace(v)
			}
		case []any:
			for _, item := range v {
				im, ok := item.(map[string]any)
				if !ok {
					continue
				}
				role, _ := im["role"].(string)
				txt := flattenAnyText(im["content"])
				appendLine(txt)
				if (role == "user" || role == "") && strings.TrimSpace(txt) != "" {
					lastUser = strings.TrimSpace(txt)
				}
			}
		}
	}

	// Google Gemini: "contents"
	if contents, ok := bodyMap["contents"].([]any); ok {
		for _, item := range contents {
			cm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			role, _ := cm["role"].(string)
			txt := flattenAnyText(cm["parts"])
			appendLine(txt)
			if (role == "user" || role == "") && strings.TrimSpace(txt) != "" {
				lastUser = strings.TrimSpace(txt)
			}
		}
	}

	full = sb.String()
	if full == "" {
		full = lastUser
	}
	return lastUser, full
}

func flattenAnyText(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case []any:
		var sb strings.Builder
		for _, item := range val {
			if piece := strings.TrimSpace(flattenAnyText(item)); piece != "" {
				if sb.Len() > 0 {
					sb.WriteByte(' ')
				}
				sb.WriteString(piece)
			}
		}
		return sb.String()
	case map[string]any:
		// Never include base64 image/file blobs in token estimation text
		if t, ok := val["text"].(string); ok {
			return t
		}
		if t, ok := val["output"].(string); ok {
			return t
		}
		if t, ok := val["parts"]; ok {
			return flattenAnyText(t)
		}
		return ""
	default:
		return ""
	}
}

func rewriteNativeRequestBody(protocol string, rawBody []byte, bodyMap map[string]any, upstreamModelID string, isStream bool) []byte {
	if protocol == "gemini_generate" {
		// Gemini places the model ID in the URL path; forward client JSON payload untouched!
		return rawBody
	}
	cloned := make(map[string]any, len(bodyMap)+2)
	for k, v := range bodyMap {
		cloned[k] = v
	}
	cloned["model"] = upstreamModelID
	if protocol == "openai_chat" && isStream && cloned["stream_options"] == nil {
		cloned["stream_options"] = map[string]any{"include_usage": true}
	}
	out, err := json.Marshal(cloned)
	if err != nil {
		return rawBody
	}
	return out
}

func buildNativeUpstreamHTTPRequest(
	c *gin.Context,
	protocol string,
	rt modelgw.ChatRouteCandidate,
	geminiAction string,
	forwardedBody []byte,
) (*http.Request, error) {
	base := strings.TrimRight(strings.TrimSpace(rt.BaseURL), "/")
	var endpoint string

	switch protocol {
	case "anthropic_messages":
		if !strings.HasSuffix(strings.ToLower(base), "/v1") {
			base += "/v1"
		}
		endpoint = base + "/messages"

	case "gemini_generate":
		lower := strings.ToLower(base)
		if !strings.HasSuffix(lower, "/v1beta") && !strings.HasSuffix(lower, "/v1") {
			base += "/v1beta"
		}
		upModel := strings.TrimPrefix(strings.TrimSpace(rt.UpstreamModelID), "models/")
		action := geminiAction
		if action == "" {
			action = "generateContent"
		}
		endpoint = base + "/models/" + url.PathEscape(upModel) + ":" + action
		if c.Request != nil && c.Request.URL != nil && c.Request.URL.RawQuery != "" {
			q := c.Request.URL.Query()
			q.Del("key")
			if enc := q.Encode(); enc != "" {
				endpoint += "?" + enc
			}
		}

	case "openai_responses":
		if strings.EqualFold(base, "https://api.openai.com") {
			base += "/v1"
		}
		endpoint = base + "/responses"

	case "openai_chat":
		fallthrough
	default:
		if strings.EqualFold(base, "https://api.openai.com") {
			base += "/v1"
		}
		endpoint = base + "/chat/completions"
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, endpoint, bytes.NewReader(forwardedBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if accept := strings.TrimSpace(c.GetHeader("Accept")); accept != "" {
		req.Header.Set("Accept", accept)
	}

	switch protocol {
	case "anthropic_messages":
		req.Header.Set("x-api-key", rt.APIKey)
		ver := strings.TrimSpace(c.GetHeader("anthropic-version"))
		if ver == "" {
			ver = "2023-06-01"
		}
		req.Header.Set("anthropic-version", ver)
		if beta := strings.TrimSpace(c.GetHeader("anthropic-beta")); beta != "" {
			req.Header.Set("anthropic-beta", beta)
		}
	case "gemini_generate":
		req.Header.Set("x-goog-api-key", rt.APIKey)
	default:
		req.Header.Set("Authorization", "Bearer "+rt.APIKey)
		if oaiBeta := strings.TrimSpace(c.GetHeader("openai-beta")); oaiBeta != "" {
			req.Header.Set("openai-beta", oaiBeta)
		}
	}
	return req, nil
}

// relayAndSniffNativeResponse streams the upstream HTTP response byte-for-byte to the client
// with zero framing alteration while non-intrusively sniffing token usage and output text for billing.
func relayAndSniffNativeResponse(
	c *gin.Context,
	resp *http.Response,
	protocol string,
	promptTokEst int,
) (outText string, pTok int, cTok int) {
	ct := resp.Header.Get("Content-Type")
	if strings.TrimSpace(ct) == "" {
		ct = "application/json; charset=utf-8"
	}
	isSSE := strings.Contains(strings.ToLower(ct), "text/event-stream")

	var textSB strings.Builder

	if !isSSE {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		c.Data(resp.StatusCode, ct, raw)
		sniffNativeJSONUsageAndText(protocol, raw, &textSB, &pTok, &cTok)
		outText = textSB.String()
		if pTok <= 0 {
			pTok = promptTokEst
		}
		if cTok <= 0 {
			cTok = max(1, utf8.RuneCountInString(outText))
		}
		return outText, pTok, cTok
	}

	c.Header("Content-Type", ct)
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(resp.StatusCode)
	flusher, _ := c.Writer.(http.Flusher)

	buf := make([]byte, 16*1024)
	var lineCarry bytes.Buffer

	processLine := func(line []byte) {
		trimmed := bytes.TrimSpace(line)
		if !bytes.HasPrefix(trimmed, []byte("data:")) {
			return
		}
		payload := bytes.TrimSpace(trimmed[5:])
		if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
			return
		}
		sniffNativeJSONUsageAndText(protocol, payload, &textSB, &pTok, &cTok)
	}

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			_, _ = c.Writer.Write(chunk)
			if flusher != nil {
				flusher.Flush()
			}
			_, _ = lineCarry.Write(chunk)
			for {
				data := lineCarry.Bytes()
				nlIdx := bytes.IndexByte(data, '\n')
				if nlIdx < 0 {
					break
				}
				line := make([]byte, nlIdx)
				copy(line, data[:nlIdx])
				lineCarry.Next(nlIdx + 1)
				processLine(line)
			}
		}
		if readErr != nil {
			break
		}
	}
	if lineCarry.Len() > 0 {
		processLine(lineCarry.Bytes())
	}

	outText = textSB.String()
	if pTok <= 0 {
		pTok = promptTokEst
	}
	if cTok <= 0 {
		cTok = max(1, utf8.RuneCountInString(outText))
	}
	return outText, pTok, cTok
}

func sniffNativeJSONUsageAndText(protocol string, rawJSON []byte, textSB *strings.Builder, pTok, cTok *int) {
	switch protocol {
	case "anthropic_messages":
		var evt struct {
			Type    string `json:"type"`
			Message struct {
				Usage struct {
					InputTokens              int `json:"input_tokens"`
					CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
					CacheReadInputTokens     int `json:"cache_read_input_tokens"`
					OutputTokens             int `json:"output_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Delta struct {
				Text string `json:"text"`
			} `json:"delta"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			Usage struct {
				InputTokens              int `json:"input_tokens"`
				CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
				CacheReadInputTokens     int `json:"cache_read_input_tokens"`
				OutputTokens             int `json:"output_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(rawJSON, &evt) != nil {
			return
		}
		if in := evt.Message.Usage.InputTokens + evt.Message.Usage.CacheCreationInputTokens + evt.Message.Usage.CacheReadInputTokens; in > 0 {
			*pTok = in
		}
		if out := evt.Message.Usage.OutputTokens; out > *cTok {
			*cTok = out
		}
		if in := evt.Usage.InputTokens + evt.Usage.CacheCreationInputTokens + evt.Usage.CacheReadInputTokens; in > 0 {
			*pTok = in
		}
		if out := evt.Usage.OutputTokens; out > 0 {
			*cTok = out
		}
		if evt.Delta.Text != "" {
			textSB.WriteString(evt.Delta.Text)
		}
		for _, blk := range evt.Content {
			if blk.Type == "text" && blk.Text != "" {
				textSB.WriteString(blk.Text)
			}
		}

	case "openai_responses":
		var evt struct {
			Type     string `json:"type"`
			Delta    string `json:"delta"`
			Response struct {
				Usage struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
				} `json:"usage"`
			} `json:"response"`
			Usage struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
			Output []struct {
				Type    string `json:"type"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"output"`
		}
		if json.Unmarshal(rawJSON, &evt) != nil {
			return
		}
		if evt.Type == "response.output_text.delta" && evt.Delta != "" {
			textSB.WriteString(evt.Delta)
		}
		if evt.Response.Usage.InputTokens > 0 {
			*pTok = evt.Response.Usage.InputTokens
		}
		if evt.Response.Usage.OutputTokens > 0 {
			*cTok = evt.Response.Usage.OutputTokens
		}
		if evt.Usage.InputTokens > 0 {
			*pTok = evt.Usage.InputTokens
		}
		if evt.Usage.OutputTokens > 0 {
			*cTok = evt.Usage.OutputTokens
		}
		if textSB.Len() == 0 {
			for _, item := range evt.Output {
				for _, cPart := range item.Content {
					if cPart.Text != "" {
						textSB.WriteString(cPart.Text)
					}
				}
			}
		}

	case "gemini_generate":
		var evt struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text    string `json:"text"`
						Thought bool   `json:"thought"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
			UsageMetadata struct {
				PromptTokenCount     int `json:"promptTokenCount"`
				CandidatesTokenCount int `json:"candidatesTokenCount"`
				ThoughtsTokenCount   int `json:"thoughtsTokenCount"`
			} `json:"usageMetadata"`
		}
		if json.Unmarshal(rawJSON, &evt) != nil {
			return
		}
		if evt.UsageMetadata.PromptTokenCount > 0 {
			*pTok = evt.UsageMetadata.PromptTokenCount
		}
		if out := evt.UsageMetadata.CandidatesTokenCount + evt.UsageMetadata.ThoughtsTokenCount; out > 0 {
			*cTok = out
		}
		for _, cand := range evt.Candidates {
			for _, pt := range cand.Content.Parts {
				if !pt.Thought && pt.Text != "" {
					textSB.WriteString(pt.Text)
				}
			}
		}

	default: // openai_chat
		var evt struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(rawJSON, &evt) != nil {
			return
		}
		if evt.Usage.PromptTokens > 0 {
			*pTok = evt.Usage.PromptTokens
		}
		if evt.Usage.CompletionTokens > 0 {
			*cTok = evt.Usage.CompletionTokens
		}
		if len(evt.Choices) > 0 {
			if evt.Choices[0].Delta.Content != "" {
				textSB.WriteString(evt.Choices[0].Delta.Content)
			} else if evt.Choices[0].Message.Content != "" {
				textSB.WriteString(evt.Choices[0].Message.Content)
			}
		}
	}
}

func writeNativeProtocolError(c *gin.Context, protocol string, status int, code, message string) {
	switch protocol {
	case "anthropic_messages":
		c.JSON(status, gin.H{
			"type": "error",
			"error": gin.H{
				"type":    code,
				"message": message,
			},
		})
	case "gemini_generate":
		c.JSON(status, gin.H{
			"error": gin.H{
				"code":    status,
				"status":  strings.ToUpper(code),
				"message": message,
			},
		})
	default:
		c.JSON(status, gin.H{
			"error": gin.H{
				"code":    code,
				"type":    code,
				"message": message,
			},
		})
	}
}

func asInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return 0
	}
}
