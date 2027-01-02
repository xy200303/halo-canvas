package service

import (
	"context"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/mailer"
	"halo-canvas/internal/infrastructure/payment"
	billingcontract "halo-canvas/internal/module/billing/contract"
	filecontract "halo-canvas/internal/module/file/contract"
	iamcontract "halo-canvas/internal/module/iam/contract"
	systemcontract "halo-canvas/internal/module/system/contract"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

var beijingZone = time.FixedZone("CST", 8*3600)

type Deps struct {
	Store    Store
	Cfg      config.Config
	Payments *payment.Registry
	Mailer   *mailer.Sender
	Files    filecontract.Service
	Users    iamcontract.Directory
	Settings systemcontract.SettingsReader
	Audit    systemcontract.AuditRecorder
	Clock    func() time.Time
}

type Service struct {
	store    Store
	cfg      config.Config
	payments *payment.Registry
	mailer   *mailer.Sender
	files    filecontract.Service
	users    iamcontract.Directory
	settings systemcontract.SettingsReader
	audit    systemcontract.AuditRecorder
	signer   *crypto.EntitlementSigner
	clock    func() time.Time
}

func New(deps Deps) (*Service, error) {
	seedHex := strings.TrimSpace(deps.Cfg.EntitlementEd25519Hex)
	if seedHex == "" {
		seedHex = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	}
	signer, err := crypto.NewEntitlementSignerFromHexSeed(seedHex)
	if err != nil {
		return nil, err
	}
	clk := deps.Clock
	if clk == nil {
		clk = time.Now
	}
	payReg := deps.Payments
	if payReg == nil {
		payReg = payment.NewRegistry(deps.Cfg.WeChatPay, deps.Cfg.Alipay, deps.Cfg.ZPay)
	}
	mailSender := deps.Mailer
	if mailSender == nil {
		mailSender = mailer.NewSender(deps.Cfg.SMTP)
	}
	return &Service{
		store:    deps.Store,
		cfg:      deps.Cfg,
		payments: payReg,
		mailer:   mailSender,
		files:    deps.Files,
		users:    deps.Users,
		settings: deps.Settings,
		audit:    deps.Audit,
		signer:   signer,
		clock:    clk,
	}, nil
}

func (s *Service) now() time.Time {
	return s.clock().UTC()
}

func (s *Service) PublicKeyHex() string {
	return s.signer.PublicKeyHex()
}

func (s *Service) AvailablePayChannels() []string {
	if s.payments == nil {
		return nil
	}
	return s.payments.AvailableChannels()
}

func (s *Service) EnsureWallet(ctx context.Context, userID string) (*billingcontract.WalletSummary, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return nil, errs.BadRequest()
	}
	acc, err := s.store.EnsureWallet(ctx, uid, s.now())
	if err != nil {
		return nil, err
	}
	sum := acc.Summary()
	return &sum, nil
}

func (s *Service) GrantWelcomeOnce(ctx context.Context, userID string, amountYuan decimal.Decimal) (bool, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return false, errs.BadRequest()
	}
	now := s.now()
	if _, err := s.store.EnsureWallet(ctx, uid, now); err != nil {
		return false, err
	}
	amt := amountYuan.Round(6)
	if !amt.IsPositive() {
		return false, nil
	}
	_, created, err := s.store.PostCredit(
		ctx,
		uid,
		"welcome:"+uid,
		"grant",
		amt,
		"",
		"",
		"welcome_grant",
		"new user welcome credit",
		now,
	)
	return created, err
}

func (s *Service) GetWallet(ctx context.Context, userID string) (*billingcontract.WalletSummary, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return nil, errs.BadRequest()
	}
	acc, err := s.store.GetWallet(ctx, uid)
	if err != nil {
		return nil, err
	}
	sum := acc.Summary()
	return &sum, nil
}

func (s *Service) ListWalletsAdmin(ctx context.Context) ([]WalletAccount, error) {
	rows, err := s.store.ListWallets(ctx)
	if err != nil {
		return nil, err
	}
	if s.users != nil && len(rows) > 0 {
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			if r.UserID != "" {
				ids = append(ids, r.UserID)
			}
		}
		if resolved, rErr := s.users.ResolveUsers(ctx, ids); rErr == nil {
			for i := range rows {
				if u, ok := resolved[rows[i].UserID]; ok {
					rows[i].UserPhone = u.Phone
				}
			}
		}
	}
	return rows, nil
}

// AdjustWalletAdmin 支持运营后台正负手工调账（入账走 grant，扣减走 reversal 且不得低于冻结额）。
func (s *Service) AdjustWalletAdmin(ctx context.Context, operatorID, targetUserID string, deltaYuan decimal.Decimal, remark string) (*billingcontract.WalletSummary, error) {
	uid := strings.TrimSpace(targetUserID)
	amt := deltaYuan.Round(6)
	if uid == "" || amt.IsZero() || amt.Abs().GreaterThan(decimal.NewFromInt(1_000_000)) {
		return nil, errs.New(errs.CodeCreditsAdjustInvalid, 400, nil)
	}
	kind := "grant"
	reason := "admin_grant"
	if amt.IsNegative() {
		kind = "reversal"
		reason = "admin_deduct"
	}
	cleanRemark := strings.TrimSpace(remark)
	if cleanRemark == "" {
		cleanRemark = "admin manual wallet adjustment"
	}
	now := s.now()
	opKey := "admin_adj:" + uid + ":" + uuidv7.New()
	acc, _, err := s.store.PostCredit(ctx, uid, opKey, kind, amt, "", strings.TrimSpace(operatorID), reason, cleanRemark, now)
	if err != nil {
		return nil, err
	}
	s.recordAudit(ctx, operatorID, "wallet.adjust", "wallet", acc.ID, map[string]any{
		"target_user_id": uid,
		"delta_yuan":     amt.StringFixed(6),
		"remark":         cleanRemark,
	})
	sum := acc.Summary()
	return &sum, nil
}

func (s *Service) ListLedger(ctx context.Context, userID string, limit int) ([]LedgerEntry, error) {
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	cleanUID := strings.TrimSpace(userID)
	if cleanUID != "" && !uuidv7.IsValid(cleanUID) {
		if s.users != nil {
			if u, err := s.users.FindUser(ctx, cleanUID); err == nil && u != nil && uuidv7.IsValid(u.ID) {
				cleanUID = u.ID
			} else {
				return []LedgerEntry{}, nil
			}
		} else {
			return []LedgerEntry{}, nil
		}
	}
	rows, err := s.store.ListLedger(ctx, cleanUID, limit)
	if err != nil {
		return nil, err
	}
	s.enrichLedgerPhones(ctx, rows)
	return rows, nil
}

func (s *Service) Reconcile(ctx context.Context) (*ReconcileReport, error) {
	return s.store.ReconcileAll(ctx, s.now())
}

func (s *Service) SweepMaintenance(ctx context.Context, holdTimeout time.Duration) ([]string, int, error) {
	if holdTimeout <= 0 {
		holdTimeout = 15 * time.Minute
	}
	now := s.now()
	// Reconcile recent pending orders against live payment gateways before expiring overdue orders
	if s.payments != nil && len(s.payments.AvailableChannels()) > 0 {
		if orders, err := s.store.ListOrders(ctx, ""); err == nil {
			recentCutoff := now.Add(-24 * time.Hour)
			checked := 0
			for _, ord := range orders {
				if ord.Status != "pending" || ord.PayChannel == "" || ord.CreatedAt.Before(recentCutoff) {
					continue
				}
				if checked >= 30 {
					break
				}
				checked++
				if qRes, qErr := s.payments.QueryOrder(ctx, ord.PayChannel, ord.OrderNo); qErr == nil && qRes != nil && qRes.Paid {
					if matchesExactOrderAmount(qRes.AmountYuan, ord.PayableYuan) {
						_, _ = s.store.ConfirmOrderPaid(ctx, ord.OrderNo, ord.PayChannel, qRes.ChannelTxID, now)
					}
				}
			}
		}
	}
	return s.store.SweepExpired(ctx, holdTimeout, now)
}

func (s *Service) DashboardStats(ctx context.Context, days int) (*billingcontract.BillingStats, error) {
	if days <= 0 {
		days = 7
	}
	now := s.now().In(beijingZone)
	daily := make(map[string]decimal.Decimal, days)
	for i := days - 1; i >= 0; i-- {
		dayKey := now.AddDate(0, 0, -i).Format("2006-01-02")
		daily[dayKey] = decimal.Zero
	}

	subs, err := s.store.ListAllSubscriptions(ctx)
	if err != nil {
		return nil, err
	}
	activePaid := 0
	for _, sub := range subs {
		if sub.Status == "active" && sub.TierLevel >= 20 {
			if sub.ExpiresAt == nil || sub.ExpiresAt.After(now) {
				activePaid++
			}
		}
	}

	orders, err := s.store.ListOrders(ctx, "")
	if err != nil {
		return nil, err
	}
	paidCount := 0
	gross := decimal.Zero
	for _, ord := range orders {
		if ord.Status == "paid" {
			paidCount++
			gross = gross.Add(ord.PayableYuan)
			ts := ord.CreatedAt
			if ord.PaidAt != nil {
				ts = *ord.PaidAt
			}
			dayKey := ts.In(beijingZone).Format("2006-01-02")
			if prev, exists := daily[dayKey]; exists {
				daily[dayKey] = prev.Add(ord.PayableYuan)
			}
		}
	}

	wallets, err := s.store.ListWallets(ctx)
	if err != nil {
		return nil, err
	}
	totalBal := decimal.Zero
	totalFrz := decimal.Zero
	for _, w := range wallets {
		totalBal = totalBal.Add(w.Balance)
		totalFrz = totalFrz.Add(w.Frozen)
	}

	return &billingcontract.BillingStats{
		ActivePaidSubscribers: activePaid,
		PaidOrdersCount:       paidCount,
		GrossRevenueYuan:      gross.Round(2),
		TotalBalanceYuan:      totalBal.Round(6),
		TotalFrozenYuan:       totalFrz.Round(6),
		DailyRevenue:          daily,
	}, nil
}

func (s *Service) enrichLedgerPhones(ctx context.Context, rows []LedgerEntry) {
	if s.users == nil || len(rows) == 0 {
		return
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.UserPhone == "" && r.UserID != "" {
			ids = append(ids, r.UserID)
		}
	}
	if len(ids) == 0 {
		return
	}
	resolved, err := s.users.ResolveUsers(ctx, ids)
	if err != nil {
		return
	}
	for i := range rows {
		if u, ok := resolved[rows[i].UserID]; ok {
			rows[i].UserPhone = u.Phone
		}
	}
}

func (s *Service) recordAudit(ctx context.Context, operatorID, action, targetType, targetID string, detail map[string]any) {
	if s.audit == nil || strings.TrimSpace(operatorID) == "" {
		return
	}
	phone := ""
	if s.users != nil {
		if u, err := s.users.FindUser(ctx, operatorID); err == nil && u != nil {
			phone = u.Phone
		}
	}
	s.audit.RecordAudit(ctx, operatorID, phone, action, targetType, targetID, "", detail)
}
