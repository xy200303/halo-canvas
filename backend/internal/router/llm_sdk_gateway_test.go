package router

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	"github.com/shopspring/decimal"
)

func TestOfficialSDKLLMProtocolStreamingAndToolCalls(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		// 1. Anthropic Messages SSE stream (/v1/messages)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("event: message_start\n"))
			_, _ = w.Write([]byte(`data: {"type":"message_start","message":{"id":"msg_claude_01","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4","usage":{"input_tokens":42,"output_tokens":1}}}` + "\n\n"))
			_, _ = w.Write([]byte("event: content_block_start\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}` + "\n\n"))
			_, _ = w.Write([]byte("event: content_block_delta\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"先构思分镜"}}` + "\n\n"))
			_, _ = w.Write([]byte("event: content_block_stop\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_stop","index":0}` + "\n\n"))
			_, _ = w.Write([]byte("event: content_block_start\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}` + "\n\n"))
			_, _ = w.Write([]byte("event: content_block_delta\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"哈喽 Claude 流式输出"}}` + "\n\n"))
			_, _ = w.Write([]byte("event: content_block_stop\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_stop","index":1}` + "\n\n"))
			_, _ = w.Write([]byte("event: content_block_start\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_01","name":"create_shot","input":{}}}` + "\n\n"))
			_, _ = w.Write([]byte("event: content_block_delta\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"shot\":1}"}}` + "\n\n"))
			_, _ = w.Write([]byte("event: content_block_stop\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_stop","index":2}` + "\n\n"))
			_, _ = w.Write([]byte("event: message_delta\n"))
			_, _ = w.Write([]byte(`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":19}}` + "\n\n"))
			_, _ = w.Write([]byte("event: message_stop\n"))
			_, _ = w.Write([]byte(`data: {"type":"message_stop"}` + "\n\n"))

		// 2. OpenAI Responses SSE stream (/responses)
		case r.Method == http.MethodPost && r.URL.Path == "/responses":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"type":"response.created","sequence_number":1,"response":{"id":"resp_oai_01","status":"in_progress"}}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"response.reasoning_text.delta","sequence_number":2,"delta":"推理步骤A"}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"response.output_text.delta","sequence_number":3,"delta":"Responses 实时流"}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"response.output_item.added","sequence_number":4,"output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_oai_99","name":"add_node"}}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"response.function_call_arguments.delta","sequence_number":5,"output_index":1,"delta":"{\"title\":\"镜头1\"}"}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"response.completed","sequence_number":6,"response":{"id":"resp_oai_01","status":"completed","usage":{"input_tokens":33,"output_tokens":15,"total_tokens":48}}}` + "\n\n"))

		// 3. Google Gemini streamGenerateContent SSE (/v1beta/models/gemini-2.5-pro:streamGenerateContent)
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/v1beta/models/gemini-2.5-pro:streamGenerateContent"):
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"responseId":"gem_01","candidates":[{"content":{"role":"model","parts":[{"thought":true,"text":"Gemini 思考中"},{"text":"Gemini 原生流式分镜"}]}}],"usageMetadata":{"promptTokenCount":28,"candidatesTokenCount":12}}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"responseId":"gem_01","candidates":[{"finishReason":"STOP","content":{"role":"model","parts":[{"functionCall":{"name":"render_frame","args":{"fps":24}}}]}}],"usageMetadata":{"promptTokenCount":28,"candidatesTokenCount":16}}` + "\n\n"))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	reqPayload, _ := json.Marshal(map[string]any{
		"model":  "test-model",
		"stream": true,
		"messages": []map[string]any{
			{"role": "system", "content": "你是分镜导演"},
			{"role": "user", "content": "生成一段开场镜头"},
		},
		"tools": []map[string]any{
			{
				"type": "function",
				"function": map[string]any{
					"name":        "create_shot",
					"description": "创建分镜",
					"parameters": map[string]any{
						"type":                 "object",
						"additionalProperties": false,
						"properties": map[string]any{
							"shot": map[string]any{"type": "integer"},
						},
					},
				},
			},
		},
	})

	t.Run("AnthropicSDKStreamingAndToolUse", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		ok, code, outTxt, pTok, cTok, err := invokeAnthropicAsOpenAI(context.Background(), c, modelgw.ChatRouteCandidate{
			Protocol:        "anthropic_messages",
			BaseURL:         upstream.URL + "/v1",
			APIKey:          "sk-ant-test",
			UpstreamModelID: "claude-sonnet-4",
			CostFactor:      decimal.RequireFromString("1.00"),
			IsLive:          true,
		}, "claude-sonnet-4", reqPayload, 10)
		if err != nil || !ok || code != http.StatusOK {
			t.Fatalf("anthropic sdk invoke failed: ok=%v code=%d err=%v", ok, code, err)
		}
		if outTxt != "哈喽 Claude 流式输出" || pTok != 42 || cTok != 19 {
			t.Fatalf("unexpected anthropic result: out=%q pTok=%d cTok=%d", outTxt, pTok, cTok)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `"reasoning_content":"先构思分镜"`) || !strings.Contains(body, `"name":"create_shot"`) || !strings.Contains(body, `"finish_reason":"tool_calls"`) {
			t.Fatalf("missing expected SSE chunks in anthropic body:\n%s", body)
		}
	})

	t.Run("OpenAIResponsesSDKStreamingAndFunctionCall", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		ok, code, outTxt, pTok, cTok, err := invokeOpenAIResponsesAsOpenAI(context.Background(), c, modelgw.ChatRouteCandidate{
			Protocol:        "openai_responses",
			BaseURL:         upstream.URL,
			APIKey:          "sk-oai-test",
			UpstreamModelID: "gpt-5",
			CostFactor:      decimal.RequireFromString("1.00"),
			IsLive:          true,
		}, "gpt-5", reqPayload, 10)
		if err != nil || !ok || code != http.StatusOK {
			t.Fatalf("openai responses sdk invoke failed: ok=%v code=%d err=%v", ok, code, err)
		}
		if outTxt != "Responses 实时流" || pTok != 33 || cTok != 15 {
			t.Fatalf("unexpected responses result: out=%q pTok=%d cTok=%d", outTxt, pTok, cTok)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `"reasoning_content":"推理步骤A"`) || !strings.Contains(body, `"name":"add_node"`) || !strings.Contains(body, `[DONE]`) {
			t.Fatalf("missing expected SSE chunks in responses body:\n%s", body)
		}
	})

	t.Run("GoogleGenAISDKStreamingThoughtsAndFunctionCall", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		ok, code, outTxt, pTok, cTok, err := invokeGeminiAsOpenAI(context.Background(), c, modelgw.ChatRouteCandidate{
			Protocol:        "gemini_generate",
			BaseURL:         upstream.URL + "/v1beta",
			APIKey:          "AIza-test",
			UpstreamModelID: "gemini-2.5-pro",
			CostFactor:      decimal.RequireFromString("1.00"),
			IsLive:          true,
		}, "gemini-2.5-pro", reqPayload, 10)
		if err != nil || !ok || code != http.StatusOK {
			t.Fatalf("google genai sdk invoke failed: ok=%v code=%d err=%v", ok, code, err)
		}
		if outTxt != "Gemini 原生流式分镜" || pTok != 28 || cTok != 16 {
			t.Fatalf("unexpected gemini result: out=%q pTok=%d cTok=%d", outTxt, pTok, cTok)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `"reasoning_content":"Gemini 思考中"`) || !strings.Contains(body, `"name":"render_frame"`) || !strings.Contains(body, `"finish_reason":"tool_calls"`) {
			t.Fatalf("missing expected SSE chunks in gemini body:\n%s", body)
		}
	})
}
