package config

import (
	"bufio"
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

type WeChatPayConfig struct {
	AppID                string
	MchID                string
	SerialNo             string
	PrivateKeyPEM        string
	APIv3Key             string
	PlatformPublicKeyPEM string
	NotifyURL            string
	APIBaseURL           string
}

func (w WeChatPayConfig) Configured() bool {
	return strings.TrimSpace(w.AppID) != "" &&
		strings.TrimSpace(w.MchID) != "" &&
		strings.TrimSpace(w.SerialNo) != "" &&
		strings.TrimSpace(w.PrivateKeyPEM) != "" &&
		strings.TrimSpace(w.PlatformPublicKeyPEM) != "" &&
		len(strings.TrimSpace(w.APIv3Key)) == 32
}

type AlipayConfig struct {
	AppID              string
	PrivateKeyPEM      string
	AlipayPublicKeyPEM string
	NotifyURL          string
	ReturnURL          string
	GatewayURL         string
	ProductMode        string // page (default: alipay.trade.page.pay) | precreate (alipay.trade.precreate)
	AppBaseURL         string
	CashierSignSecret  string
}

func (a AlipayConfig) Configured() bool {
	return strings.TrimSpace(a.AppID) != "" &&
		strings.TrimSpace(a.PrivateKeyPEM) != "" &&
		strings.TrimSpace(a.AlipayPublicKeyPEM) != ""
}

type ZPayConfig struct {
	PID       string
	Key       string
	APIBase   string   // default https://zpayz.cn
	Channels  []string // e.g. ["alipay", "wxpay"]
	CID       string   // optional channel ID filter
	NotifyURL string
}

func (z ZPayConfig) Configured() bool {
	return strings.TrimSpace(z.PID) != "" && strings.TrimSpace(z.Key) != ""
}

func (z ZPayConfig) SupportsType(payType string) bool {
	if !z.Configured() {
		return false
	}
	if len(z.Channels) == 0 {
		return payType == "alipay" || payType == "wxpay"
	}
	for _, ch := range z.Channels {
		switch strings.ToLower(strings.TrimSpace(ch)) {
		case "alipay", "alipay_qr":
			if payType == "alipay" {
				return true
			}
		case "wxpay", "wechat", "wechat_native":
			if payType == "wxpay" {
				return true
			}
		}
	}
	return false
}

type SMTPConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string
}

func (s SMTPConfig) Configured() bool {
	return strings.TrimSpace(s.Host) != "" && s.Port > 0 && strings.TrimSpace(s.From) != ""
}

type ModerationConfig struct {
	APIURL string
	APIKey string
}

func (m ModerationConfig) Configured() bool {
	return strings.TrimSpace(m.APIURL) != ""
}

type Config struct {
	AppEnv                string
	HTTPAddr              string
	AppBaseURL            string
	TrustedProxies        []string
	SiteDistPath          string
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
	WeChatPay             WeChatPayConfig
	Alipay                AlipayConfig
	ZPay                  ZPayConfig
	SMTP                  SMTPConfig
	Moderation            ModerationConfig
}

func Load() Config {
	cfg, err := LoadFromEnv()
	if err != nil {
		panic(err)
	}
	return *cfg
}

func loadDotEnvFile(filePath string) {
	f, err := os.Open(filePath)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	// Allow long RSA2 PEM lines up to 64 KB
	scanner.Buffer(make([]byte, 0, 16*1024), 64*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		} else if strings.HasPrefix(val, "#") {
			val = ""
		} else if hashIdx := strings.Index(val, " #"); hashIdx >= 0 {
			val = strings.TrimSpace(val[:hashIdx])
		}
		if key != "" {
			if _, exists := os.LookupEnv(key); !exists {
				_ = os.Setenv(key, val)
			}
		}
	}
}

func LoadFromEnv() (*Config, error) {
	for _, candidate := range []string{".env.local", ".env", "../.env.local", "../.env"} {
		loadDotEnvFile(candidate)
	}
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

	trustedProxies := parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))

	adminPassDefault := "Admin@2026"
	initUserPassDefault := "User@2026"
	if isProd {
		adminPassDefault = ""
		initUserPassDefault = ""
	}
	adminPass := getEnv("ADMIN_PASSWORD", adminPassDefault)
	initUserPass := getEnv("INIT_USER_PASSWORD", initUserPassDefault)

	return &Config{
		AppEnv:                appEnv,
		HTTPAddr:              getEnv("HTTP_ADDR", ":8080"),
		AppBaseURL:            appBaseURL,
		TrustedProxies:        trustedProxies,
		SiteDistPath:          strings.TrimSpace(os.Getenv("SITE_DIST_PATH")),
		SPADistPath:           strings.TrimSpace(os.Getenv("SPA_DIST_PATH")),
		DatabaseDSN:           getEnv("DATABASE_DSN", os.Getenv("POSTGRES_DSN")),
		RedisAddr:             strings.TrimSpace(os.Getenv("REDIS_ADDR")),
		RedisPassword:         os.Getenv("REDIS_PASSWORD"),
		RedisDB:               getEnvIntZero("REDIS_DB", 0),
		JWTSecret:             jwtSecret,
		MasterAESKeyHex:       masterHex,
		EntitlementEd25519Hex: ed25519Hex,
		AdminPhone:            getEnv("ADMIN_PHONE", "13800000000"),
		AdminPassword:         adminPass,
		AdminName:             getEnv("ADMIN_NAME", "系统管理员"),
		InitUserPhone:         getEnv("INIT_USER_PHONE", "13800138000"),
		InitUserPassword:      initUserPass,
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
		WeChatPay: WeChatPayConfig{
			AppID:                strings.TrimSpace(os.Getenv("WECHAT_PAY_APP_ID")),
			MchID:                strings.TrimSpace(os.Getenv("WECHAT_PAY_MCH_ID")),
			SerialNo:             strings.TrimSpace(os.Getenv("WECHAT_PAY_SERIAL_NO")),
			PrivateKeyPEM:        strings.ReplaceAll(strings.TrimSpace(os.Getenv("WECHAT_PAY_PRIVATE_KEY_PEM")), `\n`, "\n"),
			APIv3Key:             strings.TrimSpace(os.Getenv("WECHAT_PAY_APIV3_KEY")),
			PlatformPublicKeyPEM: strings.ReplaceAll(strings.TrimSpace(os.Getenv("WECHAT_PAY_PLATFORM_PUBLIC_KEY_PEM")), `\n`, "\n"),
			NotifyURL:            getEnv("WECHAT_PAY_NOTIFY_URL", appBaseURL+"/api/v1/webhooks/payment/wechat"),
			APIBaseURL:           getEnv("WECHAT_PAY_API_BASE", "https://api.mch.weixin.qq.com"),
		},
		Alipay: AlipayConfig{
			AppID:              strings.TrimSpace(os.Getenv("ALIPAY_APP_ID")),
			PrivateKeyPEM:      strings.ReplaceAll(strings.TrimSpace(getEnv("ALIPAY_PRIVATE_KEY_PEM", os.Getenv("ALIPAY_PRIVATE_KEY"))), `\n`, "\n"),
			AlipayPublicKeyPEM: strings.ReplaceAll(strings.TrimSpace(getEnv("ALIPAY_PUBLIC_KEY_PEM", os.Getenv("ALIPAY_PUBLIC_KEY"))), `\n`, "\n"),
			NotifyURL:          getEnv("ALIPAY_NOTIFY_URL", appBaseURL+"/api/v1/webhooks/payment/alipay"),
			ReturnURL:          getEnv("ALIPAY_RETURN_URL", appBaseURL+"/api/v1/billing/alipay/return"),
			GatewayURL:         getEnv("ALIPAY_GATEWAY_URL", "https://openapi.alipay.com/gateway.do"),
			ProductMode:        strings.ToLower(getEnv("ALIPAY_PRODUCT_MODE", "page")),
			AppBaseURL:         appBaseURL,
			CashierSignSecret:  linkSecret,
		},
		ZPay: loadZPayConfig(appBaseURL),
		SMTP: SMTPConfig{
			Host:     strings.TrimSpace(os.Getenv("SMTP_HOST")),
			Port:     getEnvInt("SMTP_PORT", 465),
			User:     strings.TrimSpace(os.Getenv("SMTP_USER")),
			Password: os.Getenv("SMTP_PASS"),
			From:     getEnv("SMTP_FROM", strings.TrimSpace(os.Getenv("SMTP_USER"))),
		},
		Moderation: ModerationConfig{
			APIURL: strings.TrimSpace(os.Getenv("MODERATION_API_URL")),
			APIKey: strings.TrimSpace(os.Getenv("MODERATION_API_KEY")),
		},
	}, nil
}

func loadZPayConfig(appBaseURL string) ZPayConfig {
	pid := getEnv("ZPAY_PID", os.Getenv("EPAY_PID"))
	key := getEnv("ZPAY_KEY", os.Getenv("EPAY_KEY"))
	rawBase := getEnv("ZPAY_API_BASE", getEnv("EPAY_API_BASE", "https://zpayz.cn"))
	rawBase = strings.TrimRight(strings.TrimSpace(rawBase), "/")
	rawBase = strings.TrimSuffix(rawBase, "/mapi.php")
	rawBase = strings.TrimSuffix(rawBase, "/submit.php")
	rawBase = strings.TrimSuffix(rawBase, "/api.php")
	if rawBase == "" {
		rawBase = "https://zpayz.cn"
	}

	rawChannels := getEnv("ZPAY_CHANNELS", getEnv("EPAY_CHANNELS", "alipay,wxpay"))
	channels := make([]string, 0, 2)
	for _, item := range strings.Split(rawChannels, ",") {
		if clean := strings.ToLower(strings.TrimSpace(item)); clean != "" {
			channels = append(channels, clean)
		}
	}

	return ZPayConfig{
		PID:       strings.TrimSpace(pid),
		Key:       strings.TrimSpace(key),
		APIBase:   rawBase,
		Channels:  channels,
		CID:       strings.TrimSpace(getEnv("ZPAY_CID", os.Getenv("EPAY_CID"))),
		NotifyURL: getEnv("ZPAY_NOTIFY_URL", getEnv("EPAY_NOTIFY_URL", appBaseURL+"/api/v1/webhooks/payment/zpay")),
	}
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

func parseTrustedProxies(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []string{"127.0.0.1", "::1"}
	}
	parts := strings.Split(trimmed, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if clean := strings.TrimSpace(p); clean != "" {
			out = append(out, clean)
		}
	}
	if len(out) == 0 {
		return []string{"127.0.0.1", "::1"}
	}
	return out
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
