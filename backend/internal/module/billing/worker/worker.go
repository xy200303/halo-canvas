package worker

import (
	"context"
	"time"

	billingservice "halo-canvas/internal/module/billing/service"
	"halo-canvas/internal/shared/async"
)

// Start 启动商业计费后台异步维护协程（统一经 shared/async.Go 托管 panic recover）：
// 1. 重试 settlement_queue 中暂未完成的两步结算凭据；
// 2. 清理过期未付订单、超时僵尸冻结单并执行季/年卡 30 天滚动发放。
func Start(ctx context.Context, svc *billingservice.Service, interval time.Duration) {
	if svc == nil {
		return
	}
	if interval <= 0 {
		interval = 30 * time.Second
	}
	async.Go("billing.settlement-and-maintenance-worker", func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = svc.RetrySettlements(ctx, 50)
				_, _, _ = svc.SweepMaintenance(ctx, 15*time.Minute)
			}
		}
	})
}
