package modelgw

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/anthropics/anthropic-sdk-go"
	anthropicopt "github.com/anthropics/anthropic-sdk-go/option"
	"github.com/google/uuid"
	"github.com/openai/openai-go/v3"
	openaiopt "github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/param"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
	"github.com/volcengine/volcengine-go-sdk/service/arkruntime"
	arkmodel "github.com/volcengine/volcengine-go-sdk/service/arkruntime/model"
	"google.golang.org/genai"
)

// invokeLiveText executes synchronous text completions via the 4 official Go SDKs
// (google.golang.org/genai, anthropic-sdk-go, volcengine arkruntime, and openai-go/v3).
func (p *declarativeProvider) invokeLiveText(ctx context.Context, base, apiKey string, req UnifiedGenRequest) (*ProviderResult, bool, error) {
	httpc := newSDKHTTPClient(60 * time.Second)
	promptEst := max(1, utf8.RuneCountInString(strings.TrimSpace(req.Prompt)))
	maxOut := req.MaxTokens
	if maxOut <= 0 {
		maxOut = 2048
	}

	switch p.code {
	case "gemini_generate":
		rootBase, apiVer := splitGeminiBaseAndVer(base)
		client, err := genai.NewClient(ctx, &genai.ClientConfig{
			APIKey:     apiKey,
			Backend:    genai.BackendGeminiAPI,
			HTTPClient: httpc,
			HTTPOptions: genai.HTTPOptions{
				BaseURL:    rootBase,
				APIVersion: apiVer,
			},
		})
		if err != nil {
			return nil, false, err
		}
		cleanModel := strings.TrimPrefix(strings.TrimSpace(req.ModelKey), "models/")
		resp, err := client.Models.GenerateContent(ctx, cleanModel, []*genai.Content{
			{
				Role:  genai.RoleUser,
				Parts: []*genai.Part{genai.NewPartFromText(req.Prompt)},
			},
		}, &genai.GenerateContentConfig{
			MaxOutputTokens: int32(maxOut),
		})
		if err != nil {
			return nil, false, err
		}
		txt := strings.TrimSpace(resp.Text())
		if txt == "" {
			return nil, false, nil
		}
		pTok := promptEst
		cTok := max(1, utf8.RuneCountInString(txt))
		if resp.UsageMetadata != nil {
			if resp.UsageMetadata.PromptTokenCount > 0 {
				pTok = int(resp.UsageMetadata.PromptTokenCount)
			}
			if resp.UsageMetadata.CandidatesTokenCount > 0 {
				cTok = int(resp.UsageMetadata.CandidatesTokenCount)
			}
		}
		tID := resp.ResponseID
		if tID == "" {
			tID = "gemini_" + uuid.NewString()[:10]
		}
		return &ProviderResult{
			UpstreamTaskID:   tID,
			TextOutput:       txt,
			PromptTokens:     pTok,
			CompletionTokens: cTok,
			Raw:              map[string]any{"provider": p.code, "live": true},
		}, true, nil

	case "anthropic_messages":
		client := anthropic.NewClient(
			anthropicopt.WithoutEnvironmentDefaults(),
			anthropicopt.WithAPIKey(apiKey),
			anthropicopt.WithBaseURL(normalizeAnthropicBase(base)),
			anthropicopt.WithHTTPClient(httpc),
			anthropicopt.WithMaxRetries(0),
		)
		msg, err := client.Messages.New(ctx, anthropic.MessageNewParams{
			Model:     anthropic.Model(req.ModelKey),
			MaxTokens: int64(maxOut),
			Messages: []anthropic.MessageParam{
				anthropic.NewUserMessage(anthropic.NewTextBlock(req.Prompt)),
			},
		})
		if err != nil {
			return nil, false, err
		}
		var sb strings.Builder
		for _, block := range msg.Content {
			if tb, ok := block.AsAny().(anthropic.TextBlock); ok {
				sb.WriteString(tb.Text)
			}
		}
		txt := strings.TrimSpace(sb.String())
		if txt == "" {
			return nil, false, nil
		}
		return &ProviderResult{
			UpstreamTaskID:   msg.ID,
			TextOutput:       txt,
			PromptTokens:     max(1, int(msg.Usage.InputTokens)),
			CompletionTokens: max(1, int(msg.Usage.OutputTokens)),
			Raw:              map[string]any{"provider": p.code, "live": true},
		}, true, nil

	case "openai_responses":
		client := openai.NewClient(
			openaiopt.WithAPIKey(apiKey),
			openaiopt.WithBaseURL(strings.TrimRight(base, "/")+"/"),
			openaiopt.WithHTTPClient(httpc),
			openaiopt.WithMaxRetries(0),
		)
		resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
			Model:           shared.ResponsesModel(req.ModelKey),
			Input:           responses.ResponseNewParamsInputUnion{OfString: param.NewOpt(req.Prompt)},
			MaxOutputTokens: param.NewOpt(int64(maxOut)),
			Store:           param.NewOpt(false),
		})
		if err != nil {
			return nil, false, err
		}
		txt := strings.TrimSpace(resp.OutputText())
		if txt == "" {
			return nil, false, nil
		}
		pTok := int(resp.Usage.InputTokens)
		cTok := int(resp.Usage.OutputTokens)
		if pTok <= 0 {
			pTok = promptEst
		}
		if cTok <= 0 {
			cTok = max(1, utf8.RuneCountInString(txt))
		}
		return &ProviderResult{
			UpstreamTaskID:   resp.ID,
			TextOutput:       txt,
			PromptTokens:     pTok,
			CompletionTokens: cTok,
			Raw:              map[string]any{"provider": p.code, "live": true},
		}, true, nil

	default:
		// Native Volcengine Ark SDK for volces.com endpoints
		if strings.Contains(strings.ToLower(base), "volces.com") {
			arkClient := arkruntime.NewClientWithApiKey(
				apiKey,
				arkruntime.WithBaseUrl(strings.TrimRight(base, "/")),
				arkruntime.WithHTTPClient(httpc),
			)
			promptCopy := req.Prompt
			resp, err := arkClient.CreateChatCompletion(ctx, arkmodel.CreateChatCompletionRequest{
				Model: req.ModelKey,
				Messages: []*arkmodel.ChatCompletionMessage{
					{
						Role: arkmodel.ChatMessageRoleUser,
						Content: &arkmodel.ChatCompletionMessageContent{
							StringValue: &promptCopy,
						},
					},
				},
			})
			if err != nil {
				return nil, false, err
			}
			if len(resp.Choices) > 0 && resp.Choices[0].Message.Content != nil && resp.Choices[0].Message.Content.StringValue != nil {
				txt := strings.TrimSpace(*resp.Choices[0].Message.Content.StringValue)
				if txt != "" {
					pTok := max(promptEst, resp.Usage.PromptTokens)
					cTok := max(1, resp.Usage.CompletionTokens)
					return &ProviderResult{
						UpstreamTaskID:   resp.ID,
						TextOutput:       txt,
						PromptTokens:     pTok,
						CompletionTokens: cTok,
						Raw:              map[string]any{"provider": p.code, "live": true, "sdk": "volcengine-ark"},
					}, true, nil
				}
			}
			return nil, false, nil
		}

		// Official openai-go/v3 for OpenAI & OpenAI-compatible Chat Completions
		client := openai.NewClient(
			openaiopt.WithAPIKey(apiKey),
			openaiopt.WithBaseURL(strings.TrimRight(base, "/")+"/"),
			openaiopt.WithHTTPClient(httpc),
			openaiopt.WithMaxRetries(0),
		)
		resp, err := client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
			Model: shared.ChatModel(req.ModelKey),
			Messages: []openai.ChatCompletionMessageParamUnion{
				openai.UserMessage(req.Prompt),
			},
		})
		if err != nil {
			return nil, false, err
		}
		if len(resp.Choices) == 0 {
			return nil, false, nil
		}
		txt := strings.TrimSpace(resp.Choices[0].Message.Content)
		if txt == "" {
			return nil, false, nil
		}
		pTok := int(resp.Usage.PromptTokens)
		cTok := int(resp.Usage.CompletionTokens)
		if pTok <= 0 {
			pTok = promptEst
		}
		if cTok <= 0 {
			cTok = max(1, utf8.RuneCountInString(txt))
		}
		return &ProviderResult{
			UpstreamTaskID:   resp.ID,
			TextOutput:       txt,
			PromptTokens:     pTok,
			CompletionTokens: cTok,
			Raw:              map[string]any{"provider": p.code, "live": true, "sdk": "openai-go/v3"},
		}, true, nil
	}
}
