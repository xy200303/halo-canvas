// Package storage implements the unified multi-driver object storage registry (local | cos | oss):
//  1. `local` driver is always mounted with strict path-traversal guards and HMAC-signed local URLs.
//  2. `cos` & `oss` drivers share a unified AWS S3 Signature V4 implementation powered by github.com/minio/minio-go/v7
//     (compatible with Tencent Cloud COS, Alibaba Cloud OSS, Cloudflare R2, MinIO, and AWS S3).
package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Driver interface {
	Name() string
	Put(key, contentType string, r io.Reader) error
	Read(key string) ([]byte, error)
	Delete(key string) error
	SignedGetURL(key string, ttl time.Duration) (string, bool)
	PresignPut(key, contentType string, ttl time.Duration) (string, map[string]string, bool)
}

type Registry struct {
	cfg         config.UploadConfig
	appBaseURL  string
	drivers     map[string]Driver
	defaultName string
}

func NewRegistry(appBaseURL string, up config.UploadConfig, cosCfg config.COSConfig, ossCfg config.OSSConfig) *Registry {
	base := strings.TrimRight(strings.TrimSpace(appBaseURL), "/")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	reg := &Registry{
		cfg:        up,
		appBaseURL: base,
		drivers:    make(map[string]Driver),
	}
	reg.drivers["local"] = &localDriver{
		dir:        up.LocalDir,
		appBaseURL: base,
		linkSecret: up.LinkSecret,
	}
	if cosCfg.Configured() {
		if drv, err := newCOSDriver(cosCfg, ""); err == nil {
			reg.drivers["cos"] = drv
		}
	}
	if ossCfg.Configured() {
		if drv, err := newOSSDriver(ossCfg, ""); err == nil {
			reg.drivers["oss"] = drv
		}
	}
	def := strings.ToLower(strings.TrimSpace(up.Mode))
	if _, ok := reg.drivers[def]; !ok {
		def = "local"
	}
	reg.defaultName = def
	return reg
}

func (r *Registry) DefaultDriverName() string { return r.defaultName }

func (r *Registry) HasDriver(name string) bool {
	_, ok := r.drivers[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

func (r *Registry) Default() Driver {
	return r.drivers[r.defaultName]
}

func (r *Registry) For(name string) (Driver, error) {
	d, ok := r.drivers[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return nil, fmt.Errorf("storage driver %q is not configured", name)
	}
	return d, nil
}

// BuildASCIIObjectKey constructs a collision-free, pure-ASCII object key `{scene}/{yyyyMM}/{phone}/{randHex}.{ext}`
// so cloud object storage signatures never fail on UTF-8 paths.
func BuildASCIIObjectKey(scene, userPhone, randHex, filename string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
	var safeExt strings.Builder
	for i := 0; i < len(ext) && i < 12; i++ {
		ch := ext[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			safeExt.WriteByte(ch)
		}
	}
	suffix := safeExt.String()
	if suffix == "" {
		suffix = "bin"
	}
	return fmt.Sprintf(
		"%s/%s/%s/%s.%s",
		sanitizeASCII(scene, "temp30d"),
		time.Now().Format("200601"),
		sanitizeASCII(userPhone, "guest"),
		sanitizeASCII(randHex, "obj"),
		suffix,
	)
}

func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func sanitizeASCII(raw, fallback string) string {
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			b.WriteByte(ch)
		}
	}
	if b.Len() == 0 {
		return fallback
	}
	return b.String()
}

func validObjectKey(key string) bool {
	return key != "" && !strings.ContainsAny(key, `\:`) && !strings.Contains(key, "..")
}

// ---------------- 1. Local Disk Driver (with Path-Traversal Guard & HMAC Short Links) ----------------

type localDriver struct {
	dir        string
	appBaseURL string
	linkSecret string
}

func (d *localDriver) Name() string { return "local" }

func (d *localDriver) Put(key, _ string, r io.Reader) error {
	p, err := SafeLocalPath(d.dir, key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.Create(p)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r)
	return err
}

func (d *localDriver) Read(key string) ([]byte, error) {
	p, err := SafeLocalPath(d.dir, key)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

func (d *localDriver) Delete(key string) error {
	p, err := SafeLocalPath(d.dir, key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (d *localDriver) signToken(method, key, contentType string, exp int64) string {
	secret := d.linkSecret
	if secret == "" {
		secret = "local-dev-link-secret"
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%s\n%s\n%s\n%d", method, key, contentType, exp)
	return hex.EncodeToString(mac.Sum(nil))
}

func (d *localDriver) VerifySignedLink(method, key, contentType string, exp int64, sig string, now time.Time) bool {
	if !validObjectKey(key) || exp <= now.Unix() {
		return false
	}
	expected := d.signToken(method, key, contentType, exp)
	return hmac.Equal([]byte(expected), []byte(sig))
}

func (d *localDriver) SignedGetURL(key string, ttl time.Duration) (string, bool) {
	if !validObjectKey(key) {
		return "", false
	}
	exp := time.Now().Add(ttl).Unix()
	sig := d.signToken(http.MethodGet, key, "", exp)
	q := url.Values{}
	q.Set("key", key)
	q.Set("exp", strconv.FormatInt(exp, 10))
	q.Set("sig", sig)
	return fmt.Sprintf("%s/api/v1/files/object?%s", d.appBaseURL, q.Encode()), true
}

func (d *localDriver) PresignPut(key, contentType string, ttl time.Duration) (string, map[string]string, bool) {
	if !validObjectKey(key) {
		return "", nil, false
	}
	exp := time.Now().Add(ttl).Unix()
	sig := d.signToken(http.MethodPut, key, contentType, exp)
	q := url.Values{}
	q.Set("key", key)
	q.Set("ct", contentType)
	q.Set("exp", strconv.FormatInt(exp, 10))
	q.Set("sig", sig)
	headers := map[string]string{}
	if contentType != "" {
		headers["Content-Type"] = contentType
	}
	return fmt.Sprintf("%s/api/v1/files/object?%s", d.appBaseURL, q.Encode()), headers, true
}

// VerifyLocalLink verifies a signed local PUT/GET request against the mounted local driver.
func (r *Registry) VerifyLocalLink(method, key, contentType string, exp int64, sig string, now time.Time) bool {
	ld, ok := r.drivers["local"].(*localDriver)
	if !ok {
		return false
	}
	return ld.VerifySignedLink(method, key, contentType, exp, sig, now)
}

func SafeLocalPath(root, key string) (string, error) {
	if !validObjectKey(key) {
		return "", fmt.Errorf("invalid storage key")
	}
	cleanRoot := filepath.Clean(root)
	full := filepath.Join(cleanRoot, filepath.FromSlash(key))
	rel, err := filepath.Rel(cleanRoot, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("storage path escapes root")
	}
	return full, nil
}

// ---------------- 2. Unified S3 V4 Driver (minio-go/v7 for Tencent COS, Alibaba OSS, R2, MinIO, AWS S3) ----------------

const maxS3PresignTTL = 7 * 24 * time.Hour

type s3Driver struct {
	name      string
	bucket    string
	defaultEx time.Duration
	client    *minio.Client
}

func newS3Driver(name, rawEndpoint, accessKey, secretKey, bucket, region string, expireSec int) (*s3Driver, error) {
	hostPort, useSSL, pathStyle := parseS3Endpoint(rawEndpoint)
	reg := strings.TrimSpace(region)
	if reg == "" {
		reg = "us-east-1"
	}
	lookup := minio.BucketLookupDNS
	if pathStyle {
		lookup = minio.BucketLookupPath
	}
	cli, err := minio.New(hostPort, &minio.Options{
		Creds:        credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure:       useSSL,
		Region:       reg,
		BucketLookup: lookup,
	})
	if err != nil {
		return nil, err
	}
	defTTL := time.Duration(expireSec) * time.Second
	if defTTL <= 0 {
		defTTL = time.Hour
	}
	return &s3Driver{
		name:      name,
		bucket:    strings.TrimSpace(bucket),
		defaultEx: defTTL,
		client:    cli,
	}, nil
}

func newCOSDriver(cfg config.COSConfig, endpointOverride string) (*s3Driver, error) {
	ep := strings.TrimSpace(endpointOverride)
	if ep == "" {
		ep = fmt.Sprintf("https://cos.%s.myqcloud.com", strings.TrimSpace(cfg.Region))
	}
	return newS3Driver("cos", ep, cfg.SecretID, cfg.SecretKey, cfg.Bucket, cfg.Region, cfg.ExpireSeconds)
}

func newOSSDriver(cfg config.OSSConfig, endpointOverride string) (*s3Driver, error) {
	ep := strings.TrimSpace(endpointOverride)
	if ep == "" {
		ep = strings.TrimSpace(cfg.Endpoint)
	}
	reg := inferOSSRegion(cfg.Endpoint)
	return newS3Driver("oss", ep, cfg.AccessKeyID, cfg.AccessKeySecret, cfg.Bucket, reg, cfg.ExpireSeconds)
}

func parseS3Endpoint(raw string) (hostPort string, useSSL bool, pathStyle bool) {
	trimmed := strings.TrimSpace(raw)
	useSSL = true
	if strings.HasPrefix(trimmed, "http://") {
		useSSL = false
		trimmed = strings.TrimPrefix(trimmed, "http://")
	} else if strings.HasPrefix(trimmed, "https://") {
		useSSL = true
		trimmed = strings.TrimPrefix(trimmed, "https://")
	}
	hostPort = strings.TrimRight(trimmed, "/")
	if idx := strings.IndexByte(hostPort, '/'); idx > 0 {
		hostPort = hostPort[:idx]
	}
	hostOnly := hostPort
	if h, _, err := net.SplitHostPort(hostPort); err == nil {
		hostOnly = h
	}
	// Use path-style addressing for IP/localhost endpoints (e.g. MinIO or httptest); virtual-hosted for cloud domains.
	if net.ParseIP(hostOnly) != nil || strings.EqualFold(hostOnly, "localhost") {
		pathStyle = true
	}
	return hostPort, useSSL, pathStyle
}

func inferOSSRegion(endpoint string) string {
	h := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(endpoint), "https://"), "http://")
	if parts := strings.Split(h, "."); len(parts) > 0 && parts[0] != "" {
		return strings.TrimPrefix(parts[0], "oss-")
	}
	return "cn-hangzhou"
}

func (d *s3Driver) clampTTL(ttl time.Duration) time.Duration {
	if ttl <= 0 {
		ttl = d.defaultEx
	}
	if ttl > maxS3PresignTTL {
		return maxS3PresignTTL
	}
	return ttl
}

func (d *s3Driver) Name() string { return d.name }

func (d *s3Driver) Put(key, contentType string, r io.Reader) error {
	if !validObjectKey(key) {
		return fmt.Errorf("invalid storage key")
	}
	raw, err := io.ReadAll(io.LimitReader(r, 200<<20))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	_, err = d.client.PutObject(ctx, d.bucket, key, bytes.NewReader(raw), int64(len(raw)), minio.PutObjectOptions{
		ContentType:          contentType,
		DisableContentSha256: true,
	})
	return err
}

func (d *s3Driver) Read(key string) ([]byte, error) {
	if !validObjectKey(key) {
		return nil, fmt.Errorf("invalid storage key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	obj, err := d.client.GetObject(ctx, d.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer obj.Close()
	return io.ReadAll(io.LimitReader(obj, 200<<20))
}

func (d *s3Driver) Delete(key string) error {
	if !validObjectKey(key) {
		return fmt.Errorf("invalid storage key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return d.client.RemoveObject(ctx, d.bucket, key, minio.RemoveObjectOptions{})
}

func (d *s3Driver) SignedGetURL(key string, ttl time.Duration) (string, bool) {
	if !validObjectKey(key) {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u, err := d.client.PresignedGetObject(ctx, d.bucket, key, d.clampTTL(ttl), nil)
	if err != nil || u == nil {
		return "", false
	}
	return u.String(), true
}

func (d *s3Driver) PresignPut(key, contentType string, ttl time.Duration) (string, map[string]string, bool) {
	if !validObjectKey(key) {
		return "", nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u, err := d.client.PresignedPutObject(ctx, d.bucket, key, d.clampTTL(ttl))
	if err != nil || u == nil {
		return "", nil, false
	}
	headers := map[string]string{}
	if contentType != "" {
		headers["Content-Type"] = contentType
	}
	return u.String(), headers, true
}
