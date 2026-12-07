// Package storage implements the unified multi-driver object storage registry (local | cos | oss)
// using pure Go standard library signatures (zero heavy cloud SDK dependencies):
//  1. `local` driver is ALWAYS mounted with strict path-traversal guards and HMAC-signed local URLs.
//  2. `cos` driver implements Tencent Cloud COS `q-sign-algorithm=sha1` signing.
//  3. `oss` driver implements Alibaba Cloud OSS V1 `HMAC-SHA1` query/URL signing.
package storage

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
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
		reg.drivers["cos"] = newCOSDriver(cosCfg, "")
	}
	if ossCfg.Configured() {
		reg.drivers["oss"] = newOSSDriver(ossCfg, "")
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
// so Tencent COS and Alibaba OSS signatures never fail on UTF-8 paths.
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

// ---------------- 2. Tencent Cloud COS Driver (Stdlib q-sign-algorithm=sha1) ----------------

type cosDriver struct {
	secretID        string
	secretKey       string
	bucket          string
	region          string
	expireSec       int
	endpointBaseURL string // optional override for testing
	httpc           *http.Client
}

func newCOSDriver(cfg config.COSConfig, endpointBaseURL string) *cosDriver {
	exp := cfg.ExpireSeconds
	if exp <= 0 {
		exp = 3600
	}
	return &cosDriver{
		secretID:        cfg.SecretID,
		secretKey:       cfg.SecretKey,
		bucket:          cfg.Bucket,
		region:          cfg.Region,
		expireSec:       exp,
		endpointBaseURL: strings.TrimRight(endpointBaseURL, "/"),
		httpc:           &http.Client{Timeout: 20 * time.Second},
	}
}

func (d *cosDriver) Name() string { return "cos" }

func (d *cosDriver) host() string {
	if d.endpointBaseURL != "" {
		if u, err := url.Parse(d.endpointBaseURL); err == nil && u.Host != "" {
			return u.Host
		}
	}
	return fmt.Sprintf("%s.cos.%s.myqcloud.com", d.bucket, d.region)
}

func (d *cosDriver) objectURL(key string) *url.URL {
	cleanPath := "/" + strings.TrimPrefix(key, "/")
	if d.endpointBaseURL != "" {
		if u, err := url.Parse(d.endpointBaseURL); err == nil {
			u.Path = strings.TrimRight(u.Path, "/") + cleanPath
			return u
		}
	}
	return &url.URL{
		Scheme: "https",
		Host:   d.host(),
		Path:   cleanPath,
	}
}

func (d *cosDriver) SignedGetURL(key string, ttl time.Duration) (string, bool) {
	if !validObjectKey(key) || d.secretID == "" || d.secretKey == "" {
		return "", false
	}
	u := d.objectURL(key)
	now := time.Now()
	u.RawQuery = d.signQuery(http.MethodGet, u.EscapedPath(), now, now.Add(ttl)).Encode()
	return u.String(), true
}

func (d *cosDriver) PresignPut(key, contentType string, ttl time.Duration) (string, map[string]string, bool) {
	if !validObjectKey(key) || d.secretID == "" || d.secretKey == "" {
		return "", nil, false
	}
	u := d.objectURL(key)
	now := time.Now()
	u.RawQuery = d.signQuery(http.MethodPut, u.EscapedPath(), now, now.Add(ttl)).Encode()
	headers := map[string]string{}
	if contentType != "" {
		headers["Content-Type"] = contentType
	}
	return u.String(), headers, true
}

func (d *cosDriver) Put(key, contentType string, r io.Reader) error {
	putURL, headers, ok := d.PresignPut(key, contentType, time.Duration(d.expireSec)*time.Second)
	if !ok {
		return fmt.Errorf("invalid COS key or credentials")
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPut, putURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := d.httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("COS put failed: %s %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (d *cosDriver) Read(key string) ([]byte, error) {
	getURL, ok := d.SignedGetURL(key, time.Duration(d.expireSec)*time.Second)
	if !ok {
		return nil, fmt.Errorf("invalid COS key")
	}
	resp, err := d.httpc.Get(getURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return nil, fmt.Errorf("COS read failed: %s %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return io.ReadAll(io.LimitReader(resp.Body, 100<<20))
}

func (d *cosDriver) Delete(key string) error {
	if !validObjectKey(key) {
		return fmt.Errorf("invalid COS key")
	}
	u := d.objectURL(key)
	now := time.Now()
	u.RawQuery = d.signQuery(http.MethodDelete, u.EscapedPath(), now, now.Add(5*time.Minute)).Encode()
	req, err := http.NewRequest(http.MethodDelete, u.String(), nil)
	if err != nil {
		return err
	}
	resp, err := d.httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("COS delete failed: %s", resp.Status)
	}
	return nil
}

func (d *cosDriver) signQuery(method, escapedPath string, start, end time.Time) url.Values {
	keyTime := fmt.Sprintf("%d;%d", start.Unix(), end.Unix())
	signKeyMac := hmac.New(sha1.New, []byte(d.secretKey))
	_, _ = signKeyMac.Write([]byte(keyTime))
	signKey := hex.EncodeToString(signKeyMac.Sum(nil))

	headers := map[string]string{"host": d.host()}
	headerKeys := make([]string, 0, len(headers))
	for k := range headers {
		headerKeys = append(headerKeys, k)
	}
	sort.Strings(headerKeys)

	var headerList, headerString strings.Builder
	for i, k := range headerKeys {
		if i > 0 {
			headerList.WriteByte(';')
			headerString.WriteByte('&')
		}
		headerList.WriteString(k)
		headerString.WriteString(k)
		headerString.WriteByte('=')
		headerString.WriteString(url.QueryEscape(headers[k]))
	}

	httpString := fmt.Sprintf("%s\n%s\n\n%s\n", strings.ToLower(method), escapedPath, headerString.String())
	httpHash := sha1.Sum([]byte(httpString))
	stringToSign := fmt.Sprintf("sha1\n%s\n%s\n", keyTime, hex.EncodeToString(httpHash[:]))

	sigMac := hmac.New(sha1.New, []byte(signKey))
	_, _ = sigMac.Write([]byte(stringToSign))
	signature := hex.EncodeToString(sigMac.Sum(nil))

	q := url.Values{}
	q.Set("q-sign-algorithm", "sha1")
	q.Set("q-ak", d.secretID)
	q.Set("q-sign-time", keyTime)
	q.Set("q-key-time", keyTime)
	q.Set("q-header-list", headerList.String())
	q.Set("q-url-param-list", "")
	q.Set("q-signature", signature)
	return q
}

// ---------------- 3. Alibaba Cloud OSS Driver (Stdlib HMAC-SHA1 V1 Signature) ----------------

type ossDriver struct {
	accessKeyID     string
	accessKeySecret string
	bucket          string
	endpoint        string
	expireSec       int
	endpointBaseURL string // optional override for testing
	httpc           *http.Client
}

func newOSSDriver(cfg config.OSSConfig, endpointBaseURL string) *ossDriver {
	exp := cfg.ExpireSeconds
	if exp <= 0 {
		exp = 3600
	}
	cleanEp := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(cfg.Endpoint), "https://"), "http://")
	cleanEp = strings.TrimRight(cleanEp, "/")
	return &ossDriver{
		accessKeyID:     cfg.AccessKeyID,
		accessKeySecret: cfg.AccessKeySecret,
		bucket:          cfg.Bucket,
		endpoint:        cleanEp,
		expireSec:       exp,
		endpointBaseURL: strings.TrimRight(endpointBaseURL, "/"),
		httpc:           &http.Client{Timeout: 20 * time.Second},
	}
}

func (d *ossDriver) Name() string { return "oss" }

func (d *ossDriver) objectURL(key string) *url.URL {
	cleanPath := "/" + strings.TrimPrefix(key, "/")
	if d.endpointBaseURL != "" {
		if u, err := url.Parse(d.endpointBaseURL); err == nil {
			u.Path = strings.TrimRight(u.Path, "/") + cleanPath
			return u
		}
	}
	return &url.URL{
		Scheme: "https",
		Host:   fmt.Sprintf("%s.%s", d.bucket, d.endpoint),
		Path:   cleanPath,
	}
}

func (d *ossDriver) signURL(method, key, contentType string, expiresUnix int64) string {
	cleanKey := strings.TrimPrefix(key, "/")
	canonicalResource := fmt.Sprintf("/%s/%s", d.bucket, cleanKey)
	stringToSign := fmt.Sprintf("%s\n\n%s\n%d\n%s", strings.ToUpper(method), contentType, expiresUnix, canonicalResource)
	mac := hmac.New(sha1.New, []byte(d.accessKeySecret))
	_, _ = mac.Write([]byte(stringToSign))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	u := d.objectURL(cleanKey)
	q := url.Values{}
	q.Set("OSSAccessKeyId", d.accessKeyID)
	q.Set("Expires", strconv.FormatInt(expiresUnix, 10))
	q.Set("Signature", sig)
	u.RawQuery = q.Encode()
	return u.String()
}

func (d *ossDriver) SignedGetURL(key string, ttl time.Duration) (string, bool) {
	if !validObjectKey(key) || d.accessKeyID == "" || d.accessKeySecret == "" {
		return "", false
	}
	exp := time.Now().Add(ttl).Unix()
	return d.signURL(http.MethodGet, key, "", exp), true
}

func (d *ossDriver) PresignPut(key, contentType string, ttl time.Duration) (string, map[string]string, bool) {
	if !validObjectKey(key) || d.accessKeyID == "" || d.accessKeySecret == "" {
		return "", nil, false
	}
	exp := time.Now().Add(ttl).Unix()
	headers := map[string]string{}
	if contentType != "" {
		headers["Content-Type"] = contentType
	}
	return d.signURL(http.MethodPut, key, contentType, exp), headers, true
}

func (d *ossDriver) Put(key, contentType string, r io.Reader) error {
	putURL, headers, ok := d.PresignPut(key, contentType, time.Duration(d.expireSec)*time.Second)
	if !ok {
		return fmt.Errorf("invalid OSS key or credentials")
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPut, putURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := d.httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("OSS put failed: %s %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (d *ossDriver) Read(key string) ([]byte, error) {
	getURL, ok := d.SignedGetURL(key, time.Duration(d.expireSec)*time.Second)
	if !ok {
		return nil, fmt.Errorf("invalid OSS key")
	}
	resp, err := d.httpc.Get(getURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return nil, fmt.Errorf("OSS read failed: %s %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return io.ReadAll(io.LimitReader(resp.Body, 100<<20))
}

func (d *ossDriver) Delete(key string) error {
	if !validObjectKey(key) {
		return fmt.Errorf("invalid OSS key")
	}
	exp := time.Now().Add(5 * time.Minute).Unix()
	delURL := d.signURL(http.MethodDelete, key, "", exp)
	req, err := http.NewRequest(http.MethodDelete, delURL, nil)
	if err != nil {
		return err
	}
	resp, err := d.httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("OSS delete failed: %s", resp.Status)
	}
	return nil
}
