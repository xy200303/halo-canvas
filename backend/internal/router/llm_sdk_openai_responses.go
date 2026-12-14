package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	"github.com/openai/openai-go/v3"
	openaiopt "github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/param"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
)

func buildOpenAIResponsesSDKParams(rawOpenAI []byte, upstreamModel string) (responses.ResponseNewParams, bool, error) {
	var src parsedOpenAIChatRequest
	if err := json.Unmarshal(rawOpenAI, &src); err != nil {
		return responses.ResponseNewParams{}, false, err
	}

	var instructions []string
	items := make(responses.ResponseInputParam, 0, len(src.Messages))

	for _, msg := range src.Messages {
		switch msg.Role {
		case "system", "developer":
			if txt := strings.TrimSpace(extractOpenAIMessageText(msg.Content)); txt != "" {
				instructions = append(instructions, txt)
			}

		case "user":
			parts := parseOpenAIMessageParts(msg.Content)
			contentList := make(responses.ResponseInputMessageContentListParam, 0, max(1, len(parts)))
			for _, pt := range parts {
				switch pt.Kind {
				case "text":
					if pt.Text != "" {
						contentList = append(contentList, responses.ResponseInputContentParamOfInputText(pt.Text))
					}
				case "image_base64", "image_url":
					if pt.URL != "" {
						imgParam := responses.ResponseInputImageParam{
							Detail:   responses.ResponseInputImageDetailAuto,
							ImageURL: param.NewOpt(pt.URL),
						}
						contentList = append(contentList, responses.ResponseInputContentUnionParam{OfInputImage: &imgParam})
					}
				}
			}
			if len(contentList) == 0 {
				contentList = append(contentList, responses.ResponseInputContentParamOfInputText(" "))
			}
			items = append(items, responses.ResponseInputItemParamOfMessage(contentList, responses.EasyInputMessageRoleUser))

		case "assistant":
			if txt := strings.TrimSpace(extractOpenAIMessageText(msg.Content)); txt != "" {
				items = append(items, responses.ResponseInputItemParamOfMessage(txt, responses.EasyInputMessageRoleAssistant))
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
				items = append(items, responses.ResponseInputItemParamOfFunctionCall(args, callID, tc.Function.Name))
			}

		case "tool":
			if msg.ToolCallID != "" {
				outItem := responses.ResponseInputItemParamOfFunctionCallOutput(extractOpenAIMessageText(msg.Content))
				if outItem.OfFunctionCallOutput != nil {
					outItem.OfFunctionCallOutput.CallID = param.NewOpt(msg.ToolCallID)
				}
				items = append(items, outItem)
			}
		}
	}

	if len(items) == 0 {
		items = append(items, responses.ResponseInputItemParamOfMessage(" ", responses.EasyInputMessageRoleUser))
	}

	params := responses.ResponseNewParams{
		Model: shared.ResponsesModel(upstreamModel),
		Input: responses.ResponseNewParamsInputUnion{OfInputItemList: items},
		Store: param.NewOpt(false),
	}
	if len(instructions) > 0 {
		params.Instructions = param.NewOpt(strings.Join(instructions, "\n\n"))
	}
	if maxOut := src.effectiveMaxTokens(0); maxOut > 0 {
		params.MaxOutputTokens = param.NewOpt(int64(maxOut))
	}
	if src.Temperature != nil {
		params.Temperature = param.NewOpt(*src.Temperature)
	}
	if len(src.Tools) > 0 {
		tools := make([]responses.ToolUnionParam, 0, len(src.Tools))
		for _, t := range src.Tools {
			if strings.TrimSpace(t.Function.Name) == "" {
				continue
			}
			schema := t.Function.Parameters
			if schema == nil {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			tp := responses.ToolParamOfFunction(t.Function.Name, schema, false)
			if tp.OfFunction != nil && t.Function.Description != "" {
				tp.OfFunction.Description = param.NewOpt(t.Function.Description)
			}
			tools = append(tools, tp)
		}
		if len(tools) > 0 {
			params.Tools = tools
		}
	}

	return params, src.Stream, nil
}

func extractOpenAIStatusCode(err error) int {
	var apiErr *openai.Error
	if errors.As(err, &apiErr) && apiErr.StatusCode > 0 {
		return apiErr.StatusCode
	}
	return http.StatusBadGateway
}

// invokeOpenAIResponsesAsOpenAI uses official openai-go/v3 to execute /responses (streaming or non-streaming)
// and translates events into standard OpenAI Chat Completions SSE chunks or JSON.
func invokeOpenAIResponsesAsOpenAI(
	ctx context.Context,
	c *gin.Context,
	rt modelgw.ChatRouteCandidate,
	modelKey string,
	rawOpenAI []byte,
	promptTokEst int,
) (ok bool, statusCode int, outText string, pTok int, cTok int, err error) {
	params, wantStream, err := buildOpenAIResponsesSDKParams(rawOpenAI, rt.UpstreamModelID)
	if err != nil {
		return false, http.StatusBadRequest, "", 0, 0, err
	}

	baseURL := strings.TrimRight(strings.TrimSpace(rt.BaseURL), "/") + "/"
	client := openai.NewClient(
		openaiopt.WithAPIKey(rt.APIKey),
		openaiopt.WithBaseURL(baseURL),
		openaiopt.WithHTTPClient(newRouterSDKHTTPClient(180 * time.Second)),
		openaiopt.WithMaxRetries(0),
	)

	if wantStream {
		stream := client.Responses.NewStreaming(ctx, params)
		defer stream.Close()

		sse := newOpenAISSEStreamWriter(c, modelKey)
		var textSB strings.Builder
		toolIndexByOutputIdx := make(map[int64]int)
		nextToolIdx := 0

		for stream.Next() {
			event := stream.Current()
			switch event.Type {
			case "response.created":
				if event.Response.ID != "" {
					sse.ensureStarted(event.Response.ID)
				}
			case "response.output_text.delta":
				if event.Delta != "" {
					textSB.WriteString(event.Delta)
					sse.WriteContentDelta(event.Delta)
				}
			case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
				if event.Delta != "" {
					sse.WriteReasoningDelta(event.Delta)
				}
			case "response.output_item.added":
				if event.Item.Type == "function_call" {
					tIdx := nextToolIdx
					nextToolIdx++
					toolIndexByOutputIdx[event.OutputIndex] = tIdx
					callID := event.Item.CallID
					if callID == "" {
						callID = event.Item.ID
					}
					if callID == "" {
						callID = "call_" + uuid.NewString()[:12]
					}
					sse.WriteToolCallDelta(tIdx, callID, event.Item.Name, "")
				}
			case "response.function_call_arguments.delta":
				if event.Delta != "" {
					tIdx, exists := toolIndexByOutputIdx[event.OutputIndex]
					if !exists {
						tIdx = nextToolIdx
						nextToolIdx++
						toolIndexByOutputIdx[event.OutputIndex] = tIdx
					}
					sse.WriteToolCallDelta(tIdx, "", "", event.Delta)
				}
			case "response.completed":
				pTok = int(event.Response.Usage.InputTokens)
				cTok = int(event.Response.Usage.OutputTokens)
				if textSB.Len() == 0 && event.Response.OutputText() != "" {
					txt := event.Response.OutputText()
					textSB.WriteString(txt)
					sse.WriteContentDelta(txt)
				}
			}
		}

		if sErr := stream.Err(); sErr != nil {
			if !sse.started {
				return false, extractOpenAIStatusCode(sErr), "", 0, 0, sErr
			}
		}

		outText = textSB.String()
		if pTok <= 0 {
			pTok = promptTokEst
		}
		if cTok <= 0 {
			cTok = max(1, utf8.RuneCountInString(outText)+nextToolIdx*24)
		}
		finishReason := "stop"
		if nextToolIdx > 0 {
			finishReason = "tool_calls"
		}
		sse.Finish(finishReason, pTok, cTok)
		return true, http.StatusOK, outText, pTok, cTok, nil
	}

	resp, rErr := client.Responses.New(ctx, params)
	if rErr != nil {
		return false, extractOpenAIStatusCode(rErr), "", 0, 0, rErr
	}

	var textSB strings.Builder
	toolCalls := make([]openAIToolCall, 0, 2)
	for _, item := range resp.Output {
		switch item.Type {
		case "message":
			for _, cPart := range item.Content {
				if cPart.Text != "" {
					textSB.WriteString(cPart.Text)
				}
			}
		case "function_call":
			fn := item.AsFunctionCall()
			callID := fn.CallID
			if callID == "" {
				callID = fn.ID
			}
			if callID == "" {
				callID = "call_" + uuid.NewString()[:12]
			}
			tc := openAIToolCall{
				Index: len(toolCalls),
				ID:    callID,
				Type:  "function",
			}
			tc.Function.Name = fn.Name
			tc.Function.Arguments = fn.Arguments
			toolCalls = append(toolCalls, tc)
		}
	}
	outText = textSB.String()
	if outText == "" {
		outText = resp.OutputText()
	}
	pTok = int(resp.Usage.InputTokens)
	cTok = int(resp.Usage.OutputTokens)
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
	emitOpenAIChatResponse(c, false, modelKey, resp.ID, outText, "", toolCalls, finishReason, pTok, cTok)
	return true, http.StatusOK, outText, pTok, cTok, nil
}
