package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	billingcontract "halo-canvas/internal/module/billing/contract"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

// RequestDigest 生成预冻结幂等参数摘要：相同 (user_id, request_key) 且摘要一致视为安全重试，摘要不同则报 HOLD_CONFLICT。
func RequestDigest(in billingcontract.PreChargeInput) string {
	canonical := fmt.Sprintf(
		"%s|%s|%s|%d|%d|%s|%s|%s|%s|%s|%s|%s|%t",
		strings.TrimSpace(in.ModelKey),
		strings.TrimSpace(in.MediaType),
		strings.TrimSpace(in.Snapshot.Unit),
		in.EstimatedPrompt,
		in.MaxTokens,
		in.Units.Round(6).StringFixed(6),
		in.Snapshot.SaleUnit.Round(6).StringFixed(6),
		in.Snapshot.SaleInputPerM.Round(6).StringFixed(6),
		in.Snapshot.SaleOutputPerM.Round(6).StringFixed(6),
		in.Snapshot.SaleCachedPerM.Round(6).StringFixed(6),
		in.Snapshot.MinChargeYuan.Round(6).StringFixed(6),
		in.Snapshot.DiscountRate.Round(6).StringFixed(6),
		in.Snapshot.IsFree,
	)
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

// PreCharge 执行第一阶段预冻结：校验价格快照、锁定可用余额、动态钳制最大可承受输出 Token 并写入 hold_events。
func (s *Service) PreCharge(ctx context.Context, input billingcontract.PreChargeInput) (*billingcontract.HoldReceipt, error) {
	uid := strings.TrimSpace(input.UserID)
	if uid == "" || strings.TrimSpace(input.ModelKey) == "" {
		return nil, errs.BadRequest()
	}
	if err := ValidateSnapshot(input.Snapshot); err != nil {
		return nil, err
	}
	reqKey := strings.TrimSpace(input.RequestID)
	if reqKey == "" {
		reqKey = uuidv7.New()
	}
	input.RequestID = reqKey
	digest := RequestDigest(input)

	// reserved 与 clampedMax 在 Store 行锁内按实时 wallet.Available() 计算，此处先传入 0 交由 ReserveHold 在锁内计算
	hold, err := s.store.ReserveHold(ctx, uid, reqKey, digest, input, input.Units, input.MaxTokens, s.now())
	if err != nil {
		return nil, err
	}
	return &billingcontract.HoldReceipt{
		HoldID:            hold.ID,
		UserID:            hold.UserID,
		ReservedYuan:      hold.ReservedYuan,
		ClampedMaxTokens:  hold.ClampedMaxTokens,
		IsFree:            hold.Funding == "free",
		State:             hold.State,
		AlreadyDispatched: hold.State != "reserved" || hold.DispatchedAt != nil,
	}, nil
}

// BeginDispatch 在真正发起上游模型请求前认领一次性发送权，阻断跨用户或跨模型盗刷与并发重放。
func (s *Service) BeginDispatch(ctx context.Context, dispatch billingcontract.Dispatch) error {
	if strings.TrimSpace(dispatch.HoldID) == "" ||
		strings.TrimSpace(dispatch.UserID) == "" ||
		strings.TrimSpace(dispatch.ModelKey) == "" {
		return errs.Forbidden(errs.CodeDispatchForbidden)
	}
	return s.store.ClaimDispatch(ctx, dispatch, s.now())
}

// Settle 执行第二阶段两步结算：先将上游原始用量凭据落入 settlement_queue，再在单笔钱包事务内扣减真实金额并释放预留冻结。
func (s *Service) Settle(ctx context.Context, input billingcontract.SettleInput) (*billingcontract.SettleReceipt, error) {
	holdID := strings.TrimSpace(input.HoldID)
	if holdID == "" {
		return nil, errs.BadRequest()
	}
	input.HoldID = holdID
	now := s.now()
	if input.NotStarted {
		return s.store.ApplySettlement(ctx, input, "", now)
	}
	rawBytes, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	qItem, err := s.store.EnqueueSettlement(ctx, holdID, string(rawBytes), now)
	if err != nil {
		return nil, err
	}
	qID := ""
	if qItem != nil {
		qID = qItem.ID
	}
	return s.store.ApplySettlement(ctx, input, qID, now)
}

// RetrySettlements 由后台 billing/worker 周期执行，将瞬时故障留在 settlement_queue 中的凭据重放落账。
func (s *Service) RetrySettlements(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		limit = 50
	}
	now := s.now()
	items, err := s.store.ClaimPendingSettlements(ctx, now, limit)
	if err != nil {
		return 0, err
	}
	completed := 0
	for _, item := range items {
		var in billingcontract.SettleInput
		if err := json.Unmarshal([]byte(item.Payload), &in); err != nil {
			continue
		}
		in.HoldID = item.HoldID
		if _, err := s.store.ApplySettlement(ctx, in, item.ID, now); err == nil {
			completed++
		}
	}
	return completed, nil
}

// CancelHold 在未实际发送上游或前置校验失败时全额释放预冻结（零金钱流水污染）。
func (s *Service) CancelHold(ctx context.Context, holdID string) error {
	_, err := s.Settle(ctx, billingcontract.SettleInput{
		HoldID:     strings.TrimSpace(holdID),
		NotStarted: true,
	})
	return err
}

// RefundHold 对已结算的扣费单执行追加式退款流水（kind=refund, original_id 指向原 consume 流水）。
func (s *Service) RefundHold(ctx context.Context, operatorID, holdID, reason string) error {
	cleanHoldID := strings.TrimSpace(holdID)
	if cleanHoldID == "" {
		return errs.BadRequest()
	}
	if err := s.store.RefundSettledHold(ctx, strings.TrimSpace(operatorID), cleanHoldID, strings.TrimSpace(reason), s.now()); err != nil {
		return err
	}
	s.recordAudit(ctx, operatorID, "hold.refund", "billing_hold", cleanHoldID, map[string]any{
		"reason": strings.TrimSpace(reason),
	})
	return nil
}
