package modelgw

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/volcengine/volcengine-go-sdk/service/arkruntime"
	arkmodel "github.com/volcengine/volcengine-go-sdk/service/arkruntime/model"
	"google.golang.org/genai"
)

// invokeLiveVideo dispatches async video generation across official Go SDKs
// (Volcengine Ark Seedance & Google GenAI Veo) and vertical video adapters (Wan / Kling / Hailuo / Vidu / Sora).
func (p *declarativeProvider) invokeLiveVideo(ctx context.Context, base, apiKey string, req UnifiedGenRequest) (*ProviderResult, bool, error) {
	pollCtx, cancel := context.WithTimeout(ctx, defaultAsyncTimeout)
	defer cancel()
	httpc := newSDKHTTPClient(45 * time.Second)

	durSec := req.DurationSec
	if durSec <= 0 {
		durSec = 5
	}
	resSpec := strings.TrimSpace(req.Resolution)
	if resSpec == "" {
		resSpec = "720p"
	}

	switch p.code {
	case "volc_seedance":
		return p.invokeVolcArkSeedanceVideo(pollCtx, ctx, httpc, base, apiKey, req, durSec, resSpec)
	case "gemini_veo_video":
		return p.invokeGoogleGenAIVeoVideo(pollCtx, ctx, httpc, base, apiKey, req, durSec, resSpec)
	default:
		return p.invokeVerticalVideo(pollCtx, ctx, httpc, base, apiKey, req, durSec, resSpec)
	}
}

func (p *declarativeProvider) invokeVolcArkSeedanceVideo(
	pollCtx context.Context,
	storeCtx context.Context,
	httpc *http.Client,
	base, apiKey string,
	req UnifiedGenRequest,
	durSec int,
	resSpec string,
) (*ProviderResult, bool, error) {
	arkClient := arkruntime.NewClientWithApiKey(
		apiKey,
		arkruntime.WithBaseUrl(strings.TrimRight(base, "/")),
		arkruntime.WithHTTPClient(httpc),
	)

	promptWithArgs := fmt.Sprintf("%s --resolution %s --duration %d", strings.TrimSpace(req.Prompt), resSpec, durSec)
	items := make([]*arkmodel.CreateContentGenerationContentItem, 0, 1+len(req.InputImages))
	items = append(items, &arkmodel.CreateContentGenerationContentItem{
		Type: arkmodel.ContentGenerationContentItemTypeText,
		Text: &promptWithArgs,
	})
	for _, img := range req.InputImages {
		u := strings.TrimSpace(img)
		if u != "" {
			items = append(items, &arkmodel.CreateContentGenerationContentItem{
				Type:     arkmodel.ContentGenerationContentItemTypeImage,
				ImageURL: &arkmodel.ImageURL{URL: u},
			})
		}
	}

	created, err := arkClient.CreateContentGenerationTask(pollCtx, arkmodel.CreateContentGenerationTaskRequest{
		Model:   req.ModelKey,
		Content: items,
	})
	if err != nil {
		return nil, false, err
	}
	taskID := strings.TrimSpace(created.ID)
	if taskID == "" {
		return nil, false, errors.New("volcengine seedance missing task id")
	}

	wait := defaultPollInitialInterval
	for {
		got, gErr := arkClient.GetContentGenerationTask(pollCtx, arkmodel.GetContentGenerationTaskRequest{
			ID: taskID,
		})
		if gErr != nil {
			return nil, false, gErr
		}
		status := strings.ToLower(strings.TrimSpace(got.Status))
		if status == "failed" || status == "cancelled" || status == "canceled" {
			errDetail := status
			if got.Error != nil && got.Error.Message != "" {
				errDetail = got.Error.Message
			}
			return nil, false, fmt.Errorf("volcengine seedance task failed: %s", errDetail)
		}
		vidURL := strings.TrimSpace(got.Content.VideoURL)
		if vidURL == "" {
			vidURL = strings.TrimSpace(got.Content.FileURL)
		}
		if (status == "succeeded" || status == "success" || status == "completed") && vidURL != "" {
			cached := p.cacheRemoteMediaURLToStorage(storeCtx, vidURL, "video/mp4", "mp4")
			return &ProviderResult{
				UpstreamTaskID: taskID,
				MediaURL:       cached,
				DurationMs:     durSec * 1000,
				Raw:            map[string]any{"provider": p.code, "live": true, "resolution": resSpec, "sdk": "volcengine-ark"},
			}, true, nil
		}

		if err := sleepWithContext(pollCtx, wait); err != nil {
			return nil, false, err
		}
		if wait < defaultPollMaxInterval {
			wait = min(defaultPollMaxInterval, wait*2)
		}
	}
}

func (p *declarativeProvider) invokeGoogleGenAIVeoVideo(
	pollCtx context.Context,
	storeCtx context.Context,
	httpc *http.Client,
	base, apiKey string,
	req UnifiedGenRequest,
	durSec int,
	resSpec string,
) (*ProviderResult, bool, error) {
	rootBase, apiVer := splitGeminiBaseAndVer(base)
	client, err := genai.NewClient(pollCtx, &genai.ClientConfig{
		APIKey:     apiKey,
		Backend:    genai.BackendGeminiAPI,
		HTTPClient: httpc,
		HTTPOptions: genai.HTTPOptions{
			BaseURL:    rootBase,
			APIVersion: apiVer,
		},
	})
	if err != nil {
		return nil, false, err
	}

	cleanModel := strings.TrimPrefix(strings.TrimSpace(req.ModelKey), "models/")
	var inputImage *genai.Image
	if len(req.InputImages) > 0 {
		if imgBytes, mimeType, ok := decodeImageInputBytes(pollCtx, httpc, req.InputImages[0]); ok && len(imgBytes) > 0 {
			inputImage = &genai.Image{
				ImageBytes: imgBytes,
				MIMEType:   mimeType,
			}
		}
	}

	dur32 := int32(durSec)
	cfg := &genai.GenerateVideosConfig{
		DurationSeconds: &dur32,
	}
	if resSpec == "720p" || resSpec == "1080p" {
		cfg.Resolution = resSpec
	}

	op, err := client.Models.GenerateVideos(pollCtx, cleanModel, req.Prompt, inputImage, cfg)
	if err != nil {
		return nil, false, err
	}
	if op == nil || strings.TrimSpace(op.Name) == "" {
		return nil, false, errors.New("gemini veo missing operation name")
	}

	wait := defaultPollInitialInterval
	for !op.Done {
		if err := sleepWithContext(pollCtx, wait); err != nil {
			return nil, false, err
		}
		if wait < defaultPollMaxInterval {
			wait = min(defaultPollMaxInterval, wait*2)
		}
		op, err = client.Operations.GetVideosOperation(pollCtx, op, nil)
		if err != nil {
			return nil, false, err
		}
		if op == nil {
			return nil, false, errors.New("gemini veo operation poll returned nil")
		}
	}

	if len(op.Error) > 0 {
		return nil, false, fmt.Errorf("veo operation failed: %v", op.Error)
	}
	if op.Response != nil {
		for _, gv := range op.Response.GeneratedVideos {
			if gv == nil || gv.Video == nil {
				continue
			}
			if len(gv.Video.VideoBytes) > 0 {
				mimeType := gv.Video.MIMEType
				if mimeType == "" {
					mimeType = "video/mp4"
				}
				mediaURL := p.cacheMediaBytesToStorage(gv.Video.VideoBytes, mimeType, "mp4")
				return &ProviderResult{
					UpstreamTaskID: op.Name,
					MediaURL:       mediaURL,
					DurationMs:     durSec * 1000,
					Raw:            map[string]any{"provider": p.code, "live": true, "sdk": "google-genai"},
				}, true, nil
			}
			if vidURI := strings.TrimSpace(gv.Video.URI); vidURI != "" {
				if strings.Contains(vidURI, "generativelanguage.googleapis.com") && !strings.Contains(vidURI, "key=") {
					sep := "?"
					if strings.Contains(vidURI, "?") {
						sep = "&"
					}
					vidURI += sep + "key=" + apiKey
				}
				cached := p.cacheRemoteMediaURLToStorage(storeCtx, vidURI, "video/mp4", "mp4")
				return &ProviderResult{
					UpstreamTaskID: op.Name,
					MediaURL:       cached,
					DurationMs:     durSec * 1000,
					Raw:            map[string]any{"provider": p.code, "live": true, "sdk": "google-genai"},
				}, true, nil
			}
		}
	}
	return nil, false, errors.New("veo operation finished without video output")
}
