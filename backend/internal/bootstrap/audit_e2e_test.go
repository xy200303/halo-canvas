package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/bootstrap"
	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	filecontract "halo-canvas/internal/module/file/contract"
	gatewayservice "halo-canvas/internal/module/gateway/service"
)

func doJSONReq(t *testing.T, h http.Handler, method, target, bearer, rawBody string, extraHeaders map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var bodyReader io.Reader
	if rawBody != "" {
		bodyReader = strings.NewReader(rawBody)
	}
	req := httptest.NewRequest(method, target, bodyReader)
	if rawBody != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestEndToEndSecurityContractsAuthScopeFileXSSSyncSystemContentAndGateway(t *testing.T) {
	var lastForwardedImageN atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/images/generations":
			var doc map[string]any
			_ = json.Unmarshal(raw, &doc)
			if n, ok := doc["n"].(float64); ok {
				lastForwardedImageN.Store(int64(n))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"error":{"message":"upstream auth failed for key sk-secret-upstream-token-999999 and Bearer secret_jwt_abc123456"}}`))
			return
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/contents/generations/tasks":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"cgt-inline-flags-1"}`))
			return
		default:
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"Bearer leaked_bearer_xyz987654 sk-leaked-abc123456"}`))
		}
	}))
	defer upstream.Close()

	cfg := config.Load()
	cfg.AppBaseURL = "https://canvas.halotest.cn"
	cfg.Upload.LocalDir = t.TempDir()
	app, err := bootstrap.Wire(context.Background(), cfg, database.NewMemory())
	if err != nil {
		t.Fatalf("bootstrap.Wire: %v", err)
	}
	defer app.Close()

	// 1. Login as client user and admin
	uLogin := doJSONReq(t, app.Engine, http.MethodPost, "/api/v1/auth/login", "", `{"phone":"`+cfg.InitUserPhone+`","password":"`+cfg.InitUserPassword+`"}`, nil)
	if uLogin.Code != http.StatusOK {
		t.Fatalf("user login failed (%d): %s", uLogin.Code, uLogin.Body.String())
	}
	var uEnv struct {
		Data struct {
			AccessToken string `json:"access_token"`
			User        struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"data"`
	}
	_ = json.Unmarshal(uLogin.Body.Bytes(), &uEnv)
	userTok := uEnv.Data.AccessToken
	userID := uEnv.Data.User.ID

	aLogin := doJSONReq(t, app.Engine, http.MethodPost, "/admin/api/v1/auth/login", "", `{"phone":"`+cfg.AdminPhone+`","password":"`+cfg.AdminPassword+`"}`, nil)
	if aLogin.Code != http.StatusOK {
		t.Fatalf("admin login failed (%d): %s", aLogin.Code, aLogin.Body.String())
	}
	var aEnv struct {
		Data struct {
			AccessToken string `json:"access_token"`
			Admin       struct {
				ID string `json:"id"`
			} `json:"admin"`
		} `json:"data"`
	}
	_ = json.Unmarshal(aLogin.Body.Bytes(), &aEnv)
	adminTok := aEnv.Data.AccessToken

	// 2. Auth header & scope isolation:
	// ?key=, x-api-key, x-goog-api-key, and Token header MUST be rejected on /api/v1/* and /admin/api/v1/*
	for _, hdrs := range []map[string]string{
		{"x-api-key": userTok},
		{"x-goog-api-key": userTok},
		{"Authorization": "Token " + userTok},
	} {
		r := doJSONReq(t, app.Engine, http.MethodGet, "/api/v1/me/profile", "", "", hdrs)
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("expected non-Bearer auth header %v to be rejected on /api/v1/me/profile, got %d", hdrs, r.Code)
		}
		rAdm := doJSONReq(t, app.Engine, http.MethodGet, "/admin/api/v1/auth/me", "", "", hdrs)
		if rAdm.Code != http.StatusUnauthorized {
			t.Fatalf("expected non-Bearer auth header %v to be rejected on /admin/api/v1/auth/me, got %d", hdrs, rAdm.Code)
		}
	}
	if r := doJSONReq(t, app.Engine, http.MethodGet, "/api/v1/me/profile?key="+url.QueryEscape(userTok), "", "", nil); r.Code != http.StatusUnauthorized {
		t.Fatalf("expected ?key= query token to be rejected on /api/v1/me/profile, got %d", r.Code)
	}
	if r := doJSONReq(t, app.Engine, http.MethodGet, "/admin/api/v1/auth/me?key="+url.QueryEscape(adminTok), "", "", nil); r.Code != http.StatusUnauthorized {
		t.Fatalf("expected ?key= query token to be rejected on /admin/api/v1/auth/me, got %d", r.Code)
	}
	// Client-scoped token MUST be rejected on /admin/api/v1/dicts/options!
	if r := doJSONReq(t, app.Engine, http.MethodGet, "/admin/api/v1/dicts/options", userTok, "", nil); r.Code != http.StatusForbidden {
		t.Fatalf("expected client token on /admin/api/v1/dicts/options to return 403, got %d: %s", r.Code, r.Body.String())
	}
	if r := doJSONReq(t, app.Engine, http.MethodGet, "/admin/api/v1/dicts/options", adminTok, "", nil); r.Code != http.StatusOK {
		t.Fatalf("expected admin token on /admin/api/v1/dicts/options to return 200, got %d", r.Code)
	}

	// 3. File XSS defenses, scene restriction, PublicURL host spoofing protection, security headers & expiry
	// Reject SVG Content-Type
	svgReq := httptest.NewRequest(http.MethodPost, "/api/v1/files/upload", strings.NewReader(`<svg onload="alert(1)"></svg>`))
	svgReq.Header.Set("Authorization", "Bearer "+userTok)
	svgReq.Header.Set("Content-Type", "image/svg+xml")
	svgRec := httptest.NewRecorder()
	app.Engine.ServeHTTP(svgRec, svgReq)
	if svgRec.Code == http.StatusOK {
		t.Fatalf("CRITICAL: expected image/svg+xml upload to be rejected")
	}
	// Reject PNG Content-Type smuggling <svg magic bytes
	smuggleReq := httptest.NewRequest(http.MethodPost, "/api/v1/files/upload", strings.NewReader(`  <?xml version="1.0"?><svg onload="alert(1)"/>`))
	smuggleReq.Header.Set("Authorization", "Bearer "+userTok)
	smuggleReq.Header.Set("Content-Type", "image/png")
	smuggleReq.Header.Set("X-File-Name", "avatar.png")
	smuggleRec := httptest.NewRecorder()
	app.Engine.ServeHTTP(smuggleRec, smuggleReq)
	if smuggleRec.Code == http.StatusOK {
		t.Fatalf("CRITICAL: expected disguised <svg magic bytes to be rejected")
	}
	// Reject restricted X-File-Scene: invoice
	sceneReq := httptest.NewRequest(http.MethodPost, "/api/v1/files/upload", bytes.NewReader([]byte("\x89PNG\r\n\x1a\nreal-png")))
	sceneReq.Header.Set("Authorization", "Bearer "+userTok)
	sceneReq.Header.Set("Content-Type", "image/png")
	sceneReq.Header.Set("X-File-Scene", "invoice")
	sceneRec := httptest.NewRecorder()
	app.Engine.ServeHTTP(sceneRec, sceneReq)
	if sceneRec.Code != http.StatusForbidden {
		t.Fatalf("expected user upload to invoice scene to return 403, got %d", sceneRec.Code)
	}
	// Valid PNG upload ignores forged Host / X-Forwarded-Proto and serves with nosniff + CSP
	pngReq := httptest.NewRequest(http.MethodPost, "http://evil-spoofed.example.com/api/v1/files/upload", bytes.NewReader([]byte("\x89PNG\r\n\x1a\nreal-png")))
	pngReq.Host = "evil-spoofed.example.com"
	pngReq.Header.Set("X-Forwarded-Proto", "http")
	pngReq.Header.Set("Authorization", "Bearer "+userTok)
	pngReq.Header.Set("Content-Type", "image/png")
	pngReq.Header.Set("X-File-Scene", "avatar")
	pngReq.Header.Set("X-File-Name", "avatar.png")
	pngRec := httptest.NewRecorder()
	app.Engine.ServeHTTP(pngRec, pngReq)
	if pngRec.Code != http.StatusOK || !strings.Contains(pngRec.Body.String(), "https://canvas.halotest.cn/api/v1/files/") || strings.Contains(pngRec.Body.String(), "evil-spoofed") {
		t.Fatalf("expected PublicURL built strictly from AppBaseURL, got (%d): %s", pngRec.Code, pngRec.Body.String())
	}
	var upEnv struct {
		Data struct {
			FileID    string `json:"file_id"`
			SignedURL string `json:"signed_url"`
		} `json:"data"`
	}
	_ = json.Unmarshal(pngRec.Body.Bytes(), &upEnv)

	getPng := doJSONReq(t, app.Engine, http.MethodGet, upEnv.Data.SignedURL, "", "", nil)
	if getPng.Code != http.StatusOK ||
		getPng.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(getPng.Header().Get("Content-Security-Policy"), "sandbox; default-src 'none'") {
		t.Fatalf("missing nosniff or CSP headers on GetSignedFile: %+v", getPng.Header())
	}

	// Non-raster JSON file saved internally MUST force Content-Disposition: attachment; invoice file cannot be deleted by user; expired file returns 404
	ctx := context.Background()
	jsonFile, _ := app.File.SaveFile(ctx, filecontract.SaveFileInput{
		UserID:      userID,
		Scene:       filecontract.SceneInvoice,
		FileName:    "inv.json",
		ContentType: "application/json",
		Data:        []byte(`{"ok":true}`),
	})
	getJSON := doJSONReq(t, app.Engine, http.MethodGet, jsonFile.SignedURL, "", "", nil)
	if !strings.HasPrefix(getJSON.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("expected Content-Disposition: attachment for non-raster/media/PDF content, got %q", getJSON.Header().Get("Content-Disposition"))
	}
	if delInv := doJSONReq(t, app.Engine, http.MethodDelete, "/api/v1/me/files/"+jsonFile.ID, userTok, "", nil); delInv.Code != http.StatusForbidden {
		t.Fatalf("expected non-admin deletion of invoice file to return 403, got %d", delInv.Code)
	}
	expFile, _ := app.File.SaveFile(ctx, filecontract.SaveFileInput{
		UserID:      userID,
		Scene:       filecontract.SceneTemp30D,
		FileName:    "expired.png",
		ContentType: "image/png",
		Data:        []byte("\x89PNG\r\n\x1a\nexp"),
		TTL:         time.Nanosecond,
	})
	time.Sleep(2 * time.Millisecond)
	if getExp := doJSONReq(t, app.Engine, http.MethodGet, expFile.SignedURL, "", "", nil); getExp.Code != http.StatusNotFound {
		t.Fatalf("expected expired file to return 404, got %d", getExp.Code)
	}

	// 4. SyncProject ignores negative/zero client size_bytes
	syncRes := doJSONReq(t, app.Engine, http.MethodPut, "/api/v1/projects/sync", userTok,
		`{"id":"proj-neg","title":"负体积测试","size_bytes":-999999,"graph_json":{"nodes":[{"id":"n1"}]}}`, nil)
	if syncRes.Code != http.StatusOK {
		t.Fatalf("SyncProject failed (%d): %s", syncRes.Code, syncRes.Body.String())
	}
	var syncEnv struct {
		Data struct {
			SizeBytes int64 `json:"size_bytes"`
		} `json:"data"`
	}
	_ = json.Unmarshal(syncRes.Body.Bytes(), &syncEnv)
	if syncEnv.Data.SizeBytes <= 0 {
		t.Fatalf("expected positive server-computed SizeBytes, got %d", syncEnv.Data.SizeBytes)
	}

	// 5. System: partial UpdateSystemSettings preserves OfficialChannelEnabled; AppRelease platform/is_active; AuditLogs pagination & operator_id search
	partSet := doJSONReq(t, app.Engine, http.MethodPut, "/admin/api/v1/system/settings", adminTok, `{"max_canvas_snapshot_mb":30}`, nil)
	if partSet.Code != http.StatusOK || !strings.Contains(partSet.Body.String(), `"official_channel_enabled":true`) {
		t.Fatalf("partial UpdateSystemSettings clobbered OfficialChannelEnabled: (%d) %s", partSet.Code, partSet.Body.String())
	}
	// Unmatched platform "darwin" MUST return empty releases [] (NOT win32 fallback!)
	chkDarwin := doJSONReq(t, app.Engine, http.MethodGet, "/api/v1/app/check-update?platform=darwin", "", "", nil)
	if chkDarwin.Code != http.StatusOK || !strings.Contains(chkDarwin.Body.String(), `"releases":[]`) {
		t.Fatalf("expected empty releases [] for unmatched darwin platform, got: %s", chkDarwin.Body.String())
	}
	// Audit log search by substring action="system_settings" & operator UUID
	audRes := doJSONReq(t, app.Engine, http.MethodGet, "/admin/api/v1/audit-logs?action=system_settings&actor="+aEnv.Data.Admin.ID, adminTok, "", nil)
	if audRes.Code != http.StatusOK || !strings.Contains(audRes.Body.String(), `"total":1`) {
		t.Fatalf("expected audit log found by substring action & operator UUID, got: %s", audRes.Body.String())
	}

	// 6. Content: Announcement active time window; Community anti-self-unhide & CoverURL scheme validation
	futureStart := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	annRes := doJSONReq(t, app.Engine, http.MethodPost, "/admin/api/v1/announcements", adminTok,
		`{"title":"未来维护预告","content":"两小时后生效","level":"warning","target_client":"desktop","is_active":true,"starts_at":"`+futureStart+`"}`, nil)
	if annRes.Code != http.StatusOK || !strings.Contains(annRes.Body.String(), `"level":"warning"`) {
		t.Fatalf("upsert future announcement failed (%d): %s", annRes.Code, annRes.Body.String())
	}
	chkAnns := doJSONReq(t, app.Engine, http.MethodGet, "/api/v1/app/check-update", "", "", nil)
	if strings.Contains(chkAnns.Body.String(), "未来维护预告") {
		t.Fatalf("future announcement before starts_at must not appear in public check-update")
	}
	// Reject javascript: cover_url
	badCover := doJSONReq(t, app.Engine, http.MethodPost, "/api/v1/community/canvases", userTok,
		`{"source_project_id":"p1","title":"XSS封面","cover_url":"javascript:alert(1)","canvas_snapshot":{"nodes":[]}}`, nil)
	if badCover.Code == http.StatusOK {
		t.Fatalf("expected javascript: cover_url to be rejected")
	}
	goodPub := doJSONReq(t, app.Engine, http.MethodPost, "/api/v1/community/canvases", userTok,
		`{"source_project_id":"p-hide-test","title":"合规作品","cover_url":"https://canvas.halotest.cn/cover.png","canvas_snapshot":{"nodes":[]}}`, nil)
	if goodPub.Code != http.StatusOK {
		t.Fatalf("publish valid community canvas failed (%d): %s", goodPub.Code, goodPub.Body.String())
	}
	var pubEnv struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(goodPub.Body.Bytes(), &pubEnv)
	_ = doJSONReq(t, app.Engine, http.MethodPatch, "/admin/api/v1/community/canvases/"+pubEnv.Data.ID, adminTok, `{"status":"hidden"}`, nil)
	rePub := doJSONReq(t, app.Engine, http.MethodPost, "/api/v1/community/canvases", userTok,
		`{"source_project_id":"p-hide-test","title":"试图自解封","canvas_snapshot":{"nodes":[]}}`, nil)
	if rePub.Code != http.StatusForbidden {
		t.Fatalf("expected re-publishing admin-hidden canvas to return 403, got %d", rePub.Code)
	}

	// 7. Gateway: wildcard DELETE /models/*modelKey with slash, image "n" clamping, Seedance inline --rs/--dur pricing, and sanitized /me/usage-logs
	_, _ = app.Gateway.UpsertModel(ctx, aEnv.Data.Admin.ID, gatewayservice.ModelCatalogItem{
		ModelKey:    "deepseek/deepseek-r1-slash",
		DisplayName: "Slash Model",
		MediaType:   "text",
		IsActive:    true,
	})
	delSlash := doJSONReq(t, app.Engine, http.MethodDelete, "/admin/api/v1/models/deepseek/deepseek-r1-slash", adminTok, "", nil)
	if delSlash.Code != http.StatusOK {
		t.Fatalf("expected wildcard DELETE /models/deepseek/deepseek-r1-slash to return 200, got %d: %s", delSlash.Code, delSlash.Body.String())
	}

	_, _ = app.Billing.AdjustWalletAdmin(ctx, "", userID, decimal.NewFromInt(10), "gateway test topup")
	_, _ = app.Gateway.UpsertProvider(ctx, "", gatewayservice.ProviderAccount{
		Modality: "image", ProviderCode: "openai_images", Name: "Img", BaseURL: upstream.URL,
		SupportedModels: []string{"flux-kontext-pro"}, IsActive: true,
	}, "sk-live-img-key-123456")
	_, _ = app.Gateway.UpsertProvider(ctx, "", gatewayservice.ProviderAccount{
		Modality: "video", ProviderCode: "volc_seedance", Protocol: "volc_seedance", Name: "Seedance", BaseURL: upstream.URL + "/api/v3",
		SupportedModels: []string{"seedance-1.5-lite"}, IsActive: true,
	}, "sk-live-vid-key-123456")

	// Image "n": 50 MUST be clamped to 8 in forwarded body!
	_ = doJSONReq(t, app.Engine, http.MethodPost, "/gw/v1/images/generations", userTok, `{"model":"flux-kontext-pro","prompt":"cat","n":50}`, nil)
	if lastForwardedImageN.Load() != 8 {
		t.Fatalf("expected forwarded image n clamped to 8, got %d", lastForwardedImageN.Load())
	}

	// Free user smuggling "--rs 1080p --dur 10s" in Seedance prompt MUST be caught by matrix tier check (1080p requires tier >= 20)!
	vidTierBlock := doJSONReq(t, app.Engine, http.MethodPost, "/gw/api/v3/contents/generations/tasks", userTok,
		`{"model":"seedance-1.5-lite","content":[{"type":"text","text":"cyberpunk rain --rs 1080p --dur 10s"}]}`, nil)
	if vidTierBlock.Code != http.StatusForbidden {
		t.Fatalf("expected Seedance inline --rs 1080p flag to enforce tier>=20 check (403), got %d: %s", vidTierBlock.Code, vidTierBlock.Body.String())
	}
	// 720p with string duration "10s" reserves 0.40 (10s matrix price, not 5s 0.20!)
	wBeforeVid, _ := app.Billing.GetWallet(ctx, userID)
	vid10s := doJSONReq(t, app.Engine, http.MethodPost, "/gw/api/v3/contents/generations/tasks", userTok,
		`{"model":"seedance-1.5-lite","duration":"10s","content":[{"type":"text","text":"cyberpunk rain"}]}`, nil)
	if vid10s.Code != http.StatusOK {
		t.Fatalf("expected 720p 10s Seedance create to succeed (%d): %s", vid10s.Code, vid10s.Body.String())
	}
	wAfterVid, _ := app.Billing.GetWallet(ctx, userID)
	if !wAfterVid.Frozen.Sub(wBeforeVid.Frozen).Equal(decimal.RequireFromString("0.40")) {
		t.Fatalf("expected '10s' duration string to reserve 0.40, reserved delta=%s", wAfterVid.Frozen.Sub(wBeforeVid.Frozen))
	}

	// /api/v1/me/usage-logs MUST omit upstream_cost_yuan, channel_id, channel_name, upstream_model_id, route_attempts AND redact sk-* / Bearer!
	logsRes := doJSONReq(t, app.Engine, http.MethodGet, "/api/v1/me/usage-logs", userTok, "", nil)
	if logsRes.Code != http.StatusOK {
		t.Fatalf("ListMyUsageLogs failed (%d): %s", logsRes.Code, logsRes.Body.String())
	}
	logsBody := logsRes.Body.String()
	for _, forbidden := range []string{
		"upstream_cost_yuan",
		"cost_yuan",
		"gross_profit_yuan",
		"channel_id",
		"channel_name",
		"upstream_model_id",
		"route_attempts",
		"sk-secret-upstream-token",
		"secret_jwt_abc123456",
	} {
		if strings.Contains(logsBody, forbidden) {
			t.Fatalf("CRITICAL: /api/v1/me/usage-logs leaked %q in payload: %s", forbidden, logsBody)
		}
	}

	// 8. Logout & Admin User Disable revoke active JWTs immediately
	logoutRes := doJSONReq(t, app.Engine, http.MethodPost, "/api/v1/auth/logout", userTok, "", nil)
	if logoutRes.Code != http.StatusOK {
		t.Fatalf("logout failed (%d): %s", logoutRes.Code, logoutRes.Body.String())
	}
	if meAfterLogout := doJSONReq(t, app.Engine, http.MethodGet, "/api/v1/me/profile", userTok, "", nil); meAfterLogout.Code != http.StatusUnauthorized {
		t.Fatalf("expected JWT to be revoked immediately after logout, got %d", meAfterLogout.Code)
	}

	// Re-login user, then disable via PATCH /admin/api/v1/users/:id/status -> immediate 403 ACCOUNT_DISABLED!
	uLogin2 := doJSONReq(t, app.Engine, http.MethodPost, "/api/v1/auth/login", "", `{"phone":"`+cfg.InitUserPhone+`","password":"`+cfg.InitUserPassword+`"}`, nil)
	_ = json.Unmarshal(uLogin2.Body.Bytes(), &uEnv)
	disableRes := doJSONReq(t, app.Engine, http.MethodPatch, "/admin/api/v1/users/"+userID+"/status", adminTok, `{"status":"disabled"}`, nil)
	if disableRes.Code != http.StatusOK {
		t.Fatalf("PATCH user status disabled failed (%d): %s", disableRes.Code, disableRes.Body.String())
	}
	if meDisabled := doJSONReq(t, app.Engine, http.MethodGet, "/api/v1/me/profile", uEnv.Data.AccessToken, "", nil); meDisabled.Code != http.StatusForbidden {
		t.Fatalf("expected disabled user token to return 403 ACCOUNT_DISABLED, got %d: %s", meDisabled.Code, meDisabled.Body.String())
	}
}
