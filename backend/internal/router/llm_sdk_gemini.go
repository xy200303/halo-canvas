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
	"google.golang.org/genai"
)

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

func splitGeminiBaseAndVersion(raw string) (string, string) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	lower := strings.ToLower(trimmed)
	switch {
	case strings.HasSuffix(lower, "/v1beta"):
		return trimmed[:len(trimmed)-len("/v1beta")], "v1beta"
	case strings.HasSuffix(lower, "/v1"):
		return trimmed[:len(trimmed)-len("/v1")], "v1"
	default:
		return trimmed, "v1beta"
	}
}

func buildGeminiSDKInputs(rawOpenAI []byte) ([]*genai.Content, *genai.GenerateContentConfig, bool, error) {
	var src parsedOpenAIChatRequest
	if err := json.Unmarshal(rawOpenAI, &src); err != nil {
		return nil, nil, false, err
	}

	var systemParts []string
	contents := make([]*genai.Content, 0, len(src.Messages))
	toolNameByCallID := make(map[string]string)

	for _, msg := range src.Messages {
		switch msg.Role {
		case "system", "developer":
			if txt := strings.TrimSpace(extractOpenAIMessageText(msg.Content)); txt != "" {
				systemParts = append(systemParts, txt)
			}

		case "user":
			parts := parseOpenAIMessageParts(msg.Content)
			gParts := make([]*genai.Part, 0, max(1, len(parts)))
			for _, pt := range parts {
				switch pt.Kind {
				case "text":
					if pt.Text != "" {
						gParts = append(gParts, genai.NewPartFromText(pt.Text))
					}
				case "image_base64":
					if len(pt.RawBytes) > 0 {
						gParts = append(gParts, genai.NewPartFromBytes(pt.RawBytes, pt.MimeType))
					}
				case "image_url":
					if pt.URL != "" {
						gParts = append(gParts, genai.NewPartFromURI(pt.URL, "image/png"))
					}
				}
			}
			if len(gParts) == 0 {
				gParts = append(gParts, genai.NewPartFromText(" "))
			}
			contents = append(contents, &genai.Content{
				Role:  genai.RoleUser,
				Parts: gParts,
			})

		case "assistant":
			gParts := make([]*genai.Part, 0, 1+len(msg.ToolCalls))
			if txt := extractOpenAIMessageText(msg.Content); strings.TrimSpace(txt) != "" {
				gParts = append(gParts, genai.NewPartFromText(txt))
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
				gParts = append(gParts, genai.NewPartFromFunctionCall(tc.Function.Name, argsObj))
			}
			if len(gParts) > 0 {
				contents = append(contents, &genai.Content{
					Role:  genai.RoleModel,
					Parts: gParts,
				})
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
			frPart := genai.NewPartFromFunctionResponse(fnName, respObj)
			if n := len(contents); n > 0 && contents[n-1].Role == genai.RoleUser &&
				len(contents[n-1].Parts) > 0 && contents[n-1].Parts[0].FunctionResponse != nil {
				contents[n-1].Parts = append(contents[n-1].Parts, frPart)
				continue
			}
			contents = append(contents, &genai.Content{
				Role:  genai.RoleUser,
				Parts: []*genai.Part{frPart},
			})
		}
	}

	if len(contents) == 0 {
		contents = append(contents, &genai.Content{
			Role:  genai.RoleUser,
			Parts: []*genai.Part{genai.NewPartFromText(" ")},
		})
	}

	cfg := &genai.GenerateContentConfig{}
	if len(systemParts) > 0 {
		cfg.SystemInstruction = &genai.Content{
			Parts: []*genai.Part{genai.NewPartFromText(strings.Join(systemParts, "\n\n"))},
		}
	}
	if maxOut := src.effectiveMaxTokens(0); maxOut > 0 {
		cfg.MaxOutputTokens = int32(maxOut)
	}
	if src.Temperature != nil {
		temp32 := float32(*src.Temperature)
		cfg.Temperature = &temp32
	}
	if len(src.Tools) > 0 {
		decls := make([]*genai.FunctionDeclaration, 0, len(src.Tools))
		for _, t := range src.Tools {
			if strings.TrimSpace(t.Function.Name) == "" {
				continue
			}
			fd := &genai.FunctionDeclaration{
				Name:        t.Function.Name,
				Description: t.Function.Description,
			}
			if len(t.Function.Parameters) > 0 {
				fd.ParametersJsonSchema = sanitizeGeminiSchema(t.Function.Parameters)
			}
			decls = append(decls, fd)
		}
		if len(decls) > 0 {
			cfg.Tools = []*genai.Tool{{FunctionDeclarations: decls}}
		}
	}

	return contents, cfg, src.Stream, nil
}

func extractGeminiStatusCode(err error) int {
	var apiErr genai.APIError
	if errors.As(err, &apiErr) && apiErr.Code > 0 {
		return apiErr.Code
	}
	var apiErrPtr *genai.APIError
	if errors.As(err, &apiErrPtr) && apiErrPtr != nil && apiErrPtr.Code > 0 {
		return apiErrPtr.Code
	}
	return http.StatusBadGateway
}

// invokeGeminiAsOpenAI uses official google.golang.org/genai to run real-time streaming or non-streaming
// Gemini GenerateContent calls and converts output/thoughts/tool_calls into OpenAI Chat Completions format.
func invokeGeminiAsOpenAI(
	ctx context.Context,
	c *gin.Context,
	rt modelgw.ChatRouteCandidate,
	modelKey string,
	rawOpenAI []byte,
	promptTokEst int,
) (ok bool, statusCode int, outText string, pTok int, cTok int, err error) {
	contents, genCfg, wantStream, err := buildGeminiSDKInputs(rawOpenAI)
	if err != nil {
		return false, http.StatusBadRequest, "", 0, 0, err
	}

	rootBase, apiVer := splitGeminiBaseAndVersion(rt.BaseURL)
	client, cErr := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:     rt.APIKey,
		Backend:    genai.BackendGeminiAPI,
		HTTPClient: newRouterSDKHTTPClient(180 * time.Second),
		HTTPOptions: genai.HTTPOptions{
			BaseURL:    rootBase,
			APIVersion: apiVer,
		},
	})
	if cErr != nil {
		return false, http.StatusBadGateway, "", 0, 0, cErr
	}

	cleanModel := strings.TrimPrefix(strings.TrimSpace(rt.UpstreamModelID), "models/")

	if wantStream {
		sse := newOpenAISSEStreamWriter(c, modelKey)
		var textSB strings.Builder
		nextToolIdx := 0
		finishReason := "stop"

		for resp, sErr := range client.Models.GenerateContentStream(ctx, cleanModel, contents, genCfg) {
			if sErr != nil {
				if !sse.started {
					return false, extractGeminiStatusCode(sErr), "", 0, 0, sErr
				}
				break
			}
			if resp == nil {
				continue
			}
			sse.ensureStarted(resp.ResponseID)
			if resp.UsageMetadata != nil {
				if resp.UsageMetadata.PromptTokenCount > 0 {
					pTok = int(resp.UsageMetadata.PromptTokenCount)
				}
				if resp.UsageMetadata.CandidatesTokenCount > 0 {
					cTok = int(resp.UsageMetadata.CandidatesTokenCount)
				}
			}
			for _, cand := range resp.Candidates {
				if cand == nil {
					continue
				}
				if cand.FinishReason == genai.FinishReasonMaxTokens {
					finishReason = "length"
				}
				if cand.Content == nil {
					continue
				}
				for _, part := range cand.Content.Parts {
					if part == nil {
						continue
					}
					if part.Text != "" {
						if part.Thought {
							sse.WriteReasoningDelta(part.Text)
						} else {
							textSB.WriteString(part.Text)
							sse.WriteContentDelta(part.Text)
						}
					}
					if part.FunctionCall != nil && part.FunctionCall.Name != "" {
						argsBytes, _ := json.Marshal(part.FunctionCall.Args)
						callID := part.FunctionCall.ID
						if callID == "" {
							callID = "call_" + uuid.NewString()[:12]
						}
						sse.WriteToolCallDelta(nextToolIdx, callID, part.FunctionCall.Name, string(argsBytes))
						nextToolIdx++
						finishReason = "tool_calls"
					}
				}
			}
		}

		outText = textSB.String()
		if pTok <= 0 {
			pTok = promptTokEst
		}
		if cTok <= 0 {
			cTok = max(1, utf8.RuneCountInString(outText)+nextToolIdx*24)
		}
		sse.Finish(finishReason, pTok, cTok)
		return true, http.StatusOK, outText, pTok, cTok, nil
	}

	resp, gErr := client.Models.GenerateContent(ctx, cleanModel, contents, genCfg)
	if gErr != nil {
		return false, extractGeminiStatusCode(gErr), "", 0, 0, gErr
	}
	if resp == nil || len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil {
		return false, http.StatusBadGateway, "", 0, 0, errors.New("gemini returned empty candidates")
	}

	var textSB strings.Builder
	var reasoningSB strings.Builder
	toolCalls := make([]openAIToolCall, 0, 2)
	for _, part := range resp.Candidates[0].Content.Parts {
		if part == nil {
			continue
		}
		if part.Text != "" {
			if part.Thought {
				reasoningSB.WriteString(part.Text)
			} else {
				textSB.WriteString(part.Text)
			}
		}
		if part.FunctionCall != nil && part.FunctionCall.Name != "" {
			argsBytes, _ := json.Marshal(part.FunctionCall.Args)
			callID := part.FunctionCall.ID
			if callID == "" {
				callID = "call_" + uuid.NewString()[:12]
			}
			tc := openAIToolCall{
				Index: len(toolCalls),
				ID:    callID,
				Type:  "function",
			}
			tc.Function.Name = part.FunctionCall.Name
			tc.Function.Arguments = string(argsBytes)
			toolCalls = append(toolCalls, tc)
		}
	}

	outText = textSB.String()
	if resp.UsageMetadata != nil {
		pTok = int(resp.UsageMetadata.PromptTokenCount)
		cTok = int(resp.UsageMetadata.CandidatesTokenCount)
	}
	if pTok <= 0 {
		pTok = promptTokEst
	}
	if cTok <= 0 {
		cTok = max(1, utf8.RuneCountInString(outText)+len(toolCalls)*24)
	}
	finishReason := "stop"
	if len(toolCalls) > 0 {
		finishReason = "tool_calls"
	} else if resp.Candidates[0].FinishReason == genai.FinishReasonMaxTokens {
		finishReason = "length"
	}

	emitOpenAIChatResponse(c, false, modelKey, resp.ResponseID, outText, reasoningSB.String(), toolCalls, finishReason, pTok, cTok)
	return true, http.StatusOK, outText, pTok, cTok, nil
}
