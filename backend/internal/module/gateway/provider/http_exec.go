package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type UpstreamTarget struct {
	BaseURL         string
	APIKey          string
	Protocol        string
	UpstreamModelID string
}

// RewriteLLMRequestBody 将请求体中的模型标识替换为上游真实模型 ID，注入流式 usage 开关，并应用预冻结钳制后的最大输出 Token。
func RewriteLLMRequestBody(protocol string, rawBody []byte, bodyMap map[string]any, upstreamModelID string, isStream bool, clampedMaxTokens int) []byte {
	cloned := make(map[string]any, len(bodyMap)+3)
	for k, v := range bodyMap {
		cloned[k] = v
	}
	if protocol == "gemini_generate" || protocol == "gemini_image" {
		if clampedMaxTokens > 0 {
			genCfg, _ := cloned["generationConfig"].(map[string]any)
			if genCfg == nil {
				genCfg = make(map[string]any)
			}
			cur := asInt(genCfg["maxOutputTokens"])
			if cur <= 0 || cur > clampedMaxTokens {
				genCfg["maxOutputTokens"] = clampedMaxTokens
			}
			cloned["generationConfig"] = genCfg
			if out, err := json.Marshal(cloned); err == nil {
				return out
			}
		}
		return rawBody
	}

	cloned["model"] = upstreamModelID
	if protocol == "openai_chat" && isStream && cloned["stream_options"] == nil {
		cloned["stream_options"] = map[string]any{"include_usage": true}
	}
	if clampedMaxTokens > 0 {
		switch protocol {
		case "openai_responses", "openai_responses_image":
			if cur := asInt(cloned["max_output_tokens"]); cur <= 0 || cur > clampedMaxTokens {
				cloned["max_output_tokens"] = clampedMaxTokens
			}
		case "anthropic_messages":
			if cur := asInt(cloned["max_tokens"]); cur <= 0 || cur > clampedMaxTokens {
				cloned["max_tokens"] = clampedMaxTokens
			}
		default:
			if _, hasComp := cloned["max_completion_tokens"]; hasComp {
				if cur := asInt(cloned["max_completion_tokens"]); cur <= 0 || cur > clampedMaxTokens {
					cloned["max_completion_tokens"] = clampedMaxTokens
				}
				if _, hasMax := cloned["max_tokens"]; hasMax {
					if cur := asInt(cloned["max_tokens"]); cur <= 0 || cur > clampedMaxTokens {
						cloned["max_tokens"] = clampedMaxTokens
					}
				}
			} else if cur := asInt(cloned["max_tokens"]); cur <= 0 || cur > clampedMaxTokens {
				cloned["max_tokens"] = clampedMaxTokens
			}
		}
	}
	out, err := json.Marshal(cloned)
	if err != nil {
		return rawBody
	}
	return out
}

// BuildSyncHTTPRequest 构造同步协议（OpenAI Chat/Responses/Images/Audio、Anthropic、Gemini）的上游 HTTP 请求。
func BuildSyncHTTPRequest(
	ctx context.Context,
	wireProtocol, pathSuffix string,
	target UpstreamTarget,
	geminiAction, rawQuery, acceptHdr, anthropicVer, anthropicBeta string,
	body []byte,
	contentType string,
) (*http.Request, error) {
	base := strings.TrimRight(strings.TrimSpace(target.BaseURL), "/")
	var endpoint string

	switch wireProtocol {
	case "anthropic_messages":
		if !strings.HasSuffix(strings.ToLower(base), "/v1") {
			base += "/v1"
		}
		endpoint = base + "/messages"

	case "gemini_generate", "gemini_image":
		lower := strings.ToLower(base)
		if !strings.HasSuffix(lower, "/v1beta") && !strings.HasSuffix(lower, "/v1") {
			base += "/v1beta"
		}
		upModel := strings.TrimPrefix(strings.TrimSpace(target.UpstreamModelID), "models/")
		act := geminiAction
		if act == "" {
			act = "generateContent"
		}
		endpoint = base + "/models/" + url.PathEscape(upModel) + ":" + act
		if rawQuery != "" {
			if q, qErr := url.ParseQuery(rawQuery); qErr == nil {
				q.Del("key")
				if enc := q.Encode(); enc != "" {
					endpoint += "?" + enc
				}
			}
		}

	default:
		if u, uErr := url.Parse(base); uErr == nil && (u.Path == "" || u.Path == "/") {
			base += "/v1"
		}
		endpoint = base + pathSuffix
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	if acceptHdr != "" {
		req.Header.Set("Accept", acceptHdr)
	}

	switch wireProtocol {
	case "anthropic_messages":
		req.Header.Set("x-api-key", target.APIKey)
		if anthropicVer == "" {
			anthropicVer = "2023-06-01"
		}
		req.Header.Set("anthropic-version", anthropicVer)
		if anthropicBeta != "" {
			req.Header.Set("anthropic-beta", anthropicBeta)
		}
	case "gemini_generate", "gemini_image":
		req.Header.Set("x-goog-api-key", target.APIKey)
	default:
		req.Header.Set("Authorization", "Bearer "+target.APIKey)
	}
	return req, nil
}

func NormalizeUpstreamRoot(rawBase, wantSuffix string) string {
	b := strings.TrimRight(strings.TrimSpace(rawBase), "/")
	lower := strings.ToLower(b)
	switch strings.ToLower(wantSuffix) {
	case "/v1":
		if strings.HasSuffix(lower, "/v1/videos") {
			b = b[:len(b)-len("/videos")]
			lower = strings.ToLower(b)
		}
	case "/api/v3":
		if strings.HasSuffix(lower, "/api/v3/contents/generations/tasks") {
			b = b[:len(b)-len("/contents/generations/tasks")]
			lower = strings.ToLower(b)
		}
	}
	if wantSuffix == "" || strings.HasSuffix(lower, strings.ToLower(wantSuffix)) {
		return b
	}
	if wantSuffix == "/v1beta" && strings.HasSuffix(lower, "/v1") {
		return b[:len(b)-3] + "/v1beta"
	}
	return b + wantSuffix
}

func ApplyVideoAuthHeaders(req *http.Request, authMode, baseURL, apiKey string) {
	_ = baseURL
	cleanKey := strings.TrimSpace(apiKey)
	switch authMode {
	case "dashscope":
		req.Header.Set("Authorization", "Bearer "+cleanKey)
		req.Header.Set("X-DashScope-Async", "enable")
	case "vidu_token":
		if strings.HasPrefix(cleanKey, "Token ") || strings.HasPrefix(cleanKey, "Bearer ") {
			req.Header.Set("Authorization", cleanKey)
		} else {
			req.Header.Set("Authorization", "Token "+cleanKey)
		}
	case "gemini":
		req.Header.Set("x-goog-api-key", cleanKey)
	default:
		req.Header.Set("Authorization", "Bearer "+cleanKey)
	}
}

func decodeJSONMapUseNumber(raw []byte) (map[string]any, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil || doc == nil {
		return nil, false
	}
	return doc, true
}

func AsStringID(v any) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case json.Number:
		return strings.TrimSpace(val.String())
	case float64:
		if val > 0 {
			return strconv.FormatInt(int64(val), 10)
		}
	case int64:
		if val > 0 {
			return strconv.FormatInt(val, 10)
		}
	case int:
		if val > 0 {
			return strconv.Itoa(val)
		}
	}
	return ""
}

func ExtractJSONPathStrings(raw []byte, paths ...string) string {
	doc, ok := decodeJSONMapUseNumber(raw)
	if !ok {
		return ""
	}
	for _, p := range paths {
		parts := strings.Split(p, ".")
		var cur any = doc
		for _, seg := range parts {
			m, ok := cur.(map[string]any)
			if !ok {
				cur = nil
				break
			}
			cur = m[seg]
		}
		if s := AsStringID(cur); s != "" {
			return s
		}
	}
	return ""
}

func IsVendorCreateErrorJSON(raw []byte) bool {
	doc, ok := decodeJSONMapUseNumber(raw)
	if !ok {
		return false
	}
	if errVal, exists := doc["error"]; exists && errVal != nil {
		if s, ok := errVal.(string); !ok || strings.TrimSpace(s) != "" {
			return true
		}
	}
	if br, ok := doc["base_resp"].(map[string]any); ok {
		if code := asInt(br["status_code"]); code != 0 {
			return true
		}
	}
	if codeVal, exists := doc["code"]; exists {
		switch cv := codeVal.(type) {
		case json.Number:
			if n, err := cv.Int64(); err == nil && n != 0 && n != 200 {
				return true
			}
		case float64:
			if int(cv) != 0 && int(cv) != 200 {
				return true
			}
		case string:
			clean := strings.TrimSpace(cv)
			if clean != "" && clean != "0" && clean != "200" && !strings.EqualFold(clean, "ok") && !strings.EqualFold(clean, "success") {
				return true
			}
		}
	}
	return false
}

func asInt(v any) int {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
		if f, err := n.Float64(); err == nil {
			return int(f)
		}
		return 0
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case string:
		p, _ := strconv.Atoi(strings.TrimSpace(n))
		return p
	default:
		return 0
	}
}
