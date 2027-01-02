package provider

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// UsageCapture 保存从流式 SSE 或同步 JSON 响应中无损提取的真实 Token 用量（含缓存命中 Token）、有效产出标记与安全拦截状态。
type UsageCapture struct {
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

// RelayAndSniffResponse 将上游 HTTP 响应原封不动写回客户端 Writer（支持 SSE 实时 Flush），同时旁路嗅探真实 Token、缓存命中凭据与流式断连/安全拒答状态。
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
		raw, rErr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		w.Header().Set("Content-Type", ct)
		w.WriteHeader(resp.StatusCode)
		if _, wErr := w.Write(raw); wErr != nil {
			capOut.ClientWriteFailed = true
		}
		SniffJSONChunk(protocol, raw, &textSB, &capOut)
		capOut.OutputText = textSB.String()
		if capOut.OutputText != "" {
			capOut.EmittedOutput = true
		}
		if !capOut.EmittedOutput {
			if capOut.SafetyBlockedReason != "" {
				capOut.UpstreamFailed = true
				capOut.UpstreamError = "upstream safety blocked: " + capOut.SafetyBlockedReason
			} else if isSyncPayloadErrorOrBlocked(raw) {
				capOut.UpstreamFailed = true
				capOut.UpstreamError = "upstream 200 payload reported error or safety block"
			} else if rErr != nil {
				capOut.UpstreamReadFailed = true
				capOut.UpstreamFailed = true
				capOut.UpstreamError = "upstream read interrupted before deliverable output"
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
			if _, wErr := w.Write(chunk); wErr != nil {
				capOut.ClientWriteFailed = true
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				capOut.UpstreamReadFailed = true
			}
			break
		}
	}
	if lineCarry.Len() > 0 {
		processLine(lineCarry.Bytes())
	}
	capOut.OutputText = textSB.String()
	if capOut.OutputText != "" {
		capOut.EmittedOutput = true
	}

	// 流式结算铁律：
	// 1) 上游触发安全拒答（SAFETY / PROHIBITED_CONTENT / REFUSAL / content_filter）且零有效产出 -> 标记失败，全额释放预冻结（0 扣费）；
	// 2) 在尚未产出任何有效内容前流中断（上游断流或客户端首包前取消） -> 标记失败释放预冻结（0 扣费）；
	// 3) 已向客户端吐出有效内容（EmittedOutput=true）后客户端主动断开 -> 保持 Failed=false，若有真实用量则实扣，若未收到尾包用量则进入 pending_usage 待核实，绝不估算乱扣。
	if !capOut.EmittedOutput {
		if capOut.SafetyBlockedReason != "" {
			capOut.UpstreamFailed = true
			capOut.UpstreamError = "upstream safety blocked: " + capOut.SafetyBlockedReason
		} else if capOut.UpstreamReadFailed || capOut.ClientWriteFailed {
			capOut.UpstreamFailed = true
			capOut.UpstreamError = "stream closed before deliverable output"
		}
	}
	return capOut
}

// SniffJSONChunk 解析 OpenAI Chat / Responses、Anthropic Messages、Google Gemini 四大原生协议的用量、缓存命中、有效产出与安全拦截状态。
func SniffJSONChunk(protocol string, rawJSON []byte, textSB *strings.Builder, out *UsageCapture) {
	switch protocol {
	case "anthropic_messages":
		var evt struct {
			ID      string `json:"id"`
			Type    string `json:"type"`
			Message struct {
				ID         string `json:"id"`
				StopReason string `json:"stop_reason"`
				Usage      struct {
					InputTokens              int `json:"input_tokens"`
					CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
					CacheReadInputTokens     int `json:"cache_read_input_tokens"`
					OutputTokens             int `json:"output_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Delta struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				PartialJSON string `json:"partial_json"`
				StopReason  string `json:"stop_reason"`
			} `json:"delta"`
			ContentBlock struct {
				Type string `json:"type"`
			} `json:"content_block"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			StopReason string `json:"stop_reason"`
			Usage      struct {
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
		for _, sr := range []string{evt.StopReason, evt.Message.StopReason, evt.Delta.StopReason} {
			if strings.EqualFold(strings.TrimSpace(sr), "refusal") {
				out.SafetyBlockedReason = "REFUSAL"
			}
		}
		// Claude message_start carries full input + cache breakdown; message_delta updates cumulative output_tokens without repeating input_tokens.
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
		if c := evt.Usage.OutputTokens; c > out.CompletionTokens {
			out.CompletionTokens = c
			out.HasUsage = true
		}
		if evt.ContentBlock.Type == "tool_use" || evt.Delta.PartialJSON != "" {
			out.EmittedOutput = true
		}
		if evt.Delta.Text != "" {
			out.EmittedOutput = true
			if textSB != nil {
				textSB.WriteString(evt.Delta.Text)
			}
		}
		for _, blk := range evt.Content {
			if blk.Type == "tool_use" {
				out.EmittedOutput = true
			}
			if blk.Type == "text" && blk.Text != "" {
				out.EmittedOutput = true
				if textSB != nil {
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
				ID                string `json:"id"`
				Status            string `json:"status"`
				IncompleteDetails struct {
					Reason string `json:"reason"`
				} `json:"incomplete_details"`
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
				Type    string `json:"type"`
				Content []struct {
					Type    string `json:"type"`
					Text    string `json:"text"`
					Refusal string `json:"refusal"`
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
		if strings.EqualFold(evt.Response.IncompleteDetails.Reason, "content_filter") {
			out.SafetyBlockedReason = "CONTENT_FILTER"
		}
		if evt.Type == "response.output_text.delta" && evt.Delta != "" {
			out.EmittedOutput = true
			if textSB != nil {
				textSB.WriteString(evt.Delta)
			}
		}
		if evt.Type == "response.function_call_arguments.delta" || evt.Type == "response.image_generation_call.completed" {
			out.EmittedOutput = true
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
		for _, item := range evt.Output {
			if item.Type == "function_call" || item.Type == "image_generation_call" {
				out.EmittedOutput = true
			}
			for _, cPart := range item.Content {
				if cPart.Refusal != "" {
					out.SafetyBlockedReason = "REFUSAL"
				}
				if cPart.Text != "" {
					out.EmittedOutput = true
					if textSB != nil && textSB.Len() == 0 {
						textSB.WriteString(cPart.Text)
					}
				}
			}
		}

	case "gemini_generate", "gemini_image":
		var evt struct {
			ResponseID     string `json:"responseId"`
			PromptFeedback struct {
				BlockReason string `json:"blockReason"`
			} `json:"promptFeedback"`
			Candidates []struct {
				FinishReason string `json:"finishReason"`
				Content      struct {
					Parts []struct {
						Text         string         `json:"text"`
						Thought      bool           `json:"thought"`
						FunctionCall map[string]any `json:"functionCall"`
						InlineData   map[string]any `json:"inlineData"`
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
		if br := strings.ToUpper(strings.TrimSpace(evt.PromptFeedback.BlockReason)); br != "" {
			out.SafetyBlockedReason = br
		}
		if evt.UsageMetadata.PromptTokenCount > 0 || evt.UsageMetadata.CandidatesTokenCount > 0 || evt.UsageMetadata.ThoughtsTokenCount > 0 {
			if evt.UsageMetadata.PromptTokenCount > 0 {
				out.PromptTokens = evt.UsageMetadata.PromptTokenCount
				out.CachedTokens = evt.UsageMetadata.CachedContentTokenCount
			}
			// Gemini CandidatesTokenCount 不含思考 Token（ThoughtsTokenCount），上游按输出单价合并计费。
			if comp := evt.UsageMetadata.CandidatesTokenCount + evt.UsageMetadata.ThoughtsTokenCount; comp > out.CompletionTokens {
				out.CompletionTokens = comp
			}
			out.HasUsage = true
		}
		for _, cand := range evt.Candidates {
			switch strings.ToUpper(strings.TrimSpace(cand.FinishReason)) {
			case "SAFETY", "PROHIBITED_CONTENT", "BLOCKLIST", "SPII", "IMAGE_SAFETY", "RECITATION":
				out.SafetyBlockedReason = strings.ToUpper(strings.TrimSpace(cand.FinishReason))
			}
			for _, pt := range cand.Content.Parts {
				if len(pt.FunctionCall) > 0 || len(pt.InlineData) > 0 {
					out.EmittedOutput = true
				}
				if !pt.Thought && pt.Text != "" {
					out.EmittedOutput = true
					if textSB != nil {
						textSB.WriteString(pt.Text)
					}
				}
			}
		}

	default: // openai_chat / DeepSeek / Volcengine Ark / DashScope compatible
		var evt struct {
			ID      string `json:"id"`
			Choices []struct {
				FinishReason string `json:"finish_reason"`
				Delta        struct {
					Content   string `json:"content"`
					Refusal   string `json:"refusal"`
					ToolCalls []any  `json:"tool_calls"`
					Audio     any    `json:"audio"`
				} `json:"delta"`
				Message struct {
					Content   string `json:"content"`
					Refusal   string `json:"refusal"`
					ToolCalls []any  `json:"tool_calls"`
					Audio     any    `json:"audio"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens         int `json:"prompt_tokens"`
				CompletionTokens     int `json:"completion_tokens"`
				PromptCacheHitTokens int `json:"prompt_cache_hit_tokens"` // DeepSeek native field
				PromptTokensDetails  struct {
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
		for _, ch := range evt.Choices {
			if strings.EqualFold(strings.TrimSpace(ch.FinishReason), "content_filter") {
				out.SafetyBlockedReason = "CONTENT_FILTER"
			}
			if ch.Delta.Refusal != "" || ch.Message.Refusal != "" {
				out.SafetyBlockedReason = "REFUSAL"
			}
			if len(ch.Delta.ToolCalls) > 0 || ch.Delta.Audio != nil || len(ch.Message.ToolCalls) > 0 || ch.Message.Audio != nil {
				out.EmittedOutput = true
			}
			if ch.Delta.Content != "" {
				out.EmittedOutput = true
				if textSB != nil {
					textSB.WriteString(ch.Delta.Content)
				}
			} else if ch.Message.Content != "" {
				out.EmittedOutput = true
				if textSB != nil {
					textSB.WriteString(ch.Message.Content)
				}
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
			if frUpper != "SAFETY" && frUpper != "PROHIBITED_CONTENT" && frUpper != "BLOCKLIST" && frUpper != "SPII" && frUpper != "IMAGE_SAFETY" && frUpper != "RECITATION" {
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
