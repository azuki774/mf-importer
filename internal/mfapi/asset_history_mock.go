package mfapi

import (
	"context"
	"mf-importer/internal/model"
	"mf-importer/internal/openapi"
	"time"
)

func (m *MockAPIService) GetAssetHistory(ctx context.Context, p openapi.GetAssetHistoryParams) (openapi.AssetHistoryPage, error) {
	return (assetHistoryService{repo: syntheticAssetHistoryRepository(), now: time.Now}).history(ctx, p)
}

// These fixed, hand-written rows are entirely synthetic. They never load
// personal financial data, and exercise the same carry-forward/null handling
// as DB mode: a gap inside the range (no row on 2000-01-02) and a month-end row.
func syntheticAssetHistoryRepository() memoryAssetHistoryRepository {
	jan1 := time.Date(2000, 1, 1, 0, 0, 0, 0, jst)
	jan3 := time.Date(2000, 1, 3, 0, 0, 0, 0, jst)
	jan31 := time.Date(2000, 1, 31, 0, 0, 0, 0, jst)
	feb1 := time.Date(2000, 2, 1, 0, 0, 0, 0, jst)
	rows := []model.AssetHistory{
		{Date: jan1, TotalAmount: 120, CashDepositCrypto: 70, Stocks: 40, InvestmentTrusts: 8, Points: 2},
		{Date: jan3, TotalAmount: 130, CashDepositCrypto: 70, Stocks: 50, InvestmentTrusts: 8, Points: 2},
		{Date: jan31, TotalAmount: 200, CashDepositCrypto: 80, Stocks: 110, InvestmentTrusts: 8, Points: 2},
		{Date: feb1, TotalAmount: 210, CashDepositCrypto: 80, Stocks: 120, InvestmentTrusts: 8, Points: 2},
	}
	return memoryAssetHistoryRepository{rows: rows}
}

type memoryAssetHistoryRepository struct{ rows []model.AssetHistory }

func (m memoryAssetHistoryRepository) ListAssetHistoriesInRange(ctx context.Context, from, to time.Time) ([]model.AssetHistory, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows := []model.AssetHistory{}
	for _, row := range m.rows {
		if !row.Date.Before(from) && row.Date.Before(to) {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (m memoryAssetHistoryRepository) LatestAssetHistory(ctx context.Context, at time.Time, inclusive bool) (*model.AssetHistory, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var result *model.AssetHistory
	for i, row := range m.rows {
		if row.Date.After(at) || !inclusive && row.Date.Equal(at) {
			continue
		}
		if result == nil || row.Date.After(result.Date) {
			result = &m.rows[i]
		}
	}
	return result, nil
}
