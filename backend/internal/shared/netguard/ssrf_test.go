package netguard_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"halo-canvas/internal/shared/netguard"
)

func TestValidateExternalURLBlocksPrivateIMDSCGNATAndLoopbackInProd(t *testing.T) {
	t.Setenv("APP_ENV", "production")

	blocked := []string{
		"http://127.0.0.1:8080/admin",
		"http://[::1]:8080/admin",
		"http://[::ffff:127.0.0.1]:8080/admin",
		"http://10.0.0.1/secret",
		"http://172.16.0.1/secret",
		"http://172.31.255.254/secret",
		"http://192.168.1.1/secret",
		"http://169.254.169.254/latest/meta-data/",
		"http://100.100.100.200/latest/meta-data/",
		"http://100.64.0.1/internal",
		"http://[fe80::1]/link-local",
		"http://[fc00::1]/ula",
		"http://[fd12:3456::1]/ula",
		"http://0.0.0.0:8080/",
		"http://[::]:8080/",
		"http://224.0.0.1/",
		"file:///etc/passwd",
		"gopher://127.0.0.1:6379/_INFO",
		"https://user:pass@example.com/api",
	}
	for _, u := range blocked {
		if err := netguard.ValidateExternalURL(u, false); err == nil {
			t.Errorf("expected URL %q to be blocked in production (!allowPrivate), got nil", u)
		}
	}

	// Dial-time enforcement blocks connecting to local httptest server when APP_ENV=production and allowPrivate=false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	prodCli := netguard.NewSafeHTTPClient(3*time.Second, false)
	if resp, err := prodCli.Get(srv.URL); err == nil {
		_ = resp.Body.Close()
		t.Fatalf("expected dial to %s to be blocked in production when allowPrivate=false", srv.URL)
	}
}

func TestDevAllowsLoopbackOnlyWhileStillBlockingPrivateAndRedirectStripsAuth(t *testing.T) {
	t.Setenv("APP_ENV", "dev")

	// Even in dev, RFC1918, IMDS, CGNAT, and unspecified remain strictly blocked when allowPrivate=false
	for _, u := range []string{
		"http://10.0.0.5/internal",
		"http://172.20.0.1/internal",
		"http://192.168.0.10/internal",
		"http://169.254.169.254/latest/meta-data/",
		"http://100.100.100.200/latest/meta-data/",
		"http://0.0.0.0:80/",
	} {
		if err := netguard.ValidateExternalURL(u, false); err == nil {
			t.Errorf("expected %q blocked in dev when allowPrivate=false", u)
		}
	}

	// Redirect to private IMDS IP is blocked by CheckRedirect
	evilRedirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer evilRedirect.Close()

	cli := netguard.NewSafeHTTPClient(3*time.Second, false, "x-goog-api-key")
	if resp, err := cli.Get(evilRedirect.URL); err == nil {
		_ = resp.Body.Close()
		t.Fatalf("expected redirect to 169.254.169.254 to be blocked")
	}

	// Cross-host redirect strips sensitive auth headers!
	var leakedAuth atomic.Bool
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("x-goog-api-key") != "" {
			leakedAuth.Store(true)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	originSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetSrv.URL+"/media.mp4", http.StatusFound)
	}))
	defer originSrv.Close()

	req, _ := http.NewRequest(http.MethodGet, originSrv.URL+"/start", nil)
	req.Header.Set("Authorization", "Bearer sk-secret")
	req.Header.Set("x-goog-api-key", "AIzaSecret")
	resp, err := cli.Do(req)
	if err != nil {
		t.Fatalf("expected cross-loopback redirect in dev to succeed without auth headers: %v", err)
	}
	_ = resp.Body.Close()
	if leakedAuth.Load() {
		t.Fatalf("expected sensitive auth headers stripped on cross-host redirect")
	}
}
