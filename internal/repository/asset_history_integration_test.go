package repository_test

import (
	"context"
	"testing"
	"time"

	"mf-importer/internal/repository"
)

func TestAssetHistoryReadsMariaDB(t *testing.T) {
	gdb := financialTestDB(t)
	db := &repository.DBClient{Conn: gdb}
	ctx := context.Background()
	// All rows below are hand-written synthetic data.
	exec := func(query string, args ...any) {
		t.Helper()
		if gdb.Exec(query, args...).Error != nil {
			t.Fatal("seed synthetic asset history")
		}
	}
	exec("INSERT INTO asset_history (date,total_amount,cash_deposit_crypto,stocks,investment_trusts,points,details) VALUES ('1999-12-15',100,60,30,8,2,'synthetic')")
	exec("INSERT INTO asset_history (date,total_amount,cash_deposit_crypto,stocks,investment_trusts,points) VALUES ('2000-01-01',120,70,40,8,2)")
	exec("INSERT INTO asset_history (date,total_amount,cash_deposit_crypto,stocks,investment_trusts,points) VALUES ('2000-01-03',130,70,50,8,2)")
	exec("INSERT INTO asset_history (date,total_amount,cash_deposit_crypto,stocks,investment_trusts,points) VALUES ('2000-01-31',200,80,110,8,2)")

	jst := time.FixedZone("Asia/Tokyo", 9*60*60)
	date := func(s string) time.Time {
		t.Helper()
		d, err := time.ParseInLocation(time.DateOnly, s, jst)
		if err != nil {
			t.Fatal("invalid test date")
		}
		return d
	}

	// Range is [from, to) and ordered by date ascending; 01-03 is excluded.
	rows, err := db.ListAssetHistoriesInRange(ctx, date("1999-12-31"), date("2000-01-03"))
	if err != nil || len(rows) != 1 || rows[0].Date.Format(time.DateOnly) != "2000-01-01" {
		t.Fatalf("range read: %v %d", err, len(rows))
	}
	rows, err = db.ListAssetHistoriesInRange(ctx, date("1999-12-01"), date("2000-02-01"))
	if err != nil || len(rows) != 4 {
		t.Fatalf("full range read: %v %d", err, len(rows))
	}
	for i, want := range []string{"1999-12-15", "2000-01-01", "2000-01-03", "2000-01-31"} {
		if rows[i].Date.Format(time.DateOnly) != want {
			t.Fatalf("range order: index %d is %s, want %s", i, rows[i].Date.Format(time.DateOnly), want)
		}
	}
	if rows[3].TotalAmount != 200 || rows[3].CashDepositCrypto != 80 || rows[3].Stocks != 110 || rows[3].InvestmentTrusts != 8 || rows[3].Points != 2 {
		t.Fatalf("synthetic amounts: %+v", rows[3])
	}

	// Latest is inclusive by default (date <= at) and strict before otherwise.
	row, err := db.LatestAssetHistory(ctx, date("2000-01-02"), true)
	if err != nil || row == nil || row.Date.Format(time.DateOnly) != "2000-01-01" || row.TotalAmount != 120 {
		t.Fatalf("inclusive latest: %v %v", err, row)
	}
	row, err = db.LatestAssetHistory(ctx, date("2000-01-02"), false)
	if err != nil || row == nil || row.Date.Format(time.DateOnly) != "2000-01-01" {
		t.Fatalf("exclusive latest before first gap: %v %v", err, row)
	}
	row, err = db.LatestAssetHistory(ctx, date("2000-01-03"), true)
	if err != nil || row == nil || row.Date.Format(time.DateOnly) != "2000-01-03" || row.TotalAmount != 130 {
		t.Fatalf("inclusive latest on a row date: %v %v", err, row)
	}
	row, err = db.LatestAssetHistory(ctx, date("1999-01-01"), true)
	if err != nil || row != nil {
		t.Fatalf("latest before any row must be nil: %v %v", err, row)
	}

	// The untouched legacy reads keep working alongside the range reads.
	legacy, err := db.GetAssetHistoryByDate(ctx, date("2000-01-31"))
	if err != nil || legacy.TotalAmount != 200 {
		t.Fatalf("legacy read by date: %v", err)
	}
}
