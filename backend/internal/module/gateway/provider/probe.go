package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"halo-canvas/internal/shared/netguard"
)

type ProbeOutcome struct {
	Reachable       bool
	StatusCode      int
	LatencyMs       int
	StatusText      string
	DiscoveredCount int
}

type DiscoveredModel struct {
	ID           string   `json:"id"`
	DisplayName  string   `json:"display_name"`
	Modality     string   `json:"modality"`
	Capabilities []string `json:"capabilities"`
}

func noRedirectClient(timeout time.Duration, allowPrivate bool) *http.Client {
	return netguard.NewSafeNoRedirectHTTPClient(timeout, allowPrivate)
}

// CanDiscoverModels 返回指定协议是否支持标准 GET /models 自动拉取。
func CanDiscoverModels(protocol string) bool {
	p := strings.ToLower(strings.TrimSpace(protocol))
	switch p {
	case "volc_seedance", "aliyun_wan_video", "kling_video", "vidu_video", "minimax_hailuo_video":
		return false
	}
	return !strings.HasPrefix(p, "ark_") && !strings.HasPrefix(p, "dashscope_")
}

func buildModelsProbeURL(rawBase, protocol string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(rawBase), "/")
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return "", fmt.Errorf("API 地址必须以 http:// 或 https:// 开头")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("API 地址格式无效")
	}
	p := strings.ToLower(strings.TrimSpace(protocol))
	switch {
	case strings.Contains(p, "anthropic"):
		if strings.HasSuffix(strings.ToLower(trimmed), "/v1") {
			return trimmed + "/models", nil
		}
		return trimmed + "/v1/models", nil
	case strings.Contains(p, "gemini"):
		if strings.Contains(strings.ToLower(trimmed), "/openai") {
			if strings.HasSuffix(strings.ToLower(trimmed), "/models") {
				return trimmed, nil
			}
			return trimmed + "/models", nil
		}
		base := trimmed
		lower := strings.ToLower(base)
		if !strings.Contains(lower, "/v1beta") && !strings.Contains(lower, "/v1") {
			base += "/v1beta"
		}
		return base + "/models", nil
	default:
		if strings.HasSuffix(strings.ToLower(trimmed), "/models") {
			return trimmed, nil
		}
		if u.Path == "" || u.Path == "/" {
			return trimmed + "/v1/models", nil
		}
		return trimmed + "/models", nil
	}
}

func applyProbeHeaders(req *http.Request, protocol, probeURL, apiKey string) {
	req.Header.Set("Accept", "application/json")
	p := strings.ToLower(strings.TrimSpace(protocol))
	switch {
	case strings.Contains(p, "anthropic"):
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
		req.Header.Set("Authorization", "Bearer "+apiKey)
	case strings.Contains(p, "gemini"):
		if strings.Contains(strings.ToLower(probeURL), "/openai/") {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		} else {
			req.Header.Set("x-goog-api-key", apiKey)
		}
	case strings.Contains(p, "vidu"):
		req.Header.Set("Authorization", "Token "+apiKey)
	default:
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
}

// InferModelModalityAndCaps 从模型编码推断所属模态与能力标签。
func InferModelModalityAndCaps(modelID string) (modality string, caps []string) {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	switch {
	case strings.Contains(lower, "whisper") || strings.Contains(lower, "transcribe") || strings.Contains(lower, "paraformer") || strings.Contains(lower, "sensevoice"):
		return "asr", []string{"asr"}
	case strings.Contains(lower, "tts") || strings.Contains(lower, "cosyvoice") || strings.Contains(lower, "speech"):
		return "tts", []string{"tts"}
	case strings.Contains(lower, "suno") || strings.Contains(lower, "lyria") || strings.Contains(lower, "music") || strings.Contains(lower, "chirp") || strings.Contains(lower, "stable-audio"):
		return "music", []string{"music"}
	case strings.Contains(lower, "sora") || strings.Contains(lower, "veo") || strings.Contains(lower, "seedance") || strings.Contains(lower, "kling") || strings.Contains(lower, "hailuo") || strings.Contains(lower, "vidu") || strings.Contains(lower, "grok-video") || (strings.Contains(lower, "wan") && (strings.Contains(lower, "t2v") || strings.Contains(lower, "i2v") || strings.Contains(lower, "video"))):
		return "video", []string{"video"}
	case strings.Contains(lower, "gpt-image") || strings.Contains(lower, "dall-e") || strings.Contains(lower, "imagen") || strings.Contains(lower, "seedream") || strings.Contains(lower, "wanx") || strings.Contains(lower, "flux") || strings.Contains(lower, "qwen-image") || strings.Contains(lower, "grok-2-image") || (strings.Contains(lower, "gemini") && strings.Contains(lower, "image")):
		return "image", []string{"image"}
	}
	caps = []string{"tool_call"}
	if strings.Contains(lower, "reason") || strings.Contains(lower, "-r1") || strings.Contains(lower, "/r1") ||
		strings.HasPrefix(lower, "o1") || strings.HasPrefix(lower, "o3") || strings.HasPrefix(lower, "o4") ||
		strings.Contains(lower, "thinking") || strings.Contains(lower, "qwq") {
		caps = append(caps, "reasoning")
	}
	if strings.Contains(lower, "vl") || strings.Contains(lower, "vision") || strings.Contains(lower, "4o") ||
		strings.Contains(lower, "gpt-4.1") || strings.Contains(lower, "gpt-5") || strings.Contains(lower, "claude") ||
		strings.Contains(lower, "gemini") {
		caps = append(caps, "vision")
	}
	if strings.Contains(lower, "deepseek") || strings.Contains(lower, "claude") || strings.Contains(lower, "gpt-") || strings.Contains(lower, "gemini") || strings.Contains(lower, "qwen") {
		caps = append(caps, "prompt_cache")
	}
	caps = append(caps, "structured_output")
	return "text", caps
}

// DiscoverUpstreamModels 向支持 /models 的上游网关拉取可用模型列表（禁止 HTTP 重定向以防止 API Key 跨域泄露）。
func DiscoverUpstreamModels(ctx context.Context, baseURL, apiKey, protocol string) ([]DiscoveredModel, int, int, error) {
	if !CanDiscoverModels(protocol) {
		return nil, 0, 0, fmt.Errorf("当前协议不支持在线拉取模型列表，请直接输入或套用推荐模型 ID")
	}
	probeURL, err := buildModelsProbeURL(baseURL, protocol)
	if err != nil {
		return nil, 0, 0, err
	}
	allowPrivate := netguard.AllowPrivateFromEnv()
	if err := netguard.ValidateExternalURL(probeURL, allowPrivate); err != nil {
		return nil, 0, 0, fmt.Errorf("上游地址安全校验未通过: %v", err)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, probeURL, nil)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("无法创建上游探测请求")
	}
	applyProbeHeaders(req, protocol, probeURL, apiKey)

	started := time.Now()
	resp, err := noRedirectClient(12*time.Second, allowPrivate).Do(req)
	lat := max(1, int(time.Since(started).Milliseconds()))
	if err != nil {
		return nil, 0, lat, fmt.Errorf("连接上游失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, lat, fmt.Errorf("上游返回 HTTP %d（请检查 Base URL 与 API Key）", resp.StatusCode)
	}
	const limit = 2 << 20
	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(rawBody) > limit {
		return nil, resp.StatusCode, lat, fmt.Errorf("上游响应体过大或读取失败")
	}
	var parsed struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
		} `json:"data"`
		Models []struct {
			Name        string `json:"name"`
			DisplayName string `json:"displayName"`
		} `json:"models"`
	}
	if json.Unmarshal(rawBody, &parsed) != nil || (parsed.Data == nil && parsed.Models == nil) {
		return nil, resp.StatusCode, lat, fmt.Errorf("上游未返回标准模型列表 JSON")
	}

	seen := make(map[string]bool, len(parsed.Data)+len(parsed.Models))
	out := make([]DiscoveredModel, 0, len(parsed.Data)+len(parsed.Models))
	add := func(rawID, rawName string) {
		id := strings.TrimSpace(rawID)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		disp := strings.TrimSpace(rawName)
		if disp == "" {
			disp = id
		}
		mod, caps := InferModelModalityAndCaps(id)
		out = append(out, DiscoveredModel{
			ID:           id,
			DisplayName:  disp,
			Modality:     mod,
			Capabilities: caps,
		})
	}
	for _, it := range parsed.Data {
		add(it.ID, it.DisplayName)
	}
	for _, it := range parsed.Models {
		add(strings.TrimPrefix(strings.TrimSpace(it.Name), "models/"), it.DisplayName)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, resp.StatusCode, lat, nil
}

// ProbeEndpoint 对上游模型渠道发起轻量连通性探测（禁止重定向以防密钥外泄）。
func ProbeEndpoint(ctx context.Context, baseURL, apiKey, protocol string) ProbeOutcome {
	probeURL, err := buildModelsProbeURL(baseURL, protocol)
	if err != nil {
		return ProbeOutcome{Reachable: false, LatencyMs: 0, StatusText: err.Error()}
	}
	allowPrivate := netguard.AllowPrivateFromEnv()
	if err := netguard.ValidateExternalURL(probeURL, allowPrivate); err != nil {
		return ProbeOutcome{Reachable: false, LatencyMs: 0, StatusText: err.Error()}
	}
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, probeURL, nil)
	if err != nil {
		return ProbeOutcome{Reachable: false, StatusText: err.Error()}
	}
	applyProbeHeaders(req, protocol, probeURL, apiKey)

	started := time.Now()
	resp, err := noRedirectClient(8*time.Second, allowPrivate).Do(req)
	lat := max(1, int(time.Since(started).Milliseconds()))
	if err != nil {
		return ProbeOutcome{Reachable: false, LatencyMs: lat, StatusText: err.Error()}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return ProbeOutcome{Reachable: false, StatusCode: resp.StatusCode, LatencyMs: lat, StatusText: fmt.Sprintf("鉴权拒绝 (HTTP %d)", resp.StatusCode)}
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return ProbeOutcome{Reachable: false, StatusCode: resp.StatusCode, LatencyMs: lat, StatusText: fmt.Sprintf("拒绝重定向地址 (HTTP %d)", resp.StatusCode)}
	}
	if resp.StatusCode >= 500 {
		return ProbeOutcome{Reachable: false, StatusCode: resp.StatusCode, LatencyMs: lat, StatusText: fmt.Sprintf("上游服务异常 (HTTP %d)", resp.StatusCode)}
	}
	return ProbeOutcome{Reachable: true, StatusCode: resp.StatusCode, LatencyMs: lat, StatusText: fmt.Sprintf("OK (HTTP %d)", resp.StatusCode)}
}
