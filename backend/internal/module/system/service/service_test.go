package service_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/infrastructure/database"
	billingcontract "halo-canvas/internal/module/billing/contract"
	gatewaycontract "halo-canvas/internal/module/gateway/contract"
	iamcontract "halo-canvas/internal/module/iam/contract"
	systemclient "halo-canvas/internal/module/system/client"
	systemmodel "halo-canvas/internal/module/system/model"
	systemservice "halo-canvas/internal/module/system/service"
	"halo-canvas/internal/shared/uuidv7"
)

type stubIAMDir struct{}

func (stubIAMDir) CurrentActor(context.Context, string) (iamcontract.Actor, error) {
	return iamcontract.Actor{}, nil
}
func (stubIAMDir) CheckPermission(string, string) bool { return false }
func (stubIAMDir) GetPublicAuthConfig(context.Context) iamcontract.PublicAuthConfig {
	return iamcontract.PublicAuthConfig{}
}
func (stubIAMDir) FindUser(context.Context, string) (*iamcontract.UserSummary, error) {
	return nil, nil
}
func (stubIAMDir) ResolveUsers(context.Context, []string) (map[string]iamcontract.UserSummary, error) {
	return nil, nil
}
func (stubIAMDir) CountUsers(context.Context) (int64, error) { return 42, nil }

type stubContentStats struct{}

func (stubContentStats) CountCommunityCanvases(context.Context) (int64, error) { return 8, nil }

type stubBillingSvc struct{ billingcontract.Service }

func (stubBillingSvc) DashboardStats(context.Context, int) (*billingcontract.BillingStats, error) {
	today := time.Now().UTC().Format("2006-01-02")
	return &billingcontract.BillingStats{
		ActivePaidSubscribers: 15,
		PaidOrdersCount:       20,
		GrossRevenueYuan:      decimal.RequireFromString("1980.00"),
		TotalBalanceYuan:      decimal.RequireFromString("650.50"),
		TotalFrozenYuan:       decimal.RequireFromString("12.25"),
		DailyRevenue: map[string]decimal.Decimal{
			today: decimal.RequireFromString("299.00"),
		},
	}, nil
}

type stubGatewaySvc struct{ gatewaycontract.Service }

func (stubGatewaySvc) DashboardStats(context.Context, int) (*gatewaycontract.GatewayStats, error) {
	today := time.Now().UTC().Format("2006-01-02")
	return &gatewaycontract.GatewayStats{
		CallsTotal:     100,
		CallsToday:     25,
		SucceededTotal: 96,
		TotalSaleYuan:  decimal.RequireFromString("120.00"),
		TotalCostYuan:  decimal.RequireFromString("48.00"),
		DailyCalls: map[string]gatewaycontract.DailyCallStat{
			today: {
				Calls:    25,
				SaleYuan: decimal.RequireFromString("30.00"),
				CostYuan: decimal.RequireFromString("12.00"),
			},
		},
		ByModality: []gatewaycontract.ModalityStat{
			{MediaType: "image", Calls: 60, SaleYuan: decimal.RequireFromString("60.00"), CostYuan: decimal.RequireFromString("24.00")},
			{MediaType: "video", Calls: 40, SaleYuan: decimal.RequireFromString("60.00"), CostYuan: decimal.RequireFromString("24.00")},
		},
		ProviderHealth: []gatewaycontract.ProviderHealth{
			{ProviderCode: "openai_chat", AvgLatencyMs: 320, ErrorRatePct: "1.00", Status: "healthy"},
		},
	}, nil
}

func TestSystemSettingsDictsReleasesAuditAndDashboard(t *testing.T) {
	ctx := context.Background()

	pluginSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
			"version": 1,
			"plugins": [
				{"id": "webdav-sync", "name": "canvas-plugin-webdav-sync"},
				{"id": "kling-byok", "name": "kling", "icon": "./icons/kling.png", "versions": {"1.0.0": {"tarball": "dist/kling-1.0.0.tgz"}}}
			]
		}`))
	}))
	defer pluginSrv.Close()

	repo := systemmodel.New(database.NewMemory())
	svc := systemservice.New(
		repo,
		systemclient.NewPluginRegistryClient(),
		"local",
		stubIAMDir{},
		stubBillingSvc{},
		stubGatewaySvc{},
		stubContentStats{},
	)

	// 1. Built-in dictionaries & UUIDv7 IDs
	dts, err := svc.ListDictTypes(ctx)
	if err != nil || len(dts) != 6 {
		t.Fatalf("expected 6 seeded builtin dict types, got %d err=%v", len(dts), err)
	}
	for _, dt := range dts {
		if !uuidv7.IsValid(dt.ID) {
			t.Fatalf("expected UUIDv7 dict type ID, got %q", dt.ID)
		}
	}
	if err := svc.DeleteDictType(ctx, "media_modality"); err == nil {
		t.Fatalf("expected builtin dict type deletion to be protected")
	}

	// 2. App releases & platform filter
	rels, err := svc.ListReleasesForPlatform(ctx, "win32")
	if err != nil || len(rels) != 1 || !uuidv7.IsValid(rels[0].ID) {
		t.Fatalf("expected seeded win32 release with UUIDv7 ID, got %+v err=%v", rels, err)
	}

	// 3. Audit log UUIDv7
	opID := uuidv7.New()
	svc.RecordAudit(ctx, opID, "13800000000", "update_system_settings", "sys_config", "local", "127.0.0.1", map[string]any{"k": "v"})
	audits, err := svc.ListAuditLogs(ctx, "", "", "")
	if err != nil || len(audits) != 1 || !uuidv7.IsValid(audits[0].ID) {
		t.Fatalf("expected 1 UUIDv7 audit log, got %+v err=%v", audits, err)
	}

	// 4. Plugin registry URL validation & normalization + filtering webdav-sync
	cur := svc.GetSystemSettings(ctx)
	cur.PluginRegistryURL = pluginSrv.URL + "/index.json"
	if _, err := svc.UpdateSystemSettings(ctx, cur); err != nil {
		t.Fatalf("update plugin registry URL: %v", err)
	}
	idxJSON := string(svc.GetPluginRegistryIndex(ctx))
	if strings.Contains(idxJSON, "webdav-sync") || !strings.Contains(idxJSON, pluginSrv.URL+"/icons/kling.png") {
		t.Fatalf("unexpected normalized plugin index: %s", idxJSON)
	}

	// 5. Dashboard summary aggregation across 4 domain contracts
	dash, err := svc.GetDashboardSummary(ctx, 14)
	if err != nil {
		t.Fatalf("get dashboard summary: %v", err)
	}
	if dash.TotalUsers != 42 || dash.CommunityCanvasesCount != 8 || dash.ActivePaidSubscribers != 15 || dash.PaidOrdersCount != 20 {
		t.Fatalf("dashboard counts mismatch: %+v", dash)
	}
	if dash.EstimatedGrossMarginPct != "60.00" || dash.TaskSuccessRatePct != "96.00" || len(dash.DailyTrends) != 14 {
		t.Fatalf("dashboard ratios/trends mismatch: margin=%s sr=%s trends=%d", dash.EstimatedGrossMarginPct, dash.TaskSuccessRatePct, len(dash.DailyTrends))
	}
}
