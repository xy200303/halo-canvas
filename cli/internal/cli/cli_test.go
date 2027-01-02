package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveRuntimeConfigAndToolInvocation(t *testing.T) {
	tmp := t.TempDir()
	// 1. Default port 19527 when runtime.json does not exist
	cfg := ResolveRuntimeConfig(tmp)
	if cfg.URL != "http://127.0.0.1:19527" {
		t.Fatalf("expected default http://127.0.0.1:19527, got %s", cfg.URL)
	}

	const expectedToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	// 2. Start a mock HaloCanvas local gateway and test status, tool list, tool schema, tool call, routes, and mcp proxy
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" && r.Header.Get("X-Halo-Local-Token") != expectedToken {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"ok":false,"error":"FORBIDDEN"}`))
			return
		}
		switch r.URL.Path {
		case "/health":
			_, _ = w.Write([]byte(`{"ok":true,"activeClients":1}`))
		case "/api/halo/state":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"signedIn":true,"cloudReachable":true,"officialChannelActive":true}}`))
		case "/api/halo/media/capabilities":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"ffmpegAvailable":true}}`))
		case "/api/halo/publisher/platforms":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"platforms":[{"id":"douyin","titleMax":30},{"id":"x","supportsCover":false}]}}`))
		case "/api/halo/publisher/validate":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if _, hasCover := body["coverNodeId"]; hasCover && body["platform"] == "x" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"ok":false,"message":"x does not support cover"}`))
				return
			}
			resp, _ := json.Marshal(map[string]any{"ok": true, "data": body})
			_, _ = w.Write(resp)
		case "/api/halo/replica/split-shots":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			videoObj, _ := body["video"].(map[string]any)
			if videoObj == nil || (videoObj["storageKey"] == nil && videoObj["url"] == nil) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"ok":false,"message":"missing video"}`))
				return
			}
			resp, _ := json.Marshal(map[string]any{"ok": true, "data": map[string]any{"video": videoObj, "shotCount": body["shotCount"]}})
			_, _ = w.Write(resp)
		case "/api/channels":
			_, _ = w.Write([]byte(`{"channels":[{"id":"byok-1","name":"OpenAI","baseUrl":"https://api.openai.com/v1","groups":[{"id":"grp-1","name":"Default","hasApiKey":true,"models":[{"name":"gpt-4o","capability":"text"}]}]}]}`))
		case "/api/channels/probe":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			resp, _ := json.Marshal(map[string]any{"reachable": true, "latencyMs": 12, "groupId": body["groupId"]})
			_, _ = w.Write(resp)
		case "/api/halo/backups/cloud-sync":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"cloudSyncedCount":2,"cloudSkipped":false}}`))
		case "/api/tools/list":
			_, _ = w.Write([]byte(`{"ok":true,"result":[` +
				`{"name":"canvas_get_state","description":"Read active canvas"},` +
				`{"name":"plugin_call_builtin_canvas_compose_video","binding":"01950000-0000-7000-8000-000000000001","readOnly":false,"description":"Speech-led FFmpeg composition"},` +
				`{"name":"plugin_read_builtin_publisher_status","binding":"01950000-0000-7000-8000-000000000002","readOnly":true,"description":"Read 7 platform specs"},` +
				`{"name":"plugin_call_builtin_canvas_tidy_layout","binding":"01950000-0000-7000-8000-000000000003","readOnly":false,"description":"Tidy storyboard rows"}` +
				`]}`))
		case "/api/tools":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			name, _ := body["name"].(string)
			if name == "canvas_compose_video" || name == "canvas_tidy_layout" || name == "publisher_status" {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"ok":false,"error":{"code":"UNKNOWN_TOOL"}}`))
				return
			}
			resp, _ := json.Marshal(map[string]any{"ok": true, "called": name, "input": body["input"]})
			_, _ = w.Write(resp)
		case "/mcp":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"ok":false,"error":"NOT_FOUND"}`))
		}
	}))
	defer srv.Close()

	haloHomeDir := filepath.Join(tmp, "custom-halo-home")
	_ = os.MkdirAll(haloHomeDir, 0o700)
	_ = os.WriteFile(
		filepath.Join(haloHomeDir, "runtime.json"),
		[]byte(`{"url":"`+srv.URL+`/","token":"`+expectedToken+`"}`),
		0o600,
	)

	t.Setenv("HALO_HOME", haloHomeDir)
	resolved := ResolveRuntimeConfig("")
	if resolved.URL != srv.URL || resolved.Token != expectedToken {
		t.Fatalf("expected url=%s token=%s from HALO_HOME, got url=%s token=%s", srv.URL, expectedToken, resolved.URL, resolved.Token)
	}

	var out, errBuf bytes.Buffer
	if code := Run([]string{"status"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("status failed: code=%d err=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), `"activeClients": 1`) {
		t.Fatalf("unexpected status output: %s", out.String())
	}

	out.Reset()
	if code := Run([]string{"tool", "schema", "canvas_get_state"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("tool schema failed: code=%d err=%s", code, errBuf.String())
	}

	out.Reset()
	if code := Run([]string{"tool", "call", "canvas_get_state", "--stdin"}, strings.NewReader(`{"nodeId":"n1"}`), &out, &errBuf); code != 0 {
		t.Fatalf("tool call --stdin failed: code=%d err=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), `"n1"`) {
		t.Fatalf("unexpected tool call output: %s", out.String())
	}

	// Verify plugin_call_builtin_* and plugin_read_builtin_* schema + binding-wrapped invocation
	out.Reset()
	if code := Run([]string{"tool", "schema", "canvas_compose_video"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("plugin_call_builtin_ tool schema failed: code=%d err=%s", code, errBuf.String())
	}
	out.Reset()
	if code := Run([]string{"tool", "schema", "publisher_status"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("plugin_read_builtin_ tool schema failed: code=%d err=%s", code, errBuf.String())
	}

	out.Reset()
	if code := Run([]string{"tool", "call", "canvas_compose_video", "--input", `{"fit":"audio"}`}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("plugin tool call failed: code=%d err=%s out=%s", code, errBuf.String(), out.String())
	}
	if !strings.Contains(out.String(), `"plugin_call_builtin_canvas_compose_video"`) ||
		!strings.Contains(out.String(), `"01950000-0000-7000-8000-000000000001"`) {
		t.Fatalf("expected binding-wrapped plugin tool call, got: %s", out.String())
	}

	out.Reset()
	if code := Run([]string{"layout", "tidy"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("layout tidy failed: code=%d err=%s out=%s", code, errBuf.String(), out.String())
	}
	if !strings.Contains(out.String(), `"plugin_call_builtin_canvas_tidy_layout"`) ||
		!strings.Contains(out.String(), `"01950000-0000-7000-8000-000000000003"`) {
		t.Fatalf("expected binding-wrapped layout tidy call, got: %s", out.String())
	}

	// Verify fixed routes: publish, replica split --video, pool status/check, backup cloud-sync
	out.Reset()
	if code := Run([]string{"publish", "status"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("publish status failed: code=%d err=%s", code, errBuf.String())
	}
	out.Reset()
	if code := Run([]string{"publish", "submit", "--platform", "x", "--video", "v_node_1", "--desc", "Launch clip"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("publish submit failed: code=%d err=%s out=%s", code, errBuf.String(), out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run([]string{"replica", "split", "--shots", "4"}, strings.NewReader(""), &out, &errBuf); code == 0 {
		t.Fatalf("expected replica split without --video to fail")
	}
	out.Reset()
	errBuf.Reset()
	if code := Run([]string{"replica", "split", "--video", "vid_asset_01", "--shots", "4"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("replica split --video failed: code=%d err=%s out=%s", code, errBuf.String(), out.String())
	}
	if !strings.Contains(out.String(), `"vid_asset_01"`) {
		t.Fatalf("unexpected replica split output: %s", out.String())
	}

	out.Reset()
	if code := Run([]string{"pool", "status"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("pool status failed: code=%d err=%s", code, errBuf.String())
	}
	out.Reset()
	if code := Run([]string{"pool", "check"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("pool check failed: code=%d err=%s out=%s", code, errBuf.String(), out.String())
	}
	if !strings.Contains(out.String(), `"grp-1"`) {
		t.Fatalf("expected grp-1 probe in pool check output: %s", out.String())
	}

	out.Reset()
	if code := Run([]string{"backup", "cloud-sync"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("backup cloud-sync failed: code=%d err=%s", code, errBuf.String())
	}

	out.Reset()
	if code := Run([]string{"mcp"}, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`+"\n"), &out, &errBuf); code != 0 {
		t.Fatalf("mcp bridge failed: code=%d", code)
	}
	if !strings.Contains(out.String(), `"2025-03-26"`) {
		t.Fatalf("unexpected mcp output: %s", out.String())
	}
}
