package worker

import (
	"context"
	"time"

	gatewayservice "halo-canvas/internal/module/gateway/service"
	"halo-canvas/internal/shared/async"
)

// Start 启动模型网关异步视频终态巡检协程（统一由 shared/async.Go 托管）：
// 对客户端中途关闭/断网未继续轮询的 running 异步视频任务主动回源核实终态，完成 30 天原片落盘与实扣结算或失败解冻。
func Start(ctx context.Context, svc *gatewayservice.Service, interval time.Duration) {
	if svc == nil {
		return
	}
	if interval <= 0 {
		interval = 15 * time.Second
	}
	async.Go("gateway.async-video-reconcile-worker", func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _, _ = svc.ReconcileRunningAsyncCalls(ctx, 20*time.Second)
			}
		}
	})
}
