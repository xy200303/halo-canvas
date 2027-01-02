package service

import (
	"context"
	"net/http"

	"halo-canvas/internal/module/gateway/provider"
)

type CapturedLLMUsage struct {
	UpstreamID          string
	OutputText          string
	PromptTokens        int
	CompletionTokens    int
	CachedTokens        int
	HasUsage            bool
	EmittedOutput       bool
	SafetyBlockedReason string
	ClientWriteFailed   bool
	UpstreamReadFailed  bool
	UpstreamFailed      bool
	UpstreamError       string
}

func RewriteLLMRequestBody(protocol string, rawBody []byte, bodyMap map[string]any, upstreamModelID string, isStream bool, clampedMaxTokens int) []byte {
	return provider.RewriteLLMRequestBody(protocol, rawBody, bodyMap, upstreamModelID, isStream, clampedMaxTokens)
}

func BuildSyncHTTPRequest(
	ctx context.Context,
	wireProtocol, pathSuffix string,
	rt RouteCandidate,
	geminiAction, rawQuery, acceptHdr, anthropicVer, anthropicBeta string,
	body []byte,
	contentType string,
) (*http.Request, error) {
	return provider.BuildSyncHTTPRequest(ctx, wireProtocol, pathSuffix, provider.UpstreamTarget{
		BaseURL:         rt.BaseURL,
		APIKey:          rt.APIKey,
		Protocol:        rt.Protocol,
		UpstreamModelID: rt.UpstreamModelID,
	}, geminiAction, rawQuery, acceptHdr, anthropicVer, anthropicBeta, body, contentType)
}

func RelayAndSniffResponse(w http.ResponseWriter, resp *http.Response, protocol string) CapturedLLMUsage {
	capOut := provider.RelayAndSniffResponse(w, resp, protocol)
	return CapturedLLMUsage{
		UpstreamID:          capOut.UpstreamID,
		OutputText:          capOut.OutputText,
		PromptTokens:        capOut.PromptTokens,
		CompletionTokens:    capOut.CompletionTokens,
		CachedTokens:        capOut.CachedTokens,
		HasUsage:            capOut.HasUsage,
		EmittedOutput:       capOut.EmittedOutput,
		SafetyBlockedReason: capOut.SafetyBlockedReason,
		ClientWriteFailed:   capOut.ClientWriteFailed,
		UpstreamReadFailed:  capOut.UpstreamReadFailed,
		UpstreamFailed:      capOut.UpstreamFailed,
		UpstreamError:       capOut.UpstreamError,
	}
}

func NormalizeUpstreamRoot(rawBase, wantSuffix string) string {
	return provider.NormalizeUpstreamRoot(rawBase, wantSuffix)
}

func ApplyVideoAuthHeaders(req *http.Request, authMode, baseURL, apiKey string) {
	provider.ApplyVideoAuthHeaders(req, authMode, baseURL, apiKey)
}

func ExtractJSONPathStrings(raw []byte, paths ...string) string {
	return provider.ExtractJSONPathStrings(raw, paths...)
}

func IsVendorCreateErrorJSON(raw []byte) bool {
	return provider.IsVendorCreateErrorJSON(raw)
}

func AsStringID(v any) string {
	return provider.AsStringID(v)
}
