package provider

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// UsageCapture 保存从流式 SSE 或同步 JSON 响应中无损提取的真实 Token 用量（含缓存命中 Token）与文本摘要。
type UsageCapture struct {
	UpstreamID       string
	OutputText       string
	PromptTokens     int
	CompletionTokens int
	CachedTokens     int
	HasUsage         bool
	UpstreamFailed   bool
	UpstreamError    string
}

// RelayAndSniffResponse 将上游 HTTP 响应原封不动写回客户端 Writer（支持 SSE 实时 Flush），同时旁路嗅探真实 Token 与缓存命中凭据。
func RelayAndSniffResponse(w http.ResponseWriter, resp *http.Response, protocol string) UsageCapture {
	ct := resp.Header.Get("Content-Type")
	if strings.TrimSpace(ct) == "" {
		ct = "application/json; charset=utf-8"
	}
	isSSE := strings.Contains(strings.ToLower(ct), "text/event-stream")
	var (
		capOut UsageCapture
		textSB strings.Builder
	)

	if !isSSE {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		w.Header().Set("Content-Type", ct)
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(raw)
		SniffJSONChunk(protocol, raw, &textSB, &capOut)
		capOut.OutputText = textSB.String()
		if !capOut.HasUsage && capOut.OutputText == "" {
			if isSyncPayloadErrorOrBlocked(raw) {
				capOut.UpstreamFailed = true
				capOut.UpstreamError = "upstream 200 payload reported error or safety block"
			}
		}
		return capOut
	}

	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(resp.StatusCode)
	flusher, _ := w.(http.Flusher)

	buf := make([]byte, 16*1024)
	var lineCarry bytes.Buffer

	processLine := func(line []byte) {
		trimmed := bytes.TrimSpace(line)
		if !bytes.HasPrefix(trimmed, []byte("data:")) {
			return
		}
		payload := bytes.TrimSpace(trimmed[5:])
		if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
			return
		}
		SniffJSONChunk(protocol, payload, &textSB, &capOut)
	}

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			_, _ = w.Write(chunk)
			if flusher != nil {
				flusher.Flush()
			}
			_, _ = lineCarry.Write(chunk)
			for {
				data := lineCarry.Bytes()
				nlIdx := bytes.IndexByte(data, '\n')
				if nlIdx < 0 {
					break
				}
				line := make([]byte, nlIdx)
				copy(line, data[:nlIdx])
				lineCarry.Next(nlIdx + 1)
				processLine(line)
			}
		}
		if readErr != nil {
			break
		}
	}
	if lineCarry.Len() > 0 {
		processLine(lineCarry.Bytes())
	}
	capOut.OutputText = textSB.String()
	return capOut
}

// SniffJSONChunk 解析 OpenAI Chat / Responses、Anthropic Messages、Google Gemini 四大原生协议的用量与缓存命中明细。
func SniffJSONChunk(protocol string, rawJSON []byte, textSB *strings.Builder, out *UsageCapture) {
	switch protocol {
	case "anthropic_messages":
		var evt struct {
			ID      string `json:"id"`
			Message struct {
				ID    string `json:"id"`
				Usage struct {
					InputTokens              int `json:"input_tokens"`
					CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
					CacheReadInputTokens     int `json:"cache_read_input_tokens"`
					OutputTokens             int `json:"output_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Delta struct {
				Text string `json:"text"`
			} `json:"delta"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			Usage struct {
				InputTokens              int `json:"input_tokens"`
				CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
				CacheReadInputTokens     int `json:"cache_read_input_tokens"`
				OutputTokens             int `json:"output_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(rawJSON, &evt) != nil {
			return
		}
		if evt.ID != "" {
			out.UpstreamID = evt.ID
		} else if evt.Message.ID != "" {
			out.UpstreamID = evt.Message.ID
		}
		if in := evt.Message.Usage.InputTokens + evt.Message.Usage.CacheCreationInputTokens + evt.Message.Usage.CacheReadInputTokens; in > 0 {
			out.PromptTokens = in
			out.CachedTokens = evt.Message.Usage.CacheReadInputTokens
			out.HasUsage = true
		}
		if c := evt.Message.Usage.OutputTokens; c > out.CompletionTokens {
			out.CompletionTokens = c
			out.HasUsage = true
		}
		if in := evt.Usage.InputTokens + evt.Usage.CacheCreationInputTokens + evt.Usage.CacheReadInputTokens; in > 0 {
			out.PromptTokens = in
			out.CachedTokens = evt.Usage.CacheReadInputTokens
			out.HasUsage = true
		}
		if c := evt.Usage.OutputTokens; c > 0 {
			out.CompletionTokens = c
			out.HasUsage = true
		}
		if evt.Delta.Text != "" && textSB != nil {
			textSB.WriteString(evt.Delta.Text)
		}
		if textSB != nil {
			for _, blk := range evt.Content {
				if blk.Type == "text" && blk.Text != "" {
					textSB.WriteString(blk.Text)
				}
			}
		}

	case "openai_responses", "openai_responses_image":
		var evt struct {
			ID       string `json:"id"`
			Type     string `json:"type"`
			Delta    string `json:"delta"`
			Response struct {
				ID    string `json:"id"`
				Usage struct {
					InputTokens        int `json:"input_tokens"`
					OutputTokens       int `json:"output_tokens"`
					InputTokensDetails struct {
						CachedTokens int `json:"cached_tokens"`
					} `json:"input_tokens_details"`
				} `json:"usage"`
			} `json:"response"`
			Usage struct {
				InputTokens        int `json:"input_tokens"`
				OutputTokens       int `json:"output_tokens"`
				InputTokensDetails struct {
					CachedTokens int `json:"cached_tokens"`
				} `json:"input_tokens_details"`
			} `json:"usage"`
			Output []struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"output"`
		}
		if json.Unmarshal(rawJSON, &evt) != nil {
			return
		}
		if evt.Response.ID != "" {
			out.UpstreamID = evt.Response.ID
		} else if evt.ID != "" && out.UpstreamID == "" {
			out.UpstreamID = evt.ID
		}
		if evt.Type == "response.output_text.delta" && evt.Delta != "" && textSB != nil {
			textSB.WriteString(evt.Delta)
		}
		if evt.Response.Usage.InputTokens > 0 || evt.Response.Usage.OutputTokens > 0 {
			out.PromptTokens = evt.Response.Usage.InputTokens
			out.CompletionTokens = evt.Response.Usage.OutputTokens
			out.CachedTokens = evt.Response.Usage.InputTokensDetails.CachedTokens
			out.HasUsage = true
		}
		if evt.Usage.InputTokens > 0 || evt.Usage.OutputTokens > 0 {
			out.PromptTokens = evt.Usage.InputTokens
			out.CompletionTokens = evt.Usage.OutputTokens
			out.CachedTokens = evt.Usage.InputTokensDetails.CachedTokens
			out.HasUsage = true
		}
		if textSB != nil && textSB.Len() == 0 {
			for _, item := range evt.Output {
				for _, cPart := range item.Content {
					if cPart.Text != "" {
						textSB.WriteString(cPart.Text)
					}
				}
			}
		}

	case "gemini_generate", "gemini_image":
		var evt struct {
			ResponseID string `json:"responseId"`
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text    string `json:"text"`
						Thought bool   `json:"thought"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
			UsageMetadata struct {
				PromptTokenCount        int `json:"promptTokenCount"`
				CachedContentTokenCount int `json:"cachedContentTokenCount"`
				CandidatesTokenCount    int `json:"candidatesTokenCount"`
				ThoughtsTokenCount      int `json:"thoughtsTokenCount"`
			} `json:"usageMetadata"`
		}
		if json.Unmarshal(rawJSON, &evt) != nil {
			return
		}
		if evt.ResponseID != "" {
			out.UpstreamID = evt.ResponseID
		}
		if evt.UsageMetadata.PromptTokenCount > 0 || evt.UsageMetadata.CandidatesTokenCount > 0 {
			out.PromptTokens = evt.UsageMetadata.PromptTokenCount
			out.CachedTokens = evt.UsageMetadata.CachedContentTokenCount
			out.CompletionTokens = evt.UsageMetadata.CandidatesTokenCount + evt.UsageMetadata.ThoughtsTokenCount
			out.HasUsage = true
		}
		if textSB != nil {
			for _, cand := range evt.Candidates {
				for _, pt := range cand.Content.Parts {
					if !pt.Thought && pt.Text != "" {
						textSB.WriteString(pt.Text)
					}
				}
			}
		}

	default: // openai_chat / DeepSeek / Volcengine Ark / DashScope compatible
		var evt struct {
			ID      string `json:"id"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens          int `json:"prompt_tokens"`
				CompletionTokens      int `json:"completion_tokens"`
				PromptCacheHitTokens  int `json:"prompt_cache_hit_tokens"` // DeepSeek native field
				PromptTokensDetails   struct {
					CachedTokens int `json:"cached_tokens"` // OpenAI standard field
				} `json:"prompt_tokens_details"`
			} `json:"usage"`
		}
		if json.Unmarshal(rawJSON, &evt) != nil {
			return
		}
		if evt.ID != "" {
			out.UpstreamID = evt.ID
		}
		if evt.Usage.PromptTokens > 0 || evt.Usage.CompletionTokens > 0 {
			out.PromptTokens = evt.Usage.PromptTokens
			out.CompletionTokens = evt.Usage.CompletionTokens
			cached := evt.Usage.PromptTokensDetails.CachedTokens
			if cached == 0 && evt.Usage.PromptCacheHitTokens > 0 {
				cached = evt.Usage.PromptCacheHitTokens
			}
			if cached > out.PromptTokens {
				cached = out.PromptTokens
			}
			out.CachedTokens = cached
			out.HasUsage = true
		}
		if textSB != nil && len(evt.Choices) > 0 {
			if evt.Choices[0].Delta.Content != "" {
				textSB.WriteString(evt.Choices[0].Delta.Content)
			} else if evt.Choices[0].Message.Content != "" {
				textSB.WriteString(evt.Choices[0].Message.Content)
			}
		}
	}
	if out.CachedTokens > out.PromptTokens {
		out.CachedTokens = out.PromptTokens
	}
	if out.CachedTokens < 0 {
		out.CachedTokens = 0
	}
}

func isSyncPayloadErrorOrBlocked(rawJSON []byte) bool {
	if IsVendorCreateErrorJSON(rawJSON) {
		return true
	}
	doc, ok := decodeJSONMapUseNumber(rawJSON)
	if !ok {
		return false
	}
	if pf, ok := doc["promptFeedback"].(map[string]any); ok {
		if br, _ := pf["blockReason"].(string); strings.TrimSpace(br) != "" {
			return true
		}
	}
	if cands, ok := doc["candidates"].([]any); ok && len(cands) > 0 {
		hasPart := false
		allBlocked := true
		for _, c := range cands {
			cm, _ := c.(map[string]any)
			fr, _ := cm["finishReason"].(string)
			frUpper := strings.ToUpper(strings.TrimSpace(fr))
			if frUpper != "SAFETY" && frUpper != "PROHIBITED_CONTENT" && frUpper != "BLOCKLIST" && frUpper != "IMAGE_SAFETY" {
				allBlocked = false
			}
			if contentObj, ok := cm["content"].(map[string]any); ok {
				if parts, ok := contentObj["parts"].([]any); ok && len(parts) > 0 {
					hasPart = true
				}
			}
		}
		if !hasPart && allBlocked {
			return true
		}
	}
	return false
}
