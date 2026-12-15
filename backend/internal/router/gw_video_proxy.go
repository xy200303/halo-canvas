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

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/middleware"
	"github.com/halocanvas/halo-canvas/backend/internal/module/generation"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/response"
)

func registerGatewayVideoRoutes(gw *gin.RouterGroup, ct *Container) {
	// 1. Volcengine Ark Seedance (seedance-video)
	gw.POST("/api/v3/contents/generations/tasks", func(c *gin.Context) {
		handleGatewayVideoJSONCreate(c, ct, videoCreateSpec{
			protocols:    []string{"volc_seedance"},
			rootSuffix:   "/api/v3",
			submitPath:   "/contents/generations/tasks",
			modelField:   "model",
			authMode:     "bearer",
			extractIDKey: []string{"id"},
		})
	})
	gw.GET("/api/v3/contents/generations/tasks/:taskId", func(c *gin.Context) {
		handleGatewayVideoPoll(c, ct, c.Param("taskId"), "/api/v3", "/contents/generations/tasks/"+url.PathEscape(c.Param("taskId")), "seedance")
	})

	// 2. Alibaba DashScope Wan (wan-video)
	gw.POST("/api/v1/services/aigc/:service/video-synthesis", func(c *gin.Context) {
		svcName := c.Param("service")
		handleGatewayVideoJSONCreate(c, ct, videoCreateSpec{
			protocols:    []string{"aliyun_wan_video"},
			rootSuffix:   "/api/v1",
			submitPath:   "/services/aigc/" + svcName + "/video-synthesis",
			modelField:   "model",
			authMode:     "dashscope",
			extractIDKey: []string{"output.task_id", "task_id", "id"},
		})
	})
	gw.GET("/api/v1/tasks/:taskId", func(c *gin.Context) {
		handleGatewayVideoPoll(c, ct, c.Param("taskId"), "/api/v1", "/tasks/"+url.PathEscape(c.Param("taskId")), "wan")
	})

	// 3. Kuaishou Kling (kling-video)
	for _, op := range []string{"text2video", "image2video"} {
		opCopy := op
		gw.POST("/v1/videos/"+opCopy, func(c *gin.Context) {
			handleGatewayVideoJSONCreate(c, ct, videoCreateSpec{
				protocols:    []string{"kling_video"},
				rootSuffix:   "/v1",
				submitPath:   "/videos/" + opCopy,
				modelField:   "model_name",
				authMode:     "bearer",
				extractIDKey: []string{"data.task_id", "task_id", "id"},
			})
		})
		gw.GET("/v1/videos/"+opCopy+"/:taskId", func(c *gin.Context) {
			handleGatewayVideoPoll(c, ct, c.Param("taskId"), "/v1", "/videos/"+opCopy+"/"+url.PathEscape(c.Param("taskId")), "kling")
		})
	}

	// 4. xAI Grok & Grok2API (grok-video-generations / grok2api-video)
	gw.POST("/v1/videos/generations", func(c *gin.Context) {
		handleGatewayVideoJSONCreate(c, ct, videoCreateSpec{
			protocols:    []string{"grok_video", "grok2api_video", "openai_sora_video"},
			rootSuffix:   "/v1",
			submitPath:   "/videos/generations",
			modelField:   "model",
			authMode:     "bearer",
			extractIDKey: []string{"request_id", "id", "task_id"},
		})
	})

	// 5. OpenAI Sora & Multimodal Videos (openai-video / openai-multimodal-video)
	gw.POST("/v1/videos", func(c *gin.Context) {
		handleGatewayOpenAIVideosCreate(c, ct)
	})
	gw.GET("/v1/videos/:taskId", func(c *gin.Context) {
		handleGatewayVideoPoll(c, ct, c.Param("taskId"), "/v1", "/videos/"+url.PathEscape(c.Param("taskId")), "openai_or_grok")
	})
	gw.GET("/v1/videos/:taskId/content", func(c *gin.Context) {
		handleGatewayOpenAIVideoContent(c, ct, c.Param("taskId"))
	})

	// 6. Shengshu Vidu (vidu-video)
	gw.POST("/ent/v2/:operation", func(c *gin.Context) {
		op := c.Param("operation")
		handleGatewayVideoJSONCreate(c, ct, videoCreateSpec{
			protocols:    []string{"vidu_video"},
			rootSuffix:   "/ent/v2",
			submitPath:   "/" + op,
			modelField:   "model",
			authMode:     "vidu_token",
			extractIDKey: []string{"task_id", "id"},
		})
	})
	gw.GET("/ent/v2/tasks/:taskId/creations", func(c *gin.Context) {
		handleGatewayVideoPoll(c, ct, c.Param("taskId"), "/ent/v2", "/tasks/"+url.PathEscape(c.Param("taskId"))+"/creations", "vidu")
	})

	// 7. MiniMax Hailuo (hailuo-video)
	gw.POST("/v1/video_generation", func(c *gin.Context) {
		handleGatewayVideoJSONCreate(c, ct, videoCreateSpec{
			protocols:    []string{"minimax_hailuo_video"},
			rootSuffix:   "/v1",
			submitPath:   "/video_generation",
			modelField:   "model",
			authMode:     "bearer",
			extractIDKey: []string{"task_id", "id"},
		})
	})
	gw.GET("/v1/query/video_generation", func(c *gin.Context) {
		tid := strings.TrimSpace(c.Query("task_id"))
		handleGatewayVideoPoll(c, ct, tid, "/v1", "/query/video_generation?task_id="+url.QueryEscape(tid), "hailuo")
	})
	gw.GET("/v1/files/retrieve", func(c *gin.Context) {
		handleGatewayHailuoFileRetrieve(c, ct)
	})

	// 8. Google Gemini Veo long-running operation poll (GET /gw/v1beta/*opPath)
	gw.GET("/v1beta/*opPath", func(c *gin.Context) {
		opPath := strings.TrimPrefix(strings.TrimSpace(c.Param("opPath")), "/")
		handleGatewayVideoPoll(c, ct, opPath, "/v1beta", "/"+opPath, "gemini_veo")
	})

	// 9. Agnes video status poll (GET /gw/agnesapi?video_id=...&model_name=...)
	gw.GET("/agnesapi", func(c *gin.Context) {
		vidID := strings.TrimSpace(c.Query("video_id"))
		rawQ := c.Request.URL.RawQuery
		qPath := "/agnesapi"
		if rawQ != "" {
			qPath += "?" + rawQ
		}
		handleGatewayVideoPoll(c, ct, vidID, "", qPath, "openai_or_grok")
	})
}

type videoCreateSpec struct {
	protocols    []string
	rootSuffix   string
	submitPath   string
	modelField   string
	authMode     string
	extractIDKey []string
}

func normalizeUpstreamRoot(rawBase, wantSuffix string) string {
	b := strings.TrimRight(strings.TrimSpace(rawBase), "/")
	if wantSuffix == "" || strings.HasSuffix(strings.ToLower(b), strings.ToLower(wantSuffix)) {
		return b
	}
	if wantSuffix == "/v1beta" && strings.HasSuffix(strings.ToLower(b), "/v1") {
		return b[:len(b)-3] + "/v1beta"
	}
	return b + wantSuffix
}

func applyVideoAuthHeaders(req *http.Request, authMode, baseURL, apiKey string) {
	switch authMode {
	case "dashscope":
		req.Header.Set("Authorization", "Bearer "+apiKey)
		req.Header.Set("X-DashScope-Async", "enable")
	case "vidu_token":
		if strings.Contains(strings.ToLower(baseURL), "vidu") {
			req.Header.Set("Authorization", "Token "+apiKey)
		} else {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
	case "gemini":
		req.Header.Set("x-goog-api-key", apiKey)
	default:
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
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
			if ds, ok := bodyMap[dk].(string); ok {
				if parsed, err := strconv.Atoi(strings.TrimSpace(ds)); err == nil && parsed > 0 {
					durationSec = parsed
					break
				}
			}
		}
	}
	if strings.Contains(resolution, "1080") {
		resolution = "1080p"
	} else if resolution == "" || strings.Contains(resolution, "720") {
		resolution = "720p"
	}
	if durationSec <= 0 {
		durationSec = 5
	}
	return modelKey, prompt, resolution, durationSec
}

func handleGatewayVideoJSONCreate(c *gin.Context, ct *Container, spec videoCreateSpec) {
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
	executeVideoCreateFlow(c, ct, spec, modelKey, prompt, resolution, durationSec, func(rt modelgw.ChatRouteCandidate) ([]byte, string, string, error) {
		cloned := make(map[string]any, len(bodyMap)+1)
		for k, v := range bodyMap {
			cloned[k] = v
		}
		cloned[spec.modelField] = rt.UpstreamModelID
		b, mErr := json.Marshal(cloned)
		endpoint := normalizeUpstreamRoot(rt.BaseURL, spec.rootSuffix) + spec.submitPath
		return b, "application/json", endpoint, mErr
	})
}

func handleGatewayGeminiVideoCreate(c *gin.Context, ct *Container) {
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
	executeVideoCreateFlow(c, ct, spec, modelKey, prompt, resolution, durationSec, func(rt modelgw.ChatRouteCandidate) ([]byte, string, string, error) {
		upModel := strings.TrimPrefix(strings.TrimSpace(rt.UpstreamModelID), "models/")
		endpoint := normalizeUpstreamRoot(rt.BaseURL, "/v1beta") + "/models/" + url.PathEscape(upModel) + ":predictLongRunning"
		return rawBody, "application/json", endpoint, nil
	})
}

func handleGatewayOpenAIVideosCreate(c *gin.Context, ct *Container) {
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
		protocols:    []string{"openai_sora_video", "openai_multimodal_video", "agnes_video"},
		rootSuffix:   "/v1",
		submitPath:   "/videos",
		authMode:     "bearer",
		extractIDKey: []string{"id", "video_id", "data.id", "task_id"},
	}
	executeVideoCreateFlow(c, ct, spec, modelKey, prompt, resolution, durationSec, func(rt modelgw.ChatRouteCandidate) ([]byte, string, string, error) {
		endpoint := normalizeUpstreamRoot(rt.BaseURL, "/v1") + "/videos"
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

func executeVideoCreateFlow(
	c *gin.Context,
	ct *Container,
	spec videoCreateSpec,
	modelKey, prompt, resolution string,
	durationSec int,
	buildPayload func(rt modelgw.ChatRouteCandidate) (body []byte, contentType string, endpoint string, err error),
) {
	userID := c.GetString(middleware.CtxKeyUserID)
	if err := ct.Content.CheckModeration(c.Request.Context(), userID, prompt); err != nil {
		response.Fail(c, err)
		return
	}

	tier, planCode, discount := resolveCallerTierAndDiscount(c.Request.Context(), ct, userID)
	est, err := ct.ModelGW.EstimateAndAuthorize(c.Request.Context(), modelgw.UnifiedGenRequest{
		ModelKey:    modelKey,
		MediaType:   "video",
		Prompt:      prompt,
		Resolution:  resolution,
		DurationSec: durationSec,
	}, tier, planCode, discount)
	if err != nil {
		response.Fail(c, err)
		return
	}

	routes, _ := ct.ModelGW.ResolveRoutes(c.Request.Context(), modelKey)
	liveRoutes := filterLiveRoutes(routes, spec.protocols...)
	taskID := "vid_" + uuid.NewString()
	primaryProto := spec.protocols[0]

	if len(liveRoutes) == 0 {
		writeUnconfiguredAndRecord(c, ct, taskID, userID, "video", modelKey, primaryProto, prompt, discount, est)
		return
	}

	if _, err := ct.Billing.HoldBalanceForTask(c.Request.Context(), userID, taskID, est.FinalYuan); err != nil {
		response.Fail(c, err)
		return
	}

	httpc := &http.Client{Timeout: 90 * time.Second}
	attempts := make([]modelgw.RouteAttempt, 0, len(liveRoutes))
	var lastStatus int
	var lastBody []byte
	var lastCT string

	for _, rt := range liveRoutes {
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
		applyVideoAuthHeaders(httpReq, spec.authMode, rt.BaseURL, rt.APIKey)

		resp, doErr := httpc.Do(httpReq)
		lat := max(1, int(time.Since(started).Milliseconds()))
		if doErr != nil {
			ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, doErr.Error()))
			continue
		}
		rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()

		if resp.StatusCode >= 300 || isVendorCreateErrorJSON(rawResp) {
			lastStatus = resp.StatusCode
			if lastStatus < 400 {
				lastStatus = http.StatusBadGateway
			}
			lastBody = rawResp
			lastCT = resp.Header.Get("Content-Type")
			ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "HTTP "+strconv.Itoa(resp.StatusCode)))
			continue
		}

		upstreamTaskID := extractJSONPathStrings(rawResp, spec.extractIDKey...)
		if upstreamTaskID == "" {
			lastStatus = http.StatusBadGateway
			lastBody = rawResp
			lastCT = resp.Header.Get("Content-Type")
			ct.ModelGW.RecordRouteOutcome(rt.ChannelID, false, lat)
			attempts = append(attempts, failedAttempt(rt, lat, "missing upstream task_id"))
			continue
		}

		ct.ModelGW.RecordRouteOutcome(rt.ChannelID, true, lat)
		attempts = append(attempts, succeededAttempt(rt, lat))

		ct.Generation.RecordAsyncSubmit(c.Request.Context(), generation.AsyncSubmitRecord{
			TaskID:           taskID,
			UpstreamTaskID:   upstreamTaskID,
			UserID:           userID,
			MediaType:        "video",
			ModelKey:         modelKey,
			Prompt:           prompt,
			Resolution:       resolution,
			DurationSec:      durationSec,
			ChannelID:        rt.ChannelID,
			ChannelName:      rt.ChannelName,
			Protocol:         rt.Protocol,
			UpstreamModelID:  rt.UpstreamModelID,
			LatencyMs:        lat,
			EstimatedYuan:    est.FinalYuan,
			UpstreamCostYuan: est.UpstreamCostYuan,
			CostFactor:       rt.CostFactor,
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

	releaseAndWriteUpstreamFailure(c, ct, primaryProto, taskID, userID, "video", modelKey, prompt, discount, est, attempts, lastStatus, lastCT, lastBody)
}

func handleGatewayVideoPoll(
	c *gin.Context,
	ct *Container,
	upstreamTaskID, rootSuffix, queryPath, vendorFlavor string,
) {
	userID := c.GetString(middleware.CtxKeyUserID)
	task, ok := ct.Generation.FindTaskByUpstreamID(c.Request.Context(), userID, upstreamTaskID)
	if !ok || task == nil {
		response.Fail(c, errs.NotFound())
		return
	}
	rt, chOK := ct.ModelGW.ResolveChannelByID(c.Request.Context(), task.ChannelID)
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

	endpoint := normalizeUpstreamRoot(rt.BaseURL, rootSuffix) + queryPath
	httpReq, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, endpoint, nil)
	if err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}
	applyVideoAuthHeaders(httpReq, authMode, rt.BaseURL, rt.APIKey)

	resp, doErr := (&http.Client{Timeout: 45 * time.Second}).Do(httpReq)
	if doErr != nil {
		writeNativeProtocolError(c, task.Protocol, http.StatusBadGateway, "upstream_poll_failed", doErr.Error())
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

	outcome, rewrittenResp, cachedURL, auxFileID := inspectAndCacheVideoPollJSON(c, ct, vendorFlavor, rt.APIKey, rawResp)
	if auxFileID != "" {
		ct.Generation.BindAuxLookupKey(c.Request.Context(), task.ID, auxFileID)
	}
	switch outcome {
	case "succeeded":
		_, _ = ct.Generation.CompleteAsyncTask(c.Request.Context(), task.ID, cachedURL)
	case "failed":
		ct.Generation.FailAsyncTask(c.Request.Context(), task.ID, "UPSTREAM_VIDEO_FAILED", "upstream video task failed")
	}

	c.Data(resp.StatusCode, respCT, rewrittenResp)
}

func handleGatewayHailuoFileRetrieve(c *gin.Context, ct *Container) {
	fileID := strings.TrimSpace(c.Query("file_id"))
	userID := c.GetString(middleware.CtxKeyUserID)
	task, ok := ct.Generation.FindTaskByUpstreamID(c.Request.Context(), userID, fileID)
	if !ok || task == nil {
		response.Fail(c, errs.NotFound())
		return
	}
	rt, chOK := ct.ModelGW.ResolveChannelByID(c.Request.Context(), task.ChannelID)
	if !chOK || rt == nil {
		response.Fail(c, errs.NotFound())
		return
	}
	endpoint := normalizeUpstreamRoot(rt.BaseURL, "/v1") + "/files/retrieve?file_id=" + url.QueryEscape(fileID)
	httpReq, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, endpoint, nil)
	if err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}
	httpReq.Header.Set("Authorization", "Bearer "+rt.APIKey)
	resp, doErr := (&http.Client{Timeout: 45 * time.Second}).Do(httpReq)
	if doErr != nil {
		writeNativeProtocolError(c, task.Protocol, http.StatusBadGateway, "upstream_retrieve_failed", doErr.Error())
		return
	}
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	_ = resp.Body.Close()

	var doc map[string]any
	if resp.StatusCode < 300 && json.Unmarshal(rawResp, &doc) == nil {
		if fileObj, ok := doc["file"].(map[string]any); ok {
			if dl, ok := fileObj["download_url"].(string); ok && strings.HasPrefix(dl, "http") {
				cached := cacheRemoteAsset30d(c.Request.Context(), ct, dl, "", "", "video/mp4", "mp4")
				fileObj["download_url"] = cached
				_, _ = ct.Generation.CompleteAsyncTask(c.Request.Context(), task.ID, cached)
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

func handleGatewayOpenAIVideoContent(c *gin.Context, ct *Container, upstreamTaskID string) {
	userID := c.GetString(middleware.CtxKeyUserID)
	task, ok := ct.Generation.FindTaskByUpstreamID(c.Request.Context(), userID, upstreamTaskID)
	if !ok || task == nil {
		response.Fail(c, errs.NotFound())
		return
	}
	rt, chOK := ct.ModelGW.ResolveChannelByID(c.Request.Context(), task.ChannelID)
	if !chOK || rt == nil {
		response.Fail(c, errs.NotFound())
		return
	}
	endpoint := normalizeUpstreamRoot(rt.BaseURL, "/v1") + "/videos/" + url.PathEscape(upstreamTaskID) + "/content"
	httpReq, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, endpoint, nil)
	if err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}
	httpReq.Header.Set("Authorization", "Bearer "+rt.APIKey)
	resp, doErr := (&http.Client{Timeout: 120 * time.Second}).Do(httpReq)
	if doErr != nil {
		writeNativeProtocolError(c, task.Protocol, http.StatusBadGateway, "upstream_download_failed", doErr.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 300 {
		_, _ = ct.Generation.CompleteAsyncTask(c.Request.Context(), task.ID, "")
	}
	respCT := resp.Header.Get("Content-Type")
	if strings.TrimSpace(respCT) == "" {
		respCT = "video/mp4"
	}
	c.DataFromReader(resp.StatusCode, resp.ContentLength, respCT, resp.Body, nil)
}

func inspectAndCacheVideoPollJSON(
	c *gin.Context,
	ct *Container,
	flavor, upstreamAPIKey string,
	rawJSON []byte,
) (outcome string, rewritten []byte, cachedURL string, auxFileID string) {
	rewritten = rawJSON
	var doc map[string]any
	if json.Unmarshal(rawJSON, &doc) != nil {
		return "running", rawJSON, "", ""
	}

	cacheVid := func(rawURL string) string {
		extraHdrK, extraHdrV := "", ""
		if flavor == "gemini_veo" {
			extraHdrK, extraHdrV = "x-goog-api-key", upstreamAPIKey
		}
		return cacheRemoteAsset30d(c.Request.Context(), ct, rawURL, extraHdrK, extraHdrV, "video/mp4", "mp4")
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
		switch strings.TrimSpace(st) {
		case "Success":
			auxFileID, _ = doc["file_id"].(string)
			return "succeeded", rawJSON, "", auxFileID
		case "Fail":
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
				if gvr, ok := respObj["generateVideoResponse"].(map[string]any); ok {
					if samples, ok := gvr["generatedSamples"].([]any); ok && len(samples) > 0 {
						if s0, ok := samples[0].(map[string]any); ok {
							if vidObj, ok := s0["video"].(map[string]any); ok {
								if uri, ok := vidObj["uri"].(string); ok && uri != "" {
									cachedURL = cacheVid(uri)
									vidObj["uri"] = cachedURL
									if b, err := json.Marshal(doc); err == nil {
										rewritten = b
									}
								}
							}
						}
					}
				}
			}
			return "succeeded", rewritten, cachedURL, ""
		}

	default: // openai_or_grok
		target := doc
		if inner, ok := doc["data"].(map[string]any); ok {
			target = inner
		}
		if target["error"] != nil {
			return "failed", rawJSON, "", ""
		}
		st, _ := target["status"].(string)
		stLower := strings.ToLower(strings.TrimSpace(st))
		if stLower == "failed" || stLower == "cancelled" || stLower == "canceled" {
			return "failed", rawJSON, "", ""
		}
		if stLower == "done" {
			if vidObj, ok := target["video"].(map[string]any); ok {
				if u, ok := vidObj["url"].(string); ok && u != "" {
					cachedURL = cacheVid(u)
					vidObj["url"] = cachedURL
					if b, err := json.Marshal(doc); err == nil {
						rewritten = b
					}
					return "succeeded", rewritten, cachedURL, ""
				}
			}
			return "failed", rawJSON, "", ""
		}
		for _, k := range []string{"video_url", "result_url", "url"} {
			if u, ok := target[k].(string); ok && strings.HasPrefix(u, "http") {
				cachedURL = cacheVid(u)
				target[k] = cachedURL
				if b, err := json.Marshal(doc); err == nil {
					rewritten = b
				}
				return "succeeded", rewritten, cachedURL, ""
			}
		}
		if stLower == "completed" {
			return "succeeded", rawJSON, "", ""
		}
	}

	return "running", rawJSON, "", ""
}

func isVendorCreateErrorJSON(raw []byte) bool {
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return false
	}
	if doc["error"] != nil {
		return true
	}
	if codeVal, exists := doc["code"]; exists {
		switch cv := codeVal.(type) {
		case float64:
			if cv != 0 {
				return true
			}
		case string:
			if cv != "" && cv != "0" && !strings.EqualFold(cv, "success") {
				return true
			}
		}
	}
	if br, ok := doc["base_resp"].(map[string]any); ok && asInt(br["status_code"]) != 0 {
		return true
	}
	return false
}

func extractJSONPathStrings(raw []byte, paths ...string) string {
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	for _, p := range paths {
		var cur any = doc
		for _, seg := range strings.Split(p, ".") {
			m, ok := cur.(map[string]any)
			if !ok {
				cur = nil
				break
			}
			cur = m[seg]
		}
		if s, ok := cur.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
