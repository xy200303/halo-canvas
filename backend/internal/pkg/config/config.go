package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type UploadConfig struct {
	Mode         string // local | cos | oss
	LocalDir     string
	MaxFileSize  int64
	PreviewTTL   int // seconds (default 5h = 18000s)
	SignedURLTTL int // seconds (default 900s)
	LinkSecret   string
}

type COSConfig struct {
	SecretID      string
	SecretKey     string
	Bucket        string // bucketname-appid
	Region        string
	ExpireSeconds int
}

func (c COSConfig) Configured() bool {
	return c.SecretID != "" && c.SecretKey != "" && c.Bucket != "" && c.Region != ""
}

type OSSConfig struct {
	AccessKeyID     string
	AccessKeySecret string
	Bucket          string
	Endpoint        string // e.g. oss-cn-hangzhou.aliyuncs.com
	ExpireSeconds   int
}

func (o OSSConfig) Configured() bool {
	return o.AccessKeyID != "" && o.AccessKeySecret != "" && o.Bucket != "" && o.Endpoint != ""
}

type SMSConfig struct {
	Enabled    bool
	SecretID   string
	SecretKey  string
	SdkAppID   string
	SignName   string
	TemplateID string
	Region     string
}

func (s SMSConfig) Configured() bool {
	return s.Enabled &&
		s.SecretID != "" &&
		s.SecretKey != "" &&
		s.SdkAppID != "" &&
		s.SignName != "" &&
		s.TemplateID != ""
}

type WeChatWebConfig struct {
	AppID       string
	AppSecret   string
	RedirectURI string
}

func (w WeChatWebConfig) Configured() bool {
	return strings.TrimSpace(w.AppID) != "" && strings.TrimSpace(w.AppSecret) != ""
}

type WeChatAppConfig struct {
	AppID     string
	AppSecret string
}

func (w WeChatAppConfig) Configured() bool {
	return strings.TrimSpace(w.AppID) != "" && strings.TrimSpace(w.AppSecret) != ""
}

type Config struct {
	AppEnv                string
	HTTPAddr              string
	AppBaseURL            string
	SPADistPath           string
	DatabaseDSN           string
	RedisAddr             string
	RedisPassword         string
	RedisDB               int
	JWTSecret             string
	MasterAESKeyHex       string
	EntitlementEd25519Hex string
	AdminPhone            string
	AdminPassword         string
	AdminName             string
	InitUserPhone         string
	InitUserPassword      string
	InitUserName          string
	Upload                UploadConfig
	COS                   COSConfig
	OSS                   OSSConfig
	SMS                   SMSConfig
	WeChatWeb             WeChatWebConfig
	WeChatApp             WeChatAppConfig
}

func Load() Config {
	cfg, err := LoadFromEnv()
	if err != nil {
		panic(err)
	}
	return *cfg
}

func LoadFromEnv() (*Config, error) {
	appEnv := getEnv("APP_ENV", "dev")
	isProd := appEnv == "prod" || appEnv == "production"

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if jwtSecret == "" {
		if isProd {
			return nil, fmt.Errorf("JWT_SECRET is required in production")
		}
		jwtSecret = "dev-only-halocanvas-jwt-secret-key-at-least-32b"
	}

	masterHex, err := resolveMasterKeyHex(os.Getenv("CRYPTO_MASTER_KEY"), jwtSecret, isProd)
	if err != nil {
		return nil, err
	}

	ed25519Hex, err := resolveEd25519Hex(os.Getenv("ENTITLEMENT_ED25519_SEED"), isProd)
	if err != nil {
		return nil, err
	}

	linkSecret := strings.TrimSpace(os.Getenv("FILE_LINK_SECRET"))
	if linkSecret == "" {
		linkSecret = jwtSecret
	}

	appBaseURL := strings.TrimRight(getEnv("APP_BASE_URL", "http://127.0.0.1:8080"), "/")

	cosCfg := COSConfig{
		SecretID:      strings.TrimSpace(os.Getenv("COS_SECRET_ID")),
		SecretKey:     strings.TrimSpace(os.Getenv("COS_SECRET_KEY")),
		Bucket:        strings.TrimSpace(os.Getenv("COS_BUCKET")),
		Region:        getEnv("COS_REGION", "ap-guangzhou"),
		ExpireSeconds: getEnvInt("COS_EXPIRE_SECONDS", 3600),
	}
	ossCfg := OSSConfig{
		AccessKeyID:     strings.TrimSpace(os.Getenv("OSS_ACCESS_KEY_ID")),
		AccessKeySecret: strings.TrimSpace(os.Getenv("OSS_ACCESS_KEY_SECRET")),
		Bucket:          strings.TrimSpace(os.Getenv("OSS_BUCKET")),
		Endpoint:        getEnv("OSS_ENDPOINT", "oss-cn-hangzhou.aliyuncs.com"),
		ExpireSeconds:   getEnvInt("OSS_EXPIRE_SECONDS", 3600),
	}

	// Auto-select storage mode from configured env credentials when UPLOAD_MODE / STORAGE_DRIVER is not explicitly set
	uploadMode := strings.ToLower(strings.TrimSpace(getEnv("UPLOAD_MODE", os.Getenv("STORAGE_DRIVER"))))
	if uploadMode == "" {
		switch {
		case cosCfg.Configured():
			uploadMode = "cos"
		case ossCfg.Configured():
			uploadMode = "oss"
		default:
			uploadMode = "local"
		}
	}

	// Auto-enable Tencent SMS whenever its 5 credentials are present in .env (unless explicitly disabled via TENCENT_SMS_ENABLED=false)
	smsSecretID := strings.TrimSpace(os.Getenv("TENCENT_SMS_SECRET_ID"))
	smsSecretKey := strings.TrimSpace(os.Getenv("TENCENT_SMS_SECRET_KEY"))
	smsAppID := strings.TrimSpace(os.Getenv("TENCENT_SMS_SDK_APP_ID"))
	smsSign := strings.TrimSpace(os.Getenv("TENCENT_SMS_SIGN_NAME"))
	smsTpl := strings.TrimSpace(os.Getenv("TENCENT_SMS_TEMPLATE_ID"))
	smsHasCreds := smsSecretID != "" && smsSecretKey != "" && smsAppID != "" && smsSign != "" && smsTpl != ""
	smsRawFlag := strings.TrimSpace(os.Getenv("TENCENT_SMS_ENABLED"))
	smsEnabled := smsHasCreds && !strings.EqualFold(smsRawFlag, "false")

	return &Config{
		AppEnv:                appEnv,
		HTTPAddr:              getEnv("HTTP_ADDR", ":8080"),
		AppBaseURL:            appBaseURL,
		SPADistPath:           strings.TrimSpace(os.Getenv("SPA_DIST_PATH")),
		DatabaseDSN:           getEnv("DATABASE_DSN", os.Getenv("POSTGRES_DSN")),
		RedisAddr:             getEnv("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:         os.Getenv("REDIS_PASSWORD"),
		RedisDB:               getEnvIntZero("REDIS_DB", 0),
		JWTSecret:             jwtSecret,
		MasterAESKeyHex:       masterHex,
		EntitlementEd25519Hex: ed25519Hex,
		AdminPhone:            getEnv("ADMIN_PHONE", "13800000000"),
		AdminPassword:         getEnv("ADMIN_PASSWORD", "Admin@2026"),
		AdminName:             getEnv("ADMIN_NAME", "系统管理员"),
		InitUserPhone:         getEnv("INIT_USER_PHONE", "13800138000"),
		InitUserPassword:      getEnv("INIT_USER_PASSWORD", "User@2026"),
		InitUserName:          getEnv("INIT_USER_NAME", "默认创作者"),
		Upload: UploadConfig{
			Mode:         uploadMode,
			LocalDir:     getEnv("UPLOAD_LOCAL_DIR", getEnv("STORAGE_LOCAL_DIR", "./tmp/storage")),
			MaxFileSize:  getEnvInt64("UPLOAD_MAX_FILE_SIZE", 100<<20),
			PreviewTTL:   getEnvInt("UPLOAD_PREVIEW_TTL", 18000),
			SignedURLTTL: getEnvInt("UPLOAD_LINK_TTL", 900),
			LinkSecret:   linkSecret,
		},
		COS: cosCfg,
		OSS: ossCfg,
		SMS: SMSConfig{
			Enabled:    smsEnabled,
			SecretID:   smsSecretID,
			SecretKey:  smsSecretKey,
			SdkAppID:   smsAppID,
			SignName:   smsSign,
			TemplateID: smsTpl,
			Region:     getEnv("TENCENT_SMS_REGION", "ap-guangzhou"),
		},
		WeChatWeb: WeChatWebConfig{
			AppID:       strings.TrimSpace(getEnv("WECHAT_WEB_APP_ID", os.Getenv("WECHAT_OPEN_APP_ID"))),
			AppSecret:   strings.TrimSpace(getEnv("WECHAT_WEB_APP_SECRET", os.Getenv("WECHAT_OPEN_APP_SECRET"))),
			RedirectURI: strings.TrimSpace(getEnv("WECHAT_WEB_REDIRECT_URI", os.Getenv("WECHAT_OPEN_REDIRECT_URI"))),
		},
		WeChatApp: WeChatAppConfig{
			AppID:     strings.TrimSpace(os.Getenv("WECHAT_APP_APP_ID")),
			AppSecret: strings.TrimSpace(os.Getenv("WECHAT_APP_APP_SECRET")),
		},
	}, nil
}

func resolveMasterKeyHex(rawHex, fallbackSeed string, isProd bool) (string, error) {
	trimmed := strings.TrimSpace(rawHex)
	if trimmed != "" {
		decoded, err := hex.DecodeString(trimmed)
		if err != nil || len(decoded) != 32 {
			return "", fmt.Errorf("CRYPTO_MASTER_KEY must be 64 hex chars (32 bytes)")
		}
		return trimmed, nil
	}
	if isProd {
		return "", fmt.Errorf("CRYPTO_MASTER_KEY is required in production")
	}
	sum := sha256.Sum256([]byte("halocanvas-master-key:" + fallbackSeed))
	return hex.EncodeToString(sum[:]), nil
}

func resolveEd25519Hex(rawHex string, isProd bool) (string, error) {
	trimmed := strings.TrimSpace(rawHex)
	if trimmed != "" {
		decoded, err := hex.DecodeString(trimmed)
		if err != nil || len(decoded) != 32 {
			return "", fmt.Errorf("ENTITLEMENT_ED25519_SEED must be 64 hex chars (32 bytes)")
		}
		return trimmed, nil
	}
	if isProd {
		return "", fmt.Errorf("ENTITLEMENT_ED25519_SEED is required in production")
	}
	return "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210", nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

func getEnvIntZero(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return fallback
}

func getEnvInt64(key string, fallback int64) int64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}
