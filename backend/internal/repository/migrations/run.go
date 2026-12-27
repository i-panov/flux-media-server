package migrations

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// sqlFS — SQL-миграции библиотеки goose (baseline и будущие версии).
// Go-миграции v01…v16 регистрируются через WithGoMigrations: их логика
// требует Go (нормализация имён в Unicode, разрешение путей по ФС).
//
//go:embed sql/*.sql
var sqlFS embed.FS

// Run выполняет миграции через goose: v01…v16 (Go, идемпотентные) и
// baseline v17 (SQL, создаёт текущую схему с нуля).
//
// Существующие установки (в БД уже есть таблица media) получают baseline
// как применённую запись в schema_migrations без выполнения SQL: их схема
// уже создана AutoMigrate/прошлыми версиями. Чистая БД применяет v1…v17,
// включая baseline. Формат schema_migrations (version, applied_at) сохранён
// через кастомный goose.Store.
func Run(db *gorm.DB, contentRoots []string) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("migrations: get sql db: %w", err)
	}
	ctx := context.Background()
	if err := ensureVersionTable(ctx, sqlDB); err != nil {
		return err
	}
	existing, err := sqlTableExists(ctx, sqlDB, "media")
	if err != nil {
		return fmt.Errorf("migrations: check existing schema: %w", err)
	}

	sqlMigrations, err := fs.Sub(sqlFS, "sql")
	if err != nil {
		return fmt.Errorf("migrations: sql fs: %w", err)
	}
	provider, err := goose.NewProvider(
		goose.DialectCustom,
		sqlDB,
		sqlMigrations,
		goose.WithStore(&legacyStore{tablename: "schema_migrations"}),
		goose.WithDisableGlobalRegistry(true),
		goose.WithGoMigrations(gooseGoMigrations(db, contentRoots)...),
	)
	if err != nil {
		return fmt.Errorf("migrations: init provider: %w", err)
	}

	if existing {
		// Сначала доводим легаси-версии до 16 (идемпотентно), затем
		// помечаем baseline применённым, не выполняя его SQL на старой схеме.
		if _, err := provider.UpTo(ctx, LegacyVersion); err != nil {
			return fmt.Errorf("migrations: apply legacy versions: %w", err)
		}
		if err := markBaselineApplied(ctx, sqlDB); err != nil {
			return err
		}
		// Применяем миграции новее baseline (v18+): существующие установки
		// раньше оставались на v17 навсегда.
		if _, err := provider.Up(ctx); err != nil {
			return fmt.Errorf("migrations: apply new versions: %w", err)
		}
		return nil
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("migrations: up: %w", err)
	}
	return nil
}

// gooseGoMigrations регистрирует v1…v16 в формате goose. Каждая версия
// выполняется в goose-транзакции (RunTx); gorm-обёртка поверх того же
// *sql.Tx не открывает второй conn — важно для in-memory SQLite с пулом 1.
// Версию в schema_migrations пишет goose в той же транзакции: при сбое
// тело откатывается, версия остаётся pending (повтор идемпотентен).
func gooseGoMigrations(db *gorm.DB, contentRoots []string) []*goose.Migration {
	gormBody := func(body func(*gorm.DB) error) *goose.GoFunc {
		return &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
			gdb, err := gorm.Open(sqlite.New(sqlite.Config{Conn: tx}), &gorm.Config{
				Logger: db.Logger,
			})
			if err != nil {
				return fmt.Errorf("gorm over goose tx: %w", err)
			}
			return body(gdb.WithContext(ctx))
		}}
	}
	return []*goose.Migration{
		goose.NewGoMigration(1, gormBody(v1), nil),
		goose.NewGoMigration(2, gormBody(v2), nil),
		goose.NewGoMigration(3, gormBody(v3), nil),
		goose.NewGoMigration(4, gormBody(v4), nil),
		goose.NewGoMigration(5, gormBody(v5), nil),
		goose.NewGoMigration(6, gormBody(v6), nil),
		goose.NewGoMigration(7, gormBody(v7), nil),
		goose.NewGoMigration(8, gormBody(v8), nil),
		goose.NewGoMigration(9, gormBody(v9), nil),
		goose.NewGoMigration(10, gormBody(v10), nil),
		goose.NewGoMigration(11, gormBody(v11), nil),
		goose.NewGoMigration(12, gormBody(v12), nil),
		goose.NewGoMigration(13, gormBody(v13), nil),
		goose.NewGoMigration(14, gormBody(v14(contentRoots)), nil),
		goose.NewGoMigration(15, gormBody(v15), nil),
		goose.NewGoMigration(16, gormBody(v16), nil),
		goose.NewGoMigration(18, gormBody(v18), nil),
	}
}

func ensureVersionTable(ctx context.Context, sqlDB *sql.DB) error {
	_, err := sqlDB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version integer PRIMARY KEY,
		applied_at datetime
	)`)
	if err != nil {
		return fmt.Errorf("migrations: create schema_migrations: %w", err)
	}
	return nil
}

func markBaselineApplied(ctx context.Context, sqlDB *sql.DB) error {
	_, err := sqlDB.ExecContext(ctx,
		`INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
		BaselineVersion, time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("migrations: mark baseline applied: %w", err)
	}
	return nil
}

func sqlTableExists(ctx context.Context, sqlDB *sql.DB, table string) (bool, error) {
	var count int64
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table,
	).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// legacyStore реализует database.Store goose поверх старой таблицы
// schema_migrations (version, applied_at). Down-миграций нет, но Delete
// реализован для полноты интерфейса.
type legacyStore struct {
	tablename string
}

var _ database.Store = (*legacyStore)(nil)

func (s *legacyStore) Tablename() string { return s.tablename }

func (s *legacyStore) CreateVersionTable(ctx context.Context, db database.DBTxConn) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS `+s.tablename+` (
		version integer PRIMARY KEY,
		applied_at datetime
	)`)
	return err
}

func (s *legacyStore) Insert(ctx context.Context, db database.DBTxConn, req database.InsertRequest) error {
	_, err := db.ExecContext(ctx,
		`INSERT INTO `+s.tablename+` (version, applied_at) VALUES (?, ?)`,
		req.Version, time.Now().UTC(),
	)
	return err
}

func (s *legacyStore) Delete(ctx context.Context, db database.DBTxConn, version int64) error {
	_, err := db.ExecContext(ctx, `DELETE FROM `+s.tablename+` WHERE version = ?`, version)
	return err
}

func (s *legacyStore) GetMigration(ctx context.Context, db database.DBTxConn, version int64) (*database.GetMigrationResult, error) {
	// goose ожидает служебную версию 0; в старой schema_migrations её не
	// было, поэтому синтезируем её, не добавляя строку в таблицу.
	if version == 0 {
		return &database.GetMigrationResult{IsApplied: true}, nil
	}
	var appliedAt time.Time
	err := db.QueryRowContext(ctx,
		`SELECT applied_at FROM `+s.tablename+` WHERE version = ?`, version,
	).Scan(&appliedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, database.ErrVersionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &database.GetMigrationResult{Timestamp: appliedAt, IsApplied: true}, nil
}

func (s *legacyStore) GetLatestVersion(ctx context.Context, db database.DBTxConn) (int64, error) {
	var version sql.NullInt64
	if err := db.QueryRowContext(ctx,
		`SELECT MAX(version) FROM `+s.tablename,
	).Scan(&version); err != nil {
		return 0, err
	}
	if !version.Valid {
		return 0, nil
	}
	return version.Int64, nil
}

func (s *legacyStore) ListMigrations(ctx context.Context, db database.DBTxConn) ([]*database.ListMigrationsResult, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT version FROM `+s.tablename+` ORDER BY version DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := []*database.ListMigrationsResult{{Version: 0, IsApplied: true}}
	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		result = append(result, &database.ListMigrationsResult{Version: version, IsApplied: true})
	}
	return result, rows.Err()
}
