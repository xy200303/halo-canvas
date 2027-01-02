package service_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	"halo-canvas/internal/infrastructure/sms"
	iamclient "halo-canvas/internal/module/iam/client"
	iammodel "halo-canvas/internal/module/iam/model"
	iamservice "halo-canvas/internal/module/iam/service"
	"halo-canvas/internal/shared/errs"
)

func newHardenedIAMTestRig(t *testing.T) (*iamservice.Service, *iammodel.Repo) {
	t.Helper()
	mockSMS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Response":{"RequestId":"r1","SendStatusSet":[{"Code":"Ok","Message":"ok"}]}}`))
	}))
	t.Cleanup(mockSMS.Close)

	mockWeChat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sns/oauth2/access_token":
			code := r.URL.Query().Get("code")
			_, _ = w.Write([]byte(`{"access_token":"wx_tok","openid":"oid_` + code + `","unionid":"uid_` + code + `","errcode":0}`))
		case "/sns/userinfo":
			_, _ = w.Write([]byte(`{"nickname":"微信安全测试"}`))
		}
	}))
	t.Cleanup(mockWeChat.Close)

	cfg := config.Config{
		JWTSecret:        "audit-regression-jwt-secret-key-at-least-32-bytes",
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
	repo := iammodel.New(database.NewMemory())
	svc := iamservice.New(
		cfg,
		repo,
		sms.NewSenderWithEndpoint(cfg.SMS, mockSMS.URL),
		nil,
		iamclient.NewWeChatClient(mockWeChat.URL),
		newFakeBilling(),
		fakeSettings{},
	)
	return svc, repo
}

func assertAppErrorCode(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error code %s, got nil", wantCode)
	}
	var appErr *errs.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *errs.AppError(%s), got %T: %v", wantCode, err, err)
	}
	if appErr.Code != wantCode {
		t.Fatalf("expected error code %s, got %s (%v)", wantCode, appErr.Code, appErr)
	}
}

func TestSMSOTPBypassWeChatTicketReplayAndPhoneCollision(t *testing.T) {
	ctx := context.Background()
	svc, _ := newHardenedIAMTestRig(t)

	// 1. Obtain a real WeChatBindTicket
	qr, err := svc.BuildWeChatQRCode(ctx, "")
	if err != nil {
		t.Fatalf("BuildWeChatQRCode: %v", err)
	}
	cb, err := svc.HandleWeChatCallback(ctx, "ticket_user_1", qr.State, "web", "zh-CN")
	if err != nil || cb.BindTicket == "" {
		t.Fatalf("HandleWeChatCallback: %+v err=%v", cb, err)
	}

	// 2. RegisterByPhone MUST NOT skip SMS OTP verification even when WeChatBindTicket is present!
	_, err = svc.RegisterByPhone(ctx, iamservice.RegisterInput{
		Phone:            "13611112222",
		Password:         "ValidPass@123",
		WeChatBindTicket: cb.BindTicket,
	})
	assertAppErrorCode(t, err, errs.CodeSMSCodeInvalid)

	// 3. RegisterByPhone with valid OTP but expired/invalid WeChatBindTicket must fail with WECHAT_BIND_TICKET_EXPIRED
	svc.InjectOTPForTest("13611112222", "654321")
	_, err = svc.RegisterByPhone(ctx, iamservice.RegisterInput{
		Phone:            "13611112222",
		Password:         "ValidPass@123",
		SMSCode:          "654321",
		WeChatBindTicket: "01940000-0000-7000-8000-999999999999",
	})
	assertAppErrorCode(t, err, errs.CodeWeChatBindTicketExpired)

	// 4. BindWeChatPhone for new phone account MUST require SMS OTP when SMS is enabled, AND must NOT consume BindTicket on failed OTP!
	_, err = svc.BindWeChatPhone(ctx, iamservice.WeChatBindInput{
		BindTicket: cb.BindTicket,
		Phone:      "13611113333",
		SMSCode:    "000000",
		Password:   "ValidPass@123",
	})
	assertAppErrorCode(t, err, errs.CodeSMSCodeInvalid)

	// BindTicket must still be valid when retrying with valid OTP!
	svc.InjectOTPForTest("13611113333", "223344")
	bound, err := svc.BindWeChatPhone(ctx, iamservice.WeChatBindInput{
		BindTicket: cb.BindTicket,
		Phone:      "13611113333",
		SMSCode:    "223344",
		Password:   "ValidPass@123",
	})
	if err != nil || !bound.User.WeChatBound {
		t.Fatalf("expected BindWeChatPhone to succeed after prior bad OTP, got %+v err=%v", bound, err)
	}

	// 5. Disabling the bound WeChat user must block WeChat callback login with 403 ACCOUNT_DISABLED (not treat as unbound!)
	admRes, _ := svc.AdminLogin(ctx, "13800000000", "Admin@2026")
	if _, err := svc.SetUserStatusAdmin(ctx, admRes.Admin.ID, bound.User.ID, "disabled"); err != nil {
		t.Fatalf("SetUserStatusAdmin disabled: %v", err)
	}
	qrDisabled, _ := svc.BuildWeChatQRCode(ctx, "")
	_, err = svc.HandleWeChatCallback(ctx, "ticket_user_1", qrDisabled.State, "web", "zh-CN")
	assertAppErrorCode(t, err, errs.CodeAccountDisabled)

	// 6. Phone collision in RegisterByPhone / CreateUserAdmin MUST NOT overwrite existing account ID or PasswordHash!
	origUser, err := svc.GetUser(ctx, "13800138000")
	if err != nil {
		t.Fatalf("GetUser orig: %v", err)
	}
	svc.InjectOTPForTest("13800138000", "778899")
	_, err = svc.RegisterByPhone(ctx, iamservice.RegisterInput{
		Phone:    "13800138000",
		Password: "AttackerNewPassword1!",
		SMSCode:  "778899",
	})
	assertAppErrorCode(t, err, errs.CodePhoneAlreadyExists)

	afterCollision, _ := svc.GetUser(ctx, "13800138000")
	if afterCollision.ID != origUser.ID {
		t.Fatalf("phone collision overwrote user ID: got %s want %s", afterCollision.ID, origUser.ID)
	}
	if _, err := svc.LoginByPassword(ctx, "13800138000", "User@2026", "zh-CN"); err != nil {
		t.Fatalf("original user password was corrupted after phone collision attempt: %v", err)
	}
}

func TestPasswordPolicyTokenVersionAndRBACPrivilegeEscalation(t *testing.T) {
	ctx := context.Background()
	svc, _ := newHardenedIAMTestRig(t)

	admLogin, err := svc.AdminLogin(ctx, "13800000000", "Admin@2026")
	if err != nil {
		t.Fatalf("AdminLogin: %v", err)
	}
	superAdminID := admLogin.Admin.ID

	// 1. Password policy: < 8 chars, > 72 bytes, or empty admin create/reset must fail
	if _, err := svc.CreateUserAdmin(ctx, "13500001111", "", "EmptyPass"); err == nil {
		t.Fatalf("expected empty password on CreateUserAdmin to be rejected")
	}
	if _, err := svc.CreateUserAdmin(ctx, "13500001111", "short7", "ShortPass"); err == nil {
		t.Fatalf("expected <8 rune password to be rejected")
	}
	if _, err := svc.CreateUserAdmin(ctx, "13500001111", strings.Repeat("A", 73), "Over72Bytes"); err == nil {
		t.Fatalf("expected >72 byte password to be rejected")
	}

	targetUser, err := svc.CreateUserAdmin(ctx, "13500001111", "ValidUser@2026", "普通用户")
	if err != nil {
		t.Fatalf("CreateUserAdmin valid: %v", err)
	}

	// 2. TokenVersion increments on ChangeMyPassword, ResetUserPasswordAdmin, and LogoutSession
	act1, _ := svc.CurrentActor(ctx, targetUser.ID)
	if act1.TokenVersion != 1 {
		t.Fatalf("expected initial TokenVersion=1, got %d", act1.TokenVersion)
	}
	if err := svc.ChangeMyPassword(ctx, targetUser.ID, "ValidUser@2026", "NextUser@2026"); err != nil {
		t.Fatalf("ChangeMyPassword: %v", err)
	}
	act2, _ := svc.CurrentActor(ctx, targetUser.ID)
	if act2.TokenVersion != 2 {
		t.Fatalf("expected TokenVersion=2 after ChangeMyPassword, got %d", act2.TokenVersion)
	}
	if _, err := svc.ResetUserPasswordAdmin(ctx, superAdminID, targetUser.ID, "AdminReset@2026"); err != nil {
		t.Fatalf("ResetUserPasswordAdmin: %v", err)
	}
	act3, _ := svc.CurrentActor(ctx, targetUser.ID)
	if act3.TokenVersion != 3 {
		t.Fatalf("expected TokenVersion=3 after ResetUserPasswordAdmin, got %d", act3.TokenVersion)
	}
	if err := svc.LogoutSession(ctx, targetUser.ID); err != nil {
		t.Fatalf("LogoutSession: %v", err)
	}
	act4, _ := svc.CurrentActor(ctx, targetUser.ID)
	if act4.TokenVersion != 4 {
		t.Fatalf("expected TokenVersion=4 after LogoutSession, got %d", act4.TokenVersion)
	}

	// 3. Built-in 'user' and 'admin' roles are protected from permission tampering / lockout
	if _, err := svc.UpdateRolePermissions(ctx, superAdminID, "user", []string{"client:workspace", "system:write"}); err == nil {
		t.Fatalf("expected built-in 'user' role permission modification to be forbidden")
	}
	if _, err := svc.UpdateRolePermissions(ctx, superAdminID, "admin", []string{"dashboard:read"}); err == nil {
		t.Fatalf("expected stripping built-in 'admin' role permissions to be forbidden")
	}

	// 4. Sub-admin with system:write CANNOT reset super_admin's password, disable super_admin, edit own role, or edit broader role
	_, err = svc.UpsertRole(ctx, superAdminID, iamservice.UpsertRoleInput{
		Code:        "sub_user_mgr",
		Name:        "用户协管",
		Permissions: []string{"system:read", "system:write"},
	})
	if err != nil {
		t.Fatalf("UpsertRole sub_user_mgr: %v", err)
	}
	_, err = svc.UpsertRole(ctx, superAdminID, iamservice.UpsertRoleInput{
		Code:        "finance_auditor",
		Name:        "财务审计",
		Permissions: []string{"billing:read"},
	})
	if err != nil {
		t.Fatalf("UpsertRole finance_auditor: %v", err)
	}
	subMgr, err := svc.CreateAdminAccount(ctx, superAdminID, "13500008888", "SubMgr@2026", "用户协管员", "sub_user_mgr")
	if err != nil {
		t.Fatalf("CreateAdminAccount subMgr: %v", err)
	}
	finAuditor, err := svc.CreateAdminAccount(ctx, superAdminID, "13500009999", "Auditor@2026", "财务审计员", "finance_auditor")
	if err != nil {
		t.Fatalf("CreateAdminAccount finAuditor: %v", err)
	}

	// Sub-admin cannot reset super_admin password!
	if _, err := svc.ResetUserPasswordAdmin(ctx, subMgr.ID, superAdminID, "HackedAdmin@123"); err == nil {
		t.Fatalf("CRITICAL: sub-admin must NEVER be able to reset super_admin password")
	}
	// Sub-admin cannot reset finance_auditor password because finance_auditor holds billing:read outside subMgr's permissions!
	if _, err := svc.ResetUserPasswordAdmin(ctx, subMgr.ID, finAuditor.ID, "HackedAuditor@123"); err == nil {
		t.Fatalf("expected sub-admin to be blocked from resetting user with non-subset permissions")
	}
	// Sub-admin CAN reset regular 'user' if subMgr also holds client:workspace? Note subMgr does NOT hold client:workspace!
	if _, err := svc.ResetUserPasswordAdmin(ctx, subMgr.ID, targetUser.ID, "SubReset@123"); err == nil {
		t.Fatalf("expected sub-admin lacking client:workspace to be blocked from modifying user holding client:workspace")
	}
	// Sub-admin cannot edit own role or finance_auditor role
	if _, err := svc.UpdateRolePermissions(ctx, subMgr.ID, "sub_user_mgr", []string{"system:read"}); err == nil {
		t.Fatalf("expected sub-admin editing own role to be forbidden")
	}
	if _, err := svc.UpdateRolePermissions(ctx, subMgr.ID, "finance_auditor", []string{"system:read"}); err == nil {
		t.Fatalf("expected sub-admin overwriting finance_auditor role to be forbidden")
	}
	// Super-admin cannot self-disable or disable last active super-admin
	if _, err := svc.SetUserStatusAdmin(ctx, superAdminID, superAdminID, "disabled"); err == nil {
		t.Fatalf("expected anti-self-disable / anti-last-admin-disable to block disabling sole super_admin")
	}
}
