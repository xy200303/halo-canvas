package router

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
)

type openAIToolCall struct {
	Index    int    `json:"index,omitempty"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// buildAnthropicMessagesRequest converts an OpenAI Chat Completions request (including tools & tool_calls)
// into an Anthropic /v1/messages JSON payload.
func buildAnthropicMessagesRequest(rawOpenAI []byte, upstreamModel string) ([]byte, bool, error) {
	var src struct {
		Stream      bool    `json:"stream"`
		MaxTokens   int     `json:"max_tokens"`
		Temperature *float64 `json:"temperature,omitempty"`
		Messages    []struct {
			Role       string           `json:"role"`
			Content    any              `json:"content"`
			ToolCallID string           `json:"tool_call_id,omitempty"`
			ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
		} `json:"messages"`
		Tools []struct {
			Type     string `json:"type"`
			Function struct {
				Name        string         `json:"name"`
				Description string         `json:"description,omitempty"`
				Parameters  map[string]any `json:"parameters,omitempty"`
			} `json:"function"`
		} `json:"tools,omitempty"`
	}
	if err := json.Unmarshal(rawOpenAI, &src); err != nil {
		return nil, false, err
	}

	var systemParts []string
	anthMessages := make([]map[string]any, 0, len(src.Messages))

	extractText := func(content any) string {
		switch v := content.(type) {
		case string:
			return v
		case []any:
			var sb strings.Builder
			for _, part := range v {
				if pm, ok := part.(map[string]any); ok {
					if txt, ok := pm["text"].(string); ok {
						sb.WriteString(txt)
					}
				}
			}
			return sb.String()
		default:
			if v == nil {
				return ""
			}
			b, _ := json.Marshal(v)
			return string(b)
		}
	}

	for _, msg := range src.Messages {
		switch msg.Role {
		case "system", "developer":
			if txt := strings.TrimSpace(extractText(msg.Content)); txt != "" {
				systemParts = append(systemParts, txt)
			}
		case "user":
			blocks := make([]map[string]any, 0, 2)
			switch v := msg.Content.(type) {
			case string:
				if v != "" {
					blocks = append(blocks, map[string]any{"type": "text", "text": v})
				}
			case []any:
				for _, part := range v {
					pm, ok := part.(map[string]any)
					if !ok {
						continue
					}
					pType, _ := pm["type"].(string)
					if pType == "text" {
						if txt, _ := pm["text"].(string); txt != "" {
							blocks = append(blocks, map[string]any{"type": "text", "text": txt})
						}
					} else if pType == "image_url" {
						if imgObj, ok := pm["image_url"].(map[string]any); ok {
							if u, _ := imgObj["url"].(string); strings.HasPrefix(u, "data:") {
								if comma := strings.IndexByte(u, ','); comma > 5 {
									meta := u[5:comma]
									mediaType := strings.Split(meta, ";")[0]
									blocks = append(blocks, map[string]any{
										"type": "image",
										"source": map[string]any{
											"type":       "base64",
											"media_type": mediaType,
											"data":       u[comma+1:],
										},
									})
								}
							} else if strings.HasPrefix(u, "http") {
								blocks = append(blocks, map[string]any{
									"type": "image",
									"source": map[string]any{
										"type": "url",
										"url":  u,
									},
								})
							}
						}
					}
				}
			}
			if len(blocks) == 0 {
				blocks = append(blocks, map[string]any{"type": "text", "text": " "})
			}
			anthMessages = append(anthMessages, map[string]any{"role": "user", "content": blocks})

		case "assistant":
			blocks := make([]map[string]any, 0, 1+len(msg.ToolCalls))
			if txt := extractText(msg.Content); strings.TrimSpace(txt) != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": txt})
			}
			for _, tc := range msg.ToolCalls {
				var inputObj map[string]any
				if strings.TrimSpace(tc.Function.Arguments) != "" {
					_ = json.Unmarshal([]byte(tc.Function.Arguments), &inputObj)
				}
				if inputObj == nil {
					inputObj = map[string]any{}
				}
				tcID := tc.ID
				if tcID == "" {
					tcID = "toolu_" + uuid.NewString()[:12]
				}
				blocks = append(blocks, map[string]any{
					"type":  "tool_use",
					"id":    tcID,
					"name":  tc.Function.Name,
					"input": inputObj,
				})
			}
			if len(blocks) > 0 {
				anthMessages = append(anthMessages, map[string]any{"role": "assistant", "content": blocks})
			}

		case "tool":
			resultBlock := map[string]any{
				"type":        "tool_result",
				"tool_use_id": msg.ToolCallID,
				"content":     extractText(msg.Content),
			}
			// Merge consecutive tool results into one user turn as required by Anthropic Messages API
			if n := len(anthMessages); n > 0 && anthMessages[n-1]["role"] == "user" {
				if prevBlocks, ok := anthMessages[n-1]["content"].([]map[string]any); ok && len(prevBlocks) > 0 && prevBlocks[0]["type"] == "tool_result" {
					anthMessages[n-1]["content"] = append(prevBlocks, resultBlock)
					continue
				}
			}
			anthMessages = append(anthMessages, map[string]any{
				"role":    "user",
				"content": []map[string]any{resultBlock},
			})
		}
	}

	maxTok := src.MaxTokens
	if maxTok <= 0 {
		maxTok = 4096
	}
	out := map[string]any{
		"model":      upstreamModel,
		"max_tokens": maxTok,
		"messages":   anthMessages,
		"stream":     false, // Fetch complete message and emit OpenAI JSON or SSE chunks cleanly
	}
	if len(systemParts) > 0 {
		out["system"] = strings.Join(systemParts, "\n\n")
	}
	if src.Temperature != nil {
		out["temperature"] = *src.Temperature
	}
	if len(src.Tools) > 0 {
		anthTools := make([]map[string]any, 0, len(src.Tools))
		for _, t := range src.Tools {
			if t.Function.Name == "" {
				continue
			}
			schema := t.Function.Parameters
			if schema == nil {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			if _, hasType := schema["type"]; !hasType {
				schema["type"] = "object"
			}
			anthTools = append(anthTools, map[string]any{
				"name":         t.Function.Name,
				"description":  t.Function.Description,
				"input_schema": schema,
			})
		}
		if len(anthTools) > 0 {
			out["tools"] = anthTools
		}
	}

	encoded, err := json.Marshal(out)
	return encoded, src.Stream, err
}

func invokeAnthropicAsOpenAI(
	ctx context.Context,
	c *gin.Context,
	rt modelgw.ChatRouteCandidate,
	modelKey string,
	rawOpenAI []byte,
	promptTokEst int,
) (ok bool, statusCode int, outText string, pTok int, cTok int, err error) {
	anthPayload, wantStream, err := buildAnthropicMessagesRequest(rawOpenAI, rt.UpstreamModelID)
	if err != nil {
		return false, 400, "", 0, 0, err
	}
	endpoint := strings.TrimRight(rt.BaseURL, "/") + "/messages"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(anthPayload))
	if err != nil {
		return false, 0, "", 0, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", rt.APIKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	httpc := &http.Client{Timeout: 90 * time.Second}
	resp, err := httpc.Do(httpReq)
	if err != nil {
		return false, 0, "", 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return false, resp.StatusCode, "", 0, 0, nil
	}

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return false, 502, "", 0, 0, err
	}
	var anthResp struct {
		ID         string `json:"id"`
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type  string         `json:"type"`
			Text  string         `json:"text,omitempty"`
			ID    string         `json:"id,omitempty"`
			Name  string         `json:"name,omitempty"`
			Input map[string]any `json:"input,omitempty"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBytes, &anthResp); err != nil {
		return false, 502, "", 0, 0, err
	}

	var textBuilder strings.Builder
	toolCalls := make([]openAIToolCall, 0, 2)
	for _, block := range anthResp.Content {
		switch block.Type {
		case "text":
			textBuilder.WriteString(block.Text)
		case "tool_use":
			argsBytes, _ := json.Marshal(block.Input)
			tc := openAIToolCall{
				Index: len(toolCalls),
				ID:    block.ID,
				Type:  "function",
			}
			tc.Function.Name = block.Name
			tc.Function.Arguments = string(argsBytes)
			toolCalls = append(toolCalls, tc)
		}
	}

	outText = textBuilder.String()
	pTok = anthResp.Usage.InputTokens
	cTok = anthResp.Usage.OutputTokens
	if pTok <= 0 {
		pTok = promptTokEst
	}
	if cTok <= 0 {
		cTok = max(1, utf8.RuneCountInString(outText)+len(toolCalls)*24)
	}

	finishReason := "stop"
	if len(toolCalls) > 0 || anthResp.StopReason == "tool_use" {
		finishReason = "tool_calls"
	} else if anthResp.StopReason == "max_tokens" {
		finishReason = "length"
	}

	chatID := anthResp.ID
	if chatID == "" {
		chatID = "chatcmpl-" + uuid.NewString()[:12]
	}
	created := time.Now().Unix()

	if wantStream {
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-store")
		c.Status(http.StatusOK)

		delta := map[string]any{"role": "assistant"}
		if outText != "" {
			delta["content"] = outText
		}
		if len(toolCalls) > 0 {
			delta["tool_calls"] = toolCalls
		}
		firstChunk, _ := json.Marshal(map[string]any{
			"id":      chatID,
			"object":  "chat.completion.chunk",
			"created": created,
			"model":   modelKey,
			"choices": []map[string]any{
				{"index": 0, "delta": delta, "finish_reason": nil},
			},
		})
		_, _ = c.Writer.Write([]byte("data: " + string(firstChunk) + "\n\n"))

		finalChunk, _ := json.Marshal(map[string]any{
			"id":      chatID,
			"object":  "chat.completion.chunk",
			"created": created,
			"model":   modelKey,
			"choices": []map[string]any{
				{"index": 0, "delta": map[string]any{}, "finish_reason": finishReason},
			},
			"usage": map[string]int{
				"prompt_tokens":     pTok,
				"completion_tokens": cTok,
				"total_tokens":      pTok + cTok,
			},
		})
		_, _ = c.Writer.Write([]byte("data: " + string(finalChunk) + "\n\n"))
		_, _ = c.Writer.Write([]byte("data: [DONE]\n\n"))
		c.Writer.Flush()
		return true, http.StatusOK, outText, pTok, cTok, nil
	}

	msgObj := map[string]any{
		"role":    "assistant",
		"content": outText,
	}
	if len(toolCalls) > 0 {
		if outText == "" {
			msgObj["content"] = nil
		}
		msgObj["tool_calls"] = toolCalls
	}
	c.JSON(http.StatusOK, map[string]any{
		"id":      chatID,
		"object":  "chat.completion",
		"created": created,
		"model":   modelKey,
		"choices": []map[string]any{
			{"index": 0, "message": msgObj, "finish_reason": finishReason},
		},
		"usage": map[string]int{
			"prompt_tokens":     pTok,
			"completion_tokens": cTok,
			"total_tokens":      pTok + cTok,
		},
	})
	return true, http.StatusOK, outText, pTok, cTok, nil
}

// streamAndCaptureHTTPResponse forwards upstream response bytes to Gin writer with immediate flushing
// for SSE streams, and extracts OpenAI token usage + output text from either JSON or SSE chunks.
func streamAndCaptureHTTPResponse(c *gin.Context, resp *http.Response, promptTokEst int) (outText string, pTok int, cTok int) {
	ct := resp.Header.Get("Content-Type")
	c.Status(resp.StatusCode)
	if ct != "" {
		c.Header("Content-Type", ct)
	}
	isSSE := strings.Contains(strings.ToLower(ct), "text/event-stream")
	if isSSE {
		c.Header("Cache-Control", "no-store")
	}

	var captured bytes.Buffer
	buf := make([]byte, 4096)
	for {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			_, _ = c.Writer.Write(chunk)
			if captured.Len() < 2<<20 {
				_, _ = captured.Write(chunk)
			}
			if isSSE {
				c.Writer.Flush()
			}
		}
		if rErr != nil {
			break
		}
	}

	pTok = promptTokEst
	if !isSSE {
		var parsed struct {
			Choices []struct {
				Message struct {
					Content   string           `json:"content"`
					ToolCalls []openAIToolCall `json:"tool_calls"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(captured.Bytes(), &parsed) == nil {
			if len(parsed.Choices) > 0 {
				outTxt := parsed.Choices[0].Message.Content
				outText = outTxt
			}
			if parsed.Usage.PromptTokens > 0 || parsed.Usage.CompletionTokens > 0 {
				return outText, max(1, parsed.Usage.PromptTokens), max(1, parsed.Usage.CompletionTokens)
			}
		}
		cTok = max(16, utf8.RuneCount(captured.Bytes())/4)
		return outText, pTok, cTok
	}

	// Parse SSE lines for streamed delta content, tool arguments, and final usage frame
	var textSB strings.Builder
	var toolArgChars int
	scanner := bufio.NewScanner(bytes.NewReader(captured.Bytes()))
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var evt struct {
			Choices []struct {
				Delta struct {
					Content   string           `json:"content"`
					ToolCalls []openAIToolCall `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(payload), &evt) == nil {
			if len(evt.Choices) > 0 {
				if evt.Choices[0].Delta.Content != "" {
					textSB.WriteString(evt.Choices[0].Delta.Content)
				}
				for _, tc := range evt.Choices[0].Delta.ToolCalls {
					toolArgChars += len(tc.Function.Name) + len(tc.Function.Arguments)
				}
			}
			if evt.Usage != nil && (evt.Usage.PromptTokens > 0 || evt.Usage.CompletionTokens > 0) {
				pTok = max(1, evt.Usage.PromptTokens)
				cTok = max(1, evt.Usage.CompletionTokens)
			}
		}
	}
	outText = textSB.String()
	if cTok <= 0 {
		cTok = max(8, utf8.RuneCountInString(outText)+toolArgChars/3)
	}
	return outText, pTok, cTok
}
