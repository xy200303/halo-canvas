package router

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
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
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/storage"
	"github.com/shopspring/decimal"
)

// registerGatewayRoutes mounts HaloCanvas's unified `/gw` transparent billing gateway,
// 100% aligned with Infinite Canvas's unmodified builtinCallScripts across Text, Image, Video, and Audio.
func registerGatewayRoutes(r *gin.Engine, ct *Container) {
	gw := r.Group("/gw", ct.Access.RequireUser())

	// 1. Text & Multimodal Chat / Responses / Messages / Gemini
	gw.POST("/v1/chat/completions", func(c *gin.Context) {
		handleGatewayJSONSync(c, ct, "openai_chat", "/chat/completions")
	})
	gw.POST("/v1/responses", func(c *gin.Context) {
		handleGatewayJSONSync(c, ct, "openai_responses", "/responses")
	})
	gw.POST("/v1/messages", func(c *gin.Context) {
		handleGatewayJSONSync(c, ct, "anthropic_messages", "/messages")
	})
	gw.POST("/v1beta/models/*modelAction", func(c *gin.Context) {
		handleGatewayGeminiPost(c, ct)
	})
	gw.POST("/v1/models/*modelAction", func(c *gin.Context) {
		handleGatewayGeminiPost(c, ct)
	})

	// 2. Native Image Generation & Editing (JSON & multipart/form-data)
	gw.POST("/v1/images/generations", func(c *gin.Context) {
		handleGatewayImages(c, ct, "/images/generations")
	})
	gw.POST("/v1/images/edits", func(c *gin.Context) {
		handleGatewayImages(c, ct, "/images/edits")
	})

	// 3. Native Audio Speech (openai-audio) & Whisper ASR (/v1/audio/transcriptions)
	gw.POST("/v1/audio/speech", func(c *gin.Context) {
		handleGatewayAudioSpeech(c, ct)
	})
	gw.POST("/v1/audio/transcriptions", func(c *gin.Context) {
		handleGatewayAudioTranscriptions(c, ct)
	})

	// 4. Native Two-Phase Async Video Create & Stateless Poll Routes
	registerGatewayVideoRoutes(gw, ct)
}

type multipartPartCopy struct {
	fieldName string
	fileName  string
	header    textproto.MIMEHeader
	data      []byte
}

func parseMultipartParts(contentType string, rawBody []byte) ([]multipartPartCopy, map[string]string, error) {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, nil, err
	}
	boundary := params["boundary"]
	if boundary == "" {
		return nil, nil, errs.BadRequest()
	}
	mr := multipart.NewReader(bytes.NewReader(rawBody), boundary)
	parts := make([]multipartPartCopy, 0, 8)
	fields := make(map[string]string, 8)
	for {
		p, pErr := mr.NextPart()
		if pErr == io.EOF {
			break
		}
		if pErr != nil {
			return nil, nil, pErr
		}
		b, rErr := io.ReadAll(io.LimitReader(p, 32<<20))
		_ = p.Close()
		if rErr != nil {
			return nil, nil, rErr
		}
		fn := p.FormName()
		fileN := p.FileName()
		parts = append(parts, multipartPartCopy{
			fieldName: fn,
			fileName:  fileN,
			header:    p.Header,
			data:      b,
		})
		if fileN == "" && fn != "" {
			fields[fn] = string(b)
		}
	}
	return parts, fields, nil
}

func rebuildMultipartWithUpstreamModel(parts []multipartPartCopy, upstreamModelID string) ([]byte, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	replacedModel := false
	for _, pt := range parts {
		val := pt.data
		if pt.fileName == "" && (pt.fieldName == "model" || pt.fieldName == "model_name") {
			val = []byte(upstreamModelID)
			replacedModel = true
		}
		pw, err := mw.CreatePart(pt.header)
		if err != nil {
			return nil, "", err
		}
		if _, err := pw.Write(val); err != nil {
			return nil, "", err
		}
	}
	if !replacedModel {
		_ = mw.WriteField("model", upstreamModelID)
	}
	_ = mw.Close()
	return buf.Bytes(), mw.FormDataContentType(), nil
}

func resolveCallerTierAndDiscount(ctx context.Context, ct *Container, userID string) (int, string, string) {
	sub, _, _, _ := ct.Billing.GetUserSnapshot(ctx, userID)
	if sub == nil {
		return 0, "free", "1.00"
	}
	plans, _, _ := ct.Billing.ListCatalog(ctx, "zh-CN", true)
	for _, p := range plans {
		if p.Code == sub.PlanCode {
			return sub.TierLevel, sub.PlanCode, p.Entitlements.ModelDiscountRate
		}
	}
	return sub.TierLevel, sub.PlanCode, "1.00"
}

func filterLiveRoutes(routes []modelgw.ChatRouteCandidate, allowedProtocols ...string) []modelgw.ChatRouteCandidate {
	out := make([]modelgw.ChatRouteCandidate, 0, len(routes))
	for _, rt := range routes {
		if !rt.IsLive {
			continue
		}
		if len(allowedProtocols) == 0 {
			out = append(out, rt)
			continue
		}
		p := strings.TrimSpace(rt.Protocol)
		if p == "" {
			p = "openai_chat"
		}
		for _, allow := range allowedProtocols {
			if p == allow {
				out = append(out, rt)
				break
			}
		}
	}
	return out
}

func handleGatewayGeminiPost(c *gin.Context, ct *Container) {
	rawAction := strings.TrimPrefix(strings.TrimSpace(c.Param("modelAction")), "/")
	geminiAction := "generateContent"
	if idx := strings.LastIndexByte(rawAction, ':'); idx > 0 {
		geminiAction = rawAction[idx+1:]
	}
	if strings.EqualFold(geminiAction, "predictLongRunning") {
		handleGatewayGeminiVideoCreate(c, ct)
		return
	}
	handleGatewayJSONSync(c, ct, "gemini_generate", "")
}

func handleGatewayJSONSync(c *gin.Context, ct *Container, wireProtocol, pathSuffix string) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 16<<20))
	if err != nil || len(rawBody) == 0 {
		response.Fail(c, errs.BadRequest())
		return
	}

	meta, err := parseNativeLLMRequestMeta(wireProtocol, c, rawBody)
	if err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}

	userID := c.GetString(middleware.CtxKeyUserID)
	if err := ct.Content.CheckModeration(c.Request.Context(), userID, meta.lastUserPrompt); err != nil {
		response.Fail(c, err)
		return
	}

	mediaType := "text"
	if catItem, ok := ct.ModelGW.GetModel(c.Request.Context(), meta.modelKey); ok && catItem != nil {
		mediaType = catItem.MediaType
	}

	tier, planCode, discount := resolveCallerTierAndDiscount(c.Request.Context(), ct, userID)
	est, err := ct.ModelGW.EstimateAndAuthorize(c.Request.Context(), modelgw.UnifiedGenRequest{
		ModelKey:   meta.modelKey,
		MediaType:  mediaType,
		Prompt:     meta.fullPromptText,
		Resolution: meta.resolution,
		MaxTokens:  meta.maxOutTokens,
	}, tier, planCode, discount)
	if err != nil {
		response.Fail(c, err)
		return
	}

	allowedProtos := []string{wireProtocol}
	switch wireProtocol {
	case "openai_chat":
		allowedProtos = []string{"openai_chat", "openai_chat_image", "openai_chat_audio", "agnes_text"}
	case "openai_responses":
		allowedProtos = []string{"openai_responses", "openai_responses_image"}
	case "gemini_generate":
		allowedProtos = []string{"gemini_generate", "gemini_image"}
	}

	routes, _ := ct.ModelGW.ResolveRoutes(c.Request.Context(), meta.modelKey)
	liveRoutes := filterLiveRoutes(routes, allowedProtos...)
	taskID := "gw_" + uuid.NewString()

	if len(liveRoutes) == 0 {
		writeUnconfiguredAndRecord(c, ct, taskID, userID, mediaType, meta.modelKey, wireProtocol, meta.lastUserPrompt, discount, est)
		return
	}

	if _, err := ct.Billing.HoldBalanceForTask(c.Request.Context(), userID, taskID, est.FinalYuan); err != nil {
		response.Fail(c, err)
		return
	}

	promptTokEst := max(1, utf8.RuneCountInString(meta.fullPromptText))
	httpc := &http.Client{Timeout: 240 * time.Second}
	attempts := make([]modelgw.RouteAttempt, 0, len(liveRoutes))
	var lastStatus int
	var lastBody []byte
	var lastCT string

	for _, rt := range liveRoutes {
		started := time.Now()
		forwarded := rewriteNativeRequestBody(wireProtocol, rawBody, meta.bodyMap, rt.UpstreamModelID, meta.isStream)
		httpReq, reqErr := buildGatewaySyncRequest(c, wireProtocol, pathSuffix, rt, meta.geminiAction, forwarded, "application/json")
		if reqErr != nil {
			continue
		}
		resp, doErr := httpc.Do(httpReq)
		lat := max(1, int(time.Since(started).Milliseconds()))
		if doErr != nil {
			ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, doErr.Error()))
			continue
		}
		if resp.StatusCode >= 300 {
			lastBody, _ = io.ReadAll(io.LimitReader(resp.Body, 256<<10))
			_ = resp.Body.Close()
			lastStatus = resp.StatusCode
			lastCT = resp.Header.Get("Content-Type")
			ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "HTTP "+strconv.Itoa(resp.StatusCode)))
			continue
		}

		outTxt, pTok, cTok := relayAndSniffNativeResponse(c, resp, wireProtocol, promptTokEst)
		_ = resp.Body.Close()

		ct.ModelGW.RecordRouteOutcome(rt.ChannelID, true, lat)
		attempts = append(attempts, succeededAttempt(rt, lat))

		charged := est.FinalYuan
		upCost := est.UpstreamCostYuan
		if est.PricingMode == "token" {
			if settled, sErr := ct.ModelGW.SettleTokenCharge(c.Request.Context(), meta.modelKey, discount, pTok, cTok); sErr == nil && settled != nil {
				charged = settled.FinalYuan
				upCost = settled.UpstreamCostYuan
			}
		}
		_ = ct.Billing.CaptureTaskHold(c.Request.Context(), taskID, charged)
		if rt.CostFactor.IsPositive() {
			upCost = upCost.Mul(rt.CostFactor).Round(6)
		}

		ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
			TaskID:           taskID,
			UserID:           userID,
			MediaType:        mediaType,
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

	releaseAndWriteUpstreamFailure(c, ct, wireProtocol, taskID, userID, mediaType, meta.modelKey, meta.lastUserPrompt, discount, est, attempts, lastStatus, lastCT, lastBody)
}

func handleGatewayImages(c *gin.Context, ct *Container, upstreamSuffix string) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 32<<20))
	if err != nil || len(rawBody) == 0 {
		response.Fail(c, errs.BadRequest())
		return
	}
	reqCT := c.GetHeader("Content-Type")
	isMultipart := strings.HasPrefix(strings.ToLower(strings.TrimSpace(reqCT)), "multipart/form-data")

	var (
		modelKey   string
		prompt     string
		sizeSpec   string
		imageCount = 1
		parts      []multipartPartCopy
		bodyMap    map[string]any
	)

	if isMultipart {
		var fields map[string]string
		parts, fields, err = parseMultipartParts(reqCT, rawBody)
		if err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		modelKey = strings.TrimSpace(fields["model"])
		prompt = strings.TrimSpace(fields["prompt"])
		sizeSpec = strings.TrimSpace(fields["size"])
		if n, nErr := strconv.Atoi(strings.TrimSpace(fields["n"])); nErr == nil && n > 1 {
			imageCount = min(n, 8)
		}
	} else {
		if err := json.Unmarshal(rawBody, &bodyMap); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		modelKey, _ = bodyMap["model"].(string)
		prompt, _ = bodyMap["prompt"].(string)
		sizeSpec, _ = bodyMap["size"].(string)
		if n := asInt(bodyMap["n"]); n > 1 {
			imageCount = min(n, 8)
		}
	}

	userID := c.GetString(middleware.CtxKeyUserID)
	if err := ct.Content.CheckModeration(c.Request.Context(), userID, prompt); err != nil {
		response.Fail(c, err)
		return
	}

	tier, planCode, discount := resolveCallerTierAndDiscount(c.Request.Context(), ct, userID)
	est, err := ct.ModelGW.EstimateAndAuthorize(c.Request.Context(), modelgw.UnifiedGenRequest{
		ModelKey:   modelKey,
		MediaType:  "image",
		Prompt:     prompt,
		Resolution: sizeSpec,
	}, tier, planCode, discount)
	if err != nil {
		response.Fail(c, err)
		return
	}
	countDec := decimal.NewFromInt(int64(imageCount))
	totalHold := est.FinalYuan.Mul(countDec).RoundCeil(6)
	totalUpCost := est.UpstreamCostYuan.Mul(countDec).RoundCeil(6)

	routes, _ := ct.ModelGW.ResolveRoutes(c.Request.Context(), modelKey)
	liveRoutes := filterLiveRoutes(routes, "openai_images", "grok_image", "agnes_image")
	taskID := "img_" + uuid.NewString()

	if len(liveRoutes) == 0 {
		writeUnconfiguredAndRecord(c, ct, taskID, userID, "image", modelKey, "openai_images", prompt, discount, est)
		return
	}

	if _, err := ct.Billing.HoldBalanceForTask(c.Request.Context(), userID, taskID, totalHold); err != nil {
		response.Fail(c, err)
		return
	}

	httpc := &http.Client{Timeout: 300 * time.Second}
	attempts := make([]modelgw.RouteAttempt, 0, len(liveRoutes))
	var lastStatus int
	var lastBody []byte
	var lastCT string

	for _, rt := range liveRoutes {
		started := time.Now()
		var fwdBody []byte
		fwdCT := "application/json"
		if isMultipart {
			var mErr error
			fwdBody, fwdCT, mErr = rebuildMultipartWithUpstreamModel(parts, rt.UpstreamModelID)
			if mErr != nil {
				continue
			}
		} else {
			cloned := make(map[string]any, len(bodyMap)+1)
			for k, v := range bodyMap {
				cloned[k] = v
			}
			cloned["model"] = rt.UpstreamModelID
			fwdBody, _ = json.Marshal(cloned)
		}

		httpReq, reqErr := buildGatewaySyncRequest(c, "openai_images", upstreamSuffix, rt, "", fwdBody, fwdCT)
		if reqErr != nil {
			continue
		}
		resp, doErr := httpc.Do(httpReq)
		lat := max(1, int(time.Since(started).Milliseconds()))
		if doErr != nil {
			ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, doErr.Error()))
			continue
		}
		rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			lastStatus = resp.StatusCode
			lastBody = rawResp
			lastCT = resp.Header.Get("Content-Type")
			ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "HTTP "+strconv.Itoa(resp.StatusCode)))
			continue
		}

		// Cache any ephemeral remote image URLs in data[*].url into 30-day storage
		rewrittenResp, firstCachedURL := cacheImageResponseURLs30d(c.Request.Context(), ct, rawResp)

		ct.ModelGW.RecordRouteOutcome(rt.ChannelID, true, lat)
		attempts = append(attempts, succeededAttempt(rt, lat))
		_ = ct.Billing.CaptureTaskHold(c.Request.Context(), taskID, totalHold)
		upCost := totalUpCost
		if rt.CostFactor.IsPositive() {
			upCost = upCost.Mul(rt.CostFactor).Round(6)
		}
		ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
			TaskID:           taskID,
			UserID:           userID,
			MediaType:        "image",
			ModelKey:         modelKey,
			Prompt:           prompt,
			MediaURL:         firstCachedURL,
			Status:           "succeeded",
			ChannelID:        rt.ChannelID,
			ChannelName:      rt.ChannelName,
			Protocol:         rt.Protocol,
			UpstreamModelID:  rt.UpstreamModelID,
			LatencyMs:        lat,
			EstimatedYuan:    totalHold,
			ChargedYuan:      totalHold,
			UpstreamCostYuan: upCost,
			DiscountRate:     discount,
			PricingMode:      est.PricingMode,
			RouteAttempts:    attempts,
		})

		respCT := resp.Header.Get("Content-Type")
		if strings.TrimSpace(respCT) == "" {
			respCT = "application/json; charset=utf-8"
		}
		c.Data(resp.StatusCode, respCT, rewrittenResp)
		return
	}

	releaseAndWriteUpstreamFailure(c, ct, "openai_images", taskID, userID, "image", modelKey, prompt, discount, est, attempts, lastStatus, lastCT, lastBody)
}

func handleGatewayAudioSpeech(c *gin.Context, ct *Container) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 4<<20))
	if err != nil || len(rawBody) == 0 {
		response.Fail(c, errs.BadRequest())
		return
	}
	var bodyMap map[string]any
	if err := json.Unmarshal(rawBody, &bodyMap); err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}
	modelKey, _ := bodyMap["model"].(string)
	inputText, _ := bodyMap["input"].(string)
	userID := c.GetString(middleware.CtxKeyUserID)

	if err := ct.Content.CheckModeration(c.Request.Context(), userID, inputText); err != nil {
		response.Fail(c, err)
		return
	}

	mediaType := "tts"
	if catItem, ok := ct.ModelGW.GetModel(c.Request.Context(), modelKey); ok && catItem != nil {
		mediaType = catItem.MediaType
	}
	tier, planCode, discount := resolveCallerTierAndDiscount(c.Request.Context(), ct, userID)
	est, err := ct.ModelGW.EstimateAndAuthorize(c.Request.Context(), modelgw.UnifiedGenRequest{
		ModelKey:  modelKey,
		MediaType: mediaType,
		Prompt:    inputText,
	}, tier, planCode, discount)
	if err != nil {
		response.Fail(c, err)
		return
	}

	routes, _ := ct.ModelGW.ResolveRoutes(c.Request.Context(), modelKey)
	liveRoutes := filterLiveRoutes(routes, "openai_speech")
	taskID := "tts_" + uuid.NewString()
	if len(liveRoutes) == 0 {
		writeUnconfiguredAndRecord(c, ct, taskID, userID, mediaType, modelKey, "openai_speech", inputText, discount, est)
		return
	}

	if _, err := ct.Billing.HoldBalanceForTask(c.Request.Context(), userID, taskID, est.FinalYuan); err != nil {
		response.Fail(c, err)
		return
	}

	httpc := &http.Client{Timeout: 120 * time.Second}
	attempts := make([]modelgw.RouteAttempt, 0, len(liveRoutes))
	var lastStatus int
	var lastBody []byte
	var lastCT string

	for _, rt := range liveRoutes {
		started := time.Now()
		cloned := make(map[string]any, len(bodyMap)+1)
		for k, v := range bodyMap {
			cloned[k] = v
		}
		cloned["model"] = rt.UpstreamModelID
		fwdBody, _ := json.Marshal(cloned)

		httpReq, reqErr := buildGatewaySyncRequest(c, "openai_speech", "/audio/speech", rt, "", fwdBody, "application/json")
		if reqErr != nil {
			continue
		}
		resp, doErr := httpc.Do(httpReq)
		lat := max(1, int(time.Since(started).Milliseconds()))
		if doErr != nil {
			ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, doErr.Error()))
			continue
		}
		audioBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			lastStatus = resp.StatusCode
			lastBody = audioBytes
			lastCT = resp.Header.Get("Content-Type")
			ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "HTTP "+strconv.Itoa(resp.StatusCode)))
			continue
		}

		ct.ModelGW.RecordRouteOutcome(rt.ChannelID, true, lat)
		attempts = append(attempts, succeededAttempt(rt, lat))
		_ = ct.Billing.CaptureTaskHold(c.Request.Context(), taskID, est.FinalYuan)
		upCost := est.UpstreamCostYuan
		if rt.CostFactor.IsPositive() {
			upCost = upCost.Mul(rt.CostFactor).Round(6)
		}
		ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
			TaskID:           taskID,
			UserID:           userID,
			MediaType:        mediaType,
			ModelKey:         modelKey,
			Prompt:           inputText,
			Status:           "succeeded",
			ChannelID:        rt.ChannelID,
			ChannelName:      rt.ChannelName,
			Protocol:         rt.Protocol,
			UpstreamModelID:  rt.UpstreamModelID,
			LatencyMs:        lat,
			CharCount:        utf8.RuneCountInString(inputText),
			EstimatedYuan:    est.FinalYuan,
			ChargedYuan:      est.FinalYuan,
			UpstreamCostYuan: upCost,
			DiscountRate:     discount,
			PricingMode:      est.PricingMode,
			RouteAttempts:    attempts,
		})

		respCT := resp.Header.Get("Content-Type")
		if strings.TrimSpace(respCT) == "" {
			respCT = "audio/mpeg"
		}
		c.Data(resp.StatusCode, respCT, audioBytes)
		return
	}

	releaseAndWriteUpstreamFailure(c, ct, "openai_speech", taskID, userID, mediaType, modelKey, inputText, discount, est, attempts, lastStatus, lastCT, lastBody)
}

func handleGatewayAudioTranscriptions(c *gin.Context, ct *Container) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 32<<20))
	if err != nil || len(rawBody) == 0 {
		response.Fail(c, errs.BadRequest())
		return
	}
	parts, fields, err := parseMultipartParts(c.GetHeader("Content-Type"), rawBody)
	if err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}
	modelKey := strings.TrimSpace(fields["model"])
	userID := c.GetString(middleware.CtxKeyUserID)

	tier, planCode, discount := resolveCallerTierAndDiscount(c.Request.Context(), ct, userID)
	est, err := ct.ModelGW.EstimateAndAuthorize(c.Request.Context(), modelgw.UnifiedGenRequest{
		ModelKey:  modelKey,
		MediaType: "asr",
		Prompt:    "audio_transcription",
	}, tier, planCode, discount)
	if err != nil {
		response.Fail(c, err)
		return
	}

	routes, _ := ct.ModelGW.ResolveRoutes(c.Request.Context(), modelKey)
	liveRoutes := filterLiveRoutes(routes, "openai_transcriptions")
	taskID := "asr_" + uuid.NewString()
	if len(liveRoutes) == 0 {
		writeUnconfiguredAndRecord(c, ct, taskID, userID, "asr", modelKey, "openai_transcriptions", "audio_transcription", discount, est)
		return
	}

	if _, err := ct.Billing.HoldBalanceForTask(c.Request.Context(), userID, taskID, est.FinalYuan); err != nil {
		response.Fail(c, err)
		return
	}

	httpc := &http.Client{Timeout: 120 * time.Second}
	attempts := make([]modelgw.RouteAttempt, 0, len(liveRoutes))
	var lastStatus int
	var lastBody []byte
	var lastCT string

	for _, rt := range liveRoutes {
		started := time.Now()
		fwdBody, fwdCT, mErr := rebuildMultipartWithUpstreamModel(parts, rt.UpstreamModelID)
		if mErr != nil {
			continue
		}
		httpReq, reqErr := buildGatewaySyncRequest(c, "openai_transcriptions", "/audio/transcriptions", rt, "", fwdBody, fwdCT)
		if reqErr != nil {
			continue
		}
		resp, doErr := httpc.Do(httpReq)
		lat := max(1, int(time.Since(started).Milliseconds()))
		if doErr != nil {
			ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, doErr.Error()))
			continue
		}
		rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			lastStatus = resp.StatusCode
			lastBody = rawResp
			lastCT = resp.Header.Get("Content-Type")
			ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "HTTP "+strconv.Itoa(resp.StatusCode)))
			continue
		}

		var parsed struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal(rawResp, &parsed)

		ct.ModelGW.RecordRouteOutcome(rt.ChannelID, true, lat)
		attempts = append(attempts, succeededAttempt(rt, lat))
		_ = ct.Billing.CaptureTaskHold(c.Request.Context(), taskID, est.FinalYuan)
		upCost := est.UpstreamCostYuan
		if rt.CostFactor.IsPositive() {
			upCost = upCost.Mul(rt.CostFactor).Round(6)
		}
		ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
			TaskID:           taskID,
			UserID:           userID,
			MediaType:        "asr",
			ModelKey:         modelKey,
			Prompt:           "audio_transcription",
			OutputText:       parsed.Text,
			Status:           "succeeded",
			ChannelID:        rt.ChannelID,
			ChannelName:      rt.ChannelName,
			Protocol:         rt.Protocol,
			UpstreamModelID:  rt.UpstreamModelID,
			LatencyMs:        lat,
			EstimatedYuan:    est.FinalYuan,
			ChargedYuan:      est.FinalYuan,
			UpstreamCostYuan: upCost,
			DiscountRate:     discount,
			PricingMode:      est.PricingMode,
			RouteAttempts:    attempts,
		})

		respCT := resp.Header.Get("Content-Type")
		if strings.TrimSpace(respCT) == "" {
			respCT = "application/json; charset=utf-8"
		}
		c.Data(resp.StatusCode, respCT, rawResp)
		return
	}

	releaseAndWriteUpstreamFailure(c, ct, "openai_transcriptions", taskID, userID, "asr", modelKey, "audio_transcription", discount, est, attempts, lastStatus, lastCT, lastBody)
}

func buildGatewaySyncRequest(
	c *gin.Context,
	protocol, pathSuffix string,
	rt modelgw.ChatRouteCandidate,
	geminiAction string,
	body []byte,
	contentType string,
) (*http.Request, error) {
	base := strings.TrimRight(strings.TrimSpace(rt.BaseURL), "/")
	var endpoint string

	switch protocol {
	case "anthropic_messages":
		if !strings.HasSuffix(strings.ToLower(base), "/v1") {
			base += "/v1"
		}
		endpoint = base + "/messages"

	case "gemini_generate", "gemini_image":
		lower := strings.ToLower(base)
		if !strings.HasSuffix(lower, "/v1beta") && !strings.HasSuffix(lower, "/v1") {
			base += "/v1beta"
		}
		upModel := strings.TrimPrefix(strings.TrimSpace(rt.UpstreamModelID), "models/")
		act := geminiAction
		if act == "" {
			act = "generateContent"
		}
		endpoint = base + "/models/" + url.PathEscape(upModel) + ":" + act
		if c.Request != nil && c.Request.URL != nil && c.Request.URL.RawQuery != "" {
			q := c.Request.URL.Query()
			q.Del("key")
			if enc := q.Encode(); enc != "" {
				endpoint += "?" + enc
			}
		}

	default:
		if u, uErr := url.Parse(base); uErr == nil && (u.Path == "" || u.Path == "/") {
			base += "/v1"
		}
		endpoint = base + pathSuffix
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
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
	case "gemini_generate", "gemini_image":
		req.Header.Set("x-goog-api-key", rt.APIKey)
	default:
		req.Header.Set("Authorization", "Bearer "+rt.APIKey)
		if oaiBeta := strings.TrimSpace(c.GetHeader("openai-beta")); oaiBeta != "" {
			req.Header.Set("openai-beta", oaiBeta)
		}
	}
	return req, nil
}

func cacheRemoteAsset30d(ctx context.Context, ct *Container, rawURL, extraHeaderKey, extraHeaderVal, defaultMime, ext string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || ct.Storage == nil || (!strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://")) {
		return trimmed
	}
	dlCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, trimmed, nil)
	if err != nil {
		return trimmed
	}
	if extraHeaderKey != "" && extraHeaderVal != "" {
		req.Header.Set(extraHeaderKey, extraHeaderVal)
	}
	resp, err := (&http.Client{Timeout: 45 * time.Second}).Do(req)
	if err != nil {
		return trimmed
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return trimmed
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 120<<20))
	if err != nil || len(data) == 0 {
		return trimmed
	}
	mimeType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if mimeType == "" || mimeType == "application/octet-stream" {
		mimeType = defaultMime
	}
	drv := ct.Storage.Default()
	randID := strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	objKey := storage.BuildASCIIObjectKey("temp30d", "cloud", randID, "gen."+ext)
	if err := drv.Put(objKey, mimeType, bytes.NewReader(data)); err == nil {
		if signed, ok := drv.SignedGetURL(objKey, 30*24*time.Hour); ok && signed != "" {
			return resolveAbsoluteAssetURL(ct.Cfg.AppBaseURL, signed)
		}
	}
	return trimmed
}

func resolveAbsoluteAssetURL(appBase, signed string) string {
	if strings.HasPrefix(signed, "http://") || strings.HasPrefix(signed, "https://") {
		return signed
	}
	return strings.TrimRight(appBase, "/") + "/" + strings.TrimLeft(signed, "/")
}

func cacheImageResponseURLs30d(ctx context.Context, ct *Container, rawJSON []byte) ([]byte, string) {
	var payload map[string]any
	if json.Unmarshal(rawJSON, &payload) != nil {
		return rawJSON, ""
	}
	dataArr, ok := payload["data"].([]any)
	if !ok || len(dataArr) == 0 {
		return rawJSON, ""
	}
	firstURL := ""
	changed := false
	for _, item := range dataArr {
		im, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if u, ok := im["url"].(string); ok && strings.HasPrefix(u, "http") {
			cached := cacheRemoteAsset30d(ctx, ct, u, "", "", "image/png", "png")
			if cached != u {
				im["url"] = cached
				changed = true
			}
			if firstURL == "" {
				firstURL = cached
			}
		}
	}
	if !changed {
		return rawJSON, firstURL
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return rawJSON, firstURL
	}
	return out, firstURL
}

func failedAttempt(rt modelgw.ChatRouteCandidate, lat int, errMsg string) modelgw.RouteAttempt {
	return modelgw.RouteAttempt{
		ChannelID:   rt.ChannelID,
		ChannelName: rt.ChannelName,
		Protocol:    rt.Protocol,
		Priority:    rt.Priority,
		Weight:      rt.Weight,
		Status:      "failed",
		LatencyMs:   lat,
		Error:       errMsg,
	}
}

func succeededAttempt(rt modelgw.ChatRouteCandidate, lat int) modelgw.RouteAttempt {
	return modelgw.RouteAttempt{
		ChannelID:   rt.ChannelID,
		ChannelName: rt.ChannelName,
		Protocol:    rt.Protocol,
		Priority:    rt.Priority,
		Weight:      rt.Weight,
		Status:      "succeeded",
		LatencyMs:   lat,
	}
}

func writeUnconfiguredAndRecord(
	c *gin.Context,
	ct *Container,
	taskID, userID, mediaType, modelKey, protocol, prompt, discount string,
	est *modelgw.PriceEstimate,
) {
	msg := "官方模型「" + modelKey + "」尚未在运营后台绑定可用渠道密钥，请在运营后台「模型管理 -> 渠道管理」配置密钥，或在客户端切换自有模型渠道。"
	if response.Locale(c) == "en-US" {
		msg = "Official model '" + modelKey + "' has no live upstream channel configured in Web Admin."
	}
	ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
		TaskID:           taskID,
		UserID:           userID,
		MediaType:        mediaType,
		ModelKey:         modelKey,
		Prompt:           prompt,
		Status:           "failed",
		ErrorCode:        "MODEL_CHANNEL_UNCONFIGURED",
		ErrorMessage:     msg,
		EstimatedYuan:    est.FinalYuan,
		ChargedYuan:      decimal.Zero,
		UpstreamCostYuan: decimal.Zero,
		DiscountRate:     discount,
		PricingMode:      est.PricingMode,
	})
	writeNativeProtocolError(c, protocol, http.StatusServiceUnavailable, "model_channel_unconfigured", msg)
}

func releaseAndWriteUpstreamFailure(
	c *gin.Context,
	ct *Container,
	protocol, taskID, userID, mediaType, modelKey, prompt, discount string,
	est *modelgw.PriceEstimate,
	attempts []modelgw.RouteAttempt,
	lastStatus int,
	lastCT string,
	lastBody []byte,
) {
	_ = ct.Billing.ReleaseTaskHold(c.Request.Context(), taskID, "gateway upstream failed")
	ct.Generation.RecordSyncCall(c.Request.Context(), generation.SyncCallRecord{
		TaskID:           taskID,
		UserID:           userID,
		MediaType:        mediaType,
		ModelKey:         modelKey,
		Prompt:           prompt,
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
	if lastStatus >= 400 && len(lastBody) > 0 {
		if strings.TrimSpace(lastCT) == "" {
			lastCT = "application/json; charset=utf-8"
		}
		c.Data(lastStatus, lastCT, lastBody)
		return
	}
	writeNativeProtocolError(c, protocol, http.StatusBadGateway, "upstream_unavailable", "all load-balanced upstream channels failed")
}
