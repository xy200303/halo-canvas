package router

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type routerReadCloser struct {
	io.Reader
	io.Closer
}

type routerSDKJSONSniffTransport struct {
	base http.RoundTripper
}

func (t routerSDKJSONSniffTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt := t.base
	if rt == nil {
		rt = http.DefaultTransport
	}
	res, err := rt.RoundTrip(req)
	if err != nil || res == nil || res.Body == nil {
		return res, err
	}
	ct := strings.ToLower(strings.TrimSpace(res.Header.Get("Content-Type")))
	if ct == "" || strings.HasPrefix(ct, "text/plain") {
		br := bufio.NewReader(res.Body)
		if peek, pErr := br.Peek(32); pErr == nil || len(peek) > 0 {
			trimmed := bytes.TrimLeft(peek, " \t\r\n")
			if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
				res.Header.Set("Content-Type", "application/json")
			}
		}
		res.Body = routerReadCloser{Reader: br, Closer: res.Body}
	}
	return res, nil
}

func newRouterSDKHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: routerSDKJSONSniffTransport{base: http.DefaultTransport},
	}
}

type openAIToolCall struct {
	Index    int    `json:"index"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

type parsedOpenAIChatMessage struct {
	Role       string           `json:"role"`
	Content    any              `json:"content"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
}

type parsedOpenAIChatTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description,omitempty"`
		Parameters  map[string]any `json:"parameters,omitempty"`
	} `json:"function"`
}

type parsedOpenAIChatRequest struct {
	Stream              bool                      `json:"stream"`
	MaxTokens           int                       `json:"max_tokens"`
	MaxCompletionTokens int                       `json:"max_completion_tokens"`
	Temperature         *float64                  `json:"temperature,omitempty"`
	ReasoningEffort     string                    `json:"reasoning_effort,omitempty"`
	Messages            []parsedOpenAIChatMessage `json:"messages"`
	Tools               []parsedOpenAIChatTool    `json:"tools,omitempty"`
}

func (r parsedOpenAIChatRequest) effectiveMaxTokens(defaultVal int) int {
	if r.MaxCompletionTokens > 0 {
		return r.MaxCompletionTokens
	}
	if r.MaxTokens > 0 {
		return r.MaxTokens
	}
	return defaultVal
}

type openAIContentPart struct {
	Kind     string // "text" | "image_base64" | "image_url"
	Text     string
	MimeType string
	DataB64  string
	RawBytes []byte
	URL      string
}

func parseOpenAIMessageParts(content any) []openAIContentPart {
	switch v := content.(type) {
	case string:
		if v == "" {
			return nil
		}
		return []openAIContentPart{{Kind: "text", Text: v}}
	case []any:
		out := make([]openAIContentPart, 0, len(v))
		for _, rawPart := range v {
			pm, ok := rawPart.(map[string]any)
			if !ok {
				continue
			}
			pType, _ := pm["type"].(string)
			switch pType {
			case "text", "input_text":
				if txt, _ := pm["text"].(string); txt != "" {
					out = append(out, openAIContentPart{Kind: "text", Text: txt})
				}
			case "image_url", "input_image":
				var rawURL string
				switch imgField := pm["image_url"].(type) {
				case string:
					rawURL = imgField
				case map[string]any:
					rawURL, _ = imgField["url"].(string)
				}
				rawURL = strings.TrimSpace(rawURL)
				if strings.HasPrefix(rawURL, "data:") {
					if comma := strings.IndexByte(rawURL, ','); comma > 5 {
						mimeType := strings.Split(rawURL[5:comma], ";")[0]
						if mimeType == "" {
							mimeType = "image/png"
						}
						b64 := rawURL[comma+1:]
						decoded, _ := base64.StdEncoding.DecodeString(b64)
						out = append(out, openAIContentPart{
							Kind:     "image_base64",
							MimeType: mimeType,
							DataB64:  b64,
							RawBytes: decoded,
							URL:      rawURL,
						})
					}
				} else if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
					out = append(out, openAIContentPart{
						Kind: "image_url",
						URL:  rawURL,
					})
				}
			}
		}
		return out
	default:
		if v == nil {
			return nil
		}
		b, _ := json.Marshal(v)
		return []openAIContentPart{{Kind: "text", Text: string(b)}}
	}
}

func extractOpenAIMessageText(content any) string {
	parts := parseOpenAIMessageParts(content)
	if len(parts) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, p := range parts {
		if p.Kind == "text" {
			sb.WriteString(p.Text)
		}
	}
	return sb.String()
}

// openAISSEStreamWriter lazily commits HTTP 200 SSE headers on the first emitted chunk
// so upstream auth/rate-limit errors before streaming begins can still fail over cleanly.
type openAISSEStreamWriter struct {
	c        *gin.Context
	modelKey string
	chatID   string
	created  int64
	started  bool
	sentRole bool
}

func newOpenAISSEStreamWriter(c *gin.Context, modelKey string) *openAISSEStreamWriter {
	return &openAISSEStreamWriter{
		c:        c,
		modelKey: modelKey,
		chatID:   "chatcmpl-" + uuid.NewString()[:12],
		created:  time.Now().Unix(),
	}
}

func (w *openAISSEStreamWriter) ensureStarted(chatID string) {
	if chatID != "" && strings.HasPrefix(w.chatID, "chatcmpl-") {
		w.chatID = chatID
	}
	if w.started {
		return
	}
	w.c.Header("Content-Type", "text/event-stream")
	w.c.Header("Cache-Control", "no-store")
	w.c.Header("X-Accel-Buffering", "no")
	w.c.Status(http.StatusOK)
	w.started = true
}

func (w *openAISSEStreamWriter) writeDelta(delta map[string]any) {
	w.ensureStarted("")
	if !w.sentRole {
		delta["role"] = "assistant"
		w.sentRole = true
	}
	chunk, _ := json.Marshal(map[string]any{
		"id":      w.chatID,
		"object":  "chat.completion.chunk",
		"created": w.created,
		"model":   w.modelKey,
		"choices": []map[string]any{
			{"index": 0, "delta": delta, "finish_reason": nil},
		},
	})
	_, _ = w.c.Writer.Write([]byte("data: " + string(chunk) + "\n\n"))
	w.c.Writer.Flush()
}

func (w *openAISSEStreamWriter) WriteContentDelta(text string) {
	if text == "" {
		return
	}
	w.writeDelta(map[string]any{"content": text})
}

func (w *openAISSEStreamWriter) WriteReasoningDelta(reasoning string) {
	if reasoning == "" {
		return
	}
	w.writeDelta(map[string]any{"reasoning_content": reasoning})
}

func (w *openAISSEStreamWriter) WriteToolCallDelta(index int, callID, fnName, argsDelta string) {
	tc := map[string]any{
		"index": index,
	}
	if callID != "" {
		tc["id"] = callID
		tc["type"] = "function"
	}
	fn := map[string]any{}
	if fnName != "" {
		fn["name"] = fnName
	}
	if argsDelta != "" || callID != "" {
		fn["arguments"] = argsDelta
	}
	tc["function"] = fn
	w.writeDelta(map[string]any{
		"tool_calls": []map[string]any{tc},
	})
}

func (w *openAISSEStreamWriter) Finish(finishReason string, pTok, cTok int) {
	w.ensureStarted("")
	if finishReason == "" {
		finishReason = "stop"
	}
	if !w.sentRole {
		w.writeDelta(map[string]any{"content": ""})
	}
	finalChunk, _ := json.Marshal(map[string]any{
		"id":      w.chatID,
		"object":  "chat.completion.chunk",
		"created": w.created,
		"model":   w.modelKey,
		"choices": []map[string]any{
			{"index": 0, "delta": map[string]any{}, "finish_reason": finishReason},
		},
		"usage": map[string]int{
			"prompt_tokens":     pTok,
			"completion_tokens": cTok,
			"total_tokens":      pTok + cTok,
		},
	})
	_, _ = w.c.Writer.Write([]byte("data: " + string(finalChunk) + "\n\n"))
	_, _ = w.c.Writer.Write([]byte("data: [DONE]\n\n"))
	w.c.Writer.Flush()
}

func emitOpenAIChatResponse(
	c *gin.Context,
	wantStream bool,
	modelKey string,
	chatID string,
	outText string,
	reasoningText string,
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
	if wantStream {
		sse := newOpenAISSEStreamWriter(c, modelKey)
		sse.ensureStarted(chatID)
		if reasoningText != "" {
			sse.WriteReasoningDelta(reasoningText)
		}
		if outText != "" {
			sse.WriteContentDelta(outText)
		}
		for i, tc := range toolCalls {
			idx := tc.Index
			if idx == 0 && i > 0 {
				idx = i
			}
			sse.WriteToolCallDelta(idx, tc.ID, tc.Function.Name, tc.Function.Arguments)
		}
		sse.Finish(finishReason, pTok, cTok)
		return
	}

	msgObj := map[string]any{
		"role":    "assistant",
		"content": outText,
	}
	if reasoningText != "" {
		msgObj["reasoning_content"] = reasoningText
	}
	if len(toolCalls) > 0 {
		if outText == "" {
			msgObj["content"] = nil
		}
		for i := range toolCalls {
			if toolCalls[i].Type == "" {
				toolCalls[i].Type = "function"
			}
		}
		msgObj["tool_calls"] = toolCalls
	}
	c.JSON(http.StatusOK, map[string]any{
		"id":      chatID,
		"object":  "chat.completion",
		"created": time.Now().Unix(),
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

// streamAndCaptureHTTPResponse relays native OpenAI-compatible HTTP/SSE responses with zero field loss
// and extracts exact token usage + output text for decimal CNY wallet settlement.
func streamAndCaptureHTTPResponse(c *gin.Context, resp *http.Response, promptTokEst int) (outText string, pTok int, cTok int) {
	ct := resp.Header.Get("Content-Type")
	c.Status(resp.StatusCode)
	if ct != "" {
		c.Header("Content-Type", ct)
	}
	isSSE := strings.Contains(strings.ToLower(ct), "text/event-stream")
	if isSSE {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Accel-Buffering", "no")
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
				outText = parsed.Choices[0].Message.Content
			}
			if parsed.Usage.PromptTokens > 0 || parsed.Usage.CompletionTokens > 0 {
				return outText, max(1, parsed.Usage.PromptTokens), max(1, parsed.Usage.CompletionTokens)
			}
		}
		cTok = max(16, utf8.RuneCount(captured.Bytes())/4)
		return outText, pTok, cTok
	}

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
					Content          string           `json:"content"`
					ReasoningContent string           `json:"reasoning_content"`
					ToolCalls        []openAIToolCall `json:"tool_calls"`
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
	return outText, pTok, max(1, cTok)
}
