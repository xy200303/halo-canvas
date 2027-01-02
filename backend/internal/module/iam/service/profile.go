package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	filecontract "halo-canvas/internal/module/file/contract"
	"halo-canvas/internal/shared/errs"
)

func normalizeAvatar(encoded string) ([]byte, error) {
	trimmed := strings.TrimSpace(encoded)
	if idx := strings.Index(trimmed, ";base64,"); idx >= 0 {
		trimmed = trimmed[idx+len(";base64,"):]
	}
	invalid := errs.New(errs.CodeAvatarInvalid, http.StatusBadRequest, nil)
	data, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil || len(data) == 0 || len(data) > 2<<20 {
		return nil, invalid
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 1024 || cfg.Height > 1024 {
		return nil, invalid
	}
	pic, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, invalid
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, pic, &jpeg.Options{Quality: 90}); err != nil {
		return nil, invalid
	}
	return buf.Bytes(), nil
}

// UpdateMyProfile 更新当前登录账号本人昵称、个性签名与头像（Avatar=nil 保留原头像，空串清除，非空解码入库）。
func (s *Service) UpdateMyProfile(ctx context.Context, idOrPhone string, in UpdateProfileInput) (*UpdatedProfileResult, error) {
	if s.store == nil {
		return nil, errs.NotFound()
	}
	name := strings.TrimSpace(in.Name)
	signature := strings.TrimSpace(in.Signature)
	if name == "" ||
		utf8.RuneCountInString(name) > 64 ||
		utf8.RuneCountInString(signature) > 120 ||
		strings.ContainsAny(name, "\r\n\x00") ||
		strings.ContainsRune(signature, 0) {
		return nil, errs.New(errs.CodeProfileInvalid, http.StatusBadRequest, nil)
	}

	u, err := s.store.GetUser(ctx, strings.TrimSpace(idOrPhone))
	if err != nil || u == nil {
		return nil, errs.NotFound()
	}
	if u.Status != "active" {
		return nil, errs.Forbidden(errs.CodeAccountDisabled)
	}

	if in.Avatar != nil {
		rawAvatar := strings.TrimSpace(*in.Avatar)
		if rawAvatar == "" {
			u.AvatarURL = ""
		} else {
			jpegBytes, aErr := normalizeAvatar(rawAvatar)
			if aErr != nil {
				return nil, aErr
			}
			s.extMu.RLock()
			fileSvc := s.files
			s.extMu.RUnlock()
			if fileSvc != nil {
				savedFile, fErr := fileSvc.SaveFile(ctx, filecontract.SaveFileInput{
					UserID:      u.ID,
					UserPhone:   u.Phone,
					Scene:       filecontract.SceneAvatar,
					FolderPath:  "/",
					FileName:    "avatar.jpg",
					ContentType: "image/jpeg",
					Data:        jpegBytes,
				})
				if fErr != nil {
					return nil, fErr
				}
				u.AvatarURL = "file:" + savedFile.ID
			} else {
				u.AvatarURL = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpegBytes)
			}
		}
	}

	u.Nickname = name
	u.Signature = signature
	saved, err := s.store.SaveUser(ctx, *u)
	if err != nil {
		return nil, err
	}
	return &UpdatedProfileResult{
		Name:      saved.Nickname,
		Nickname:  saved.Nickname,
		Signature: saved.Signature,
		AvatarURL: s.resolveAvatarURL(saved.AvatarURL),
	}, nil
}

// ValidatePasswordPolicy 统一校验密码强度（去除首尾空白后至少 8 个字符，且原始字节长度不超过 bcrypt 72 字节上限）。
func ValidatePasswordPolicy(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if utf8.RuneCountInString(trimmed) < 8 {
		return errs.New(errs.CodePasswordTooShort, http.StatusBadRequest, nil)
	}
	if len(raw) > 72 {
		return errs.New(errs.CodePasswordRuleInvalid, http.StatusBadRequest, nil)
	}
	return nil
}

// LogoutSession 递增用户 token_version 以在服务端立即吊销当前所有已签发 JWT 会话。
func (s *Service) LogoutSession(ctx context.Context, idOrPhone string) error {
	if s.store == nil {
		return errs.Unauthorized()
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	u, err := s.store.GetUser(ctx, strings.TrimSpace(idOrPhone))
	if err != nil || u == nil {
		return errs.Unauthorized()
	}
	u.TokenVersion = max(1, u.TokenVersion) + 1
	_, err = s.store.SaveUser(ctx, *u)
	return err
}

// ChangeMyPassword 校验原密码后更新当前账号登录密码并递增 token_version 吊销旧会话。
func (s *Service) ChangeMyPassword(ctx context.Context, idOrPhone, currentPassword, newPassword string) error {
	if s.store == nil {
		return errs.NotFound()
	}
	if err := ValidatePasswordPolicy(newPassword); err != nil || currentPassword == newPassword {
		return errs.New(errs.CodePasswordRuleInvalid, http.StatusBadRequest, nil)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	u, err := s.store.GetUser(ctx, strings.TrimSpace(idOrPhone))
	if err != nil || u == nil {
		return errs.NotFound()
	}
	if u.Status != "active" {
		return errs.Forbidden(errs.CodeAccountDisabled)
	}
	if currentPassword == "" || len(currentPassword) > 72 || u.PasswordHash == "" ||
		bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(currentPassword)) != nil {
		return errs.Forbidden(errs.CodeCurrentPasswordWrong)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u.PasswordHash = string(hash)
	u.TokenVersion = max(1, u.TokenVersion) + 1
	_, err = s.store.SaveUser(ctx, *u)
	return err
}

// SendMyPhoneChangeCode 校验当前密码与新手机号唯一性后，向新手机号发送换绑短信验证码。
func (s *Service) SendMyPhoneChangeCode(ctx context.Context, idOrPhone, newPhone, currentPassword string) (int, error) {
	if s.store == nil {
		return 0, errs.NotFound()
	}
	targetPhone := strings.TrimSpace(newPhone)
	if !IsValidPhone(targetPhone) {
		return 0, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if s.smsSender == nil || !s.smsSender.Enabled() {
		return 0, errs.Forbidden(errs.CodeSMSLoginDisabled)
	}

	u, err := s.store.GetUser(ctx, strings.TrimSpace(idOrPhone))
	if err != nil || u == nil {
		return 0, errs.NotFound()
	}
	if u.Status != "active" {
		return 0, errs.Forbidden(errs.CodeAccountDisabled)
	}
	if currentPassword == "" || len(currentPassword) > 72 || u.PasswordHash == "" ||
		bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(currentPassword)) != nil {
		return 0, errs.Forbidden(errs.CodeCurrentPasswordWrong)
	}
	if targetPhone == u.Phone {
		return 0, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": targetPhone})
	}
	if existing, _ := s.store.GetUserByPhone(ctx, targetPhone); existing != nil && existing.ID != u.ID {
		return 0, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": targetPhone})
	}

	return s.SendSMSCode(ctx, targetPhone)
}

// ChangeMyPhone 核销新手机号短信验证码后原子更新账号绑定手机号并递增 token_version。
func (s *Service) ChangeMyPhone(ctx context.Context, idOrPhone, newPhone, code string) error {
	if s.store == nil {
		return errs.NotFound()
	}
	targetPhone := strings.TrimSpace(newPhone)
	if !IsValidPhone(targetPhone) {
		return errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if s.smsSender == nil || !s.smsSender.Enabled() {
		return errs.Forbidden(errs.CodeSMSLoginDisabled)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	u, err := s.store.GetUser(ctx, strings.TrimSpace(idOrPhone))
	if err != nil || u == nil {
		return errs.NotFound()
	}
	if u.Status != "active" {
		return errs.Forbidden(errs.CodeAccountDisabled)
	}
	if targetPhone == u.Phone {
		return errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": targetPhone})
	}
	if existing, _ := s.store.GetUserByPhone(ctx, targetPhone); existing != nil && existing.ID != u.ID {
		return errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": targetPhone})
	}
	if !s.otpStore.Verify(targetPhone, strings.TrimSpace(code), time.Now()) {
		return errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, nil)
	}

	u.Phone = targetPhone
	u.TokenVersion = max(1, u.TokenVersion) + 1
	_, err = s.store.SaveUser(ctx, *u)
	return err
}
