package controller

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"halo-canvas/internal/middleware"
	gatewayservice "halo-canvas/internal/module/gateway/service"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/response"
)

type nativeLLMMeta struct {
	modelKey       string
	geminiAction   string
	resolution     string
	isStream       bool
	maxOutTokens   int
	imageCount     int
	lastUserPrompt string
	fullPromptText string
	toolsPayload   any
	bodyMap        map[string]any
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

func rebuildMultipartWithUpstreamModel(parts []multipartPartCopy, upstreamModelID string, overrides ...map[string]string) ([]byte, string, error) {
	var extra map[string]string
	if len(overrides) > 0 {
		extra = overrides[0]
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	replacedModel := false
	replacedExtra := make(map[string]bool, len(extra))
	for _, pt := range parts {
		val := pt.data
		if pt.fileName == "" {
			if pt.fieldName == "model" || pt.fieldName == "model_name" {
				val = []byte(upstreamModelID)
				replacedModel = true
			} else if ov, ok := extra[pt.fieldName]; ok {
				val = []byte(ov)
				replacedExtra[pt.fieldName] = true
			}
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
	for k, v := range extra {
		if !replacedExtra[k] {
			_ = mw.WriteField(k, v)
		}
	}
	_ = mw.Close()
	return buf.Bytes(), mw.FormDataContentType(), nil
}

func (h *Handler) guardPreparedHold(c *gin.Context, prep *gatewayservice.PreparedCall, finalized *bool) {
	if r := recover(); r != nil {
		if !*finalized {
			_ = h.svc.FinishSyncCall(c.Request.Context(), gatewayservice.SyncCallCompletion{
				Prepared:     prep,
				Failed:       true,
				ErrorCode:    "INTERNAL_PANIC",
				ErrorMessage: "gateway handler recovered from panic",
			})
		}
		panic(r)
	}
	if !*finalized {
		_ = h.svc.FinishSyncCall(c.Request.Context(), gatewayservice.SyncCallCompletion{
			Prepared:     prep,
			Failed:       true,
			ErrorCode:    "HANDLER_ABORTED",
			ErrorMessage: "gateway handler exited before finalizing hold",
		})
	}
}

func (h *Handler) HandleGeminiPost(c *gin.Context) {
	rawAction := strings.TrimPrefix(strings.TrimSpace(c.Param("modelAction")), "/")
	geminiAction := "generateContent"
	if idx := strings.LastIndexByte(rawAction, ':'); idx > 0 {
		geminiAction = rawAction[idx+1:]
	}
	if strings.EqualFold(geminiAction, "predictLongRunning") {
		h.handleGeminiVideoCreate(c)
		return
	}
	h.handleJSONSync(c, "gemini_generate", "")
}

func (h *Handler) handleJSONSync(c *gin.Context, wireProtocol, pathSuffix string) {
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
	actor, _ := middleware.Actor(c)

	allowedProtos := []string{wireProtocol}
	switch wireProtocol {
	case "openai_chat":
		allowedProtos = []string{"openai_chat", "openai_chat_image", "openai_chat_audio"}
	case "openai_responses":
		allowedProtos = []string{"openai_responses", "openai_responses_image"}
	case "gemini_generate":
		allowedProtos = []string{"gemini_generate", "gemini_image"}
	}

	reqKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if reqKey == "" {
		reqKey = strings.TrimSpace(c.GetHeader("X-Idempotency-Key"))
	}

	prep, err := h.svc.PrepareCall(c.Request.Context(), gatewayservice.ReserveCallInput{
		UserID:           actor.UserID,
		UserPhone:        actor.Phone,
		RequestID:        reqKey,
		ModelKey:         meta.modelKey,
		MediaType:        "text",
		AllowedProtocols: allowedProtos,
		PromptForSafety:  meta.lastUserPrompt,
		FullPrompt:       meta.fullPromptText,
		ToolsPayload:     meta.toolsPayload,
		ImageCount:       meta.imageCount,
		Resolution:       meta.resolution,
		MaxTokens:        meta.maxOutTokens,
		Units:            decimal.NewFromInt(1),
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	callFinalized := false
	defer h.guardPreparedHold(c, prep, &callFinalized)
	if len(prep.Routes) == 0 {
		callFinalized = true
		h.writeUnconfiguredChannel(c, wireProtocol, prep, meta.lastUserPrompt)
		return
	}

	httpc := &http.Client{Timeout: 240 * time.Second}
	attempts := make([]gatewayservice.RouteAttempt, 0, len(prep.Routes))
	var lastStatus int
	var lastBody []byte
	var lastCT string

	rawQ := ""
	if c.Request != nil && c.Request.URL != nil {
		rawQ = c.Request.URL.RawQuery
	}

	for _, rt := range prep.Routes {
		started := time.Now()
		forwarded := gatewayservice.RewriteLLMRequestBody(wireProtocol, rawBody, meta.bodyMap, rt.UpstreamModelID, meta.isStream, prep.ClampedMaxTokens)
		httpReq, reqErr := gatewayservice.BuildSyncHTTPRequest(
			c.Request.Context(),
			wireProtocol,
			pathSuffix,
			rt,
			meta.geminiAction,
			rawQ,
			strings.TrimSpace(c.GetHeader("Accept")),
			strings.TrimSpace(c.GetHeader("anthropic-version")),
			strings.TrimSpace(c.GetHeader("anthropic-beta")),
			forwarded,
			"application/json",
		)
		if reqErr != nil {
			continue
		}
		resp, doErr := httpc.Do(httpReq)
		lat := max(1, int(time.Since(started).Milliseconds()))
		if doErr != nil {
			h.svc.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, doErr.Error()))
			continue
		}
		if resp.StatusCode >= 300 {
			lastBody, _ = io.ReadAll(io.LimitReader(resp.Body, 256<<10))
			_ = resp.Body.Close()
			lastStatus = resp.StatusCode
			lastCT = resp.Header.Get("Content-Type")
			h.svc.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "HTTP "+strconv.Itoa(resp.StatusCode)))
			continue
		}

		usage := gatewayservice.RelayAndSniffResponse(c.Writer, resp, wireProtocol)
		_ = resp.Body.Close()
		h.svc.RecordRouteOutcome(rt.ChannelID, true, lat)
		attempts = append(attempts, succeededAttempt(rt, lat))

		rtCopy := rt
		usageMissing := !usage.UpstreamFailed && prep.Snapshot.Unit == "per_1m_tokens" && !usage.HasUsage
		errCode := ""
		if usage.UpstreamFailed {
			if usage.SafetyBlockedReason != "" {
				errCode = "UPSTREAM_SAFETY_BLOCKED"
			} else {
				errCode = "UPSTREAM_PAYLOAD_BLOCKED"
			}
		}
		callFinalized = true
		_ = h.svc.FinishSyncCall(c.Request.Context(), gatewayservice.SyncCallCompletion{
			Prepared:         prep,
			UsedRoute:        &rtCopy,
			Attempts:         attempts,
			LatencyMs:        lat,
			UpstreamID:       usage.UpstreamID,
			PromptPreview:    meta.lastUserPrompt,
			PromptTokens:     usage.PromptTokens,
			CompletionTokens: usage.CompletionTokens,
			CachedTokens:     usage.CachedTokens,
			UsageUnits:       decimal.NewFromInt(1),
			UsageMissing:     usageMissing,
			Failed:           usage.UpstreamFailed,
			ErrorCode:        errCode,
			ErrorMessage:     usage.UpstreamError,
		})
		return
	}

	callFinalized = true
	h.writeUpstreamFailureAndRelease(c, wireProtocol, prep, meta.lastUserPrompt, attempts, lastStatus, lastCT, lastBody)
}

func (h *Handler) handleImages(c *gin.Context, upstreamSuffix string) {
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

	actor, _ := middleware.Actor(c)
	units := decimal.NewFromInt(int64(imageCount))
	prep, err := h.svc.PrepareCall(c.Request.Context(), gatewayservice.ReserveCallInput{
		UserID:           actor.UserID,
		UserPhone:        actor.Phone,
		RequestID:        strings.TrimSpace(c.GetHeader("Idempotency-Key")),
		ModelKey:         modelKey,
		MediaType:        "image",
		AllowedProtocols: []string{"openai_images", "grok_image"},
		PromptForSafety:  prompt,
		FullPrompt:       prompt,
		Resolution:       sizeSpec,
		Units:            units,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	callFinalized := false
	defer h.guardPreparedHold(c, prep, &callFinalized)
	if len(prep.Routes) == 0 {
		callFinalized = true
		h.writeUnconfiguredChannel(c, "openai_images", prep, prompt)
		return
	}

	httpc := &http.Client{Timeout: 300 * time.Second}
	attempts := make([]gatewayservice.RouteAttempt, 0, len(prep.Routes))
	var lastStatus int
	var lastBody []byte
	var lastCT string

	for _, rt := range prep.Routes {
		started := time.Now()
		var fwdBody []byte
		fwdCT := "application/json"
		if isMultipart {
			var mErr error
			fwdBody, fwdCT, mErr = rebuildMultipartWithUpstreamModel(parts, rt.UpstreamModelID, map[string]string{
				"n": strconv.Itoa(imageCount),
			})
			if mErr != nil {
				continue
			}
		} else {
			cloned := make(map[string]any, len(bodyMap)+2)
			for k, v := range bodyMap {
				cloned[k] = v
			}
			cloned["model"] = rt.UpstreamModelID
			cloned["n"] = imageCount
			fwdBody, _ = json.Marshal(cloned)
		}

		httpReq, reqErr := gatewayservice.BuildSyncHTTPRequest(c.Request.Context(), "openai_images", upstreamSuffix, rt, "", "", c.GetHeader("Accept"), "", "", fwdBody, fwdCT)
		if reqErr != nil {
			continue
		}
		resp, doErr := httpc.Do(httpReq)
		lat := max(1, int(time.Since(started).Milliseconds()))
		if doErr != nil {
			h.svc.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, doErr.Error()))
			continue
		}
		rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 || gatewayservice.IsVendorCreateErrorJSON(rawResp) {
			lastStatus = resp.StatusCode
			if lastStatus < 400 {
				lastStatus = http.StatusBadGateway
			}
			lastBody = rawResp
			lastCT = resp.Header.Get("Content-Type")
			h.svc.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "HTTP "+strconv.Itoa(resp.StatusCode)))
			continue
		}

		rewrittenResp, firstURL, actualCount := h.cacheImageResponseURLs30D(c, actor.UserID, rawResp)
		if actualCount <= 0 {
			lastStatus = http.StatusBadGateway
			lastBody = rawResp
			lastCT = resp.Header.Get("Content-Type")
			h.svc.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "empty image payload"))
			continue
		}
		h.svc.RecordRouteOutcome(rt.ChannelID, true, lat)
		attempts = append(attempts, succeededAttempt(rt, lat))

		rtCopy := rt
		callFinalized = true
		_ = h.svc.FinishSyncCall(c.Request.Context(), gatewayservice.SyncCallCompletion{
			Prepared:      prep,
			UsedRoute:     &rtCopy,
			Attempts:      attempts,
			LatencyMs:     lat,
			PromptPreview: prompt,
			MediaURL:      firstURL,
			UsageUnits:    decimal.NewFromInt(int64(actualCount)),
		})

		respCT := resp.Header.Get("Content-Type")
		if strings.TrimSpace(respCT) == "" {
			respCT = "application/json; charset=utf-8"
		}
		c.Data(resp.StatusCode, respCT, rewrittenResp)
		return
	}

	callFinalized = true
	h.writeUpstreamFailureAndRelease(c, "openai_images", prep, prompt, attempts, lastStatus, lastCT, lastBody)
}

func (h *Handler) handleAudioSpeech(c *gin.Context) {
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
	charCount := max(1, utf8.RuneCountInString(inputText))
	actor, _ := middleware.Actor(c)

	prep, err := h.svc.PrepareCall(c.Request.Context(), gatewayservice.ReserveCallInput{
		UserID:           actor.UserID,
		UserPhone:        actor.Phone,
		RequestID:        strings.TrimSpace(c.GetHeader("Idempotency-Key")),
		ModelKey:         modelKey,
		MediaType:        "tts",
		AllowedProtocols: []string{"openai_speech"},
		PromptForSafety:  inputText,
		FullPrompt:       inputText,
		Units:            decimal.NewFromInt(int64(charCount)),
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	callFinalized := false
	defer h.guardPreparedHold(c, prep, &callFinalized)
	if len(prep.Routes) == 0 {
		callFinalized = true
		h.writeUnconfiguredChannel(c, "openai_speech", prep, inputText)
		return
	}

	httpc := &http.Client{Timeout: 120 * time.Second}
	attempts := make([]gatewayservice.RouteAttempt, 0, len(prep.Routes))
	var lastStatus int
	var lastBody []byte
	var lastCT string

	for _, rt := range prep.Routes {
		started := time.Now()
		cloned := make(map[string]any, len(bodyMap)+1)
		for k, v := range bodyMap {
			cloned[k] = v
		}
		cloned["model"] = rt.UpstreamModelID
		fwdBody, _ := json.Marshal(cloned)

		httpReq, reqErr := gatewayservice.BuildSyncHTTPRequest(c.Request.Context(), "openai_speech", "/audio/speech", rt, "", "", c.GetHeader("Accept"), "", "", fwdBody, "application/json")
		if reqErr != nil {
			continue
		}
		resp, doErr := httpc.Do(httpReq)
		lat := max(1, int(time.Since(started).Milliseconds()))
		if doErr != nil {
			h.svc.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, doErr.Error()))
			continue
		}
		audioBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			lastStatus = resp.StatusCode
			lastBody = audioBytes
			lastCT = resp.Header.Get("Content-Type")
			h.svc.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "HTTP "+strconv.Itoa(resp.StatusCode)))
			continue
		}

		h.svc.RecordRouteOutcome(rt.ChannelID, true, lat)
		attempts = append(attempts, succeededAttempt(rt, lat))
		rtCopy := rt
		callFinalized = true
		_ = h.svc.FinishSyncCall(c.Request.Context(), gatewayservice.SyncCallCompletion{
			Prepared:      prep,
			UsedRoute:     &rtCopy,
			Attempts:      attempts,
			LatencyMs:     lat,
			PromptPreview: inputText,
			CharCount:     charCount,
			UsageUnits:    decimal.NewFromInt(int64(charCount)),
		})

		respCT := resp.Header.Get("Content-Type")
		if strings.TrimSpace(respCT) == "" {
			respCT = "audio/mpeg"
		}
		c.Data(resp.StatusCode, respCT, audioBytes)
		return
	}

	callFinalized = true
	h.writeUpstreamFailureAndRelease(c, "openai_speech", prep, inputText, attempts, lastStatus, lastCT, lastBody)
}

func (h *Handler) handleAudioTranscriptions(c *gin.Context) {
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
	actor, _ := middleware.Actor(c)

	prep, err := h.svc.PrepareCall(c.Request.Context(), gatewayservice.ReserveCallInput{
		UserID:           actor.UserID,
		UserPhone:        actor.Phone,
		RequestID:        strings.TrimSpace(c.GetHeader("Idempotency-Key")),
		ModelKey:         modelKey,
		MediaType:        "asr",
		AllowedProtocols: []string{"openai_transcriptions"},
		Units:            decimal.NewFromInt(1),
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	callFinalized := false
	defer h.guardPreparedHold(c, prep, &callFinalized)
	if len(prep.Routes) == 0 {
		callFinalized = true
		h.writeUnconfiguredChannel(c, "openai_transcriptions", prep, "audio_transcription")
		return
	}

	httpc := &http.Client{Timeout: 120 * time.Second}
	attempts := make([]gatewayservice.RouteAttempt, 0, len(prep.Routes))
	var lastStatus int
	var lastBody []byte
	var lastCT string

	for _, rt := range prep.Routes {
		started := time.Now()
		fwdBody, fwdCT, mErr := rebuildMultipartWithUpstreamModel(parts, rt.UpstreamModelID)
		if mErr != nil {
			continue
		}
		httpReq, reqErr := gatewayservice.BuildSyncHTTPRequest(c.Request.Context(), "openai_transcriptions", "/audio/transcriptions", rt, "", "", c.GetHeader("Accept"), "", "", fwdBody, fwdCT)
		if reqErr != nil {
			continue
		}
		resp, doErr := httpc.Do(httpReq)
		lat := max(1, int(time.Since(started).Milliseconds()))
		if doErr != nil {
			h.svc.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, doErr.Error()))
			continue
		}
		rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			lastStatus = resp.StatusCode
			lastBody = rawResp
			lastCT = resp.Header.Get("Content-Type")
			h.svc.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "HTTP "+strconv.Itoa(resp.StatusCode)))
			continue
		}

		h.svc.RecordRouteOutcome(rt.ChannelID, true, lat)
		attempts = append(attempts, succeededAttempt(rt, lat))
		rtCopy := rt
		callFinalized = true
		_ = h.svc.FinishSyncCall(c.Request.Context(), gatewayservice.SyncCallCompletion{
			Prepared:      prep,
			UsedRoute:     &rtCopy,
			Attempts:      attempts,
			LatencyMs:     lat,
			PromptPreview: "audio_transcription",
			UsageUnits:    decimal.NewFromInt(1),
		})

		respCT := resp.Header.Get("Content-Type")
		if strings.TrimSpace(respCT) == "" {
			respCT = "application/json; charset=utf-8"
		}
		c.Data(resp.StatusCode, respCT, rawResp)
		return
	}

	callFinalized = true
	h.writeUpstreamFailureAndRelease(c, "openai_transcriptions", prep, "audio_transcription", attempts, lastStatus, lastCT, lastBody)
}

func (h *Handler) cacheImageResponseURLs30D(c *gin.Context, userID string, rawResp []byte) ([]byte, string, int) {
	var doc map[string]any
	if json.Unmarshal(rawResp, &doc) != nil {
		return rawResp, "", 0
	}
	var dataArr []any
	for _, key := range []string{"data", "images", "results"} {
		if arr, ok := doc[key].([]any); ok && len(arr) > 0 {
			dataArr = arr
			break
		}
	}
	if len(dataArr) == 0 {
		return rawResp, "", 0
	}
	firstURL := ""
	changed := false
	validItems := 0
	for _, item := range dataArr {
		switch im := item.(type) {
		case string:
			if strings.TrimSpace(im) != "" {
				validItems++
			}
		case map[string]any:
			if u, ok := im["url"].(string); ok && strings.HasPrefix(u, "http") {
				validItems++
				cached := h.svc.CacheRemoteMedia30DWithBase(c.Request.Context(), userID, requestBaseURL(c), u, "", "", "image/png", "png")
				if cached != u {
					im["url"] = cached
					changed = true
				}
				if firstURL == "" {
					firstURL = cached
				}
			} else if b64, ok := im["b64_json"].(string); ok && strings.TrimSpace(b64) != "" {
				validItems++
			}
		}
	}
	if !changed {
		return rawResp, firstURL, validItems
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return rawResp, firstURL, validItems
	}
	return out, firstURL, validItems
}

func (h *Handler) writeUnconfiguredChannel(c *gin.Context, protocol string, prep *gatewayservice.PreparedCall, prompt string) {
	_ = h.svc.FinishSyncCall(c.Request.Context(), gatewayservice.SyncCallCompletion{
		Prepared:      prep,
		PromptPreview: prompt,
		Failed:        true,
		ErrorCode:     "CHANNEL_UNCONFIGURED",
		ErrorMessage:  "no live upstream channel configured for model " + prep.ModelKey,
	})
	writeNativeProtocolError(c, protocol, http.StatusServiceUnavailable, "channel_unconfigured", "当前官方模型暂未绑定可用真实上游密钥，请在管理后台「模型管理 → 渠道配置」中配置")
}

func (h *Handler) writeUpstreamFailureAndRelease(
	c *gin.Context,
	protocol string,
	prep *gatewayservice.PreparedCall,
	prompt string,
	attempts []gatewayservice.RouteAttempt,
	lastStatus int,
	lastCT string,
	lastBody []byte,
) {
	redactedBody := gatewayservice.RedactUpstreamSecrets(string(lastBody))
	_ = h.svc.FinishSyncCall(c.Request.Context(), gatewayservice.SyncCallCompletion{
		Prepared:      prep,
		Attempts:      attempts,
		PromptPreview: prompt,
		Failed:        true,
		ErrorCode:     "UPSTREAM_ERROR",
		ErrorMessage:  redactedBody,
	})
	if lastStatus >= 400 && len(lastBody) > 0 {
		if strings.TrimSpace(lastCT) == "" {
			lastCT = "application/json; charset=utf-8"
		}
		c.Data(lastStatus, lastCT, []byte(redactedBody))
		return
	}
	writeNativeProtocolError(c, protocol, http.StatusBadGateway, "upstream_failed", "上游模型服务请求失败，已自动释放预冻结算力")
}

func failedAttempt(rt gatewayservice.RouteCandidate, lat int, errMsg string) gatewayservice.RouteAttempt {
	return gatewayservice.RouteAttempt{
		ChannelID:   rt.ChannelID,
		ChannelName: rt.ChannelName,
		Protocol:    rt.Protocol,
		Priority:    rt.Priority,
		Weight:      rt.Weight,
		Status:      "failed",
		LatencyMs:   lat,
		Error:       gatewayservice.RedactUpstreamSecrets(errMsg),
	}
}

func succeededAttempt(rt gatewayservice.RouteCandidate, lat int) gatewayservice.RouteAttempt {
	return gatewayservice.RouteAttempt{
		ChannelID:   rt.ChannelID,
		ChannelName: rt.ChannelName,
		Protocol:    rt.Protocol,
		Priority:    rt.Priority,
		Weight:      rt.Weight,
		Status:      "succeeded",
		LatencyMs:   lat,
	}
}

func parseNativeLLMRequestMeta(protocol string, c *gin.Context, rawBody []byte) (nativeLLMMeta, error) {
	var bodyMap map[string]any
	if err := json.Unmarshal(rawBody, &bodyMap); err != nil {
		return nativeLLMMeta{}, err
	}
	meta := nativeLLMMeta{bodyMap: bodyMap}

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
			if imgCfg, ok := genCfg["imageConfig"].(map[string]any); ok {
				if sz, ok := imgCfg["imageSize"].(string); ok {
					meta.resolution = strings.TrimSpace(sz)
				}
			}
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
	meta.toolsPayload = bodyMap["tools"]
	meta.imageCount = countMultimodalImages(bodyMap)
	meta.lastUserPrompt, meta.fullPromptText = extractPromptTexts(bodyMap)
	return meta, nil
}

func countMultimodalImages(v any) int {
	switch val := v.(type) {
	case []any:
		sum := 0
		for _, item := range val {
			sum += countMultimodalImages(item)
		}
		return sum
	case map[string]any:
		if _, ok := val["image_url"]; ok {
			return 1
		}
		if _, ok := val["inlineData"]; ok {
			return 1
		}
		if _, ok := val["inline_data"]; ok {
			return 1
		}
		if _, ok := val["file_data"]; ok {
			return 1
		}
		if _, ok := val["fileData"]; ok {
			return 1
		}
		if t, _ := val["type"].(string); t == "image" || t == "input_image" {
			return 1
		}
		sum := 0
		for k, child := range val {
			if k == "messages" || k == "input" || k == "contents" || k == "content" || k == "parts" {
				sum += countMultimodalImages(child)
			}
		}
		return sum
	default:
		return 0
	}
}

func extractPromptTexts(bodyMap map[string]any) (lastUser string, full string) {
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
	if inst, ok := bodyMap["instructions"].(string); ok {
		appendLine(inst)
	}
	appendLine(flattenAnyText(bodyMap["system"]))
	appendLine(flattenAnyText(bodyMap["systemInstruction"]))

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

func writeNativeProtocolError(c *gin.Context, protocol string, status int, code, message string) {
	switch protocol {
	case "anthropic_messages":
		c.JSON(status, gin.H{
			"type":  "error",
			"error": gin.H{"type": code, "message": message},
		})
	case "gemini_generate", "gemini_image", "gemini_veo_video":
		c.JSON(status, gin.H{
			"error": gin.H{"code": status, "status": strings.ToUpper(code), "message": message},
		})
	default:
		c.JSON(status, gin.H{
			"error": gin.H{"code": code, "type": code, "message": message},
		})
	}
}

func asInt(v any) int {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
		if f, err := n.Float64(); err == nil {
			return int(f)
		}
		return 0
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case string:
		p, _ := strconv.Atoi(strings.TrimSpace(n))
		return p
	default:
		return 0
	}
}
