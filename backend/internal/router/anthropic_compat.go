package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/anthropics/anthropic-sdk-go"
	anthropicopt "github.com/anthropics/anthropic-sdk-go/option"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
)

// normalizeAnthropicSDKBase strips a trailing "/v1" because anthropic-sdk-go appends "/v1/messages" itself.
func normalizeAnthropicSDKBase(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if strings.HasSuffix(strings.ToLower(trimmed), "/v1") {
		trimmed = trimmed[:len(trimmed)-3]
	}
	return trimmed
}

func buildAnthropicSDKParams(rawOpenAI []byte, upstreamModel string) (anthropic.MessageNewParams, bool, error) {
	var src parsedOpenAIChatRequest
	if err := json.Unmarshal(rawOpenAI, &src); err != nil {
		return anthropic.MessageNewParams{}, false, err
	}

	var systemBlocks []anthropic.TextBlockParam
	messages := make([]anthropic.MessageParam, 0, len(src.Messages))

	for _, msg := range src.Messages {
		switch msg.Role {
		case "system", "developer":
			if txt := strings.TrimSpace(extractOpenAIMessageText(msg.Content)); txt != "" {
				systemBlocks = append(systemBlocks, anthropic.TextBlockParam{Text: txt})
			}

		case "user":
			parts := parseOpenAIMessageParts(msg.Content)
			blocks := make([]anthropic.ContentBlockParamUnion, 0, max(1, len(parts)))
			for _, pt := range parts {
				switch pt.Kind {
				case "text":
					if pt.Text != "" {
						blocks = append(blocks, anthropic.NewTextBlock(pt.Text))
					}
				case "image_base64":
					if pt.DataB64 != "" {
						blocks = append(blocks, anthropic.NewImageBlockBase64(pt.MimeType, pt.DataB64))
					}
				case "image_url":
					if pt.URL != "" {
						blocks = append(blocks, anthropic.NewImageBlock(anthropic.URLImageSourceParam{URL: pt.URL}))
					}
				}
			}
			if len(blocks) == 0 {
				blocks = append(blocks, anthropic.NewTextBlock(" "))
			}
			messages = append(messages, anthropic.NewUserMessage(blocks...))

		case "assistant":
			blocks := make([]anthropic.ContentBlockParamUnion, 0, 1+len(msg.ToolCalls))
			if txt := extractOpenAIMessageText(msg.Content); strings.TrimSpace(txt) != "" {
				blocks = append(blocks, anthropic.NewTextBlock(txt))
			}
			for _, tc := range msg.ToolCalls {
				var inputObj any = map[string]any{}
				if strings.TrimSpace(tc.Function.Arguments) != "" {
					var parsedMap map[string]any
					if json.Unmarshal([]byte(tc.Function.Arguments), &parsedMap) == nil && parsedMap != nil {
						inputObj = parsedMap
					}
				}
				tcID := tc.ID
				if tcID == "" {
					tcID = "toolu_" + uuid.NewString()[:12]
				}
				blocks = append(blocks, anthropic.NewToolUseBlock(tcID, inputObj, tc.Function.Name))
			}
			if len(blocks) > 0 {
				messages = append(messages, anthropic.NewAssistantMessage(blocks...))
			}

		case "tool":
			resBlock := anthropic.NewToolResultBlock(msg.ToolCallID, extractOpenAIMessageText(msg.Content), false)
			// Merge consecutive tool_result messages into one user turn per Anthropic Messages API spec
			if n := len(messages); n > 0 && messages[n-1].Role == anthropic.MessageParamRoleUser &&
				len(messages[n-1].Content) > 0 && messages[n-1].Content[0].OfToolResult != nil {
				messages[n-1].Content = append(messages[n-1].Content, resBlock)
				continue
			}
			messages = append(messages, anthropic.NewUserMessage(resBlock))
		}
	}

	if len(messages) == 0 {
		messages = append(messages, anthropic.NewUserMessage(anthropic.NewTextBlock(" ")))
	}

	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(upstreamModel),
		MaxTokens: int64(src.effectiveMaxTokens(4096)),
		Messages:  messages,
	}
	if len(systemBlocks) > 0 {
		params.System = systemBlocks
	}
	if src.Temperature != nil {
		params.Temperature = anthropic.Float(*src.Temperature)
	}
	if len(src.Tools) > 0 {
		tools := make([]anthropic.ToolUnionParam, 0, len(src.Tools))
		for _, t := range src.Tools {
			if strings.TrimSpace(t.Function.Name) == "" {
				continue
			}
			schema := anthropic.ToolInputSchemaParam{}
			if t.Function.Parameters != nil {
				if props, hasProps := t.Function.Parameters["properties"]; hasProps {
					schema.Properties = props
				}
				if reqRaw, hasReq := t.Function.Parameters["required"]; hasReq {
					switch rv := reqRaw.(type) {
					case []string:
						schema.Required = rv
					case []any:
						reqs := make([]string, 0, len(rv))
						for _, el := range rv {
							if s, ok := el.(string); ok && s != "" {
								reqs = append(reqs, s)
							}
						}
						schema.Required = reqs
					}
				}
				extra := make(map[string]any)
				for k, v := range t.Function.Parameters {
					if k != "type" && k != "properties" && k != "required" {
						extra[k] = v
					}
				}
				if len(extra) > 0 {
					schema.ExtraFields = extra
				}
			}
			tp := anthropic.ToolParam{
				Name:        t.Function.Name,
				InputSchema: schema,
			}
			if t.Function.Description != "" {
				tp.Description = anthropic.String(t.Function.Description)
			}
			tools = append(tools, anthropic.ToolUnionParam{OfTool: &tp})
		}
		if len(tools) > 0 {
			params.Tools = tools
		}
	}

	return params, src.Stream, nil
}

func extractAnthropicStatusCode(err error) int {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) && apiErr.StatusCode > 0 {
		return apiErr.StatusCode
	}
	return http.StatusBadGateway
}

// invokeAnthropicAsOpenAI uses official anthropic-sdk-go to run streaming or non-streaming Claude Messages
// and emits real-time OpenAI Chat Completions SSE chunks or JSON.
func invokeAnthropicAsOpenAI(
	ctx context.Context,
	c *gin.Context,
	rt modelgw.ChatRouteCandidate,
	modelKey string,
	rawOpenAI []byte,
	promptTokEst int,
) (ok bool, statusCode int, outText string, pTok int, cTok int, err error) {
	params, wantStream, err := buildAnthropicSDKParams(rawOpenAI, rt.UpstreamModelID)
	if err != nil {
		return false, http.StatusBadRequest, "", 0, 0, err
	}

	client := anthropic.NewClient(
		anthropicopt.WithoutEnvironmentDefaults(),
		anthropicopt.WithAPIKey(rt.APIKey),
		anthropicopt.WithBaseURL(normalizeAnthropicSDKBase(rt.BaseURL)),
		anthropicopt.WithHTTPClient(newRouterSDKHTTPClient(180 * time.Second)),
		anthropicopt.WithMaxRetries(0),
	)

	if wantStream {
		stream := client.Messages.NewStreaming(ctx, params)
		defer stream.Close()

		sse := newOpenAISSEStreamWriter(c, modelKey)
		var accumulated anthropic.Message
		var textSB strings.Builder
		toolIndexByBlock := make(map[int64]int)
		nextToolIdx := 0

		for stream.Next() {
			event := stream.Current()
			_ = accumulated.Accumulate(event)

			switch evt := event.AsAny().(type) {
			case anthropic.MessageStartEvent:
				sse.ensureStarted(evt.Message.ID)
			case anthropic.ContentBlockStartEvent:
				if evt.ContentBlock.Type == "tool_use" {
					tIdx := nextToolIdx
					nextToolIdx++
					toolIndexByBlock[evt.Index] = tIdx
					callID := evt.ContentBlock.ID
					if callID == "" {
						callID = "toolu_" + uuid.NewString()[:12]
					}
					sse.WriteToolCallDelta(tIdx, callID, evt.ContentBlock.Name, "")
				}
			case anthropic.ContentBlockDeltaEvent:
				switch delta := evt.Delta.AsAny().(type) {
				case anthropic.TextDelta:
					if delta.Text != "" {
						textSB.WriteString(delta.Text)
						sse.WriteContentDelta(delta.Text)
					}
				case anthropic.ThinkingDelta:
					if delta.Thinking != "" {
						sse.WriteReasoningDelta(delta.Thinking)
					}
				case anthropic.InputJSONDelta:
					if tIdx, exists := toolIndexByBlock[evt.Index]; exists && delta.PartialJSON != "" {
						sse.WriteToolCallDelta(tIdx, "", "", delta.PartialJSON)
					}
				}
			}
		}

		if sErr := stream.Err(); sErr != nil {
			if !sse.started {
				return false, extractAnthropicStatusCode(sErr), "", 0, 0, sErr
			}
		}

		outText = textSB.String()
		pTok = int(accumulated.Usage.InputTokens)
		cTok = int(accumulated.Usage.OutputTokens)
		if pTok <= 0 {
			pTok = promptTokEst
		}
		if cTok <= 0 {
			cTok = max(1, utf8.RuneCountInString(outText)+nextToolIdx*24)
		}
		finishReason := "stop"
		if nextToolIdx > 0 || accumulated.StopReason == anthropic.StopReasonToolUse {
			finishReason = "tool_calls"
		} else if accumulated.StopReason == anthropic.StopReasonMaxTokens {
			finishReason = "length"
		}
		sse.Finish(finishReason, pTok, cTok)
		return true, http.StatusOK, outText, pTok, cTok, nil
	}

	msg, mErr := client.Messages.New(ctx, params)
	if mErr != nil {
		return false, extractAnthropicStatusCode(mErr), "", 0, 0, mErr
	}

	var textSB strings.Builder
	var reasoningSB strings.Builder
	toolCalls := make([]openAIToolCall, 0, 2)
	for _, block := range msg.Content {
		switch b := block.AsAny().(type) {
		case anthropic.TextBlock:
			textSB.WriteString(b.Text)
		case anthropic.ThinkingBlock:
			reasoningSB.WriteString(b.Thinking)
		case anthropic.ToolUseBlock:
			tc := openAIToolCall{
				Index: len(toolCalls),
				ID:    b.ID,
				Type:  "function",
			}
			tc.Function.Name = b.Name
			if len(b.Input) > 0 {
				tc.Function.Arguments = string(b.Input)
			} else {
				tc.Function.Arguments = "{}"
			}
			toolCalls = append(toolCalls, tc)
		}
	}

	outText = textSB.String()
	pTok = int(msg.Usage.InputTokens)
	cTok = int(msg.Usage.OutputTokens)
	if pTok <= 0 {
		pTok = promptTokEst
	}
	if cTok <= 0 {
		cTok = max(1, utf8.RuneCountInString(outText)+len(toolCalls)*24)
	}
	finishReason := "stop"
	if len(toolCalls) > 0 || msg.StopReason == anthropic.StopReasonToolUse {
		finishReason = "tool_calls"
	} else if msg.StopReason == anthropic.StopReasonMaxTokens {
		finishReason = "length"
	}

	emitOpenAIChatResponse(c, false, modelKey, msg.ID, outText, reasoningSB.String(), toolCalls, finishReason, pTok, cTok)
	return true, http.StatusOK, outText, pTok, cTok, nil
}
