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

	// 2. Start a mock HaloCanvas local gateway and test status, tool list, tool schema, tool call, and mcp proxy
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			_, _ = w.Write([]byte(`{"ok":true,"activeClients":1}`))
		case "/api/halo/state":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"signedIn":true}}`))
		case "/api/halo/media/capabilities":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"ffmpegAvailable":true}}`))
		case "/api/halo/publisher/status":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"allowDirectPublish":false}}`))
		case "/api/tools/list":
			_, _ = w.Write([]byte(`{"ok":true,"result":[{"name":"canvas_get_state","description":"Read active canvas"},{"name":"plugin_builtin_canvas_compose_video","description":"Speech-led FFmpeg composition"}]}`))
		case "/api/tools":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			resp, _ := json.Marshal(map[string]any{"ok": true, "called": body["name"], "input": body["input"]})
			_, _ = w.Write(resp)
		case "/mcp":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26"}}`))
		}
	}))
	defer srv.Close()

	_ = os.WriteFile(filepath.Join(tmp, "runtime.json"), []byte(`{"url":"`+srv.URL+`/"}`), 0o600)
	resolved := ResolveRuntimeConfig(tmp)
	if resolved.URL != srv.URL {
		t.Fatalf("expected %s, got %s", srv.URL, resolved.URL)
	}

	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("GATEWAY_PORT", strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))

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

	out.Reset()
	if code := Run([]string{"tool", "schema", "canvas_compose_video"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("plugin alias tool schema failed: code=%d err=%s", code, errBuf.String())
	}

	out.Reset()
	if code := Run([]string{"publish", "status"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("publish status failed: code=%d err=%s", code, errBuf.String())
	}

	out.Reset()
	if code := Run([]string{"mcp"}, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`+"\n"), &out, &errBuf); code != 0 {
		t.Fatalf("mcp bridge failed: code=%d", code)
	}
	if !strings.Contains(out.String(), `"2025-03-26"`) {
		t.Fatalf("unexpected mcp output: %s", out.String())
	}
}
