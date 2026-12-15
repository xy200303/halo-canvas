package router

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

type nativeLLMRequestMeta struct {
	modelKey       string
	geminiAction   string
	resolution     string
	isStream       bool
	maxOutTokens   int
	lastUserPrompt string
	fullPromptText string
	bodyMap        map[string]any
}

func parseNativeLLMRequestMeta(protocol string, c *gin.Context, rawBody []byte) (nativeLLMRequestMeta, error) {
	var bodyMap map[string]any
	if err := json.Unmarshal(rawBody, &bodyMap); err != nil {
		return nativeLLMRequestMeta{}, err
	}

	meta := nativeLLMRequestMeta{bodyMap: bodyMap}

	if protocol == "gemini_generate" {
		rawAction := strings.TrimPrefix(strings.TrimSpace(c.Param("modelAction")), "/")
		if idx := strings.LastIndexByte(rawAction, ':'); idx > 0 {
			meta.modelKey = strings.TrimPrefix(rawAction[:idx], "models/")
			meta.geminiAction = rawAction[idx+1:]
		} else {
			meta.modelKey = strings.TrimPrefix(rawAction, "models/")
			meta.geminiAction = "generateContent"
		}
		meta.isStream = strings.EqualFold(meta.geminiAction, "streamGenerateContent") || strings.EqualFold(c.Query("alt"), "sse")
		if genCfg, ok := bodyMap["generationConfig"].(map[string]any); ok {
			meta.maxOutTokens = asInt(genCfg["maxOutputTokens"])
			if imgCfg, ok := genCfg["imageConfig"].(map[string]any); ok {
				if sz, ok := imgCfg["imageSize"].(string); ok {
					meta.resolution = strings.TrimSpace(sz)
				}
			}
		}
	} else {
		if mk, ok := bodyMap["model"].(string); ok {
			meta.modelKey = strings.TrimSpace(mk)
		}
		meta.isStream, _ = bodyMap["stream"].(bool)
		for _, k := range []string{"max_completion_tokens", "max_output_tokens", "max_tokens"} {
			if v := asInt(bodyMap[k]); v > 0 {
				meta.maxOutTokens = v
				break
			}
		}
	}
	if meta.modelKey == "" {
		meta.modelKey = "deepseek-v3-storyboard"
	}

	meta.lastUserPrompt, meta.fullPromptText = extractPromptTextsFromNativeBody(bodyMap)
	return meta, nil
}

func extractPromptTextsFromNativeBody(bodyMap map[string]any) (lastUser string, full string) {
	var sb strings.Builder
	appendLine := func(s string) {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			return
		}
		if sb.Len() > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(trimmed)
	}

	if inst, ok := bodyMap["instructions"].(string); ok {
		appendLine(inst)
	}
	appendLine(flattenAnyText(bodyMap["system"]))
	appendLine(flattenAnyText(bodyMap["systemInstruction"]))

	if msgs, ok := bodyMap["messages"].([]any); ok {
		for _, m := range msgs {
			mm, ok := m.(map[string]any)
			if !ok {
				continue
			}
			role, _ := mm["role"].(string)
			txt := flattenAnyText(mm["content"])
			appendLine(txt)
			if role == "user" && strings.TrimSpace(txt) != "" {
				lastUser = strings.TrimSpace(txt)
			}
		}
	}

	if inputVal, exists := bodyMap["input"]; exists {
		switch v := inputVal.(type) {
		case string:
			appendLine(v)
			if strings.TrimSpace(v) != "" {
				lastUser = strings.TrimSpace(v)
			}
		case []any:
			for _, item := range v {
				im, ok := item.(map[string]any)
				if !ok {
					continue
				}
				role, _ := im["role"].(string)
				txt := flattenAnyText(im["content"])
				appendLine(txt)
				if (role == "user" || role == "") && strings.TrimSpace(txt) != "" {
					lastUser = strings.TrimSpace(txt)
				}
			}
		}
	}

	if contents, ok := bodyMap["contents"].([]any); ok {
		for _, item := range contents {
			cm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			role, _ := cm["role"].(string)
			txt := flattenAnyText(cm["parts"])
			appendLine(txt)
			if (role == "user" || role == "") && strings.TrimSpace(txt) != "" {
				lastUser = strings.TrimSpace(txt)
			}
		}
	}

	full = sb.String()
	if full == "" {
		full = lastUser
	}
	return lastUser, full
}

func flattenAnyText(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case []any:
		var sb strings.Builder
		for _, item := range val {
			if piece := strings.TrimSpace(flattenAnyText(item)); piece != "" {
				if sb.Len() > 0 {
					sb.WriteByte(' ')
				}
				sb.WriteString(piece)
			}
		}
		return sb.String()
	case map[string]any:
		if t, ok := val["text"].(string); ok {
			return t
		}
		if t, ok := val["output"].(string); ok {
			return t
		}
		if t, ok := val["parts"]; ok {
			return flattenAnyText(t)
		}
		return ""
	default:
		return ""
	}
}

func rewriteNativeRequestBody(protocol string, rawBody []byte, bodyMap map[string]any, upstreamModelID string, isStream bool) []byte {
	if protocol == "gemini_generate" {
		return rawBody
	}
	cloned := make(map[string]any, len(bodyMap)+2)
	for k, v := range bodyMap {
		cloned[k] = v
	}
	cloned["model"] = upstreamModelID
	if protocol == "openai_chat" && isStream && cloned["stream_options"] == nil {
		cloned["stream_options"] = map[string]any{"include_usage": true}
	}
	out, err := json.Marshal(cloned)
	if err != nil {
		return rawBody
	}
	return out
}

// relayAndSniffNativeResponse streams the upstream HTTP response byte-for-byte to the client
// with zero framing alteration while non-intrusively sniffing token usage and output text for billing.
func relayAndSniffNativeResponse(
	c *gin.Context,
	resp *http.Response,
	protocol string,
	promptTokEst int,
) (outText string, pTok int, cTok int) {
	ct := resp.Header.Get("Content-Type")
	if strings.TrimSpace(ct) == "" {
		ct = "application/json; charset=utf-8"
	}
	isSSE := strings.Contains(strings.ToLower(ct), "text/event-stream")

	var textSB strings.Builder

	if !isSSE {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		c.Data(resp.StatusCode, ct, raw)
		sniffNativeJSONUsageAndText(protocol, raw, &textSB, &pTok, &cTok)
		outText = textSB.String()
		if pTok <= 0 {
			pTok = promptTokEst
		}
		if cTok <= 0 {
			cTok = max(1, utf8.RuneCountInString(outText))
		}
		return outText, pTok, cTok
	}

	c.Header("Content-Type", ct)
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(resp.StatusCode)
	flusher, _ := c.Writer.(http.Flusher)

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
		sniffNativeJSONUsageAndText(protocol, payload, &textSB, &pTok, &cTok)
	}

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			_, _ = c.Writer.Write(chunk)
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

	outText = textSB.String()
	if pTok <= 0 {
		pTok = promptTokEst
	}
	if cTok <= 0 {
		cTok = max(1, utf8.RuneCountInString(outText))
	}
	return outText, pTok, cTok
}

func sniffNativeJSONUsageAndText(protocol string, rawJSON []byte, textSB *strings.Builder, pTok, cTok *int) {
	switch protocol {
	case "anthropic_messages":
		var evt struct {
			Type    string `json:"type"`
			Message struct {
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
		if in := evt.Message.Usage.InputTokens + evt.Message.Usage.CacheCreationInputTokens + evt.Message.Usage.CacheReadInputTokens; in > 0 {
			*pTok = in
		}
		if out := evt.Message.Usage.OutputTokens; out > *cTok {
			*cTok = out
		}
		if in := evt.Usage.InputTokens + evt.Usage.CacheCreationInputTokens + evt.Usage.CacheReadInputTokens; in > 0 {
			*pTok = in
		}
		if out := evt.Usage.OutputTokens; out > 0 {
			*cTok = out
		}
		if evt.Delta.Text != "" {
			textSB.WriteString(evt.Delta.Text)
		}
		for _, blk := range evt.Content {
			if blk.Type == "text" && blk.Text != "" {
				textSB.WriteString(blk.Text)
			}
		}

	case "openai_responses":
		var evt struct {
			Type     string `json:"type"`
			Delta    string `json:"delta"`
			Response struct {
				Usage struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
				} `json:"usage"`
			} `json:"response"`
			Usage struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
			Output []struct {
				Type    string `json:"type"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"output"`
		}
		if json.Unmarshal(rawJSON, &evt) != nil {
			return
		}
		if evt.Type == "response.output_text.delta" && evt.Delta != "" {
			textSB.WriteString(evt.Delta)
		}
		if evt.Response.Usage.InputTokens > 0 {
			*pTok = evt.Response.Usage.InputTokens
		}
		if evt.Response.Usage.OutputTokens > 0 {
			*cTok = evt.Response.Usage.OutputTokens
		}
		if evt.Usage.InputTokens > 0 {
			*pTok = evt.Usage.InputTokens
		}
		if evt.Usage.OutputTokens > 0 {
			*cTok = evt.Usage.OutputTokens
		}
		if textSB.Len() == 0 {
			for _, item := range evt.Output {
				for _, cPart := range item.Content {
					if cPart.Text != "" {
						textSB.WriteString(cPart.Text)
					}
				}
			}
		}

	case "gemini_generate":
		var evt struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text    string `json:"text"`
						Thought bool   `json:"thought"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
			UsageMetadata struct {
				PromptTokenCount     int `json:"promptTokenCount"`
				CandidatesTokenCount int `json:"candidatesTokenCount"`
				ThoughtsTokenCount   int `json:"thoughtsTokenCount"`
			} `json:"usageMetadata"`
		}
		if json.Unmarshal(rawJSON, &evt) != nil {
			return
		}
		if evt.UsageMetadata.PromptTokenCount > 0 {
			*pTok = evt.UsageMetadata.PromptTokenCount
		}
		if out := evt.UsageMetadata.CandidatesTokenCount + evt.UsageMetadata.ThoughtsTokenCount; out > 0 {
			*cTok = out
		}
		for _, cand := range evt.Candidates {
			for _, pt := range cand.Content.Parts {
				if !pt.Thought && pt.Text != "" {
					textSB.WriteString(pt.Text)
				}
			}
		}

	default: // openai_chat
		var evt struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(rawJSON, &evt) != nil {
			return
		}
		if evt.Usage.PromptTokens > 0 {
			*pTok = evt.Usage.PromptTokens
		}
		if evt.Usage.CompletionTokens > 0 {
			*cTok = evt.Usage.CompletionTokens
		}
		if len(evt.Choices) > 0 {
			if evt.Choices[0].Delta.Content != "" {
				textSB.WriteString(evt.Choices[0].Delta.Content)
			} else if evt.Choices[0].Message.Content != "" {
				textSB.WriteString(evt.Choices[0].Message.Content)
			}
		}
	}
}

func writeNativeProtocolError(c *gin.Context, protocol string, status int, code, message string) {
	switch protocol {
	case "anthropic_messages":
		c.JSON(status, gin.H{
			"type": "error",
			"error": gin.H{
				"type":    code,
				"message": message,
			},
		})
	case "gemini_generate", "gemini_image", "gemini_veo_video":
		c.JSON(status, gin.H{
			"error": gin.H{
				"code":    status,
				"status":  strings.ToUpper(code),
				"message": message,
			},
		})
	default:
		c.JSON(status, gin.H{
			"error": gin.H{
				"code":    code,
				"type":    code,
				"message": message,
			},
		})
	}
}

func asInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return 0
	}
}
