package service

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
	billingcontract "halo-canvas/internal/module/billing/contract"
	gatewaycontract "halo-canvas/internal/module/gateway/contract"
)

func (s *Service) GetDashboardSummary(ctx context.Context, days int) (*DashboardSummary, error) {
	if days < 7 {
		days = 14
	}
	if days > 90 {
		days = 90
	}

	s.mu.RLock()
	iamDir := s.iamDir
	billingSvc := s.billingSvc
	gatewaySvc := s.gatewaySvc
	contentStats := s.contentStats
	s.mu.RUnlock()

	var totalUsers int64
	if iamDir != nil {
		totalUsers, _ = iamDir.CountUsers(ctx)
	}

	var communityCount int64
	if contentStats != nil {
		communityCount, _ = contentStats.CountCommunityCanvases(ctx)
	}

	bStats := &billingcontract.BillingStats{
		DailyRevenue: make(map[string]decimal.Decimal),
	}
	if billingSvc != nil {
		if got, err := billingSvc.DashboardStats(ctx, days); err == nil && got != nil {
			bStats = got
		}
	}

	gStats := &gatewaycontract.GatewayStats{
		DailyCalls:     make(map[string]gatewaycontract.DailyCallStat),
		ByModality:     []gatewaycontract.ModalityStat{},
		ProviderHealth: []gatewaycontract.ProviderHealth{},
	}
	if gatewaySvc != nil {
		if got, err := gatewaySvc.DashboardStats(ctx, days); err == nil && got != nil {
			gStats = got
		}
	}

	revenueYuan := bStats.GrossRevenueYuan.Round(2)
	consumedYuan := gStats.TotalSaleYuan.Round(6)
	upstreamCostYuan := gStats.TotalCostYuan.Round(6)

	marginStr := "0.00"
	if consumedYuan.GreaterThan(decimal.Zero) {
		margin := consumedYuan.Sub(upstreamCostYuan).Div(consumedYuan).Mul(decimal.NewFromInt(100))
		marginStr = margin.StringFixed(2)
	} else if revenueYuan.GreaterThan(decimal.Zero) {
		margin := revenueYuan.Sub(upstreamCostYuan).Div(revenueYuan).Mul(decimal.NewFromInt(100))
		marginStr = margin.StringFixed(2)
	}

	successRateStr := "100.00"
	if gStats.CallsTotal > 0 {
		sr := decimal.NewFromInt(int64(gStats.SucceededTotal)).
			Div(decimal.NewFromInt(int64(gStats.CallsTotal))).
			Mul(decimal.NewFromInt(100))
		successRateStr = sr.StringFixed(2)
	}

	beijingZone := time.FixedZone("Asia/Shanghai", 8*3600)
	nowCST := time.Now().In(beijingZone)
	trends := make([]DailyTrendPoint, 0, days)
	for i := days - 1; i >= 0; i-- {
		dayKey := nowCST.AddDate(0, 0, -i).Format("2006-01-02")
		rev := decimal.Zero
		if bStats.DailyRevenue != nil {
			if v, ok := bStats.DailyRevenue[dayKey]; ok {
				rev = v.Round(2)
			}
		}
		var callStat gatewaycontract.DailyCallStat
		if gStats.DailyCalls != nil {
			callStat = gStats.DailyCalls[dayKey]
		}
		trends = append(trends, DailyTrendPoint{
			Date:         dayKey,
			RevenueYuan:  rev,
			ConsumedYuan: callStat.SaleYuan.Round(6),
			CostYuan:     callStat.CostYuan.Round(6),
			Calls:        callStat.Calls,
		})
	}

	modalities := gStats.ByModality
	if modalities == nil {
		modalities = []gatewaycontract.ModalityStat{}
	}
	health := gStats.ProviderHealth
	if health == nil {
		health = []gatewaycontract.ProviderHealth{}
	}

	return &DashboardSummary{
		TotalRevenueYuan:        revenueYuan,
		ActivePaidSubscribers:   bStats.ActivePaidSubscribers,
		PaidOrdersCount:         bStats.PaidOrdersCount,
		TotalUsers:              totalUsers,
		WalletBalanceTotalYuan:  bStats.TotalBalanceYuan.Round(6),
		WalletFrozenTotalYuan:   bStats.TotalFrozenYuan.Round(6),
		CommunityCanvasesCount:  communityCount,
		TotalConsumedYuan:       consumedYuan,
		TotalUpstreamCostYuan:   upstreamCostYuan,
		EstimatedGrossMarginPct: marginStr,
		TotalGenerationTasks:    gStats.CallsTotal,
		CallsToday:              gStats.CallsToday,
		TaskSuccessRatePct:      successRateStr,
		DailyTrends:             trends,
		ModalityBreakdown:       modalities,
		ProviderHealth:          health,
	}, nil
}
