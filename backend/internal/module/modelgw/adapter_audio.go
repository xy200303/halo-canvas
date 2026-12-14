package modelgw

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/openai/openai-go/v3"
	openaiopt "github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/param"
)

// invokeLiveASR executes speech-to-text transcription using official openai-go/v3 Audio.Transcriptions.
func (p *declarativeProvider) invokeLiveASR(ctx context.Context, base, apiKey string, req UnifiedGenRequest) (*ProviderResult, bool, error) {
	httpc := newSDKHTTPClient(60 * time.Second)
	rawAudio, fileName, decodeOK := decodeAudioInputBytes(ctx, httpc, req.InputAudio)
	if !decodeOK || len(rawAudio) == 0 {
		return nil, false, nil
	}

	contentType := "audio/wav"
	if strings.HasSuffix(fileName, ".mp3") {
		contentType = "audio/mpeg"
	} else if strings.HasSuffix(fileName, ".m4a") {
		contentType = "audio/mp4"
	}

	client := openai.NewClient(
		openaiopt.WithAPIKey(apiKey),
		openaiopt.WithBaseURL(strings.TrimRight(base, "/")+"/"),
		openaiopt.WithHTTPClient(httpc),
		openaiopt.WithMaxRetries(0),
	)
	res, err := client.Audio.Transcriptions.New(ctx, openai.AudioTranscriptionNewParams{
		File:  openai.File(bytes.NewReader(rawAudio), fileName, contentType),
		Model: openai.AudioModel(req.ModelKey),
	})
	if err != nil {
		return nil, false, err
	}
	txt := strings.TrimSpace(res.Text)
	if txt == "" {
		return nil, false, nil
	}
	return &ProviderResult{
		UpstreamTaskID:   p.code + "_" + uuid.NewString()[:10],
		TextOutput:       txt,
		PromptTokens:     1,
		CompletionTokens: max(1, utf8.RuneCountInString(txt)),
		Raw:              map[string]any{"provider": p.code, "live": true, "text": txt, "sdk": "openai-go/v3"},
	}, true, nil
}

// invokeOpenAISpeechTTS executes /audio/speech using official openai-go/v3 Audio.Speech.New.
func (p *declarativeProvider) invokeOpenAISpeechTTS(
	ctx context.Context,
	httpc *http.Client,
	base, apiKey, modelKey, prompt, voice string,
	speed float64,
) (*ProviderResult, bool, error) {
	client := openai.NewClient(
		openaiopt.WithAPIKey(apiKey),
		openaiopt.WithBaseURL(strings.TrimRight(base, "/")+"/"),
		openaiopt.WithHTTPClient(httpc),
		openaiopt.WithMaxRetries(0),
	)
	resp, err := client.Audio.Speech.New(ctx, openai.AudioSpeechNewParams{
		Model: openai.SpeechModel(modelKey),
		Input: prompt,
		Voice: openai.AudioSpeechNewParamsVoiceUnion{OfString: param.NewOpt(voice)},
		Speed: param.NewOpt(speed),
	})
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()

	ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	rawBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if len(rawBytes) == 0 {
		return nil, false, nil
	}
	if strings.Contains(ct, "application/json") {
		if u := extractAnyMediaURL(rawBytes); u != "" {
			cached := p.cacheRemoteMediaURLToStorage(ctx, u, "audio/mpeg", "mp3")
			return &ProviderResult{
				UpstreamTaskID: p.code + "_" + uuid.NewString()[:10],
				MediaURL:       cached,
				Raw:            map[string]any{"provider": p.code, "live": true, "sdk": "openai-go/v3"},
			}, true, nil
		}
		return nil, false, nil
	}
	mimeType := "audio/mpeg"
	ext := "mp3"
	if strings.HasPrefix(ct, "audio/") {
		mimeType = strings.Split(ct, ";")[0]
		if strings.Contains(mimeType, "wav") {
			ext = "wav"
		}
	}
	mediaURL := p.cacheMediaBytesToStorage(rawBytes, mimeType, ext)
	return &ProviderResult{
		UpstreamTaskID: p.code + "_" + uuid.NewString()[:10],
		MediaURL:       mediaURL,
		Raw:            map[string]any{"provider": p.code, "live": true, "sdk": "openai-go/v3"},
	}, true, nil
}

// invokeLiveTTS dispatches MiniMax /t2a_v2, Aliyun CosyVoice, Volcengine OpenSpeech, ElevenLabs, and OpenAI Speech SDK.
func (p *declarativeProvider) invokeLiveTTS(ctx context.Context, base, apiKey string, req UnifiedGenRequest) (*ProviderResult, bool, error) {
	httpc := newSDKHTTPClient(60 * time.Second)
	voice := strings.TrimSpace(req.Voice)
	spd := req.Speed
	if spd < 0.5 || spd > 2.0 {
		spd = 1.0
	}

	switch p.code {
	case "minimax_tts":
		mmVoice := voice
		if mmVoice == "" || mmVoice == "alloy" {
			mmVoice = "male-qn-qingse"
		}
		raw, status, err := doJSONRequest(ctx, httpc, http.MethodPost, base+"/t2a_v2", map[string]string{
			"Authorization": "Bearer " + apiKey,
		}, map[string]any{
			"model":  req.ModelKey,
			"text":   req.Prompt,
			"stream": false,
			"voice_setting": map[string]any{
				"voice_id": mmVoice,
				"speed":    spd,
				"vol":      1.0,
				"pitch":    0,
			},
			"audio_setting": map[string]any{
				"sample_rate": 32000,
				"bitrate":     128000,
				"format":      "mp3",
			},
		})
		if err != nil {
			return nil, false, err
		}
		if status == http.StatusNotFound {
			return p.invokeOpenAISpeechTTS(ctx, httpc, base, apiKey, req.ModelKey, req.Prompt, mmVoice, spd)
		}
		if status >= 400 {
			return nil, false, fmt.Errorf("minimax t2a_v2 HTTP %d: %s", status, string(raw))
		}
		if directURL := extractAnyMediaURL(raw); directURL != "" {
			cached := p.cacheRemoteMediaURLToStorage(ctx, directURL, "audio/mpeg", "mp3")
			return &ProviderResult{
				UpstreamTaskID: "mm_tts_" + uuid.NewString()[:10],
				MediaURL:       cached,
				Raw:            map[string]any{"provider": p.code, "live": true, "voice": mmVoice},
			}, true, nil
		}
		if hexAudio := extractNestedString(raw, "data", "audio"); hexAudio != "" {
			if decoded, hErr := hex.DecodeString(hexAudio); hErr == nil && len(decoded) > 0 {
				mediaURL := p.cacheMediaBytesToStorage(decoded, "audio/mpeg", "mp3")
				return &ProviderResult{
					UpstreamTaskID: "mm_tts_" + uuid.NewString()[:10],
					MediaURL:       mediaURL,
					Raw:            map[string]any{"provider": p.code, "live": true, "voice": mmVoice},
				}, true, nil
			}
		}
		return nil, false, fmt.Errorf("minimax t2a_v2 returned no audio payload: %s", string(raw))

	case "aliyun_cosyvoice":
		if strings.Contains(base, "/compatible-mode") {
			v := voice
			if v == "" {
				v = "Cherry"
			}
			return p.invokeOpenAISpeechTTS(ctx, httpc, base, apiKey, req.ModelKey, req.Prompt, v, spd)
		}
		aliVoice := voice
		if aliVoice == "" || aliVoice == "alloy" {
			if strings.Contains(strings.ToLower(req.ModelKey), "qwen") {
				aliVoice = "Cherry"
			} else {
				aliVoice = "longxiaochun"
			}
		}
		raw, status, err := doJSONRequest(ctx, httpc, http.MethodPost, base+"/services/aigc/multimodal-generation/generation", map[string]string{
			"Authorization": "Bearer " + apiKey,
		}, map[string]any{
			"model": req.ModelKey,
			"input": map[string]any{
				"text":  req.Prompt,
				"voice": aliVoice,
			},
		})
		if err == nil && status < 300 {
			if audURL := extractAnyMediaURL(raw); audURL != "" {
				cached := p.cacheRemoteMediaURLToStorage(ctx, audURL, "audio/wav", "wav")
				return &ProviderResult{
					UpstreamTaskID: "ali_tts_" + uuid.NewString()[:10],
					MediaURL:       cached,
					Raw:            map[string]any{"provider": p.code, "live": true, "voice": aliVoice},
				}, true, nil
			}
			if b64 := extractNestedString(raw, "output", "audio", "data"); b64 != "" {
				if decoded, dErr := base64.StdEncoding.DecodeString(b64); dErr == nil && len(decoded) > 0 {
					mediaURL := p.cacheMediaBytesToStorage(decoded, "audio/wav", "wav")
					return &ProviderResult{
						UpstreamTaskID: "ali_tts_" + uuid.NewString()[:10],
						MediaURL:       mediaURL,
						Raw:            map[string]any{"provider": p.code, "live": true, "voice": aliVoice},
					}, true, nil
				}
			}
		}
		return p.invokeOpenAISpeechTTS(ctx, httpc, base, apiKey, req.ModelKey, req.Prompt, aliVoice, spd)

	case "volc_openspeech":
		if strings.Contains(base, "openspeech.bytedance.com") {
			appID := ""
			accessToken := apiKey
			if parts := strings.SplitN(apiKey, "|", 2); len(parts) == 2 {
				appID = strings.TrimSpace(parts[0])
				accessToken = strings.TrimSpace(parts[1])
			}
			volcVoice := voice
			if volcVoice == "" || volcVoice == "alloy" {
				volcVoice = "BV700_streaming"
			}
			raw, status, err := doJSONRequest(ctx, httpc, http.MethodPost, base+"/tts", map[string]string{
				"Authorization": "Bearer;" + accessToken,
			}, map[string]any{
				"app": map[string]any{
					"appid":   appID,
					"token":   accessToken,
					"cluster": "volcano_tts",
				},
				"user": map[string]any{"uid": "halocanvas"},
				"audio": map[string]any{
					"voice_type":  volcVoice,
					"encoding":    "mp3",
					"speed_ratio": spd,
				},
				"request": map[string]any{
					"reqid":     uuid.NewString(),
					"text":      req.Prompt,
					"text_type": "plain",
					"operation": "query",
				},
			})
			if err != nil {
				return nil, false, err
			}
			if status >= 400 {
				return nil, false, fmt.Errorf("volcengine openspeech HTTP %d: %s", status, string(raw))
			}
			if b64 := extractNestedString(raw, "data"); b64 != "" {
				if decoded, dErr := base64.StdEncoding.DecodeString(b64); dErr == nil && len(decoded) > 0 {
					mediaURL := p.cacheMediaBytesToStorage(decoded, "audio/mpeg", "mp3")
					return &ProviderResult{
						UpstreamTaskID: "volc_tts_" + uuid.NewString()[:10],
						MediaURL:       mediaURL,
						Raw:            map[string]any{"provider": p.code, "live": true, "voice": volcVoice},
					}, true, nil
				}
			}
			return nil, false, fmt.Errorf("volcengine openspeech missing audio data: %s", string(raw))
		}
		if voice == "" {
			voice = "alloy"
		}
		return p.invokeOpenAISpeechTTS(ctx, httpc, base, apiKey, req.ModelKey, req.Prompt, voice, spd)

	case "elevenlabs_tts":
		elVoice := voice
		if elVoice == "" || elVoice == "alloy" {
			elVoice = "JBFqnCBsd6RMkjVDRZzb"
		}
		payload, _ := json.Marshal(map[string]any{
			"text":     req.Prompt,
			"model_id": req.ModelKey,
		})
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/text-to-speech/"+elVoice, bytes.NewReader(payload))
		if err != nil {
			return nil, false, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("xi-api-key", apiKey)
		resp, err := httpc.Do(httpReq)
		if err != nil {
			return nil, false, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			return nil, false, fmt.Errorf("elevenlabs tts HTTP %d: %s", resp.StatusCode, string(raw))
		}
		rawBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
		if len(rawBytes) == 0 {
			return nil, false, errors.New("elevenlabs tts returned empty audio")
		}
		mediaURL := p.cacheMediaBytesToStorage(rawBytes, "audio/mpeg", "mp3")
		return &ProviderResult{
			UpstreamTaskID: "el_tts_" + uuid.NewString()[:10],
			MediaURL:       mediaURL,
			Raw:            map[string]any{"provider": p.code, "live": true, "voice": elVoice},
		}, true, nil

	default:
		if voice == "" {
			voice = "alloy"
		}
		return p.invokeOpenAISpeechTTS(ctx, httpc, base, apiKey, req.ModelKey, req.Prompt, voice, spd)
	}
}

// invokeLiveMusic handles Suno, MiniMax Music, ElevenLabs SFX, and Fal/Stable Audio generation.
func (p *declarativeProvider) invokeLiveMusic(ctx context.Context, base, apiKey string, req UnifiedGenRequest) (*ProviderResult, bool, error) {
	pollCtx, cancel := context.WithTimeout(ctx, defaultAsyncTimeout)
	defer cancel()
	httpc := &http.Client{Timeout: 60 * time.Second}
	durSec := req.DurationSec
	if durSec <= 0 {
		durSec = 30
	}

	switch p.code {
	case "elevenlabs_sfx":
		payload, _ := json.Marshal(map[string]any{
			"text":             req.Prompt,
			"duration_seconds": min(max(durSec, 2), 22),
		})
		httpReq, err := http.NewRequestWithContext(pollCtx, http.MethodPost, base+"/sound-generation", bytes.NewReader(payload))
		if err != nil {
			return nil, false, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("xi-api-key", apiKey)
		resp, err := httpc.Do(httpReq)
		if err != nil {
			return nil, false, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			return nil, false, fmt.Errorf("elevenlabs sfx HTTP %d: %s", resp.StatusCode, string(raw))
		}
		audioBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
		if len(audioBytes) == 0 {
			return nil, false, errors.New("elevenlabs sfx returned empty audio")
		}
		mediaURL := p.cacheMediaBytesToStorage(audioBytes, "audio/mpeg", "mp3")
		return &ProviderResult{
			UpstreamTaskID: "sfx_" + uuid.NewString()[:10],
			MediaURL:       mediaURL,
			DurationMs:     durSec * 1000,
			Raw:            map[string]any{"provider": p.code, "live": true},
		}, true, nil

	case "minimax_music":
		raw, status, err := doJSONRequest(pollCtx, httpc, http.MethodPost, base+"/music_generation", map[string]string{
			"Authorization": "Bearer " + apiKey,
		}, map[string]any{
			"model":  req.ModelKey,
			"prompt": req.Prompt,
			"lyrics": req.Prompt,
		})
		if err != nil {
			return nil, false, err
		}
		if status >= 400 {
			return nil, false, fmt.Errorf("minimax music HTTP %d: %s", status, string(raw))
		}
		if directURL := extractAnyMediaURL(raw); directURL != "" {
			cached := p.cacheRemoteMediaURLToStorage(ctx, directURL, "audio/mpeg", "mp3")
			return &ProviderResult{
				UpstreamTaskID: "mm_music_" + uuid.NewString()[:10],
				MediaURL:       cached,
				DurationMs:     durSec * 1000,
				Raw:            map[string]any{"provider": p.code, "live": true},
			}, true, nil
		}
		if hexAudio := extractNestedString(raw, "data", "audio"); hexAudio != "" {
			if decoded, hErr := hex.DecodeString(hexAudio); hErr == nil && len(decoded) > 0 {
				mediaURL := p.cacheMediaBytesToStorage(decoded, "audio/mpeg", "mp3")
				return &ProviderResult{
					UpstreamTaskID: "mm_music_" + uuid.NewString()[:10],
					MediaURL:       mediaURL,
					DurationMs:     durSec * 1000,
					Raw:            map[string]any{"provider": p.code, "live": true},
				}, true, nil
			}
		}
		return nil, false, errors.New("minimax music response missing audio payload")

	case "suno_music":
		authHdr := map[string]string{"Authorization": "Bearer " + apiKey}
		submitEndpoint := base + "/suno/submit/music"
		if strings.HasSuffix(base, "/suno") {
			submitEndpoint = base + "/submit/music"
		}
		raw, status, err := doJSONRequest(pollCtx, httpc, http.MethodPost, submitEndpoint, authHdr, map[string]any{
			"gpt_description_prompt": req.Prompt,
			"prompt":                 req.Prompt,
			"mv":                     req.ModelKey,
		})
		if err != nil {
			return nil, false, err
		}
		if status >= 400 {
			return nil, false, fmt.Errorf("suno submit HTTP %d: %s", status, string(raw))
		}
		if directURL := extractAnyMediaURL(raw); directURL != "" {
			cached := p.cacheRemoteMediaURLToStorage(ctx, directURL, "audio/mpeg", "mp3")
			return &ProviderResult{
				UpstreamTaskID: extractAnyTaskID(raw),
				MediaURL:       cached,
				DurationMs:     durSec * 1000,
				Raw:            map[string]any{"provider": p.code, "live": true},
			}, true, nil
		}
		taskID := extractAnyTaskID(raw)
		if taskID == "" {
			return nil, false, errors.New("suno submit missing task id")
		}
		fetchEndpoint := base + "/suno/fetch/" + taskID
		if strings.HasSuffix(base, "/suno") {
			fetchEndpoint = base + "/fetch/" + taskID
		}
		audURL, err := pollGenericAsyncMediaURL(pollCtx, httpc, fetchEndpoint, authHdr)
		if err != nil {
			return nil, false, err
		}
		cached := p.cacheRemoteMediaURLToStorage(ctx, audURL, "audio/mpeg", "mp3")
		return &ProviderResult{
			UpstreamTaskID: taskID,
			MediaURL:       cached,
			DurationMs:     durSec * 1000,
			Raw:            map[string]any{"provider": p.code, "live": true},
		}, true, nil

	default:
		headers := map[string]string{"Authorization": "Bearer " + apiKey}
		if strings.Contains(base, "fal.run") {
			headers["Authorization"] = "Key " + apiKey
		}
		endpoint := base
		if !strings.Contains(base, "fal.run") && !strings.HasSuffix(base, "/generations") {
			endpoint = base + "/audio/generations"
		}
		raw, status, err := doJSONRequest(pollCtx, httpc, http.MethodPost, endpoint, headers, map[string]any{
			"model":         req.ModelKey,
			"prompt":        req.Prompt,
			"seconds_total": durSec,
		})
		if err != nil {
			return nil, false, err
		}
		if status >= 400 {
			return nil, false, fmt.Errorf("audio generation HTTP %d: %s", status, string(raw))
		}
		if audURL := extractAnyMediaURL(raw); audURL != "" {
			cached := p.cacheRemoteMediaURLToStorage(ctx, audURL, "audio/mpeg", "mp3")
			return &ProviderResult{
				UpstreamTaskID: p.code + "_" + uuid.NewString()[:10],
				MediaURL:       cached,
				DurationMs:     durSec * 1000,
				Raw:            map[string]any{"provider": p.code, "live": true},
			}, true, nil
		}
		return nil, false, errors.New("audio generation returned no media url")
	}
}

func decodeAudioInputBytes(ctx context.Context, httpc *http.Client, raw string) ([]byte, string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, "", false
	}
	if strings.HasPrefix(trimmed, "data:") {
		comma := strings.IndexByte(trimmed, ',')
		if comma < 0 {
			return nil, "", false
		}
		header := strings.ToLower(trimmed[:comma])
		ext := "wav"
		if strings.Contains(header, "mpeg") || strings.Contains(header, "mp3") {
			ext = "mp3"
		} else if strings.Contains(header, "mp4") || strings.Contains(header, "m4a") {
			ext = "m4a"
		}
		decoded, err := base64.StdEncoding.DecodeString(trimmed[comma+1:])
		if err != nil {
			return nil, "", false
		}
		return decoded, "audio." + ext, true
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, trimmed, nil)
		if err != nil {
			return nil, "", false
		}
		resp, err := httpc.Do(req)
		if err != nil {
			return nil, "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return nil, "", false
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
		if err != nil || len(data) == 0 {
			return nil, "", false
		}
		return data, "audio.wav", true
	}
	return nil, "", false
}
