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
			durationSec = asInt(paramsMap["duration"])
			if durationSec <= 0 {
				durationSec = asInt(paramsMap["durationSeconds"])
			}
		}
	}
	if durationSec <= 0 {
		for _, dk := range []string{"duration", "seconds"} {
			if d := asInt(bodyMap[dk]); d > 0 {
				durationSec = d
				break
			}
		}
	}
	switch {
	case strings.Contains(resolution, "4k") || strings.Contains(resolution, "2160") || strings.Contains(resolution, "3840"):
		resolution = "4k"
	case strings.Contains(resolution, "2k") || strings.Contains(resolution, "1440") || strings.Contains(resolution, "2560"):
		resolution = "2k"
	case strings.Contains(resolution, "1080") || strings.Contains(resolution, "1920") || strings.Contains(resolution, "fhd"):
		resolution = "1080p"
	case strings.Contains(resolution, "480") || strings.Contains(resolution, "540"):
		resolution = "480p"
	default:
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
			resolution = strings.ToLower(r)
		} else if strings.Contains(fields["size"], "1080") {
			resolution = "1080p"
		}
		if d, dErr := strconv.Atoi(strings.TrimSpace(fields["seconds"])); dErr == nil && d > 0 {
			durationSec = d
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
	if len(prep.Routes) == 0 {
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
		_ = h.svc.SubmitAsyncVideoCall(c.Request.Context(), prep, rt, upstreamTaskID, prompt, lat, attempts)

		respCT := resp.Header.Get("Content-Type")
		if strings.TrimSpace(respCT) == "" {
			respCT = "application/json; charset=utf-8"
		}
		c.Data(resp.StatusCode, respCT, rawResp)
		return
	}

	h.writeUpstreamFailureAndRelease(c, primaryProto, prep, prompt, attempts, lastStatus, lastCT, lastBody)
}

func (h *Handler) handleVideoPoll(c *gin.Context, upstreamTaskID, rootSuffix, queryPath, vendorFlavor string) {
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
		writeNativeProtocolError(c, callRec.Protocol, http.StatusBadGateway, "upstream_poll_failed", doErr.Error())
		return
	}
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	_ = resp.Body.Close()

	respCT := resp.Header.Get("Content-Type")
	if strings.TrimSpace(respCT) == "" {
		respCT = "application/json; charset=utf-8"
	}
	if resp.StatusCode >= 400 {
		c.Data(resp.StatusCode, respCT, rawResp)
		return
	}

	outcome, rewrittenResp, cachedURL, auxFileID := h.inspectAndCacheVideoPollJSON(c, actor.UserID, vendorFlavor, rt.APIKey, rawResp)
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
		writeNativeProtocolError(c, callRec.Protocol, http.StatusBadGateway, "upstream_retrieve_failed", doErr.Error())
		return
	}
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	_ = resp.Body.Close()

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
		writeNativeProtocolError(c, callRec.Protocol, http.StatusBadGateway, "upstream_download_failed", doErr.Error())
		return
	}
	defer resp.Body.Close()
	videoBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 96<<20))
	if readErr != nil {
		writeNativeProtocolError(c, callRec.Protocol, http.StatusBadGateway, "upstream_download_failed", readErr.Error())
		return
	}
	respCT := resp.Header.Get("Content-Type")
	if strings.TrimSpace(respCT) == "" {
		respCT = "video/mp4"
	}
	if resp.StatusCode < 300 {
		cachedURL := h.svc.SaveGeneratedMediaBytes30D(c.Request.Context(), actor.UserID, requestBaseURL(c), videoBytes, respCT, "mp4")
		_ = h.svc.CompleteAsyncVideoCall(c.Request.Context(), callRec.ID, cachedURL)
	}
	c.Data(resp.StatusCode, respCT, videoBytes)
}

func (h *Handler) inspectAndCacheVideoPollJSON(
	c *gin.Context,
	userID, flavor, upstreamAPIKey string,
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
		return h.svc.CacheRemoteMedia30DWithBase(c.Request.Context(), userID, reqBase, rawURL, hdrK, hdrV, "video/mp4", "mp4")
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
