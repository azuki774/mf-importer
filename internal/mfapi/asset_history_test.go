package mfapi

import (
	"context"
	"errors"
	"mf-importer/internal/model"
	"mf-importer/internal/openapi"
	"testing"
	"time"
)

func assetHistoryTestClock() time.Time {
	return time.Date(2000, 3, 1, 12, 0, 0, 0, jst)
}

func TestAssetHistorySingleMode(t *testing.T) {
	svc := assetHistoryService{repo: syntheticAssetHistoryRepository(), now: assetHistoryTestClock}
	// No parameters: current point = latest row, timestamp = fixed now.
	page, err := svc.history(context.Background(), openapi.GetAssetHistoryParams{})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("current point: %v", err)
	}
	point := page.Items[0]
	if point.Timestamp == nil || *point.Timestamp != "2000-03-01T12:00:00+09:00" {
		t.Fatalf("current timestamp: %v", point.Timestamp)
	}
	if point.PeriodStart != nil || point.PeriodEnd != nil {
		t.Fatal("single mode must not set period fields")
	}
	if point.TotalAmount == nil || *point.TotalAmount != "210" || *point.CashDepositCrypto != "80" || *point.Stocks != "120" || *point.InvestmentTrusts != "8" || *point.Points != "2" {
		t.Fatalf("current amounts: %+v", point)
	}
	// at is inclusive: the row dated exactly at's JST calendar day applies.
	at := financialTestPtr(time.Date(2000, 1, 3, 0, 0, 0, 0, jst))
	page, err = svc.history(context.Background(), openapi.GetAssetHistoryParams{At: at})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("at point: %v", err)
	}
	if page.Items[0].Timestamp == nil || *page.Items[0].Timestamp != "2000-01-03T00:00:00+09:00" {
		t.Fatalf("at timestamp: %v", page.Items[0].Timestamp)
	}
	if page.Items[0].TotalAmount == nil || *page.Items[0].TotalAmount != "130" {
		t.Fatalf("at amounts: %+v", page.Items[0])
	}
	// Before the first row: one item, all amounts null.
	before := financialTestPtr(time.Date(1999, 12, 31, 0, 0, 0, 0, jst))
	page, err = svc.history(context.Background(), openapi.GetAssetHistoryParams{At: before})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("empty at point: %v", err)
	}
	if page.Items[0].TotalAmount != nil || page.Items[0].Points != nil {
		t.Fatal("amounts must stay null before the first row")
	}
}

func TestAssetHistoryDailyRange(t *testing.T) {
	svc := assetHistoryService{repo: syntheticAssetHistoryRepository(), now: assetHistoryTestClock}
	page, err := svc.history(context.Background(), openapi.GetAssetHistoryParams{
		From: financialTestDate("2000-01-01"), To: financialTestDate("2000-01-05"),
	})
	if err != nil || len(page.Items) != 4 {
		t.Fatalf("daily range: %v %d", err, len(page.Items))
	}
	// 2000-01-02 has no row and carries 01-01 forward; periods tile [from, to).
	wantStart := []string{"2000-01-01", "2000-01-02", "2000-01-03", "2000-01-04"}
	wantTotal := []string{"120", "120", "130", "130"}
	wantPeriod := map[string]string{"2000-01-01": "2000-01-02", "2000-01-02": "2000-01-03", "2000-01-03": "2000-01-04", "2000-01-04": "2000-01-05"}
	for i, item := range page.Items {
		if item.Timestamp != nil || item.PeriodStart == nil || item.PeriodEnd == nil {
			t.Fatalf("range item %d mode fields: %+v", i, item)
		}
		if *item.PeriodStart != wantStart[i] || *item.PeriodEnd != wantPeriod[wantStart[i]] {
			t.Fatalf("range item %d period: %s..%s", i, *item.PeriodStart, *item.PeriodEnd)
		}
		if item.TotalAmount == nil || *item.TotalAmount != wantTotal[i] {
			t.Fatalf("range item %d total: %v", i, item.TotalAmount)
		}
	}
}

func TestAssetHistoryMonthlyRange(t *testing.T) {
	svc := assetHistoryService{repo: syntheticAssetHistoryRepository(), now: assetHistoryTestClock}
	page, err := svc.history(context.Background(), openapi.GetAssetHistoryParams{
		From: financialTestDate("1999-12-01"), To: financialTestDate("2000-02-03"),
		Interval: financialTestPtr(openapi.GetAssetHistoryParamsIntervalMonth),
	})
	if err != nil || len(page.Items) != 3 {
		t.Fatalf("monthly range: %v %d", err, len(page.Items))
	}
	// December 1999 has no row at all: null. January uses its last row (01-31);
	// February uses its row dated 02-01 even though the range ends on 02-03.
	want := []struct {
		start string
		total *string
	}{{"1999-12-01", nil}, {"2000-01-01", financialTestPtr("200")}, {"2000-02-01", financialTestPtr("210")}}
	for i, item := range page.Items {
		if item.PeriodStart == nil || *item.PeriodStart != want[i].start {
			t.Fatalf("month %d period: %v", i, item.PeriodStart)
		}
		if (item.TotalAmount == nil) != (want[i].total == nil) || (item.TotalAmount != nil && *item.TotalAmount != *want[i].total) {
			t.Fatalf("month %d total: %v, want %v", i, item.TotalAmount, want[i].total)
		}
	}
}

func TestAssetHistoryCarriesForwardFromBeforeRange(t *testing.T) {
	svc := assetHistoryService{repo: syntheticAssetHistoryRepository(), now: assetHistoryTestClock}
	page, err := svc.history(context.Background(), openapi.GetAssetHistoryParams{
		From: financialTestDate("2000-02-05"), To: financialTestDate("2000-02-08"),
	})
	if err != nil || len(page.Items) != 3 {
		t.Fatalf("after-range carry: %v %d", err, len(page.Items))
	}
	for i, item := range page.Items {
		if item.TotalAmount == nil || *item.TotalAmount != "210" {
			t.Fatalf("item %d must carry the 2000-02-01 row: %v", i, item.TotalAmount)
		}
	}
}

func TestAssetHistoryPagination(t *testing.T) {
	svc := assetHistoryService{repo: syntheticAssetHistoryRepository(), now: assetHistoryTestClock}
	limit := financialTestPtr(2)
	page, err := svc.history(context.Background(), openapi.GetAssetHistoryParams{
		From: financialTestDate("2000-01-01"), To: financialTestDate("2000-01-05"), Limit: limit,
	})
	if err != nil || len(page.Items) != 2 || *page.Items[0].PeriodStart != "2000-01-01" {
		t.Fatalf("first page: %v", err)
	}
	page, err = svc.history(context.Background(), openapi.GetAssetHistoryParams{
		From: financialTestDate("2000-01-01"), To: financialTestDate("2000-01-05"), Limit: limit, Offset: financialTestPtr(2),
	})
	if err != nil || len(page.Items) != 2 || *page.Items[0].PeriodStart != "2000-01-03" {
		t.Fatalf("second page: %v", err)
	}
	page, err = svc.history(context.Background(), openapi.GetAssetHistoryParams{
		From: financialTestDate("2000-01-01"), To: financialTestDate("2000-01-05"), Offset: financialTestPtr(4),
	})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("offset beyond range must return empty items: %v", err)
	}
}

func TestAssetHistoryInvalidRequests(t *testing.T) {
	svc := assetHistoryService{repo: syntheticAssetHistoryRepository(), now: assetHistoryTestClock}
	date := financialTestDate("2000-01-01")
	at := financialTestPtr(time.Date(2000, 1, 1, 0, 0, 0, 0, jst))
	week := financialTestPtr(openapi.GetAssetHistoryParamsInterval("week"))
	for _, p := range []openapi.GetAssetHistoryParams{
		{At: at, From: date, To: financialTestDate("2000-02-01")},
		{From: date},
		{To: date},
		{At: at, Limit: financialTestPtr(1)},
		{From: date, To: date},
		{From: financialTestDate("2000-02-01"), To: date},
		{From: date, To: financialTestDate("2000-02-01"), Interval: week},
		{From: date, To: financialTestDate("2000-02-01"), Limit: financialTestPtr(501)},
		{From: date, To: financialTestDate("2000-02-01"), Offset: financialTestPtr(-1)},
		{At: financialTestPtr(time.Date(10000, 1, 1, 0, 0, 0, 0, jst))},
	} {
		if _, err := svc.history(context.Background(), p); !errors.Is(err, model.ErrInvalidFinancialAssetRequest) {
			t.Fatalf("expected 400 for %+v, got %v", p, err)
		}
	}
}

func TestAssetHistoryRepositoryError(t *testing.T) {
	svc := assetHistoryService{repo: failingAssetHistoryRepository{err: errors.New("boom")}, now: assetHistoryTestClock}
	if _, err := svc.history(context.Background(), openapi.GetAssetHistoryParams{}); err == nil {
		t.Fatal("repository failure must propagate")
	}
}

type failingAssetHistoryRepository struct{ err error }

func (f failingAssetHistoryRepository) ListAssetHistoriesInRange(context.Context, time.Time, time.Time) ([]model.AssetHistory, error) {
	return nil, f.err
}
func (f failingAssetHistoryRepository) LatestAssetHistory(context.Context, time.Time, bool) (*model.AssetHistory, error) {
	return nil, f.err
}
