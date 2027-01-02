package controller

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"halo-canvas/internal/middleware"
	gatewayservice "halo-canvas/internal/module/gateway/service"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/response"
)

type videoCreateSpec struct {
	protocols    []string
	rootSuffix   string
	submitPath   string
	modelField   string
	authMode     string
	extractIDKey []string
}

func parseDurationSeconds(v any) int {
	if s, ok := v.(string); ok {
		clean := strings.ToLower(strings.TrimSpace(s))
		for _, suf := range []string{"seconds", "secs", "sec", "s"} {
			if strings.HasSuffix(clean, suf) {
				clean = strings.TrimSpace(strings.TrimSuffix(clean, suf))
				break
			}
		}
		if clean == "" {
			return 0
		}
		if n, err := strconv.Atoi(clean); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(clean, 64); err == nil {
			return int(f)
		}
		return 0
	}
	return asInt(v)
}

func canonicalizeVideoResolution(raw string) (canonical string, rank int) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "4k") || strings.Contains(s, "2160") || strings.Contains(s, "3840"):
		return "4k", 5
	case strings.Contains(s, "2k") || strings.Contains(s, "1440") || strings.Contains(s, "2560"):
		return "2k", 4
	case strings.Contains(s, "1080") || strings.Contains(s, "1920") || strings.Contains(s, "fhd"):
		return "1080p", 3
	case strings.Contains(s, "720") || strings.Contains(s, "1280") || strings.Contains(s, "hd"):
		return "720p", 2
	case strings.Contains(s, "480") || strings.Contains(s, "540"):
		return "480p", 1
	default:
		return "", 0
	}
}

func parseInlineVideoFlags(prompt string) (inlineRes string, inlineDur int) {
	tokens := strings.Fields(prompt)
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		flag := tok
		val := ""
		hasEq := false
		if eqIdx := strings.IndexByte(tok, '='); eqIdx > 0 {
			flag = tok[:eqIdx]
			val = strings.Trim(tok[eqIdx+1:], `"'`)
			hasEq = true
		}
		switch strings.ToLower(flag) {
		case "--rs", "--resolution", "-rs":
			if !hasEq && i+1 < len(tokens) {
				val = strings.Trim(tokens[i+1], `"'`)
				i++
			}
			if canon, rk := canonicalizeVideoResolution(val); rk > 0 {
				if _, curRk := canonicalizeVideoResolution(inlineRes); rk > curRk {
					inlineRes = canon
				}
			}
		case "--dur", "--duration", "-dur":
			if !hasEq && i+1 < len(tokens) {
				val = strings.Trim(tokens[i+1], `"'`)
				i++
			}
			if d := parseDurationSeconds(val); d > inlineDur {
				inlineDur = d
			}
		}
	}
	return inlineRes, inlineDur
}

func extractVideoSpecsFromBody(bodyMap map[string]any, modelField string) (modelKey, prompt, resolution string, durationSec int) {
	if s, ok := bodyMap[modelField].(string); ok {
		modelKey = strings.TrimSpace(s)
	}
	if modelKey == "" {
		if s, ok := bodyMap["model"].(string); ok {
			modelKey = strings.TrimSpace(s)
		}
	}
	if p, ok := bodyMap["prompt"].(string); ok {
		prompt = strings.TrimSpace(p)
	}
	if inp, ok := bodyMap["input"].(map[string]any); ok && prompt == "" {
		if p, ok := inp["prompt"].(string); ok {
			prompt = strings.TrimSpace(p)
		}
	}
	if contentArr, ok := bodyMap["content"].([]any); ok && prompt == "" {
		prompt = strings.TrimSpace(flattenAnyText(contentArr))
	}
	if instArr, ok := bodyMap["instances"].([]any); ok && len(instArr) > 0 && prompt == "" {
		if inst0, ok := instArr[0].(map[string]any); ok {
			if p, ok := inst0["prompt"].(string); ok {
				prompt = strings.TrimSpace(p)
			}
		}
	}
	for _, rk := range []string{"resolution", "size"} {
		if r, ok := bodyMap[rk].(string); ok && strings.TrimSpace(r) != "" {
			resolution = strings.ToLower(strings.TrimSpace(r))
			break
		}
	}
	if paramsMap, ok := bodyMap["parameters"].(map[string]any); ok {
		if resolution == "" {
			if r, ok := paramsMap["resolution"].(string); ok && r != "" {
				resolution = strings.ToLower(strings.TrimSpace(r))
			} else if sz, ok := paramsMap["size"].(string); ok && sz != "" {
				resolution = strings.ToLower(strings.TrimSpace(sz))
			}
		}
		if durationSec <= 0 {
			durationSec = parseDurationSeconds(paramsMap["duration"])
			if durationSec <= 0 {
				durationSec = parseDurationSeconds(paramsMap["durationSeconds"])
			}
		}
	}
	if durationSec <= 0 {
		for _, dk := range []string{"duration", "seconds"} {
			if d := parseDurationSeconds(bodyMap[dk]); d > 0 {
				durationSec = d
				break
			}
		}
	}
	inlineRes, inlineDur := parseInlineVideoFlags(prompt)
	canonRes, bodyRank := canonicalizeVideoResolution(resolution)
	if canonRes != "" {
		resolution = canonRes
	}
	if inlineRes != "" {
		if _, inlineRank := canonicalizeVideoResolution(inlineRes); inlineRank > bodyRank {
			resolution = inlineRes
		}
	}
	if inlineDur > durationSec {
		durationSec = inlineDur
	}
	if canon, rk := canonicalizeVideoResolution(resolution); rk > 0 {
		resolution = canon
	} else {
		resolution = "720p"
	}
	if durationSec <= 0 {
		durationSec = 5
	}
	return modelKey, prompt, resolution, durationSec
}

func (h *Handler) handleVideoJSONCreate(c *gin.Context, spec videoCreateSpec) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 32<<20))
	if err != nil || len(rawBody) == 0 {
		response.Fail(c, errs.BadRequest())
		return
	}
	var bodyMap map[string]any
	if err := json.Unmarshal(rawBody, &bodyMap); err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}
	modelKey, prompt, resolution, durationSec := extractVideoSpecsFromBody(bodyMap, spec.modelField)
	h.executeVideoCreateFlow(c, spec, modelKey, prompt, resolution, durationSec, func(rt gatewayservice.RouteCandidate) ([]byte, string, string, error) {
		cloned := make(map[string]any, len(bodyMap)+1)
		for k, v := range bodyMap {
			cloned[k] = v
		}
		cloned[spec.modelField] = rt.UpstreamModelID
		b, mErr := json.Marshal(cloned)
		endpoint := gatewayservice.NormalizeUpstreamRoot(rt.BaseURL, spec.rootSuffix) + spec.submitPath
		return b, "application/json", endpoint, mErr
	})
}

func (h *Handler) handleGeminiVideoCreate(c *gin.Context) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 32<<20))
	if err != nil || len(rawBody) == 0 {
		response.Fail(c, errs.BadRequest())
		return
	}
	var bodyMap map[string]any
	if err := json.Unmarshal(rawBody, &bodyMap); err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}
	rawAction := strings.TrimPrefix(strings.TrimSpace(c.Param("modelAction")), "/")
	modelKey := rawAction
	if idx := strings.LastIndexByte(rawAction, ':'); idx > 0 {
		modelKey = strings.TrimPrefix(rawAction[:idx], "models/")
	}
	_, prompt, resolution, durationSec := extractVideoSpecsFromBody(bodyMap, "model")
	spec := videoCreateSpec{
		protocols:    []string{"gemini_veo_video"},
		rootSuffix:   "/v1beta",
		authMode:     "gemini",
		extractIDKey: []string{"name", "data.name", "id"},
	}
	h.executeVideoCreateFlow(c, spec, modelKey, prompt, resolution, durationSec, func(rt gatewayservice.RouteCandidate) ([]byte, string, string, error) {
		upModel := strings.TrimPrefix(strings.TrimSpace(rt.UpstreamModelID), "models/")
		endpoint := gatewayservice.NormalizeUpstreamRoot(rt.BaseURL, "/v1beta") + "/models/" + url.PathEscape(upModel) + ":predictLongRunning"
		return rawBody, "application/json", endpoint, nil
	})
}

func (h *Handler) handleOpenAIVideosCreate(c *gin.Context) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 48<<20))
	if err != nil || len(rawBody) == 0 {
		response.Fail(c, errs.BadRequest())
		return
	}
	reqCT := c.GetHeader("Content-Type")
	isMultipart := strings.HasPrefix(strings.ToLower(strings.TrimSpace(reqCT)), "multipart/form-data")

	var (
		modelKey    string
		prompt      string
		resolution  = "720p"
		durationSec = 5
		parts       []multipartPartCopy
		bodyMap     map[string]any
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
		if r := strings.TrimSpace(fields["resolution_name"]); r != "" {
			if canon, rk := canonicalizeVideoResolution(r); rk > 0 {
				resolution = canon
			}
		} else if canon, rk := canonicalizeVideoResolution(fields["size"]); rk > 0 {
			resolution = canon
		}
		if d := parseDurationSeconds(fields["seconds"]); d > 0 {
			durationSec = d
		}
		if inlineRes, inlineDur := parseInlineVideoFlags(prompt); inlineRes != "" || inlineDur > 0 {
			if _, curRk := canonicalizeVideoResolution(resolution); inlineRes != "" {
				if _, inRk := canonicalizeVideoResolution(inlineRes); inRk > curRk {
					resolution = inlineRes
				}
			}
			if inlineDur > durationSec {
				durationSec = inlineDur
			}
		}
	} else {
		if err := json.Unmarshal(rawBody, &bodyMap); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		modelKey, prompt, resolution, durationSec = extractVideoSpecsFromBody(bodyMap, "model")
	}

	spec := videoCreateSpec{
		protocols:    []string{"openai_sora_video", "openai_multimodal_video"},
		rootSuffix:   "/v1",
		submitPath:   "/videos",
		authMode:     "bearer",
		extractIDKey: []string{"id", "video_id", "data.id", "task_id"},
	}
	h.executeVideoCreateFlow(c, spec, modelKey, prompt, resolution, durationSec, func(rt gatewayservice.RouteCandidate) ([]byte, string, string, error) {
		endpoint := gatewayservice.NormalizeUpstreamRoot(rt.BaseURL, "/v1") + "/videos"
		if isMultipart {
			b, ctHdr, mErr := rebuildMultipartWithUpstreamModel(parts, rt.UpstreamModelID)
			return b, ctHdr, endpoint, mErr
		}
		cloned := make(map[string]any, len(bodyMap)+1)
		for k, v := range bodyMap {
			cloned[k] = v
		}
		cloned["model"] = rt.UpstreamModelID
		b, mErr := json.Marshal(cloned)
		return b, "application/json", endpoint, mErr
	})
}

func (h *Handler) executeVideoCreateFlow(
	c *gin.Context,
	spec videoCreateSpec,
	modelKey, prompt, resolution string,
	durationSec int,
	buildPayload func(rt gatewayservice.RouteCandidate) ([]byte, string, string, error),
) {
	actor, _ := middleware.Actor(c)
	primaryProto := spec.protocols[0]
	prep, err := h.svc.PrepareCall(c.Request.Context(), gatewayservice.ReserveCallInput{
		UserID:           actor.UserID,
		UserPhone:        actor.Phone,
		RequestID:        strings.TrimSpace(c.GetHeader("Idempotency-Key")),
		ModelKey:         modelKey,
		MediaType:        "video",
		AllowedProtocols: spec.protocols,
		PromptForSafety:  prompt,
		FullPrompt:       prompt,
		Resolution:       resolution,
		DurationSec:      durationSec,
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
		h.writeUnconfiguredChannel(c, primaryProto, prep, prompt)
		return
	}

	httpc := &http.Client{Timeout: 90 * time.Second}
	attempts := make([]gatewayservice.RouteAttempt, 0, len(prep.Routes))
	var lastStatus int
	var lastBody []byte
	var lastCT string

	for _, rt := range prep.Routes {
		started := time.Now()
		fwdBody, fwdCT, endpoint, bErr := buildPayload(rt)
		if bErr != nil {
			continue
		}
		httpReq, reqErr := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, endpoint, bytes.NewReader(fwdBody))
		if reqErr != nil {
			continue
		}
		httpReq.Header.Set("Content-Type", fwdCT)
		gatewayservice.ApplyVideoAuthHeaders(httpReq, spec.authMode, rt.BaseURL, rt.APIKey)

		resp, doErr := httpc.Do(httpReq)
		lat := max(1, int(time.Since(started).Milliseconds()))
		if doErr != nil {
			h.svc.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, doErr.Error()))
			continue
		}
		rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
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

		upstreamTaskID := gatewayservice.ExtractJSONPathStrings(rawResp, spec.extractIDKey...)
		if upstreamTaskID == "" {
			lastStatus = http.StatusBadGateway
			lastBody = rawResp
			lastCT = resp.Header.Get("Content-Type")
			h.svc.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "missing upstream task_id"))
			continue
		}

		h.svc.RecordRouteOutcome(rt.ChannelID, true, lat)
		attempts = append(attempts, succeededAttempt(rt, lat))
		callFinalized = true
		_ = h.svc.SubmitAsyncVideoCall(c.Request.Context(), prep, rt, upstreamTaskID, prompt, lat, attempts)

		respCT := resp.Header.Get("Content-Type")
		if strings.TrimSpace(respCT) == "" {
			respCT = "application/json; charset=utf-8"
		}
		c.Data(resp.StatusCode, respCT, rawResp)
		return
	}

	callFinalized = true
	h.writeUpstreamFailureAndRelease(c, primaryProto, prep, prompt, attempts, lastStatus, lastCT, lastBody)
}

func (h *Handler) handleVideoPoll(c *gin.Context, upstreamTaskID, rootSuffix, queryPath, vendorFlavor string) {
	actor, _ := middleware.Actor(c)
	callRec, ok := h.svc.FindCallByUpstreamID(c.Request.Context(), actor.UserID, upstreamTaskID)
	if !ok || callRec == nil {
		response.Fail(c, errs.NotFound())
		return
	}
	if callRec.Status == "running" && h.svc.IsAsyncCallExpired(*callRec) {
		_ = h.svc.FailAsyncVideoCall(c.Request.Context(), callRec.ID, "ASYNC_TASK_TIMEOUT", "async video task exceeded 3h timeout")
		writeNativeProtocolError(c, callRec.Protocol, http.StatusGatewayTimeout, "async_task_timeout", "异步视频任务已超过 3 小时未完成，已自动释放预冻结算力")
		return
	}
	rt, chOK := h.svc.ResolveChannelByID(c.Request.Context(), callRec.ChannelID)
	if !chOK || rt == nil {
		response.Fail(c, errs.NotFound())
		return
	}

	authMode := "bearer"
	switch vendorFlavor {
	case "vidu":
		authMode = "vidu_token"
	case "gemini_veo":
		authMode = "gemini"
	}

	endpoint := gatewayservice.NormalizeUpstreamRoot(rt.BaseURL, rootSuffix) + queryPath
	httpReq, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, endpoint, nil)
	if err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}
	gatewayservice.ApplyVideoAuthHeaders(httpReq, authMode, rt.BaseURL, rt.APIKey)

	resp, doErr := (&http.Client{Timeout: 45 * time.Second}).Do(httpReq)
	if doErr != nil {
		writeNativeProtocolError(c, callRec.Protocol, http.StatusBadGateway, "upstream_poll_failed", gatewayservice.RedactUpstreamSecrets(doErr.Error()))
		return
	}
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	_ = resp.Body.Close()

	respCT := resp.Header.Get("Content-Type")
	if strings.TrimSpace(respCT) == "" {
		respCT = "application/json; charset=utf-8"
	}
	if resp.StatusCode == http.StatusNotFound {
		_ = h.svc.FailAsyncVideoCall(c.Request.Context(), callRec.ID, "UPSTREAM_TASK_NOT_FOUND", "upstream video task returned HTTP 404")
		c.Data(resp.StatusCode, respCT, []byte(gatewayservice.RedactUpstreamSecrets(string(rawResp))))
		return
	}
	if resp.StatusCode >= 400 {
		c.Data(resp.StatusCode, respCT, []byte(gatewayservice.RedactUpstreamSecrets(string(rawResp))))
		return
	}

	outcome, rewrittenResp, cachedURL, auxFileID := h.inspectAndCacheVideoPollJSON(c, actor.UserID, vendorFlavor, rt.BaseURL, rt.APIKey, rawResp)
	if auxFileID != "" {
		h.svc.BindAuxLookupID(c.Request.Context(), callRec.ID, auxFileID)
	}
	switch outcome {
	case "succeeded":
		_ = h.svc.CompleteAsyncVideoCall(c.Request.Context(), callRec.ID, cachedURL)
	case "failed":
		_ = h.svc.FailAsyncVideoCall(c.Request.Context(), callRec.ID, "UPSTREAM_VIDEO_FAILED", "upstream video task failed")
	}

	c.Data(resp.StatusCode, respCT, rewrittenResp)
}

func requestBaseURL(c *gin.Context) string {
	if c == nil || c.Request == nil || strings.TrimSpace(c.Request.Host) == "" {
		return ""
	}
	proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto"))
	if idx := strings.IndexByte(proto, ','); idx > 0 {
		proto = strings.TrimSpace(proto[:idx])
	}
	if proto == "" {
		if c.Request.TLS != nil {
			proto = "https"
		} else {
			proto = "http"
		}
	}
	return proto + "://" + strings.TrimSpace(c.Request.Host)
}

func decodeVideoJSONMap(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	return doc, nil
}

func (h *Handler) handleHailuoFileRetrieve(c *gin.Context) {
	fileID := strings.TrimSpace(c.Query("file_id"))
	actor, _ := middleware.Actor(c)
	callRec, ok := h.svc.FindCallByUpstreamID(c.Request.Context(), actor.UserID, fileID)
	if !ok || callRec == nil {
		response.Fail(c, errs.NotFound())
		return
	}
	rt, chOK := h.svc.ResolveChannelByID(c.Request.Context(), callRec.ChannelID)
	if !chOK || rt == nil {
		response.Fail(c, errs.NotFound())
		return
	}
	endpoint := gatewayservice.NormalizeUpstreamRoot(rt.BaseURL, "/v1") + "/files/retrieve?file_id=" + url.QueryEscape(fileID)
	httpReq, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, endpoint, nil)
	if err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}
	httpReq.Header.Set("Authorization", "Bearer "+rt.APIKey)
	resp, doErr := (&http.Client{Timeout: 45 * time.Second}).Do(httpReq)
	if doErr != nil {
		writeNativeProtocolError(c, callRec.Protocol, http.StatusBadGateway, "upstream_retrieve_failed", gatewayservice.RedactUpstreamSecrets(doErr.Error()))
		return
	}
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		_ = h.svc.FailAsyncVideoCall(c.Request.Context(), callRec.ID, "UPSTREAM_FILE_NOT_FOUND", "upstream file retrieve returned HTTP 404")
	}

	doc, decErr := decodeVideoJSONMap(rawResp)
	if resp.StatusCode < 300 && decErr == nil {
		if br, ok := doc["base_resp"].(map[string]any); ok && asInt(br["status_code"]) != 0 {
			msg, _ := br["status_msg"].(string)
			_ = h.svc.FailAsyncVideoCall(c.Request.Context(), callRec.ID, "UPSTREAM_RETRIEVE_FAILED", msg)
		} else if fileObj, ok := doc["file"].(map[string]any); ok {
			if dl, ok := fileObj["download_url"].(string); ok && strings.HasPrefix(dl, "http") {
				cached := h.svc.CacheRemoteMedia30DWithBase(c.Request.Context(), actor.UserID, requestBaseURL(c), dl, "", "", "video/mp4", "mp4")
				fileObj["download_url"] = cached
				_ = h.svc.CompleteAsyncVideoCall(c.Request.Context(), callRec.ID, cached)
				if out, mErr := json.Marshal(doc); mErr == nil {
					rawResp = out
				}
			}
		}
	}
	respCT := resp.Header.Get("Content-Type")
	if strings.TrimSpace(respCT) == "" {
		respCT = "application/json; charset=utf-8"
	}
	c.Data(resp.StatusCode, respCT, rawResp)
}

func (h *Handler) handleOpenAIVideoContent(c *gin.Context, upstreamTaskID string) {
	actor, _ := middleware.Actor(c)
	callRec, ok := h.svc.FindCallByUpstreamID(c.Request.Context(), actor.UserID, upstreamTaskID)
	if !ok || callRec == nil {
		response.Fail(c, errs.NotFound())
		return
	}
	rt, chOK := h.svc.ResolveChannelByID(c.Request.Context(), callRec.ChannelID)
	if !chOK || rt == nil {
		response.Fail(c, errs.NotFound())
		return
	}
	endpoint := gatewayservice.NormalizeUpstreamRoot(rt.BaseURL, "/v1") + "/videos/" + url.PathEscape(upstreamTaskID) + "/content"
	httpReq, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, endpoint, nil)
	if err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}
	httpReq.Header.Set("Authorization", "Bearer "+rt.APIKey)
	resp, doErr := (&http.Client{Timeout: 120 * time.Second}).Do(httpReq)
	if doErr != nil {
		writeNativeProtocolError(c, callRec.Protocol, http.StatusBadGateway, "upstream_download_failed", gatewayservice.RedactUpstreamSecrets(doErr.Error()))
		return
	}
	defer resp.Body.Close()
	videoBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 96<<20))
	if readErr != nil {
		writeNativeProtocolError(c, callRec.Protocol, http.StatusBadGateway, "upstream_download_failed", gatewayservice.RedactUpstreamSecrets(readErr.Error()))
		return
	}
	respCT := resp.Header.Get("Content-Type")
	if strings.TrimSpace(respCT) == "" {
		respCT = "video/mp4"
	}
	if resp.StatusCode == http.StatusNotFound {
		_ = h.svc.FailAsyncVideoCall(c.Request.Context(), callRec.ID, "UPSTREAM_CONTENT_NOT_FOUND", "upstream video content returned HTTP 404")
	} else if resp.StatusCode < 300 {
		cachedURL := h.svc.SaveGeneratedMediaBytes30D(c.Request.Context(), actor.UserID, requestBaseURL(c), videoBytes, respCT, "mp4")
		_ = h.svc.CompleteAsyncVideoCall(c.Request.Context(), callRec.ID, cachedURL)
	}
	c.Data(resp.StatusCode, respCT, videoBytes)
}

func (h *Handler) inspectAndCacheVideoPollJSON(
	c *gin.Context,
	userID, flavor, upstreamBaseURL, upstreamAPIKey string,
	rawJSON []byte,
) (outcome string, rewritten []byte, cachedURL string, auxFileID string) {
	rewritten = rawJSON
	doc, err := decodeVideoJSONMap(rawJSON)
	if err != nil || doc == nil {
		return "running", rawJSON, "", ""
	}
	reqBase := requestBaseURL(c)
	cacheVid := func(rawURL string) string {
		hdrK, hdrV := "", ""
		if flavor == "gemini_veo" {
			hdrK, hdrV = "x-goog-api-key", upstreamAPIKey
		}
		return h.svc.CacheRemoteMedia30DWithUpstream(c.Request.Context(), userID, reqBase, upstreamBaseURL, rawURL, hdrK, hdrV, "video/mp4", "mp4")
	}

	switch flavor {
	case "seedance":
		st, _ := doc["status"].(string)
		stLower := strings.ToLower(strings.TrimSpace(st))
		if stLower == "succeeded" {
			if contentObj, ok := doc["content"].(map[string]any); ok {
				if u, ok := contentObj["video_url"].(string); ok && u != "" {
					cachedURL = cacheVid(u)
					contentObj["video_url"] = cachedURL
				}
			}
			if out, err := json.Marshal(doc); err == nil {
				rewritten = out
			}
			return "succeeded", rewritten, cachedURL, ""
		}
		if stLower == "failed" || stLower == "cancelled" || stLower == "canceled" {
			return "failed", rawJSON, "", ""
		}

	case "wan":
		if outObj, ok := doc["output"].(map[string]any); ok {
			st, _ := outObj["task_status"].(string)
			switch strings.ToUpper(strings.TrimSpace(st)) {
			case "SUCCEEDED":
				if u, ok := outObj["video_url"].(string); ok && u != "" {
					cachedURL = cacheVid(u)
					outObj["video_url"] = cachedURL
					if b, err := json.Marshal(doc); err == nil {
						rewritten = b
					}
				}
				return "succeeded", rewritten, cachedURL, ""
			case "FAILED", "CANCELED", "CANCELLED":
				return "failed", rawJSON, "", ""
			}
		}

	case "kling":
		if codeVal, hasCode := doc["code"]; hasCode && asInt(codeVal) != 0 {
			return "failed", rawJSON, "", ""
		}
		if dataObj, ok := doc["data"].(map[string]any); ok {
			st, _ := dataObj["task_status"].(string)
			switch strings.ToLower(strings.TrimSpace(st)) {
			case "succeed":
				if tr, ok := dataObj["task_result"].(map[string]any); ok {
					if vids, ok := tr["videos"].([]any); ok && len(vids) > 0 {
						if v0, ok := vids[0].(map[string]any); ok {
							if u, ok := v0["url"].(string); ok && u != "" {
								cachedURL = cacheVid(u)
								v0["url"] = cachedURL
								if b, err := json.Marshal(doc); err == nil {
									rewritten = b
								}
							}
						}
					}
				}
				return "succeeded", rewritten, cachedURL, ""
			case "failed":
				return "failed", rawJSON, "", ""
			}
		}

	case "vidu":
		st, _ := doc["state"].(string)
		switch strings.ToLower(strings.TrimSpace(st)) {
		case "success":
			if creations, ok := doc["creations"].([]any); ok && len(creations) > 0 {
				if c0, ok := creations[0].(map[string]any); ok {
					if u, ok := c0["url"].(string); ok && u != "" {
						cachedURL = cacheVid(u)
						c0["url"] = cachedURL
						if b, err := json.Marshal(doc); err == nil {
							rewritten = b
						}
					}
				}
			}
			return "succeeded", rewritten, cachedURL, ""
		case "failed":
			return "failed", rawJSON, "", ""
		}

	case "hailuo":
		if br, ok := doc["base_resp"].(map[string]any); ok && asInt(br["status_code"]) != 0 {
			return "failed", rawJSON, "", ""
		}
		st, _ := doc["status"].(string)
		switch strings.ToLower(strings.TrimSpace(st)) {
		case "success", "succeeded", "completed":
			auxFileID = gatewayservice.AsStringID(doc["file_id"])
			if u, ok := doc["video_url"].(string); ok && strings.HasPrefix(u, "http") {
				cachedURL = cacheVid(u)
				doc["video_url"] = cachedURL
				if b, mErr := json.Marshal(doc); mErr == nil {
					rewritten = b
				}
				return "succeeded", rewritten, cachedURL, auxFileID
			}
			// 二跳模式：仅绑定 AuxLookupID，待 /v1/files/retrieve 真正拿到 download_url（或后台对账轮询取回）后再原子实扣落账
			if auxFileID != "" {
				return "awaiting_retrieve", rewritten, "", auxFileID
			}
			return "succeeded", rewritten, "", ""
		case "fail", "failed", "error":
			return "failed", rawJSON, "", ""
		}

	case "gemini_veo":
		target := doc
		if inner, ok := doc["data"].(map[string]any); ok {
			target = inner
		}
		if target["error"] != nil {
			return "failed", rawJSON, "", ""
		}
		if done, _ := target["done"].(bool); done {
			if respObj, ok := target["response"].(map[string]any); ok {
				gvr, hasSingular := respObj["generateVideoResponse"].(map[string]any)
				if !hasSingular {
					gvr, _ = respObj["generateVideosResponse"].(map[string]any)
				}
				if gvr != nil {
					samples, ok := gvr["generatedSamples"].([]any)
					if !ok {
						samples, _ = gvr["generatedVideos"].([]any)
					}
					if len(samples) > 0 {
						if s0, ok := samples[0].(map[string]any); ok {
							if vidObj, ok := s0["video"].(map[string]any); ok {
								if uri, ok := vidObj["uri"].(string); ok && uri != "" {
									cachedURL = cacheVid(uri)
									vidObj["uri"] = cachedURL
								}
							}
						}
						if _, hasGenSamples := gvr["generatedSamples"]; !hasGenSamples {
							gvr["generatedSamples"] = samples
						}
					}
					if !hasSingular {
						respObj["generateVideoResponse"] = gvr
					}
					if b, mErr := json.Marshal(doc); mErr == nil {
						rewritten = b
					}
				}
			}
			return "succeeded", rewritten, cachedURL, ""
		}

	default: // openai_or_grok
		st, _ := doc["status"].(string)
		switch strings.ToLower(strings.TrimSpace(st)) {
		case "completed", "succeeded", "success", "done":
			changed := false
			if videoObj, ok := doc["video"].(map[string]any); ok {
				if u, ok := videoObj["url"].(string); ok && strings.HasPrefix(u, "http") {
					cachedURL = cacheVid(u)
					videoObj["url"] = cachedURL
					changed = true
				}
			}
			if cachedURL == "" {
				if contentObj, ok := doc["content"].(map[string]any); ok {
					for _, k := range []string{"video_url", "url"} {
						if u, ok := contentObj[k].(string); ok && strings.HasPrefix(u, "http") {
							cachedURL = cacheVid(u)
							contentObj[k] = cachedURL
							changed = true
							break
						}
					}
				}
			}
			if cachedURL == "" {
				for _, k := range []string{"video_url", "result_url", "url"} {
					if u, ok := doc[k].(string); ok && strings.HasPrefix(u, "http") {
						cachedURL = cacheVid(u)
						doc[k] = cachedURL
						changed = true
						break
					}
				}
			}
			if changed {
				if b, mErr := json.Marshal(doc); mErr == nil {
					rewritten = b
				}
			}
			return "succeeded", rewritten, cachedURL, ""
		case "failed", "error", "cancelled", "canceled":
			return "failed", rawJSON, "", ""
		}
	}
	return "running", rewritten, cachedURL, auxFileID
}
