package modelgw

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openai/openai-go/v3"
	openaiopt "github.com/openai/openai-go/v3/option"
	"github.com/volcengine/volcengine-go-sdk/service/arkruntime"
	arkmodel "github.com/volcengine/volcengine-go-sdk/service/arkruntime/model"
	"google.golang.org/genai"
)

// invokeLiveImage dispatches image generation & editing across official Go SDKs
// (google.golang.org/genai, volcengine arkruntime, openai-go/v3) and vertical async image APIs (BFL Flux, DashScope Wanx).
func (p *declarativeProvider) invokeLiveImage(ctx context.Context, base, apiKey string, req UnifiedGenRequest) (*ProviderResult, bool, error) {
	httpc := newSDKHTTPClient(90 * time.Second)
	size := strings.TrimSpace(req.Resolution)
	if size == "" {
		size = "1024x1024"
	}

	// 1. Black Forest Labs Flux native async API
	if p.code == "flux_image" && (strings.Contains(base, "bfl.ai") || strings.Contains(base, "bfl.ml")) {
		return p.invokeFluxAsyncImage(ctx, httpc, base, apiKey, req)
	}

	// 2. Alibaba DashScope Wanx async image synthesis
	if p.code == "aliyun_wanx_image" && (strings.HasSuffix(base, "/api/v1") || !strings.Contains(base, "/compatible-mode")) {
		return p.invokeAliyunWanxAsyncImage(ctx, httpc, base, apiKey, req, size)
	}

	// 3. Google Gemini Image / Imagen via official google.golang.org/genai SDK
	if p.code == "gemini_image" {
		return p.invokeGoogleGenAIImage(ctx, httpc, base, apiKey, req)
	}

	// 4. ByteDance Volcengine Doubao Seedream via official volcengine-go-sdk/service/arkruntime
	if p.code == "volc_seedream_image" || strings.Contains(strings.ToLower(base), "volces.com") {
		return p.invokeVolcArkSeedreamImage(ctx, httpc, base, apiKey, req, size)
	}

	// 5. OpenAI & OpenAI-compatible Images (/images/generations & /images/edits) via official openai-go/v3
	return p.invokeOpenAISDKImage(ctx, httpc, base, apiKey, req, size)
}

func (p *declarativeProvider) invokeGoogleGenAIImage(
	ctx context.Context,
	httpc *http.Client,
	base, apiKey string,
	req UnifiedGenRequest,
) (*ProviderResult, bool, error) {
	rootBase, apiVer := splitGeminiBaseAndVer(base)
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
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
	if strings.HasPrefix(strings.ToLower(cleanModel), "imagen-") {
		res, iErr := client.Models.GenerateImages(ctx, cleanModel, req.Prompt, &genai.GenerateImagesConfig{
			NumberOfImages: 1,
		})
		if iErr != nil {
			return nil, false, iErr
		}
		for _, gi := range res.GeneratedImages {
			if gi != nil && gi.Image != nil && len(gi.Image.ImageBytes) > 0 {
				mimeType := gi.Image.MIMEType
				if mimeType == "" {
					mimeType = "image/png"
				}
				mediaURL := p.cacheMediaBytesToStorage(gi.Image.ImageBytes, mimeType, "png")
				return &ProviderResult{
					UpstreamTaskID: "imagen_" + uuid.NewString()[:10],
					MediaURL:       mediaURL,
					ThumbnailURL:   mediaURL,
					Raw:            map[string]any{"provider": p.code, "live": true, "sdk": "google-genai"},
				}, true, nil
			}
		}
		return nil, false, errors.New("imagen response missing image bytes")
	}

	parts := make([]*genai.Part, 0, 1+len(req.InputImages))
	parts = append(parts, genai.NewPartFromText(req.Prompt))
	for _, imgRef := range req.InputImages {
		if imgBytes, mimeType, ok := decodeImageInputBytes(ctx, httpc, imgRef); ok && len(imgBytes) > 0 {
			parts = append(parts, genai.NewPartFromBytes(imgBytes, mimeType))
		}
	}

	resp, gErr := client.Models.GenerateContent(ctx, cleanModel, []*genai.Content{
		{
			Role:  genai.RoleUser,
			Parts: parts,
		},
	}, &genai.GenerateContentConfig{
		ResponseModalities: []string{"TEXT", "IMAGE"},
	})
	if gErr != nil {
		return nil, false, gErr
	}
	if resp != nil {
		for _, cand := range resp.Candidates {
			if cand == nil || cand.Content == nil {
				continue
			}
			for _, pt := range cand.Content.Parts {
				if pt != nil && pt.InlineData != nil && len(pt.InlineData.Data) > 0 {
					mimeType := pt.InlineData.MIMEType
					if mimeType == "" {
						mimeType = "image/png"
					}
					mediaURL := p.cacheMediaBytesToStorage(pt.InlineData.Data, mimeType, "png")
					return &ProviderResult{
						UpstreamTaskID: "gemini_img_" + uuid.NewString()[:10],
						MediaURL:       mediaURL,
						ThumbnailURL:   mediaURL,
						Raw:            map[string]any{"provider": p.code, "live": true, "sdk": "google-genai"},
					}, true, nil
				}
			}
		}
	}
	return nil, false, errors.New("gemini image response missing inlineData")
}

func (p *declarativeProvider) invokeVolcArkSeedreamImage(
	ctx context.Context,
	httpc *http.Client,
	base, apiKey string,
	req UnifiedGenRequest,
	size string,
) (*ProviderResult, bool, error) {
	arkClient := arkruntime.NewClientWithApiKey(
		apiKey,
		arkruntime.WithBaseUrl(strings.TrimRight(base, "/")),
		arkruntime.WithHTTPClient(httpc),
	)
	arkReq := arkmodel.GenerateImagesRequest{
		Model:  req.ModelKey,
		Prompt: req.Prompt,
		Size:   &size,
	}
	if len(req.InputImages) == 1 {
		arkReq.Image = req.InputImages[0]
	} else if len(req.InputImages) > 1 {
		arkReq.Image = req.InputImages
	}

	res, err := arkClient.GenerateImages(ctx, arkReq)
	if err != nil {
		return nil, false, err
	}
	if len(res.Data) > 0 && res.Data[0] != nil {
		taskID := p.code + "_" + uuid.NewString()[:10]
		if res.Data[0].B64Json != nil && *res.Data[0].B64Json != "" {
			if decoded, dErr := base64.StdEncoding.DecodeString(*res.Data[0].B64Json); dErr == nil && len(decoded) > 0 {
				mediaURL := p.cacheMediaBytesToStorage(decoded, "image/png", "png")
				return &ProviderResult{
					UpstreamTaskID: taskID,
					MediaURL:       mediaURL,
					ThumbnailURL:   mediaURL,
					Raw:            map[string]any{"provider": p.code, "live": true, "sdk": "volcengine-ark"},
				}, true, nil
			}
		}
		if res.Data[0].Url != nil && *res.Data[0].Url != "" {
			cached := p.cacheRemoteMediaURLToStorage(ctx, *res.Data[0].Url, "image/png", "png")
			return &ProviderResult{
				UpstreamTaskID: taskID,
				MediaURL:       cached,
				ThumbnailURL:   cached,
				Raw:            map[string]any{"provider": p.code, "live": true, "sdk": "volcengine-ark"},
			}, true, nil
		}
	}
	return nil, false, errors.New("volcengine seedream returned empty image data")
}

func (p *declarativeProvider) invokeOpenAISDKImage(
	ctx context.Context,
	httpc *http.Client,
	base, apiKey string,
	req UnifiedGenRequest,
	size string,
) (*ProviderResult, bool, error) {
	client := openai.NewClient(
		openaiopt.WithAPIKey(apiKey),
		openaiopt.WithBaseURL(strings.TrimRight(base, "/")+"/"),
		openaiopt.WithHTTPClient(httpc),
		openaiopt.WithMaxRetries(0),
	)

	// Official OpenAI /images/edits multipart when reference images are supplied against api.openai.com
	if p.code == "openai_images" && len(req.InputImages) > 0 && strings.Contains(base, "api.openai.com") {
		if imgBytes, mimeType, ok := decodeImageInputBytes(ctx, httpc, req.InputImages[0]); ok && len(imgBytes) > 0 {
			editRes, editErr := client.Images.Edit(ctx, openai.ImageEditParams{
				Model:  openai.ImageModel(req.ModelKey),
				Prompt: req.Prompt,
				Size:   openai.ImageEditParamsSize(size),
				Image: openai.ImageEditParamsImageUnion{
					OfFile: openai.File(bytes.NewReader(imgBytes), "reference.png", mimeType),
				},
			})
			if editErr == nil && editRes != nil && len(editRes.Data) > 0 {
				if out, parsedOK := p.extractOpenAISDKImagesResponse(ctx, editRes); parsedOK {
					return out, true, nil
				}
			}
		}
	}

	reqOpts := make([]openaiopt.RequestOption, 0, 1)
	if len(req.InputImages) > 0 && !strings.Contains(base, "api.openai.com") {
		reqOpts = append(reqOpts, openaiopt.WithJSONSet("image", req.InputImages[0]))
	}
	genRes, err := client.Images.Generate(ctx, openai.ImageGenerateParams{
		Model:  openai.ImageModel(req.ModelKey),
		Prompt: req.Prompt,
		Size:   openai.ImageGenerateParamsSize(size),
	}, reqOpts...)
	if err != nil {
		return nil, false, err
	}
	if out, parsedOK := p.extractOpenAISDKImagesResponse(ctx, genRes); parsedOK {
		return out, true, nil
	}
	return nil, false, nil
}

func (p *declarativeProvider) extractOpenAISDKImagesResponse(ctx context.Context, res *openai.ImagesResponse) (*ProviderResult, bool) {
	if res == nil || len(res.Data) == 0 {
		return nil, false
	}
	taskID := p.code + "_" + uuid.NewString()[:10]
	if res.Data[0].B64JSON != "" {
		if decoded, dErr := base64.StdEncoding.DecodeString(res.Data[0].B64JSON); dErr == nil && len(decoded) > 0 {
			mediaURL := p.cacheMediaBytesToStorage(decoded, "image/png", "png")
			return &ProviderResult{
				UpstreamTaskID: taskID,
				MediaURL:       mediaURL,
				ThumbnailURL:   mediaURL,
				Raw:            map[string]any{"provider": p.code, "live": true, "sdk": "openai-go/v3"},
			}, true
		}
	}
	if res.Data[0].URL != "" {
		cached := p.cacheRemoteMediaURLToStorage(ctx, res.Data[0].URL, "image/png", "png")
		return &ProviderResult{
			UpstreamTaskID: taskID,
			MediaURL:       cached,
			ThumbnailURL:   cached,
			Raw:            map[string]any{"provider": p.code, "live": true, "sdk": "openai-go/v3"},
		}, true
	}
	return nil, false
}

func (p *declarativeProvider) invokeFluxAsyncImage(
	ctx context.Context,
	httpc *http.Client,
	base, apiKey string,
	req UnifiedGenRequest,
) (*ProviderResult, bool, error) {
	endpoint := base + "/" + strings.TrimLeft(req.ModelKey, "/")
	raw, status, err := doJSONRequest(ctx, httpc, http.MethodPost, endpoint, map[string]string{
		"x-key":         apiKey,
		"Authorization": "Bearer " + apiKey,
	}, map[string]any{
		"prompt": req.Prompt,
	})
	if err != nil {
		return nil, false, err
	}
	if status >= 400 {
		return nil, false, fmt.Errorf("upstream flux HTTP %d: %s", status, string(raw))
	}
	var sub struct {
		ID         string `json:"id"`
		PollingURL string `json:"polling_url"`
	}
	if err := json.Unmarshal(raw, &sub); err != nil || sub.ID == "" {
		return nil, false, errors.New("flux submit missing task id")
	}
	pollURL := strings.TrimSpace(sub.PollingURL)
	if pollURL == "" {
		pollURL = base + "/get_result?id=" + sub.ID
	}
	imgURL, err := pollGenericAsyncMediaURL(ctx, httpc, pollURL, map[string]string{
		"x-key":         apiKey,
		"Authorization": "Bearer " + apiKey,
	})
	if err != nil {
		return nil, false, err
	}
	cached := p.cacheRemoteMediaURLToStorage(ctx, imgURL, "image/png", "png")
	return &ProviderResult{
		UpstreamTaskID: sub.ID,
		MediaURL:       cached,
		ThumbnailURL:   cached,
		Raw:            map[string]any{"provider": p.code, "live": true},
	}, true, nil
}

func (p *declarativeProvider) invokeAliyunWanxAsyncImage(
	ctx context.Context,
	httpc *http.Client,
	base, apiKey string,
	req UnifiedGenRequest,
	size string,
) (*ProviderResult, bool, error) {
	raw, status, err := doJSONRequest(ctx, httpc, http.MethodPost, base+"/services/aigc/text2image/image-synthesis", map[string]string{
		"Authorization":     "Bearer " + apiKey,
		"X-DashScope-Async": "enable",
	}, map[string]any{
		"model": req.ModelKey,
		"input": map[string]any{"prompt": req.Prompt},
		"parameters": map[string]any{
			"size": strings.ReplaceAll(size, "x", "*"),
			"n":    1,
		},
	})
	if err != nil {
		return nil, false, err
	}
	if status >= 400 {
		return nil, false, fmt.Errorf("upstream wanx image HTTP %d: %s", status, string(raw))
	}
	taskID := extractNestedString(raw, "output", "task_id")
	if taskID == "" {
		return nil, false, errors.New("dashscope wanx missing output.task_id")
	}
	imgURL, err := pollGenericAsyncMediaURL(ctx, httpc, base+"/tasks/"+taskID, map[string]string{
		"Authorization": "Bearer " + apiKey,
	})
	if err != nil {
		return nil, false, err
	}
	cached := p.cacheRemoteMediaURLToStorage(ctx, imgURL, "image/png", "png")
	return &ProviderResult{
		UpstreamTaskID: taskID,
		MediaURL:       cached,
		ThumbnailURL:   cached,
		Raw:            map[string]any{"provider": p.code, "live": true},
	}, true, nil
}
