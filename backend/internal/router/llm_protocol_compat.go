package router

import (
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

func emitOpenAIChatResponse(
	c *gin.Context,
	wantStream bool,
	modelKey string,
	chatID string,
	outText string,
	toolCalls []openAIToolCall,
	finishReason string,
	pTok int,
	cTok int,
) {
	if chatID == "" {
		chatID = "chatcmpl-" + uuid.NewString()[:12]
	}
	if finishReason == "" {
		finishReason = "stop"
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
		return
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
}

func extractOpenAIMessageText(content any) string {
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

// invokeOpenAIResponsesAsOpenAI translates an OpenAI Chat Completions request (including tools & tool_calls)
// into an OpenAI /v1/responses call and converts the response back to Chat Completions JSON or SSE chunks.
func invokeOpenAIResponsesAsOpenAI(
	ctx context.Context,
	c *gin.Context,
	rt modelgw.ChatRouteCandidate,
	modelKey string,
	rawOpenAI []byte,
	promptTokEst int,
) (ok bool, statusCode int, outText string, pTok int, cTok int, err error) {
	var src struct {
		Stream              bool     `json:"stream"`
		MaxTokens           int      `json:"max_tokens"`
		MaxCompletionTokens int      `json:"max_completion_tokens"`
		Temperature         *float64 `json:"temperature,omitempty"`
		Messages            []struct {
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
		return false, http.StatusBadRequest, "", 0, 0, err
	}

	var instructions []string
	inputItems := make([]map[string]any, 0, len(src.Messages))
	for _, msg := range src.Messages {
		switch msg.Role {
		case "system", "developer":
			if txt := strings.TrimSpace(extractOpenAIMessageText(msg.Content)); txt != "" {
				instructions = append(instructions, txt)
			}
		case "user":
			parts := make([]map[string]any, 0, 2)
			switch v := msg.Content.(type) {
			case string:
				if v != "" {
					parts = append(parts, map[string]any{"type": "input_text", "text": v})
				}
			case []any:
				for _, p := range v {
					pm, ok := p.(map[string]any)
					if !ok {
						continue
					}
					pType, _ := pm["type"].(string)
					if pType == "text" {
						if txt, _ := pm["text"].(string); txt != "" {
							parts = append(parts, map[string]any{"type": "input_text", "text": txt})
						}
					} else if pType == "image_url" {
						if imgObj, ok := pm["image_url"].(map[string]any); ok {
							if u, _ := imgObj["url"].(string); u != "" {
								parts = append(parts, map[string]any{"type": "input_image", "image_url": u})
							}
						}
					}
				}
			}
			if len(parts) == 0 {
				parts = append(parts, map[string]any{"type": "input_text", "text": " "})
			}
			inputItems = append(inputItems, map[string]any{
				"role":    "user",
				"content": parts,
			})
		case "assistant":
			if txt := strings.TrimSpace(extractOpenAIMessageText(msg.Content)); txt != "" {
				inputItems = append(inputItems, map[string]any{
					"role": "assistant",
					"content": []map[string]any{
						{"type": "output_text", "text": txt},
					},
				})
			}
			for _, tc := range msg.ToolCalls {
				callID := tc.ID
				if callID == "" {
					callID = "call_" + uuid.NewString()[:12]
				}
				args := tc.Function.Arguments
				if strings.TrimSpace(args) == "" {
					args = "{}"
				}
				inputItems = append(inputItems, map[string]any{
					"type":      "function_call",
					"call_id":   callID,
					"name":      tc.Function.Name,
					"arguments": args,
				})
			}
		case "tool":
			if msg.ToolCallID != "" {
				inputItems = append(inputItems, map[string]any{
					"type":    "function_call_output",
					"call_id": msg.ToolCallID,
					"output":  extractOpenAIMessageText(msg.Content),
				})
			}
		}
	}

	reqBody := map[string]any{
		"model":  rt.UpstreamModelID,
		"input":  inputItems,
		"stream": false,
	}
	if len(instructions) > 0 {
		reqBody["instructions"] = strings.Join(instructions, "\n\n")
	}
	maxOut := src.MaxCompletionTokens
	if maxOut <= 0 {
		maxOut = src.MaxTokens
	}
	if maxOut > 0 {
		reqBody["max_output_tokens"] = maxOut
	}
	if src.Temperature != nil {
		reqBody["temperature"] = *src.Temperature
	}
	if len(src.Tools) > 0 {
		respTools := make([]map[string]any, 0, len(src.Tools))
		for _, t := range src.Tools {
			if t.Function.Name == "" {
				continue
			}
			schema := t.Function.Parameters
			if schema == nil {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			respTools = append(respTools, map[string]any{
				"type":        "function",
				"name":        t.Function.Name,
				"description": t.Function.Description,
				"parameters":  schema,
			})
		}
		if len(respTools) > 0 {
			reqBody["tools"] = respTools
		}
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return false, http.StatusBadRequest, "", 0, 0, err
	}
	endpoint := strings.TrimRight(rt.BaseURL, "/") + "/responses"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return false, 0, "", 0, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+rt.APIKey)

	httpc := &http.Client{Timeout: 120 * time.Second}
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
		return false, http.StatusBadGateway, "", 0, 0, err
	}
	var parsed struct {
		ID         string `json:"id"`
		OutputText string `json:"output_text"`
		Output     []struct {
			Type      string `json:"type"`
			CallID    string `json:"call_id"`
			ID        string `json:"id"`
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
			Content   []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return false, http.StatusBadGateway, "", 0, 0, err
	}

	var textSB strings.Builder
	toolCalls := make([]openAIToolCall, 0, 2)
	for _, item := range parsed.Output {
		switch item.Type {
		case "message":
			for _, cPart := range item.Content {
				if cPart.Text != "" {
					textSB.WriteString(cPart.Text)
				}
			}
		case "function_call":
			callID := item.CallID
			if callID == "" {
				callID = item.ID
			}
			if callID == "" {
				callID = "call_" + uuid.NewString()[:12]
			}
			tc := openAIToolCall{
				Index: len(toolCalls),
				ID:    callID,
				Type:  "function",
			}
			tc.Function.Name = item.Name
			tc.Function.Arguments = item.Arguments
			toolCalls = append(toolCalls, tc)
		}
	}
	outText = textSB.String()
	if outText == "" && parsed.OutputText != "" {
		outText = parsed.OutputText
	}
	pTok = parsed.Usage.InputTokens
	cTok = parsed.Usage.OutputTokens
	if pTok <= 0 {
		pTok = promptTokEst
	}
	if cTok <= 0 {
		cTok = max(1, utf8.RuneCountInString(outText)+len(toolCalls)*24)
	}
	finishReason := "stop"
	if len(toolCalls) > 0 {
		finishReason = "tool_calls"
	}
	emitOpenAIChatResponse(c, src.Stream, modelKey, parsed.ID, outText, toolCalls, finishReason, pTok, cTok)
	return true, http.StatusOK, outText, pTok, cTok, nil
}

// sanitizeGeminiSchema strips fields unsupported by Google Gemini functionDeclarations parameters (e.g. additionalProperties, $schema).
func sanitizeGeminiSchema(node any) any {
	switch v := node.(type) {
	case map[string]any:
		clean := make(map[string]any, len(v))
		for k, val := range v {
			if k == "$schema" || k == "additionalProperties" || k == "strict" {
				continue
			}
			clean[k] = sanitizeGeminiSchema(val)
		}
		return clean
	case []any:
		out := make([]any, len(v))
		for i, el := range v {
			out[i] = sanitizeGeminiSchema(el)
		}
		return out
	default:
		return node
	}
}

// invokeGeminiAsOpenAI translates an OpenAI Chat Completions request (including tools & tool_calls)
// into Google Gemini /models/{model}:generateContent and emits OpenAI Chat Completions JSON or SSE chunks.
func invokeGeminiAsOpenAI(
	ctx context.Context,
	c *gin.Context,
	rt modelgw.ChatRouteCandidate,
	modelKey string,
	rawOpenAI []byte,
	promptTokEst int,
) (ok bool, statusCode int, outText string, pTok int, cTok int, err error) {
	var src struct {
		Stream              bool     `json:"stream"`
		MaxTokens           int      `json:"max_tokens"`
		MaxCompletionTokens int      `json:"max_completion_tokens"`
		Temperature         *float64 `json:"temperature,omitempty"`
		Messages            []struct {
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
		return false, http.StatusBadRequest, "", 0, 0, err
	}

	var systemParts []string
	contents := make([]map[string]any, 0, len(src.Messages))
	toolNameByCallID := make(map[string]string)

	for _, msg := range src.Messages {
		switch msg.Role {
		case "system", "developer":
			if txt := strings.TrimSpace(extractOpenAIMessageText(msg.Content)); txt != "" {
				systemParts = append(systemParts, txt)
			}
		case "user":
			parts := make([]map[string]any, 0, 2)
			switch v := msg.Content.(type) {
			case string:
				if v != "" {
					parts = append(parts, map[string]any{"text": v})
				}
			case []any:
				for _, p := range v {
					pm, ok := p.(map[string]any)
					if !ok {
						continue
					}
					pType, _ := pm["type"].(string)
					if pType == "text" {
						if txt, _ := pm["text"].(string); txt != "" {
							parts = append(parts, map[string]any{"text": txt})
						}
					} else if pType == "image_url" {
						if imgObj, ok := pm["image_url"].(map[string]any); ok {
							if u, _ := imgObj["url"].(string); strings.HasPrefix(u, "data:") {
								if comma := strings.IndexByte(u, ','); comma > 5 {
									mimeType := strings.Split(u[5:comma], ";")[0]
									parts = append(parts, map[string]any{
										"inlineData": map[string]any{
											"mimeType": mimeType,
											"data":     u[comma+1:],
										},
									})
								}
							}
						}
					}
				}
			}
			if len(parts) == 0 {
				parts = append(parts, map[string]any{"text": " "})
			}
			contents = append(contents, map[string]any{"role": "user", "parts": parts})

		case "assistant":
			parts := make([]map[string]any, 0, 1+len(msg.ToolCalls))
			if txt := extractOpenAIMessageText(msg.Content); strings.TrimSpace(txt) != "" {
				parts = append(parts, map[string]any{"text": txt})
			}
			for _, tc := range msg.ToolCalls {
				if tc.ID != "" && tc.Function.Name != "" {
					toolNameByCallID[tc.ID] = tc.Function.Name
				}
				var argsObj map[string]any
				if strings.TrimSpace(tc.Function.Arguments) != "" {
					_ = json.Unmarshal([]byte(tc.Function.Arguments), &argsObj)
				}
				if argsObj == nil {
					argsObj = map[string]any{}
				}
				parts = append(parts, map[string]any{
					"functionCall": map[string]any{
						"name": tc.Function.Name,
						"args": argsObj,
					},
				})
			}
			if len(parts) > 0 {
				contents = append(contents, map[string]any{"role": "model", "parts": parts})
			}

		case "tool":
			fnName := toolNameByCallID[msg.ToolCallID]
			if fnName == "" {
				fnName = "tool_result"
			}
			rawOut := extractOpenAIMessageText(msg.Content)
			var respObj map[string]any
			if json.Unmarshal([]byte(rawOut), &respObj) != nil || respObj == nil {
				respObj = map[string]any{"result": rawOut}
			}
			frPart := map[string]any{
				"functionResponse": map[string]any{
					"name":     fnName,
					"response": respObj,
				},
			}
			if n := len(contents); n > 0 && contents[n-1]["role"] == "user" {
				if prevParts, ok := contents[n-1]["parts"].([]map[string]any); ok && len(prevParts) > 0 {
					if _, isFR := prevParts[0]["functionResponse"]; isFR {
						contents[n-1]["parts"] = append(prevParts, frPart)
						continue
					}
				}
			}
			contents = append(contents, map[string]any{
				"role":  "user",
				"parts": []map[string]any{frPart},
			})
		}
	}

	if len(contents) == 0 {
		contents = append(contents, map[string]any{
			"role":  "user",
			"parts": []map[string]any{{"text": " "}},
		})
	}

	genBody := map[string]any{
		"contents": contents,
	}
	if len(systemParts) > 0 {
		genBody["systemInstruction"] = map[string]any{
			"parts": []map[string]any{{"text": strings.Join(systemParts, "\n\n")}},
		}
	}
	genCfg := map[string]any{}
	maxOut := src.MaxCompletionTokens
	if maxOut <= 0 {
		maxOut = src.MaxTokens
	}
	if maxOut > 0 {
		genCfg["maxOutputTokens"] = maxOut
	}
	if src.Temperature != nil {
		genCfg["temperature"] = *src.Temperature
	}
	if len(genCfg) > 0 {
		genBody["generationConfig"] = genCfg
	}
	if len(src.Tools) > 0 {
		decls := make([]map[string]any, 0, len(src.Tools))
		for _, t := range src.Tools {
			if t.Function.Name == "" {
				continue
			}
			decl := map[string]any{
				"name":        t.Function.Name,
				"description": t.Function.Description,
			}
			if len(t.Function.Parameters) > 0 {
				decl["parameters"] = sanitizeGeminiSchema(t.Function.Parameters)
			}
			decls = append(decls, decl)
		}
		if len(decls) > 0 {
			genBody["tools"] = []map[string]any{
				{"functionDeclarations": decls},
			}
		}
	}

	payload, err := json.Marshal(genBody)
	if err != nil {
		return false, http.StatusBadRequest, "", 0, 0, err
	}

	base := strings.TrimRight(rt.BaseURL, "/")
	if !strings.Contains(base, "/v1") {
		base += "/v1beta"
	}
	cleanModel := strings.TrimPrefix(rt.UpstreamModelID, "models/")
	endpoint := base + "/models/" + cleanModel + ":generateContent?key=" + rt.APIKey
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return false, 0, "", 0, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", rt.APIKey)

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
		return false, http.StatusBadGateway, "", 0, 0, err
	}
	var gemResp struct {
		Candidates []struct {
			FinishReason string `json:"finishReason"`
			Content      struct {
				Parts []struct {
					Text         string `json:"text,omitempty"`
					FunctionCall *struct {
						Name string         `json:"name"`
						Args map[string]any `json:"args"`
					} `json:"functionCall,omitempty"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(respBytes, &gemResp); err != nil || len(gemResp.Candidates) == 0 {
		return false, http.StatusBadGateway, "", 0, 0, err
	}

	var textSB strings.Builder
	toolCalls := make([]openAIToolCall, 0, 2)
	for _, part := range gemResp.Candidates[0].Content.Parts {
		if part.Text != "" {
			textSB.WriteString(part.Text)
		}
		if part.FunctionCall != nil && part.FunctionCall.Name != "" {
			argsBytes, _ := json.Marshal(part.FunctionCall.Args)
			tc := openAIToolCall{
				Index: len(toolCalls),
				ID:    "call_" + uuid.NewString()[:12],
				Type:  "function",
			}
			tc.Function.Name = part.FunctionCall.Name
			tc.Function.Arguments = string(argsBytes)
			toolCalls = append(toolCalls, tc)
		}
	}

	outText = textSB.String()
	pTok = gemResp.UsageMetadata.PromptTokenCount
	cTok = gemResp.UsageMetadata.CandidatesTokenCount
	if pTok <= 0 {
		pTok = promptTokEst
	}
	if cTok <= 0 {
		cTok = max(1, utf8.RuneCountInString(outText)+len(toolCalls)*24)
	}
	finishReason := "stop"
	if len(toolCalls) > 0 {
		finishReason = "tool_calls"
	} else if strings.EqualFold(gemResp.Candidates[0].FinishReason, "MAX_TOKENS") {
		finishReason = "length"
	}
	emitOpenAIChatResponse(c, src.Stream, modelKey, "", outText, toolCalls, finishReason, pTok, cTok)
	return true, http.StatusOK, outText, pTok, cTok, nil
}
