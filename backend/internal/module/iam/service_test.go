package iam

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/sms"
)

func TestPhonePrimaryKeyBootstrapSMSAndWeChatAuth(t *testing.T) {
	ctx := context.Background()

	// Mock Tencent Cloud SMS API
	mockSMS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Response":{"RequestId":"r1","SendStatusSet":[{"Code":"Ok","Message":"ok"}]}}`))
	}))
	defer mockSMS.Close()

	// Mock WeChat Open Platform OAuth2 API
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

	svc := NewService(cfg, sms.NewSenderWithEndpoint(cfg.SMS, mockSMS.URL))
	svc.SetWeChatAPIBaseForTest(mockWeChat.URL)

	// 1. Seeded Admin & Init User login with Phone Primary Key
	admRes, err := svc.AdminLogin(ctx, "13800000000", "Admin@2026")
	if err != nil || admRes.Admin.Phone != "13800000000" {
		t.Fatalf("seeded admin phone login failed: %+v err=%v", admRes, err)
	}
	userRes, err := svc.LoginByPassword(ctx, "13800138000", "User@2026", "zh-CN")
	if err != nil || userRes.User.Phone != "13800138000" {
		t.Fatalf("seeded user phone login failed: %+v err=%v", userRes, err)
	}

	// Seeded admin phone can also log into Desktop Client via LoginByPassword, and short passwords return INVALID_CREDENTIALS (not BAD_REQUEST)
	if clientAdm, err := svc.LoginByPassword(ctx, "13800000000", "Admin@2026", "zh-CN"); err != nil || clientAdm.User.Phone != "13800000000" {
		t.Fatalf("expected seeded admin to log into desktop client: %+v err=%v", clientAdm, err)
	}
	if _, err := svc.LoginByPassword(ctx, "13800000000", "123", "zh-CN"); err == nil {
		t.Fatalf("expected short password login to fail")
	} else if appErr, ok := err.(*errs.AppError); !ok || appErr.Code != errs.CodeInvalidCredentials {
		t.Fatalf("expected CodeInvalidCredentials on short password login, got %v", err)
	}
	if _, err := svc.AdminLogin(ctx, "13800000000", "123"); err == nil {
		t.Fatalf("expected short password admin login to fail")
	} else if appErr, ok := err.(*errs.AppError); !ok || appErr.Code != errs.CodeInvalidCredentials {
		t.Fatalf("expected CodeInvalidCredentials on admin login wrong password, got %v", err)
	}
	// 2. SMS Verification Code Send + Login (auto-creates phone PK account)
	if cooldown, err := svc.SendSMSCode(ctx, "13912345678"); err != nil || cooldown != 60 {
		t.Fatalf("send sms code failed: cooldown=%d err=%v", cooldown, err)
	}
	svc.InjectOTPForTest("13912345678", "886699")
	smsRes, err := svc.LoginBySMS(ctx, "13912345678", "886699", "zh-CN")
	if err != nil || smsRes.User.Phone != "13912345678" {
		t.Fatalf("sms login failed: %+v err=%v", smsRes, err)
	}

	// 3. WeChat QR Code -> Callback (unbound -> returns bind_ticket) -> Bind to Phone PK -> Callback again (bound!)
	qr, err := svc.BuildWeChatQRCode(ctx, "")
	if err != nil || !qr.Configured || qr.State == "" {
		t.Fatalf("build wechat qrcode failed: %+v err=%v", qr, err)
	}
	cb1, err := svc.HandleWeChatCallback(ctx, "wx_auth_code_1", qr.State, "web", "zh-CN")
	if err != nil || cb1.Bound || cb1.BindTicket == "" || cb1.Nickname != "微信画师" {
		t.Fatalf("expected unbound wechat callback with bind_ticket, got %+v err=%v", cb1, err)
	}

	svc.InjectOTPForTest("13700001111", "112233")
	boundRes, err := svc.BindWeChatPhone(ctx, WeChatBindInput{
		BindTicket: cb1.BindTicket,
		Phone:      "13700001111",
		SMSCode:    "112233",
		Locale:     "zh-CN",
	})
	if err != nil || boundRes.User.Phone != "13700001111" || !boundRes.User.WeChatBound {
		t.Fatalf("wechat bind phone failed: %+v err=%v", boundRes, err)
	}

	qr2, _ := svc.BuildWeChatQRCode(ctx, "")
	cb2, err := svc.HandleWeChatCallback(ctx, "wx_auth_code_2", qr2.State, "web", "zh-CN")
	if err != nil || !cb2.Bound || cb2.Login == nil || cb2.Login.User.Phone != "13700001111" {
		t.Fatalf("expected instant bound login on second wechat scan, got %+v err=%v", cb2, err)
	}

	// 4. Casbin RBAC via single CheckPermission entry point (`g` user->role & `p` role->perm)
	roles, err := svc.ListRoles(ctx)
	if err != nil || len(roles) != 2 {
		t.Fatalf("expected exactly 2 baseline Casbin roles (admin & user), got %d err=%v", len(roles), err)
	}
	if !svc.CheckPermission("13800000000", "billing:write") || !svc.CheckPermission("13800000000", "menu.system.roles") {
		t.Fatalf("expected seeded admin phone to pass Casbin admin permissions via g(phone, role:admin)")
	}
	if !svc.CheckPermission("13800138000", "client:workspace") || svc.CheckPermission("13800138000", "dashboard:read") {
		t.Fatalf("expected creator phone to only have client:workspace and ZERO admin permissions")
	}
	if _, err := svc.AdminLogin(ctx, "13800138000", "User@2026"); err == nil {
		t.Fatalf("expected regular user (role:user) to be blocked from AdminLogin by Casbin")
	}

	// Live Casbin policy update via UpdateRolePermissions
	if _, err := svc.UpdateRolePermissions(ctx, "13800000000", "admin", []string{"client:workspace"}); err != nil {
		t.Fatalf("update role permissions failed: %v", err)
	}
	if !svc.CheckPermission("13800000000", "system:write") {
		t.Fatalf("expected anti-lockout protection to preserve system:write on builtin admin role")
	}
	if svc.CheckPermission("13800000000", "content:write") {
		t.Fatalf("expected unchecked content:write permission to be removed from Casbin live")
	}

	// 5. Centralized Anti-Escalation & Anti-Self-Lockout Guardrails inside IAM methods
	_, err = svc.UpsertRole(ctx, "13800000000", UpsertRoleInput{
		Code:        "content_ops",
		Name:        "内容运营",
		Permissions: []string{"menu.content.prompts", "content:read", "system:write"},
	})
	if err != nil {
		t.Fatalf("create custom role content_ops failed: %v", err)
	}
	opsUser, err := svc.CreateAdminAccount(ctx, "13800000000", "13900001111", "Ops@2026", "内容运营员", "content_ops")
	if err != nil || opsUser.Role != "content_ops" {
		t.Fatalf("create content_ops account failed: %+v err=%v", opsUser, err)
	}
	if !svc.CheckPermission("13900001111", "content:read") || svc.CheckPermission("13900001111", "billing:write") {
		t.Fatalf("expected content_ops phone to reflect live Casbin grouping and policy permissions")
	}
	if _, err := svc.SetUserRole(ctx, "13800000000", "13800000000", "user"); err == nil {
		t.Fatalf("expected self-role modification to be forbidden")
	}
	if _, err := svc.UpdateRolePermissions(ctx, "13900001111", "content_ops", []string{"billing:write"}); err == nil {
		t.Fatalf("expected privilege escalation outside operator's own permission subset to be forbidden")
	}
	if _, err := svc.SetUserRole(ctx, "13900001111", "13800138000", "admin"); err == nil {
		t.Fatalf("expected non-admin assigning builtin admin role to be forbidden")
	}
	if err := svc.DeleteUserAdmin(ctx, "13900001111", "13800000000"); err == nil {
		t.Fatalf("expected non-admin deleting an admin account to be forbidden")
	}

	// Live role revocation immediately revokes permissions on user phone without waiting for JWT expiry
	if _, err := svc.SetUserRole(ctx, "13800000000", "13900001111", "user"); err != nil {
		t.Fatalf("demote content_ops user to role:user failed: %v", err)
	}
	if svc.CheckPermission("13900001111", "content:read") {
		t.Fatalf("expected live role revocation in Casbin to take effect immediately")
	}
}
