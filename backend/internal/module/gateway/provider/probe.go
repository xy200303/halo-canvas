package provider

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type ProbeOutcome struct {
	Reachable  bool
	LatencyMs  int
	StatusText string
}

// ProbeEndpoint 对上游模型渠道发起轻量连通性探测（支持 OpenAI / Anthropic / Gemini / 视频厂商鉴权头）。
func ProbeEndpoint(ctx context.Context, baseURL, apiKey, protocol string) ProbeOutcome {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return ProbeOutcome{Reachable: false, LatencyMs: 0, StatusText: "invalid base_url"}
	}
	probeURL := base + "/models"
	if strings.Contains(protocol, "gemini") {
		if !strings.HasSuffix(strings.ToLower(base), "/v1beta") && !strings.HasSuffix(strings.ToLower(base), "/v1") {
			probeURL = base + "/v1beta/models"
		}
	} else if !strings.Contains(base, "/v1") && !strings.Contains(base, "/v2") && !strings.Contains(base, "/v3") {
		probeURL = base + "/v1/models"
	}

	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, probeURL, nil)
	if err != nil {
		return ProbeOutcome{Reachable: false, StatusText: err.Error()}
	}
	switch {
	case strings.Contains(protocol, "anthropic"):
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	case strings.Contains(protocol, "gemini"):
		req.Header.Set("x-goog-api-key", apiKey)
	case strings.Contains(protocol, "vidu"):
		req.Header.Set("Authorization", "Token "+apiKey)
	default:
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	started := time.Now()
	resp, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
	lat := int(time.Since(started).Milliseconds())
	if lat < 1 {
		lat = 1
	}
	if err != nil {
		return ProbeOutcome{Reachable: false, LatencyMs: lat, StatusText: err.Error()}
	}
	defer resp.Body.Close()

	// 401/403 indicates bad API key; 200..404/405 on custom video endpoints without /models still confirms TLS/TCP reachability if non-auth error
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return ProbeOutcome{Reachable: false, LatencyMs: lat, StatusText: fmt.Sprintf("auth rejected (HTTP %d)", resp.StatusCode)}
	}
	if resp.StatusCode >= 500 {
		return ProbeOutcome{Reachable: false, LatencyMs: lat, StatusText: fmt.Sprintf("upstream 5xx (HTTP %d)", resp.StatusCode)}
	}
	return ProbeOutcome{Reachable: true, LatencyMs: lat, StatusText: fmt.Sprintf("OK (HTTP %d)", resp.StatusCode)}
}
