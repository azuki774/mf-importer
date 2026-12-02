package repository

import (
	"context"
	"errors"
	"mf-importer/internal/model"
	"mf-importer/internal/openapi"
	"net"
	"time"

	driverMySQL "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const DBConnectRetry = 5
const DBConnectRetryInterval = 5

var NULLtimeTime = time.Time{} // mock

const tableNameDetail = "detail"
const tableNameExtractRule = "extract_rule"
const tableNameImportHistory = "import_history"
const tableNameAssetHistory = "asset_history"
const tableNameSbiSnapshot = "sbi_snapshot"
const tableNameSbiHolding = "sbi_holding"

type DBClient struct {
	Conn *gorm.DB
}

type sbiDatabaseError struct {
	operation string
	cause     error
}

func (e *sbiDatabaseError) Error() string {
	return "SBI database operation failed: " + e.operation
}

func (e *sbiDatabaseError) Unwrap() error { return e.cause }

func newSbiDatabaseError(operation string, err error) error {
	return &sbiDatabaseError{operation: operation, cause: err}
}

// buildMySQLDSN fixes the connection location because DATETIME has no timezone.
// SBI fetched_at values are stored as canonical Asia/Tokyo wall-clock values.
func buildMySQLDSN(host, port, user, pass, name string) string {
	addr := net.JoinHostPort(host, port)
	return user + ":" + pass + "@(" + addr + ")/" + name + "?parseTime=true&loc=Asia%2FTokyo"
}

func NewDBRepository(host, port, user, pass, name string) (dbR *DBClient, err error) {
	dsn := buildMySQLDSN(host, port, user, pass, name)
	var gormdb *gorm.DB

	for i := 0; i < DBConnectRetry; i++ {
		gormdb, err = gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		if err == nil {
			// Success DB connect
			break
		}
		if i == (DBConnectRetry - 1) {
			return nil, err
		}

		time.Sleep(DBConnectRetryInterval * time.Second)
	}

	return &DBClient{Conn: gormdb}, nil
}
func (d *DBClient) CloseDB() (err error) {
	dbconn, err := d.Conn.DB()
	if err != nil {
		return err
	}
	return dbconn.Close()
}

func (d *DBClient) GetCFDetails(ctx context.Context) (cfRecords []model.Detail, err error) {
	result := d.Conn.WithContext(ctx).Table(tableNameDetail).Where("maw_check_date IS NULL").Find(&cfRecords)
	if result.Error != nil {
		return []model.Detail{}, result.Error
	}
	return cfRecords, nil
}

func (d *DBClient) CheckCFDetail(ctx context.Context, cfDetail model.Detail, regist bool) (err error) {
	id := cfDetail.ID
	t := time.Now().Format("2006-01-02")
	err = d.Conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Table(tableNameDetail).Where("ID = ?", id).Update("maw_check_date", t)
		if result.Error != nil {
			return result.Error
		}

		if regist {
			result := tx.Table(tableNameDetail).Where("ID = ?", id).Update("maw_regist_date", t)
			if result.Error != nil {
				return result.Error
			}
		}
		return nil
	})

	if err != nil {
		return err
	}

	return nil
}
func (d *DBClient) GetExtractRules(ctx context.Context, sort string, order string) (er []model.ExtractRuleDB, err error) {
	result := d.Conn.WithContext(ctx).Table(tableNameExtractRule).Order(buildRuleOrderClause(sort, order)).Find(&er)
	if result.Error != nil {
		return []model.ExtractRuleDB{}, result.Error
	}
	return er, nil
}

func (d *DBClient) GetExtractRule(ctx context.Context, id int) (er model.ExtractRuleDB, err error) {
	result := d.Conn.Table(tableNameExtractRule).Where("ID = ?", id).First(&er)
	if result.Error != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.ExtractRuleDB{}, model.ErrRecordNotFound
		}
		return model.ExtractRuleDB{}, result.Error
	}
	return er, nil
}

// yyyymmdd と name と price がすべて一致するものを抽出する（登録済判断に利用）
// すでに登録があれば true とする
func (d *DBClient) CheckAlreadyRegistDetail(ctx context.Context, detail model.Detail) (exists bool, err error) {
	var getDetail model.Detail
	if err = d.Conn.WithContext(ctx).Table(tableNameDetail).
		Where("date = ?", detail.Date.Format("2006-01-02")). // DB には日付しか登録しないため変形
		Where("name = ?", detail.Name).
		Where("price = ?", detail.Price).
		First(&getDetail).Error; err != nil {
		// 何らかのエラー or データなし
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// データなし
			return false, nil
		} else {
			// 何らかのエラー
			return false, err
		}
	}
	// データあり
	return true, nil
}
func (d *DBClient) RegistDetail(ctx context.Context, detail model.Detail) (err error) {
	return d.Conn.WithContext(ctx).Table(tableNameDetail).Create(&detail).Error
}

func (d *DBClient) RegistDetailHistory(ctx context.Context, jobname string, parsedNum int, insertNum int, srcFile string) (err error) {
	importHis := model.ImportHistory{
		JobLabel:       jobname,
		ParsedEntryNum: int64(parsedNum),
		NewEntryNum:    int64(insertNum),
		SrcFile:        srcFile,
	}
	return d.Conn.WithContext(ctx).Table(tableNameImportHistory).Create(&importHis).Error
}

func (d *DBClient) GetLastDetailHistoryWhereSrcFile(ctx context.Context, srcFile string) (parsedNum, insertedNum int, err error) {
	var ih model.ImportHistory
	// src_file が一致する最新のデータ1件
	err = d.Conn.WithContext(ctx).Table(tableNameImportHistory).Where("src_file = ?", srcFile).Order("ID desc").First(&ih).Error
	if err != nil {
		return 0, 0, err
	}
	return int(ih.ParsedEntryNum), int(ih.NewEntryNum), nil
}

func (d *DBClient) GetDetails(ctx context.Context, limit int, offset int, sort string, order string) (details []model.Detail, err error) {
	err = d.Conn.WithContext(ctx).Table(tableNameDetail).
		Order(buildDetailOrderClause(sort, order)).
		Limit(limit).Offset(offset).Find(&details).Error
	return details, err
}

func (d *DBClient) CountDetails(ctx context.Context) (count int64, err error) {
	err = d.Conn.WithContext(ctx).Table(tableNameDetail).Count(&count).Error
	return count, err
}

func (d *DBClient) ResetImportDetails(ctx context.Context, id int) (err error) {
	err = d.Conn.Transaction(func(tx *gorm.DB) error {
		if err := tx.WithContext(ctx).Table(tableNameDetail).Where("id = ?", id).Update("maw_check_date", gorm.Expr("NULL")).Update("maw_regist_date", gorm.Expr("NULL")).Error; err != nil {
			return err
		}

		if err := tx.WithContext(ctx).Table(tableNameDetail).Where("id = ?", id).Update("maw_regist_date", gorm.Expr("NULL")).Error; err != nil {
			return err
		}
		return nil
	})
	return err
}

func (d *DBClient) AddExtractRule(ctx context.Context, rule openapi.RuleRequest) (ruleDB model.ExtractRuleDB, err error) {
	ruleDB = model.ExtractRuleDB{
		// ID
		FieldName:  rule.FieldName,
		Value:      rule.Value,
		ExactMatch: int64(rule.ExactMatch),
		CategoryID: int64(rule.CategoryId),
		// CreatedAt
		// UpdatedAt
	}

	result := d.Conn.Table(tableNameExtractRule).Create(&ruleDB)
	if result.Error != nil {
		return model.ExtractRuleDB{}, result.Error
	}
	return ruleDB, nil
}

func (d *DBClient) DeleteExtractRule(ctx context.Context, id int) (err error) {
	result := d.Conn.Table(tableNameExtractRule).Delete(&model.ExtractRuleDB{}, id)
	if result.Error != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.ErrRecordNotFound
		}
		return result.Error
	}
	return nil
}

// 日付がすでに登録されているかチェック（重複防止）
func (d *DBClient) CheckAlreadyRegistAssetHistory(ctx context.Context, date time.Time) (exists bool, err error) {
	var assetHistory model.AssetHistory
	if err = d.Conn.WithContext(ctx).Table(tableNameAssetHistory).
		Where("date = ?", date.Format("2006-01-02")).
		First(&assetHistory).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		} else {
			return false, err
		}
	}
	return true, nil
}

// 資産履歴を登録
func (d *DBClient) RegistAssetHistory(ctx context.Context, assetHistory model.AssetHistory) (err error) {
	return d.Conn.WithContext(ctx).Table(tableNameAssetHistory).Create(&assetHistory).Error
}

// ImportSbiSnapshot atomically creates a snapshot and its holdings. A snapshot
// with an existing fetched_at is treated as an idempotent no-op.
func (d *DBClient) ImportSbiSnapshot(ctx context.Context, snapshot *model.SbiSnapshot, holdings []model.SbiHolding) (inserted bool, err error) {
	snapshot.FetchedAt = model.NormalizeSbiFetchedAt(snapshot.FetchedAt)
	exists, err := d.sbiSnapshotExists(ctx, snapshot.FetchedAt)
	if err != nil {
		return false, newSbiDatabaseError("check existing snapshot", err)
	}
	if exists {
		return false, nil
	}

	var duplicateErr error
	err = d.Conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.WithContext(ctx).Table(tableNameSbiSnapshot).Create(snapshot).Error; err != nil {
			if isMySQLDuplicateError(err) {
				duplicateErr = err
			}
			return newSbiDatabaseError("insert snapshot", err)
		}
		inserted = true

		for index := range holdings {
			holdings[index].SnapshotID = snapshot.ID
		}
		if len(holdings) == 0 {
			return nil
		}
		if err := tx.WithContext(ctx).Table(tableNameSbiHolding).Create(&holdings).Error; err != nil {
			return newSbiDatabaseError("insert holdings", err)
		}
		return nil
	})
	if err == nil {
		return inserted, nil
	}
	if duplicateErr == nil {
		return false, err
	}

	exists, checkErr := d.sbiSnapshotExists(ctx, snapshot.FetchedAt)
	if checkErr != nil {
		return false, newSbiDatabaseError("check existing snapshot after conflict", checkErr)
	}
	if exists {
		return false, nil
	}
	return false, err
}

func (d *DBClient) sbiSnapshotExists(ctx context.Context, fetchedAt time.Time) (bool, error) {
	var existing model.SbiSnapshot
	err := d.Conn.WithContext(ctx).
		Table(tableNameSbiSnapshot).
		Select("id").
		Where("fetched_at = ?", fetchedAt).
		Take(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func isMySQLDuplicateError(err error) bool {
	var mysqlErr *driverMySQL.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

// 資産履歴を日付の降順で取得（最新から指定件数）
func (d *DBClient) GetAssetHistories(ctx context.Context, limit int) (histories []model.AssetHistory, err error) {
	err = d.Conn.WithContext(ctx).Table(tableNameAssetHistory).Order("date desc").Limit(limit).Find(&histories).Error
	return histories, err
}

// 特定日付の資産履歴を取得
func (d *DBClient) GetAssetHistoryByDate(ctx context.Context, date time.Time) (history model.AssetHistory, err error) {
	err = d.Conn.WithContext(ctx).Table(tableNameAssetHistory).
		Where("date = ?", date.Format("2006-01-02")).
		First(&history).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.AssetHistory{}, model.ErrRecordNotFound
		}
		return model.AssetHistory{}, err
	}
	return history, nil
}

// assetHistoryDate は DATE 列との比較用に JST の暦日へ正規化する。
// DATE に時刻は無いので文字列比較が最も正確で、セッションタイムゾーンにも依存しない。
func assetHistoryDate(t time.Time) string {
	return t.In(time.FixedZone("Asia/Tokyo", 9*60*60)).Format(time.DateOnly)
}

// 資産履歴を [from, to) の日付昇順で全件返す (期間集計向けの内部読み取り)。
func (d *DBClient) ListAssetHistoriesInRange(ctx context.Context, from, to time.Time) (histories []model.AssetHistory, err error) {
	err = d.Conn.WithContext(ctx).Table(tableNameAssetHistory).
		Where("date >= ? AND date < ?", assetHistoryDate(from), assetHistoryDate(to)).
		Order("date asc").
		Find(&histories).Error
	return histories, err
}

// 指定した暦日以前 (inclusive=false は厳密前) の最新の資産履歴を1件返す。存在しなければ nil。
func (d *DBClient) LatestAssetHistory(ctx context.Context, at time.Time, inclusive bool) (*model.AssetHistory, error) {
	op := "<"
	if inclusive {
		op = "<="
	}
	var history model.AssetHistory
	err := d.Conn.WithContext(ctx).Table(tableNameAssetHistory).
		Where("date "+op+" ?", assetHistoryDate(at)).
		Order("date desc").Limit(1).
		Take(&history).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &history, nil
}
