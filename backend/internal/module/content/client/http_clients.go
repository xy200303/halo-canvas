package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"halo-canvas/internal/module/content/service"
)

type ModerationHTTPClient struct {
	apiURL     string
	apiKey     string
	httpClient *http.Client
}

var _ service.ModerationClient = (*ModerationHTTPClient)(nil)

func NewModerationClient(apiURL, apiKey string) *ModerationHTTPClient {
	return &ModerationHTTPClient{
		apiURL:     strings.TrimSpace(apiURL),
		apiKey:     strings.TrimSpace(apiKey),
		httpClient: &http.Client{Timeout: 3500 * time.Millisecond},
	}
}

func (c *ModerationHTTPClient) Configured() bool {
	return c != nil && c.apiURL != ""
}

func (c *ModerationHTTPClient) Check(ctx context.Context, text string) (bool, string, error) {
	if !c.Configured() {
		return false, "", nil
	}
	modCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()

	payload, _ := json.Marshal(map[string]any{"input": text, "content": text})
	req, err := http.NewRequestWithContext(modCtx, http.MethodPost, c.apiURL, bytes.NewReader(payload))
	if err != nil {
		return false, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, "", err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var parsed struct {
		Blocked bool   `json:"blocked"`
		Flagged bool   `json:"flagged"`
		Reason  string `json:"reason"`
		Results []struct {
			Flagged bool `json:"flagged"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return false, "", err
	}
	flagged := parsed.Blocked || parsed.Flagged || (len(parsed.Results) > 0 && parsed.Results[0].Flagged)
	if !flagged {
		return false, "", nil
	}
	reason := strings.TrimSpace(parsed.Reason)
	if reason == "" {
		reason = "cloud moderation policy flagged content"
	}
	return true, reason, nil
}

type PromptSourceHTTPClient struct {
	httpClient *http.Client
}

var _ service.PromptSourceFetcher = (*PromptSourceHTTPClient)(nil)

func NewPromptSourceClient() *PromptSourceHTTPClient {
	return &PromptSourceHTTPClient{
		httpClient: &http.Client{Timeout: 12 * time.Second},
	}
}

func (c *PromptSourceHTTPClient) FetchRaw(ctx context.Context, sourceURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(sourceURL), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}
