package billing

import (
	"context"
	"strings"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/shopspring/decimal"
)

func (s *Service) DeletePlan(_ context.Context, code string) error {
	code = strings.TrimSpace(code)
	if code == "" {
		return errs.BadRequest()
	}
	if code == "free" {
		return errs.Conflict(errs.CodeBuiltinPlanProtected, nil)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	pl, ok := s.plans[code]
	if !ok {
		return errs.NotFound()
	}
	for _, sub := range s.allSubs {
		if sub != nil && (sub.PlanCode == pl.Code || (pl.ID != "" && sub.PlanID == pl.ID)) {
			return errs.Conflict(errs.CodeResourceInUse, nil)
		}
	}
	for _, sub := range s.activeSubs {
		if sub != nil && (sub.PlanCode == pl.Code || (pl.ID != "" && sub.PlanID == pl.ID)) {
			return errs.Conflict(errs.CodeResourceInUse, nil)
		}
	}
	for _, ord := range s.orders {
		if ord != nil && ord.Status == "paid" && (ord.OrderType == "subscription" || ord.OrderType == "subscription_upgrade" || ord.OrderType == "plan") && (ord.TargetID == pl.Code || (pl.ID != "" && ord.TargetID == pl.ID)) {
			return errs.Conflict(errs.CodeResourceInUse, nil)
		}
	}

	delete(s.plans, code)
	if conn := s.txOrDB(nil); conn != nil {
		if pl.ID != "" {
			_ = conn.Table("redeem_codes").Where("plan_id = ?", pl.ID).Update("plan_id", nil).Error
		}
		_ = conn.Where("code = ?", code).Delete(&planRow{}).Error
	}
	return nil
}

func (s *Service) DeleteCreditPack(_ context.Context, code string) error {
	code = strings.TrimSpace(code)
	if code == "" {
		return errs.BadRequest()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	pk, ok := s.packs[code]
	if !ok {
		return errs.NotFound()
	}
	for _, ord := range s.orders {
		if ord != nil && ord.Status == "paid" && (ord.OrderType == "credit_pack" || ord.OrderType == "pack") && (ord.TargetID == pk.Code || (pk.ID != "" && ord.TargetID == pk.ID)) {
			return errs.Conflict(errs.CodeResourceInUse, nil)
		}
	}

	delete(s.packs, code)
	if conn := s.txOrDB(nil); conn != nil {
		_ = conn.Where("code = ?", code).Delete(&creditPackRow{}).Error
	}
	return nil
}

func (s *Service) DeleteSubscriptionAdmin(_ context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errs.BadRequest()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var target *Subscription
	idx := -1
	for i, sub := range s.allSubs {
		if sub != nil && sub.ID == id {
			target = sub
			idx = i
			break
		}
	}
	if target == nil {
		for _, sub := range s.activeSubs {
			if sub != nil && sub.ID == id {
				target = sub
				break
			}
		}
	}
	if target == nil {
		return errs.NotFound()
	}
	if target.Status == "active" && target.PaidAmountYuan.GreaterThan(decimal.Zero) {
		return errs.Conflict(errs.CodePaidOrderProtected, nil)
	}

	if idx >= 0 {
		s.allSubs = append(s.allSubs[:idx], s.allSubs[idx+1:]...)
	}
	for _, other := range s.allSubs {
		if other != nil && other.UpgradedToID == id {
			other.UpgradedToID = ""
		}
	}
	if act, ok := s.activeSubs[target.UserID]; ok && act != nil && act.ID == id {
		delete(s.activeSubs, target.UserID)
	}
	for _, hold := range s.holds {
		if hold != nil && hold.SourceSubscriptionID != nil && *hold.SourceSubscriptionID == id {
			hold.SourceSubscriptionID = nil
		}
	}

	if conn := s.txOrDB(nil); conn != nil {
		_ = conn.Table("subscriptions").Where("upgraded_to_id = ?", id).Update("upgraded_to_id", nil).Error
		_ = conn.Table("credit_holds").Where("source_subscription_id = ?", id).Update("source_subscription_id", nil).Error
		_ = conn.Table("device_rebind_logs").Where("subscription_id = ?", id).Update("subscription_id", nil).Error
		_ = conn.Where("id = ?", id).Delete(&subscriptionRow{}).Error
	}
	return nil
}

func (s *Service) DeleteOrderAdmin(_ context.Context, orderNo string) error {
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" {
		return errs.BadRequest()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	ord, ok := s.orders[orderNo]
	if !ok || ord == nil {
		return errs.NotFound()
	}
	if ord.Status == "paid" {
		return errs.Conflict(errs.CodePaidOrderProtected, nil)
	}

	if ord.Status == "pending" && ord.IsPromo {
		if pl, hasPlan := s.plans[ord.TargetID]; hasPlan && pl != nil && pl.PromoReserved > 0 {
			pl.PromoReserved--
			s.persistPlanWithTxLocked(nil, pl)
		}
	}

	delete(s.orders, orderNo)
	if conn := s.txOrDB(nil); conn != nil {
		if ord.ID != "" {
			_ = conn.Table("invoice_requests").Where("order_id = ?", ord.ID).Update("order_id", nil).Error
		}
		_ = conn.Where("order_no = ?", orderNo).Delete(&orderRow{}).Error
	}
	return nil
}

func (s *Service) DeleteInvoiceAdmin(_ context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errs.BadRequest()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.invoices[id]; !ok {
		return errs.NotFound()
	}
	delete(s.invoices, id)
	if conn := s.txOrDB(nil); conn != nil {
		_ = conn.Where("id = ?", id).Delete(&invoiceRequestRow{}).Error
	}
	return nil
}

func (s *Service) DeleteRedeemCodeAdmin(_ context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errs.BadRequest()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	foundHash := ""
	for h, rec := range s.redeems {
		if rec != nil && rec.ID == id {
			foundHash = h
			break
		}
	}
	if foundHash == "" {
		return errs.NotFound()
	}
	delete(s.redeems, foundHash)
	if conn := s.txOrDB(nil); conn != nil {
		_ = conn.Where("redeem_code_id = ?", id).Delete(&redeemLogRow{}).Error
		_ = conn.Where("id = ?", id).Delete(&redeemCodeRow{}).Error
	}
	return nil
}

func (s *Service) HasPaidOrders(_ context.Context, userID string) bool {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, ord := range s.orders {
		if ord != nil && ord.UserID == userID && ord.Status == "paid" && ord.PayableYuan.GreaterThan(decimal.Zero) {
			return true
		}
	}
	for _, sub := range s.allSubs {
		if sub != nil && sub.UserID == userID && sub.Status == "active" && sub.PaidAmountYuan.GreaterThan(decimal.Zero) {
			return true
		}
	}
	return false
}

func (s *Service) PurgeUnpaidUserBilling(_ context.Context, userID string) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	conn := s.txOrDB(nil)

	for orderNo, ord := range s.orders {
		if ord == nil || ord.UserID != userID || ord.Status == "paid" {
			continue
		}
		if ord.Status == "pending" && ord.IsPromo {
			if pl, hasPlan := s.plans[ord.TargetID]; hasPlan && pl != nil && pl.PromoReserved > 0 {
				pl.PromoReserved--
				s.persistPlanWithTxLocked(nil, pl)
			}
		}
		delete(s.orders, orderNo)
		if conn != nil {
			if ord.ID != "" {
				_ = conn.Table("invoice_requests").Where("order_id = ?", ord.ID).Update("order_id", nil).Error
			}
			_ = conn.Where("order_no = ?", orderNo).Delete(&orderRow{}).Error
		}
	}

	keptSubs := make([]*Subscription, 0, len(s.allSubs))
	var removedSubIDs []string
	for _, sub := range s.allSubs {
		if sub == nil {
			continue
		}
		if sub.UserID == userID && !(sub.Status == "active" && sub.PaidAmountYuan.GreaterThan(decimal.Zero)) {
			removedSubIDs = append(removedSubIDs, sub.ID)
			continue
		}
		keptSubs = append(keptSubs, sub)
	}
	s.allSubs = keptSubs
	if act, ok := s.activeSubs[userID]; ok && act != nil && !act.PaidAmountYuan.GreaterThan(decimal.Zero) {
		delete(s.activeSubs, userID)
	}
	for _, rid := range removedSubIDs {
		for _, other := range s.allSubs {
			if other != nil && other.UpgradedToID == rid {
				other.UpgradedToID = ""
			}
		}
		for _, hold := range s.holds {
			if hold != nil && hold.SourceSubscriptionID != nil && *hold.SourceSubscriptionID == rid {
				hold.SourceSubscriptionID = nil
			}
		}
		if conn != nil && rid != "" {
			_ = conn.Table("subscriptions").Where("upgraded_to_id = ?", rid).Update("upgraded_to_id", nil).Error
			_ = conn.Table("credit_holds").Where("source_subscription_id = ?", rid).Update("source_subscription_id", nil).Error
			_ = conn.Table("device_rebind_logs").Where("subscription_id = ?", rid).Update("subscription_id", nil).Error
			_ = conn.Where("id = ?", rid).Delete(&subscriptionRow{}).Error
		}
	}

	delete(s.devices, userID)
	delete(s.wallets, userID)
	delete(s.welcomeIssued, userID)
	for fp, owner := range s.trialClaims {
		if owner == userID {
			delete(s.trialClaims, fp)
		}
	}
	if conn != nil {
		_ = conn.Where("user_phone = ?", userID).Delete(&userDeviceRow{}).Error
		_ = conn.Where("user_phone = ?", userID).Delete(&trialClaimRow{}).Error
		_ = conn.Where("user_phone = ?", userID).Delete(&walletRow{}).Error
	}
}
