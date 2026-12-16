package router_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/router"
)

func TestStaticDualSiteMounting(t *testing.T) {
	siteDir := t.TempDir()
	spaDir := t.TempDir()

	if err := os.MkdirAll(filepath.Join(siteDir, "download"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<html>official-home</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "download", "index.html"), []byte("<html>official-download</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "404.html"), []byte("<html>official-404</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spaDir, "index.html"), []byte("<html>admin-console-spa</html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Load()
	cfg.SiteDistPath = siteDir
	cfg.SPADistPath = spaDir

	engine, _, err := router.BuildEngine(cfg)
	if err != nil {
		t.Fatalf("BuildEngine: %v", err)
	}

	cases := []struct {
		path       string
		wantCode   int
		wantSubstr string
		wantLoc    string
	}{
		{path: "/", wantCode: http.StatusOK, wantSubstr: "official-home"},
		{path: "/download", wantCode: http.StatusOK, wantSubstr: "official-download"},
		{path: "/console/", wantCode: http.StatusOK, wantSubstr: "admin-console-spa"},
		{path: "/console/billing/plans", wantCode: http.StatusOK, wantSubstr: "admin-console-spa"},
		{path: "/console", wantCode: http.StatusFound, wantLoc: "/console/"},
		{path: "/login?redirect=%2Fdashboard", wantCode: http.StatusFound, wantLoc: "/console/login?redirect=%2Fdashboard"},
		{path: "/missing-page", wantCode: http.StatusNotFound, wantSubstr: "official-404"},
		{path: "/api/v1/does-not-exist", wantCode: http.StatusNotFound, wantSubstr: `"code"`},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		if rec.Code != tc.wantCode {
			t.Errorf("GET %s: status=%d, want %d (body=%s)", tc.path, rec.Code, tc.wantCode, rec.Body.String())
		}
		if tc.wantLoc != "" && rec.Header().Get("Location") != tc.wantLoc {
			t.Errorf("GET %s: Location=%q, want %q", tc.path, rec.Header().Get("Location"), tc.wantLoc)
		}
		if tc.wantSubstr != "" && !strings.Contains(rec.Body.String(), tc.wantSubstr) {
			t.Errorf("GET %s: body %q missing %q", tc.path, rec.Body.String(), tc.wantSubstr)
		}
	}
}
