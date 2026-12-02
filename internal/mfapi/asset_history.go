package mfapi

import (
	"context"
	"strconv"
	"time"

	"mf-importer/internal/model"
	"mf-importer/internal/openapi"
)

type assetHistoryRepository interface {
	ListAssetHistoriesInRange(context.Context, time.Time, time.Time) ([]model.AssetHistory, error)
	LatestAssetHistory(context.Context, time.Time, bool) (*model.AssetHistory, error)
}

type assetHistoryService struct {
	repo assetHistoryRepository
	now  func() time.Time
}

func (a *APIService) GetAssetHistory(ctx context.Context, p openapi.GetAssetHistoryParams) (openapi.AssetHistoryPage, error) {
	return (assetHistoryService{a.assetHistoryRepo, time.Now}).history(ctx, p)
}

// assetHistoryPoint は1行を decimal string の点へ変換する。row が nil
// (該当行なし) の場合は全額が null の点を返す。資産はストックなので行を合計しない。
func assetHistoryPoint(row *model.AssetHistory) openapi.AssetHistoryPoint {
	if row == nil {
		return openapi.AssetHistoryPoint{}
	}
	text := func(v int) *string { return new(strconv.FormatInt(int64(v), 10)) }
	return openapi.AssetHistoryPoint{
		TotalAmount:       text(row.TotalAmount),
		CashDepositCrypto: text(row.CashDepositCrypto),
		Stocks:            text(row.Stocks),
		InvestmentTrusts:  text(row.InvestmentTrusts),
		Points:            text(row.Points),
	}
}

func (s assetHistoryService) history(ctx context.Context, p openapi.GetAssetHistoryParams) (openapi.AssetHistoryPage, error) {
	result := openapi.AssetHistoryPage{Items: []openapi.AssetHistoryPoint{}}
	rangeMode := p.From != nil || p.To != nil
	if !rangeMode {
		if p.Interval != nil || p.Limit != nil || p.Offset != nil {
			return result, model.ErrInvalidFinancialAssetRequest
		}
		at := s.now()
		if p.At != nil {
			at = *p.At
		}
		if !validFinancialTime(at) {
			return result, model.ErrInvalidFinancialAssetRequest
		}
		row, err := s.repo.LatestAssetHistory(ctx, at, true)
		if err != nil {
			return result, err
		}
		point := assetHistoryPoint(row)
		timestamp := at.In(jst).Format(time.RFC3339Nano)
		point.Timestamp = &timestamp
		result.Items = append(result.Items, point)
		return result, nil
	}
	if p.At != nil || p.From == nil || p.To == nil {
		return result, model.ErrInvalidFinancialAssetRequest
	}
	from := financialDate(p.From.Time)
	to := financialDate(p.To.Time)
	if !validFinancialTime(from) || !validFinancialTime(to) || !from.Before(to) {
		return result, model.ErrInvalidFinancialAssetRequest
	}
	interval := "day"
	if p.Interval != nil {
		interval = string(*p.Interval)
	}
	if interval != "day" && interval != "month" {
		return result, model.ErrInvalidFinancialAssetRequest
	}
	limit, err := financialLimit(p.Limit)
	if err != nil {
		return result, err
	}
	offset, err := financialOffset(p.Offset)
	if err != nil {
		return result, err
	}
	// Count before adding offset to avoid date arithmetic overflow on large inputs.
	// The same period math as balances keeps pagination semantics identical.
	count := int((to.Unix() - from.Unix()) / 86400)
	if interval == "month" {
		count = (to.Year()-from.Year())*12 + int(to.Month()-from.Month())
		if to.Day() > 1 {
			count++
		}
	}
	if offset >= count {
		return result, nil
	}
	start := from
	if offset > 0 {
		if interval == "month" {
			start = time.Date(from.Year(), from.Month()+time.Month(offset), 1, 0, 0, 0, 0, jst)
		} else {
			start = from.AddDate(0, 0, offset)
		}
	}
	type period struct{ start, end time.Time }
	periods := []period{}
	for t := start; t.Before(to) && len(periods) < limit; {
		end := t.AddDate(0, 0, 1)
		if interval == "month" {
			end = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, jst)
		}
		if end.After(to) {
			end = to
		}
		periods = append(periods, period{t, end})
		t = end
	}
	pageEnd := periods[len(periods)-1].end
	// Rows strictly before the range carry forward into the first periods, and
	// remain null until the first row exists. Rows inside [start, pageEnd) are
	// consumed oldest first, one period at a time.
	carry, err := s.repo.LatestAssetHistory(ctx, start, false)
	if err != nil {
		return result, err
	}
	rows, err := s.repo.ListAssetHistoriesInRange(ctx, start, pageEnd)
	if err != nil {
		return result, err
	}
	index := 0
	for _, period := range periods {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		for index < len(rows) && rows[index].Date.Before(period.end) {
			carry = &rows[index]
			index++
		}
		point := assetHistoryPoint(carry)
		a, b := period.start.Format(time.DateOnly), period.end.Format(time.DateOnly)
		point.PeriodStart = &a
		point.PeriodEnd = &b
		result.Items = append(result.Items, point)
	}
	return result, nil
}
