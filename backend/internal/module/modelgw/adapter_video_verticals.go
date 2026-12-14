package modelgw

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// invokeVerticalVideo handles non-standard domestic and vertical async video generation protocols
// (Alibaba Bailian Wan 2.6/2.7, Kuaishou Kling, MiniMax Hailuo, Shengshu Vidu, and OpenAI /videos).
func (p *declarativeProvider) invokeVerticalVideo(
	pollCtx context.Context,
	storeCtx context.Context,
	httpc *http.Client,
	base, apiKey string,
	req UnifiedGenRequest,
	durSec int,
	resSpec string,
) (*ProviderResult, bool, error) {
	authHdr := map[string]string{"Authorization": "Bearer " + apiKey}

	switch p.code {
	case "aliyun_wan_video":
		inputObj := map[string]any{"prompt": req.Prompt}
		paramsObj := map[string]any{"duration": durSec}
		if len(req.InputImages) > 0 && strings.TrimSpace(req.InputImages[0]) != "" {
			inputObj["img_url"] = strings.TrimSpace(req.InputImages[0])
			paramsObj["resolution"] = strings.ToUpper(resSpec)
		} else {
			sizeVal := "1280*720"
			if strings.Contains(strings.ToLower(resSpec), "1080") {
				sizeVal = "1920*1080"
			} else if strings.Contains(resSpec, "*") {
				sizeVal = resSpec
			} else if strings.Contains(resSpec, "x") {
				sizeVal = strings.ReplaceAll(resSpec, "x", "*")
			}
			paramsObj["size"] = sizeVal
		}
		raw, status, err := doJSONRequest(pollCtx, httpc, http.MethodPost, base+"/services/aigc/video-generation/video-synthesis", map[string]string{
			"Authorization":     "Bearer " + apiKey,
			"X-DashScope-Async": "enable",
		}, map[string]any{
			"model":      req.ModelKey,
			"input":      inputObj,
			"parameters": paramsObj,
		})
		if err != nil {
			return nil, false, err
		}
		if status >= 400 {
			return nil, false, fmt.Errorf("dashscope wan video submit HTTP %d: %s", status, string(raw))
		}
		taskID := extractNestedString(raw, "output", "task_id")
		if taskID == "" {
			taskID = extractAnyTaskID(raw)
		}
		if taskID == "" {
			return nil, false, errors.New("dashscope wan video missing task_id")
		}
		vidURL, err := pollGenericAsyncMediaURL(pollCtx, httpc, base+"/tasks/"+taskID, authHdr)
		if err != nil {
			return nil, false, err
		}
		cached := p.cacheRemoteMediaURLToStorage(storeCtx, vidURL, "video/mp4", "mp4")
		return &ProviderResult{
			UpstreamTaskID: taskID,
			MediaURL:       cached,
			DurationMs:     durSec * 1000,
			Raw:            map[string]any{"provider": p.code, "live": true},
		}, true, nil

	case "kling_video":
		subPath := "/videos/text2video"
		payload := map[string]any{
			"model_name": req.ModelKey,
			"model":      req.ModelKey,
			"prompt":     req.Prompt,
			"duration":   strconv.Itoa(durSec),
		}
		if len(req.InputImages) > 0 && strings.TrimSpace(req.InputImages[0]) != "" {
			subPath = "/videos/image2video"
			payload["image"] = strings.TrimSpace(req.InputImages[0])
		}
		raw, status, err := doJSONRequest(pollCtx, httpc, http.MethodPost, base+subPath, authHdr, payload)
		if err != nil {
			return nil, false, err
		}
		if status >= 400 {
			return nil, false, fmt.Errorf("kling submit HTTP %d: %s", status, string(raw))
		}
		if directURL := extractAnyMediaURL(raw); directURL != "" {
			cached := p.cacheRemoteMediaURLToStorage(storeCtx, directURL, "video/mp4", "mp4")
			return &ProviderResult{
				UpstreamTaskID: extractAnyTaskID(raw),
				MediaURL:       cached,
				DurationMs:     durSec * 1000,
				Raw:            map[string]any{"provider": p.code, "live": true},
			}, true, nil
		}
		taskID := extractAnyTaskID(raw)
		if taskID == "" {
			return nil, false, errors.New("kling submit missing task_id")
		}
		vidURL, err := pollGenericAsyncMediaURL(pollCtx, httpc, base+subPath+"/"+taskID, authHdr)
		if err != nil {
			return nil, false, err
		}
		cached := p.cacheRemoteMediaURLToStorage(storeCtx, vidURL, "video/mp4", "mp4")
		return &ProviderResult{
			UpstreamTaskID: taskID,
			MediaURL:       cached,
			DurationMs:     durSec * 1000,
			Raw:            map[string]any{"provider": p.code, "live": true},
		}, true, nil

	case "minimax_hailuo_video":
		payload := map[string]any{
			"model":    req.ModelKey,
			"prompt":   req.Prompt,
			"duration": durSec,
		}
		if len(req.InputImages) > 0 && strings.TrimSpace(req.InputImages[0]) != "" {
			payload["first_frame_image"] = strings.TrimSpace(req.InputImages[0])
		}
		raw, status, err := doJSONRequest(pollCtx, httpc, http.MethodPost, base+"/video_generation", authHdr, payload)
		if err != nil {
			return nil, false, err
		}
		if status >= 400 {
			return nil, false, fmt.Errorf("minimax video submit HTTP %d: %s", status, string(raw))
		}
		taskID := extractAnyTaskID(raw)
		if taskID == "" {
			return nil, false, errors.New("minimax video missing task_id")
		}
		vidURL, err := pollMiniMaxVideo(pollCtx, httpc, base, taskID, authHdr)
		if err != nil {
			return nil, false, err
		}
		cached := p.cacheRemoteMediaURLToStorage(storeCtx, vidURL, "video/mp4", "mp4")
		return &ProviderResult{
			UpstreamTaskID: taskID,
			MediaURL:       cached,
			DurationMs:     durSec * 1000,
			Raw:            map[string]any{"provider": p.code, "live": true},
		}, true, nil

	default:
		reqHdr := authHdr
		submitPath := "/videos/generations"
		if p.code == "vidu_video" && strings.Contains(base, "vidu") {
			if strings.Contains(base, "api.vidu.") {
				reqHdr = map[string]string{"Authorization": "Token " + apiKey}
			}
			submitPath = "/ent/v2/text2video"
			if len(req.InputImages) > 0 {
				submitPath = "/ent/v2/img2video"
			}
		} else if p.code == "openai_sora_video" {
			submitPath = "/videos"
		}
		payload := map[string]any{
			"model":      req.ModelKey,
			"prompt":     req.Prompt,
			"resolution": resSpec,
			"duration":   durSec,
		}
		if len(req.InputImages) > 0 {
			payload["images"] = req.InputImages
			payload["image"] = req.InputImages[0]
		}
		raw, status, err := doJSONRequest(pollCtx, httpc, http.MethodPost, base+submitPath, reqHdr, payload)
		if err == nil && status == http.StatusNotFound && p.code == "openai_sora_video" {
			submitPath = "/videos/generations"
			raw, status, err = doJSONRequest(pollCtx, httpc, http.MethodPost, base+submitPath, reqHdr, payload)
		}
		if err != nil {
			return nil, false, err
		}
		if status >= 400 {
			return nil, false, fmt.Errorf("video upstream HTTP %d: %s", status, string(raw))
		}
		if directURL := extractAnyMediaURL(raw); directURL != "" {
			cached := p.cacheRemoteMediaURLToStorage(storeCtx, directURL, "video/mp4", "mp4")
			tID := extractAnyTaskID(raw)
			if tID == "" {
				tID = p.code + "_" + uuid.NewString()[:10]
			}
			return &ProviderResult{
				UpstreamTaskID: tID,
				MediaURL:       cached,
				DurationMs:     durSec * 1000,
				Raw:            map[string]any{"provider": p.code, "live": true},
			}, true, nil
		}
		taskID := extractAnyTaskID(raw)
		if taskID == "" {
			return nil, false, errors.New("video upstream returned neither media url nor task_id")
		}
		pollEndpoint := base + submitPath + "/" + taskID
		if p.code == "vidu_video" && strings.Contains(base, "vidu") {
			pollEndpoint = base + "/ent/v2/tasks/" + taskID + "/creations"
		}
		vidURL, err := pollGenericAsyncMediaURL(pollCtx, httpc, pollEndpoint, reqHdr)
		if err != nil {
			return nil, false, err
		}
		if p.code == "openai_sora_video" && vidURL == "" {
			vidURL = base + submitPath + "/" + taskID + "/content"
		}
		cached := p.cacheRemoteMediaURLToStorage(storeCtx, vidURL, "video/mp4", "mp4")
		return &ProviderResult{
			UpstreamTaskID: taskID,
			MediaURL:       cached,
			DurationMs:     durSec * 1000,
			Raw:            map[string]any{"provider": p.code, "live": true},
		}, true, nil
	}
}

func pollMiniMaxVideo(ctx context.Context, httpc *http.Client, base, taskID string, headers map[string]string) (string, error) {
	wait := defaultPollInitialInterval
	for {
		raw, status, err := doJSONRequest(ctx, httpc, http.MethodGet, base+"/query/video_generation?task_id="+taskID, headers, nil)
		if err != nil {
			return "", err
		}
		if status >= 400 {
			return "", fmt.Errorf("minimax poll HTTP %d: %s", status, string(raw))
		}
		if direct := extractAnyMediaURL(raw); direct != "" {
			return direct, nil
		}
		var q struct {
			Status string `json:"status"`
			FileID string `json:"file_id"`
		}
		_ = json.Unmarshal(raw, &q)
		st := strings.ToLower(strings.TrimSpace(q.Status))
		if st == "fail" || st == "failed" || st == "error" {
			return "", errors.New("minimax video task failed")
		}
		if (st == "success" || st == "succeeded") && q.FileID != "" {
			fRaw, fStatus, fErr := doJSONRequest(ctx, httpc, http.MethodGet, base+"/files/retrieve?file_id="+q.FileID, headers, nil)
			if fErr != nil || fStatus >= 400 {
				return "", fmt.Errorf("minimax file retrieve failed: %v", fErr)
			}
			if dl := extractAnyMediaURL(fRaw); dl != "" {
				return dl, nil
			}
		}
		if err := sleepWithContext(ctx, wait); err != nil {
			return "", err
		}
		if wait < defaultPollMaxInterval {
			wait = min(defaultPollMaxInterval, wait*2)
		}
	}
}
