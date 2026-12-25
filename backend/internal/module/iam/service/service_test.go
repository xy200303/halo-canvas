package service_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	"halo-canvas/internal/infrastructure/sms"
	billingcontract "halo-canvas/internal/module/billing/contract"
	iamclient "halo-canvas/internal/module/iam/client"
	iammodel "halo-canvas/internal/module/iam/model"
	iamservice "halo-canvas/internal/module/iam/service"
	systemcontract "halo-canvas/internal/module/system/contract"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

type fakeSettings struct{}

func (fakeSettings) GetSystemSettings(context.Context) systemcontract.SystemSettings {
	return systemcontract.SystemSettings{
		NewUserWelcomeYuan: decimal.RequireFromString("1.00"),
	}
}

type fakeBilling struct {
	billingcontract.Service
	mu         sync.Mutex
	wallets    map[string]decimal.Decimal
	paidUserID map[string]bool
}

func newFakeBilling() *fakeBilling {
	return &fakeBilling{
		wallets:    make(map[string]decimal.Decimal),
		paidUserID: make(map[string]bool),
	}
}

func (f *fakeBilling) EnsureWallet(_ context.Context, userID string) (*billingcontract.WalletSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.wallets[userID]; !ok {
		f.wallets[userID] = decimal.Zero
	}
	bal := f.wallets[userID]
	return &billingcontract.WalletSummary{UserID: userID, Balance: bal, Available: bal}, nil
}

func (f *fakeBilling) GrantWelcomeOnce(_ context.Context, userID string, amountYuan decimal.Decimal) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wallets[userID] = f.wallets[userID].Add(amountYuan)
	return true, nil
}

func (f *fakeBilling) HasPaidHistory(_ context.Context, userID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.paidUserID[userID], nil
}

func (f *fakeBilling) AdjustWalletAdmin(_ context.Context, _, targetUserID string, deltaYuan decimal.Decimal, _ string) (*billingcontract.WalletSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wallets[targetUserID] = f.wallets[targetUserID].Add(deltaYuan)
	bal := f.wallets[targetUserID]
	return &billingcontract.WalletSummary{UserID: targetUserID, Balance: bal, Available: bal}, nil
}

func TestUUIDv7AuthCasbinRBACAndBillingIntegration(t *testing.T) {
	ctx := context.Background()

	mockSMS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Response":{"RequestId":"r1","SendStatusSet":[{"Code":"Ok","Message":"ok"}]}}`))
	}))
	defer mockSMS.Close()

	mockWeChat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sns/oauth2/access_token":
			_, _ = w.Write([]byte(`{"access_token":"wx_tok","openid":"oid_creator_01","unionid":"uid_creator_01","errcode":0}`))
		case "/sns/userinfo":
			_, _ = w.Write([]byte(`{"nickname":"微信画师"}`))
		}
	}))
	defer mockWeChat.Close()

	cfg := config.Config{
		JWTSecret:        "unit-test-jwt-secret-key-at-least-32-bytes",
		AdminPhone:       "13800000000",
		AdminPassword:    "Admin@2026",
		AdminName:        "系统管理员",
		InitUserPhone:    "13800138000",
		InitUserPassword: "User@2026",
		InitUserName:     "默认创作者",
		SMS: config.SMSConfig{
			Enabled:    true,
			SecretID:   "AK_SMS",
			SecretKey:  "SK_SMS",
			SdkAppID:   "1400000001",
			SignName:   "哈喽画布",
			TemplateID: "200001",
		},
		WeChatWeb: config.WeChatWebConfig{
			AppID:       "wx_web_appid_123456",
			AppSecret:   "wx_web_secret_123456",
			RedirectURI: "http://127.0.0.1:8080/login",
		},
	}

	fb := newFakeBilling()
	repo := iammodel.New(database.NewMemory())
	svc := iamservice.New(
		cfg,
		repo,
		sms.NewSenderWithEndpoint(cfg.SMS, mockSMS.URL),
		nil,
		iamclient.NewWeChatClient(mockWeChat.URL),
		fb,
		fakeSettings{},
	)

	// 1. Seeded Admin & Init User login with UUIDv7 ID + Phone in SessionClaims
	admRes, err := svc.AdminLogin(ctx, "13800000000", "Admin@2026")
	if err != nil || !uuidv7.IsValid(admRes.Admin.ID) || admRes.Admin.Phone != "13800000000" || !admRes.Admin.IsSuperAdmin {
		t.Fatalf("seeded admin login failed: %+v err=%v", admRes, err)
	}
	claims, err := crypto.VerifyHS256(cfg.JWTSecret, admRes.AccessToken, time.Now())
	if err != nil || claims.UserID != admRes.Admin.ID || claims.Phone != "13800000000" {
		t.Fatalf("expected SessionClaims to carry both UUIDv7 UserID and Phone, got %+v err=%v", claims, err)
	}

	// CurrentActor works by both UUIDv7 ID and Phone
	actorByID, err := svc.CurrentActor(ctx, admRes.Admin.ID)
	if err != nil || !actorByID.Allows("system:write") {
		t.Fatalf("CurrentActor by UUIDv7 failed: %+v err=%v", actorByID, err)
	}
	actorByPhone, err := svc.CurrentActor(ctx, "13800000000")
	if err != nil || actorByPhone.UserID != admRes.Admin.ID {
		t.Fatalf("CurrentActor by Phone fallback failed: %+v err=%v", actorByPhone, err)
	}

	userRes, err := svc.LoginByPassword(ctx, "13800138000", "User@2026", "zh-CN")
	if err != nil || !uuidv7.IsValid(userRes.User.ID) || userRes.User.Phone != "13800138000" {
		t.Fatalf("seeded user login failed: %+v err=%v", userRes, err)
	}

	// Short password returns INVALID_CREDENTIALS
	if _, err := svc.LoginByPassword(ctx, "13800000000", "123", "zh-CN"); err == nil {
		t.Fatalf("expected short password login to fail")
	} else if appErr, ok := err.(*errs.AppError); !ok || appErr.Code != errs.CodeInvalidCredentials {
		t.Fatalf("expected CodeInvalidCredentials, got %v", err)
	}

	// 2. SMS Verification Code Send + Login -> auto-creates UUIDv7 user + grants welcome balance
	if cooldown, err := svc.SendSMSCode(ctx, "13912345678"); err != nil || cooldown != 60 {
		t.Fatalf("send sms code failed: cooldown=%d err=%v", cooldown, err)
	}
	svc.InjectOTPForTest("13912345678", "886699")
	smsRes, err := svc.LoginBySMS(ctx, "13912345678", "886699", "zh-CN")
	if err != nil || !uuidv7.IsValid(smsRes.User.ID) || !smsRes.IsNewUser {
		t.Fatalf("sms login failed: %+v err=%v", smsRes, err)
	}
	if !fb.wallets[smsRes.User.ID].Equal(decimal.RequireFromString("1.00")) {
		t.Fatalf("expected welcome balance 1.00 granted on SMS first login, got %s", fb.wallets[smsRes.User.ID])
	}

	// 3. WeChat QR Code -> Callback -> Bind -> Welcome balance -> Instant second login
	qr, err := svc.BuildWeChatQRCode(ctx, "")
	if err != nil || !qr.Configured || !uuidv7.IsValid(qr.State) {
		t.Fatalf("build wechat qrcode failed: %+v err=%v", qr, err)
	}
	cb1, err := svc.HandleWeChatCallback(ctx, "wx_auth_code_1", qr.State, "web", "zh-CN")
	if err != nil || cb1.Bound || !uuidv7.IsValid(cb1.BindTicket) || cb1.Nickname != "微信画师" {
		t.Fatalf("expected unbound wechat callback with UUIDv7 bind_ticket, got %+v err=%v", cb1, err)
	}

	svc.InjectOTPForTest("13700001111", "112233")
	boundRes, err := svc.BindWeChatPhone(ctx, iamservice.WeChatBindInput{
		BindTicket: cb1.BindTicket,
		Phone:      "13700001111",
		SMSCode:    "112233",
		Locale:     "zh-CN",
	})
	if err != nil || !uuidv7.IsValid(boundRes.User.ID) || !boundRes.User.WeChatBound {
		t.Fatalf("wechat bind phone failed: %+v err=%v", boundRes, err)
	}

	qr2, _ := svc.BuildWeChatQRCode(ctx, "")
	cb2, err := svc.HandleWeChatCallback(ctx, "wx_auth_code_2", qr2.State, "web", "zh-CN")
	if err != nil || !cb2.Bound || cb2.Login == nil || cb2.Login.User.ID != boundRes.User.ID {
		t.Fatalf("expected instant bound login on second wechat scan, got %+v err=%v", cb2, err)
	}

	// 4. Casbin RBAC keyed by user.ID (UUIDv7) + compatible phone check + paid history delete protection
	if !svc.CheckPermission(admRes.Admin.ID, "billing:write") || !svc.CheckPermission("13800000000", "menu.system.roles") {
		t.Fatalf("expected admin UUIDv7 and phone to pass Casbin permissions")
	}
	if !svc.CheckPermission(userRes.User.ID, "client:workspace") || svc.CheckPermission(userRes.User.ID, "dashboard:read") {
		t.Fatalf("expected regular user to only have client:workspace")
	}

	// Adjust credits compatible with phone or UUIDv7
	wSum, _, err := svc.AdjustUserCreditsAdmin(ctx, admRes.Admin.ID, "13912345678", decimal.RequireFromString("5.50"), "manual_bonus")
	if err != nil || !wSum.Balance.Equal(decimal.RequireFromString("6.50")) {
		t.Fatalf("adjust credits by phone failed: %+v err=%v", wSum, err)
	}

	// Protect user with paid order history from deletion
	fb.paidUserID[smsRes.User.ID] = true
	if _, err := svc.DeleteUserAdmin(ctx, admRes.Admin.ID, smsRes.User.Phone); err == nil {
		t.Fatalf("expected user with paid history to be protected from deletion")
	}

	// Anti-escalation & live role revocation
	_, err = svc.UpsertRole(ctx, admRes.Admin.ID, iamservice.UpsertRoleInput{
		Code:        "content_ops",
		Name:        "内容运营",
		Permissions: []string{"menu.content.prompts", "content:read", "system:write"},
	})
	if err != nil {
		t.Fatalf("create custom role content_ops failed: %v", err)
	}
	opsUser, err := svc.CreateAdminAccount(ctx, admRes.Admin.ID, "13900001111", "Ops@2026", "内容运营员", "content_ops")
	if err != nil || opsUser.Role != "content_ops" {
		t.Fatalf("create content_ops account failed: %+v err=%v", opsUser, err)
	}
	if _, err := svc.SetUserRole(ctx, admRes.Admin.ID, admRes.Admin.ID, "user"); err == nil {
		t.Fatalf("expected self-role modification to be forbidden")
	}
	if _, err := svc.UpdateRolePermissions(ctx, opsUser.ID, "content_ops", []string{"billing:write"}); err == nil {
		t.Fatalf("expected privilege escalation outside operator subset to be forbidden")
	}
	if _, err := svc.SetUserRole(ctx, admRes.Admin.ID, opsUser.Phone, "user"); err != nil {
		t.Fatalf("demote content_ops user by phone failed: %v", err)
	}
	if svc.CheckPermission(opsUser.ID, "content:read") {
		t.Fatalf("expected live role revocation in Casbin to take effect immediately")
	}

	// 5. Personal Center self-service: UpdateMyProfile, ChangeMyPassword, SendMyPhoneChangeCode & ChangeMyPhone
	onePxPNG := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	profUpdated, err := svc.UpdateMyProfile(ctx, admRes.Admin.ID, iamservice.UpdateProfileInput{
		Name:      "首席架构师",
		Signature: "无限画布多模态算力调度",
		Avatar:    &onePxPNG,
	})
	if err != nil || profUpdated.Name != "首席架构师" || profUpdated.Signature != "无限画布多模态算力调度" || profUpdated.AvatarURL == "" {
		t.Fatalf("UpdateMyProfile failed: %+v err=%v", profUpdated, err)
	}
	emptyAvatar := ""
	profCleared, err := svc.UpdateMyProfile(ctx, admRes.Admin.ID, iamservice.UpdateProfileInput{
		Name:      "系统管理员",
		Signature: "Updated Bio",
		Avatar:    &emptyAvatar,
	})
	if err != nil || profCleared.AvatarURL != "" {
		t.Fatalf("expected empty avatar to clear AvatarURL, got %+v err=%v", profCleared, err)
	}

	if err := svc.ChangeMyPassword(ctx, opsUser.ID, "WrongOldPass", "NewOps@2026"); err == nil {
		t.Fatalf("expected wrong current password to be rejected")
	}
	if err := svc.ChangeMyPassword(ctx, opsUser.ID, "Ops@2026", "NewOps@2026"); err != nil {
		t.Fatalf("ChangeMyPassword failed: %v", err)
	}
	if _, err := svc.LoginByPassword(ctx, opsUser.Phone, "NewOps@2026", "zh-CN"); err != nil {
		t.Fatalf("login with new password failed: %v", err)
	}

	if cooldown, err := svc.SendMyPhoneChangeCode(ctx, opsUser.ID, "13900002222", "NewOps@2026"); err != nil || cooldown != 60 {
		t.Fatalf("SendMyPhoneChangeCode failed: cooldown=%d err=%v", cooldown, err)
	}
	svc.InjectOTPForTest("13900002222", "654321")
	if err := svc.ChangeMyPhone(ctx, opsUser.ID, "13900002222", "654321"); err != nil {
		t.Fatalf("ChangeMyPhone failed: %v", err)
	}
	reloadedOps, err := svc.GetUser(ctx, opsUser.ID)
	if err != nil || reloadedOps.Phone != "13900002222" {
		t.Fatalf("expected phone updated to 13900002222, got %+v err=%v", reloadedOps, err)
	}
}
