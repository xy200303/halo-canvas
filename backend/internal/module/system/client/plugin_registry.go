package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"halo-canvas/internal/module/system/service"
	"halo-canvas/internal/shared/netguard"
)

type PluginRegistryClient struct{}

var _ service.PluginFetcher = (*PluginRegistryClient)(nil)

func NewPluginRegistryClient() *PluginRegistryClient {
	return &PluginRegistryClient{}
}

func resolveRelativeAgainstRegistry(base *url.URL, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || base == nil {
		return trimmed
	}
	ref, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	return base.ResolveReference(ref).String()
}

func (c *PluginRegistryClient) FetchNormalizedIndex(ctx context.Context, registryURL string) ([]byte, error) {
	regURL := strings.TrimSpace(registryURL)
	allowPrivate := netguard.AllowPrivateFromEnv()
	if err := netguard.ValidateExternalURL(regURL, allowPrivate); err != nil {
		return nil, err
	}
	baseParsed, err := url.Parse(regURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, regURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := netguard.NewSafeHTTPClient(5*time.Second, allowPrivate).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New("plugin registry non-2xx status")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed["version"] == nil {
		return nil, errors.New("invalid plugin registry json")
	}

	if pluginsSlice, ok := parsed["plugins"].([]any); ok {
		filtered := make([]any, 0, len(pluginsSlice))
		for _, item := range pluginsSlice {
			pm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			pName, _ := pm["name"].(string)
			pID, _ := pm["id"].(string)
			if pName == "canvas-plugin-webdav-sync" || pID == "webdav-sync" {
				continue
			}
			if iconStr, ok := pm["icon"].(string); ok && iconStr != "" {
				pm["icon"] = resolveRelativeAgainstRegistry(baseParsed, iconStr)
			}
			if versMap, ok := pm["versions"].(map[string]any); ok {
				for _, vObj := range versMap {
					if vm, ok := vObj.(map[string]any); ok {
						if tb, ok := vm["tarball"].(string); ok && tb != "" {
							vm["tarball"] = resolveRelativeAgainstRegistry(baseParsed, tb)
						}
					}
				}
			}
			filtered = append(filtered, pm)
		}
		parsed["plugins"] = filtered
	}
	return json.Marshal(parsed)
}
