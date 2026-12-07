package storage

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
)

func TestLocalDriverAndPathTraversalGuard(t *testing.T) {
	dir := t.TempDir()
	reg := NewRegistry(
		"http://127.0.0.1:8080",
		config.UploadConfig{Mode: "local", LocalDir: dir, LinkSecret: "unit-test-secret"},
		config.COSConfig{},
		config.OSSConfig{},
	)
	if reg.DefaultDriverName() != "local" {
		t.Fatalf("expected default driver local, got %s", reg.DefaultDriverName())
	}

	drv := reg.Default()
	key := BuildASCIIObjectKey("canvas", "13800138000", "ab12cd34", "项目快照.json")
	if err := drv.Put(key, "application/json", strings.NewReader(`{"nodes":[]}`)); err != nil {
		t.Fatalf("local put: %v", err)
	}
	got, err := drv.Read(key)
	if err != nil || string(got) != `{"nodes":[]}` {
		t.Fatalf("local read mismatch: %s, err=%v", string(got), err)
	}

	if _, err := SafeLocalPath(dir, "../outside.txt"); err == nil {
		t.Fatalf("expected path traversal rejection")
	}
}

func TestTencentCOSDriverAndAlibabaOSSDriverRoundTrip(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}

	mockCloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		isCOS := q.Get("q-sign-algorithm") == "sha1" && q.Get("q-signature") != ""
		isOSS := q.Get("OSSAccessKeyId") != "" && q.Get("Signature") != ""
		if !isCOS && !isOSS {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("missing valid COS or OSS signature"))
			return
		}

		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			objects[r.URL.Path] = b
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			b, ok := objects[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
		case http.MethodDelete:
			delete(objects, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer mockCloud.Close()

	// 1. Test Tencent COS driver
	cosDrv := newCOSDriver(config.COSConfig{
		SecretID:      "AKID_TEST_COS",
		SecretKey:     "SK_TEST_COS_SECRET",
		Bucket:        "halocanvas-1250000000",
		Region:        "ap-guangzhou",
		ExpireSeconds: 600,
	}, mockCloud.URL)

	cosPutURL, _, ok := cosDrv.PresignPut("temp30d/13800138000/a.png", "image/png", 5*time.Minute)
	if !ok || !strings.Contains(cosPutURL, "q-sign-algorithm=sha1") {
		t.Fatalf("unexpected COS presign URL: %s", cosPutURL)
	}
	if err := cosDrv.Put("temp30d/13800138000/a.png", "image/png", bytes.NewReader([]byte("cos-bytes"))); err != nil {
		t.Fatalf("cos put: %v", err)
	}
	cosRead, err := cosDrv.Read("temp30d/13800138000/a.png")
	if err != nil || string(cosRead) != "cos-bytes" {
		t.Fatalf("cos read mismatch: %q err=%v", string(cosRead), err)
	}
	if err := cosDrv.Delete("temp30d/13800138000/a.png"); err != nil {
		t.Fatalf("cos delete: %v", err)
	}

	// 2. Test Alibaba OSS driver
	ossDrv := newOSSDriver(config.OSSConfig{
		AccessKeyID:     "LTAI_TEST_OSS",
		AccessKeySecret: "SK_TEST_OSS_SECRET",
		Bucket:          "halocanvas-oss",
		Endpoint:        "oss-cn-hangzhou.aliyuncs.com",
		ExpireSeconds:   600,
	}, mockCloud.URL)

	ossPutURL, headers, ok := ossDrv.PresignPut("temp30d/13800138000/b.mp4", "video/mp4", 5*time.Minute)
	if !ok || !strings.Contains(ossPutURL, "OSSAccessKeyId=LTAI_TEST_OSS") || headers["Content-Type"] != "video/mp4" {
		t.Fatalf("unexpected OSS presign URL: %s headers=%v", ossPutURL, headers)
	}
	if err := ossDrv.Put("temp30d/13800138000/b.mp4", "video/mp4", bytes.NewReader([]byte("oss-video-bytes"))); err != nil {
		t.Fatalf("oss put: %v", err)
	}
	ossRead, err := ossDrv.Read("temp30d/13800138000/b.mp4")
	if err != nil || string(ossRead) != "oss-video-bytes" {
		t.Fatalf("oss read mismatch: %q err=%v", string(ossRead), err)
	}
	if err := ossDrv.Delete("temp30d/13800138000/b.mp4"); err != nil {
		t.Fatalf("oss delete: %v", err)
	}
}
