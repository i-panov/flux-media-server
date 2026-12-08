package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"flux/internal/models"
	"flux/internal/repository/migrations"

	"github.com/mattn/go-sqlite3"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// fluxDriverName — имя зарегистрированного sql-драйвера с ConnectHook,
// применяющим PRAGMA, которые НЕ поддержаны DSN-ключами mattn/go-sqlite3
// (см. parseDSNParams в драйвере): temp_store и mmap_size.
const fluxDriverName = "flux_sqlite3"

// registerFluxDriverOnce защищает sql.Register от повторной регистрации
// (InitDB зовётся многократно — тесты, консольный режим).
var registerFluxDriverOnce sync.Once

// registerFluxDriver регистрирует драйвер с хуком: PRAGMA temp_store и
// mmap_size выполняются на КАЖДОМ новом соединении пула (db.Exec в InitDB
// затронул бы только один коннект).
func registerFluxDriver() {
	registerFluxDriverOnce.Do(func() {
		sql.Register(fluxDriverName, &sqlite3.SQLiteDriver{
			ConnectHook: func(conn *sqlite3.SQLiteConn) error {
				if _, err := conn.Exec("PRAGMA temp_store = MEMORY;", nil); err != nil {
					return err
				}
				_, err := conn.Exec("PRAGMA mmap_size = 268435456;", nil)
				return err
			},
		})
	})
}

// InitDB opens the SQLite database. In debug mode all SQL statements are
// logged (including parameter values!); otherwise only warnings/errors are.
func InitDB(path string, debug ...bool) (*gorm.DB, error) {
	logMode := logger.Warn
	if len(debug) > 0 && debug[0] {
		logMode = logger.Info
	}

	// DSN-параметры обеспечивают PRAGMAs на EVERY connection in the pool,
	// not just the first one (db.Exec only affects one connection).
	// Поддержанные драйвером ключи (см. parseDSNParams): _journal, _busy_timeout,
	// _foreign_keys, _synchronous, _cache_size, _txlock. temp_store и mmap_size
	// драйвером НЕ поддержаны — применяются через ConnectHook (см. выше).
	// _txlock=immediate makes every BEGIN a BEGIN IMMEDIATE: SQLite write
	// transactions are serialized at BEGIN instead of failing with
	// SQLITE_BUSY_SNAPSHOT mid-transaction (read-then-write races in WAL).
	registerFluxDriver()
	// ParameterizedQueries: в лог попадают только плейсхолдеры — иначе при
	// SQL-ошибке туда уходят email, пути и хэши токенов.
	gormLogger := logger.New(log.New(os.Stdout, "", log.LstdFlags), logger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  logMode,
		IgnoreRecordNotFoundError: false,
		ParameterizedQueries:      true,
	})
	db, err := gorm.Open(sqlite.New(sqlite.Config{
		DriverName: fluxDriverName,
		// 15s busy_timeout: при одном писателе (BEGIN IMMEDIATE) параллельные
		// загрузки/транскод/скан чаще ждут, чем падают; 5s давали 500 клиенту.
		DSN: path + "?_journal=WAL&_busy_timeout=15000&_foreign_keys=on&_synchronous=NORMAL&_cache_size=-8000&_txlock=immediate",
	}), &gorm.Config{
		Logger: gormLogger,
	})
	if err != nil {
		return nil, err
	}

	// SQLite allows only one concurrent writer. Limiting the pool avoids
	// SQLITE_BUSY errors under concurrent writes.
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}

	// In-memory SQLite не разделяется между соединениями: каждое новое
	// соединение пула получает СВОЮ пустую базу (ни файла, ни общего
	// кеша). С пулом в одно соединение все обращения видят одну базу.
	// Без этого любая фоновая задача (бэкфилл размеров кадра при старте
	// сервера) на тестовой БД получала «no such table: …» и ломала
	// соседние тесты.
	if isMemoryPath(path) {
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)
		return db, nil
	}

	maxConns := runtime.NumCPU()
	if maxConns < 4 {
		maxConns = 4
	}
	sqlDB.SetMaxOpenConns(maxConns)

	return db, nil
}

// isMemoryPath — признак БД в памяти, у которой каждое соединение пула
// получает отдельную копию данных.
func isMemoryPath(path string) bool {
	return strings.Contains(path, ":memory:") ||
		strings.Contains(path, "mode=memory")
}

// guardLegacyCatalogSchema не даёт AutoMigrate молча пересобрать
// seasons/work_items со старыми именами FK (fk_works_seasons,
// fk_seasons_items, fk_works_items): DROP TABLE с foreign_keys=on
// каскадно удаляет эпизоды. Лучше отказать в старте и потребовать backup.
func guardLegacyCatalogSchema(db *gorm.DB) error {
	var rows []struct {
		Name string
		SQL  string
	}
	if err := db.Raw(`SELECT name, sql FROM sqlite_master
		WHERE type = 'table' AND name IN ('seasons','work_items','franchise_entries')`).
		Scan(&rows).Error; err != nil {
		return fmt.Errorf("check catalog schema: %w", err)
	}
	for _, row := range rows {
		if name := legacyCatalogFK(row.SQL); name != "" {
			return fmt.Errorf(
				"найдена устаревшая FK-связь каталога %q в таблице %s. Запуск остановлен, "+
					"чтобы не потерять work_items. Сделайте backup БД и пересоздайте seasons/work_items "+
					"с актуальными FK (fk_seasons_work, fk_work_items_work, fk_work_items_season)", name, row.Name)
		}
	}
	return nil
}

func legacyCatalogFK(ddl string) string {
	legacy := []string{"fk_works_seasons", "fk_works_items", "fk_seasons_items"}
	for _, name := range legacy {
		if strings.Contains(ddl, name) {
			return name
		}
	}
	return ""
}

func AutoMigrate(db *gorm.DB) error {
	if err := guardLegacyCatalogSchema(db); err != nil {
		return err
	}
	if err := db.SetupJoinTable(&models.Media{}, "Artists", &models.MediaArtist{}); err != nil {
		return err
	}
	if err := db.AutoMigrate(
		&models.Media{},
		&models.Metadata{},
		&models.User{},
		&models.WatchProgress{},
		&models.Favorite{},
		&models.Collection{},
		&models.CollectionItem{},
		&models.Lyrics{},
		&models.RefreshToken{},
		&models.DeviceAuth{},
		&models.Artist{},
		&models.TranscodeTask{},
		&models.ExtractTask{},
		&models.UploadTask{},
		&models.Subtitle{},
		&models.SchemaMigration{},
		&models.Setting{},
		&models.Work{},
		&models.Season{},
		&models.WorkItem{},
		&models.Franchise{},
		&models.FranchiseEntry{},
		&models.Tag{},
		&models.MediaTag{},
		&models.WorkTag{},
		&models.FranchiseTag{},
		&models.ImportJob{},
		&models.ImportEpisode{},
		&models.ClipTask{},
		&models.ThumbnailTask{},
	); err != nil {
		return err
	}
	if err := createCatalogIndexes(db); err != nil {
		return err
	}
	if err := createMetadataIndexes(db); err != nil {
		return err
	}
	if err := seedSystemTags(db); err != nil {
		return err
	}
	if err := createVideoKindTriggers(db); err != nil {
		return err
	}
	if err := createMediaSourceTriggers(db); err != nil {
		return err
	}
	return nil
}

// createVideoKindTriggers проверяет media.video_kind без пересборки media.
// CHECK через AutoMigrate на existing-БД вызывал recreateTable с DROP TABLE
// и каскадно сносил favorites/progress/subtitles и остальные дочерние строки.
func createVideoKindTriggers(db *gorm.DB) error {
	condition := `(
		(NEW.type = 'video' AND (NEW.video_kind IS NULL OR NEW.video_kind NOT IN ('movie','episode')))
		OR (NEW.type IS NOT NULL AND NEW.type <> 'video' AND NEW.video_kind IS NOT NULL)
		OR (NEW.type IS NULL AND NEW.video_kind IS NOT NULL)
	)`
	queries := []string{
		`DROP TRIGGER IF EXISTS media_video_kind_insert`,
		`CREATE TRIGGER media_video_kind_insert BEFORE INSERT ON media
		FOR EACH ROW WHEN ` + condition + `
		BEGIN SELECT RAISE(ABORT, 'media_video_kind'); END`,
		`DROP TRIGGER IF EXISTS media_video_kind_update`,
		`CREATE TRIGGER media_video_kind_update
		BEFORE UPDATE OF type, video_kind ON media
		FOR EACH ROW WHEN (NEW.type IS NOT OLD.type OR NEW.video_kind IS NOT OLD.video_kind)
			AND ` + condition + `
		BEGIN SELECT RAISE(ABORT, 'media_video_kind'); END`,
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, query := range queries {
			if err := tx.Exec(query).Error; err != nil {
				return fmt.Errorf("create media_video_kind trigger: %w", err)
			}
		}
		return nil
	})
}

// createCatalogIndexes добавляет частичные UNIQUE-индексы, которые GORM
// не умеет выразить тегами. Обычные position-индексы создаёт AutoMigrate.
func createCatalogIndexes(db *gorm.DB) error {
	indexes := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_work_items_work_media
			ON work_items(work_id, media_id) WHERE work_id IS NOT NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_work_items_season_media
			ON work_items(season_id, media_id) WHERE season_id IS NOT NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_franchise_entries_work
			ON franchise_entries(franchise_id, work_id) WHERE work_id IS NOT NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_franchise_entries_media
			ON franchise_entries(franchise_id, media_id) WHERE media_id IS NOT NULL`,
	}
	for _, query := range indexes {
		if err := db.Exec(query).Error; err != nil {
			return fmt.Errorf("create catalog index: %w", err)
		}
	}
	return nil
}

func seedSystemTags(db *gorm.DB) error {
	for _, row := range []struct{ slug, name string }{
		{"film", "Фильм"},
		{"clip", "Клип"},
		{"podcast", "Подкаст"},
	} {
		if err := db.Exec(`INSERT OR IGNORE INTO tags
			(tag_group, slug, name, created_at, updated_at)
			VALUES ('format', ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			row.slug, row.name).Error; err != nil {
			return fmt.Errorf("seed tag %s: %w", row.slug, err)
		}
	}
	return nil
}

// createMetadataIndexes — partial unique, которые нельзя вешать до
// AutoMigrate на свежей БД: таблиц ещё нет.
func createMetadataIndexes(db *gorm.DB) error {
	indexes := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_metadata_source_external
			ON metadata(source, external_id) WHERE COALESCE(external_id, '') <> ''`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_media_metadata
			ON media(metadata_id) WHERE metadata_id IS NOT NULL`,
	}
	for _, query := range indexes {
		if err := db.Exec(query).Error; err != nil {
			return fmt.Errorf("create metadata index: %w", err)
		}
	}
	return nil
}

// RunMigrations applies schema fixes that AutoMigrate cannot perform
// (dropping/replacing wrong indexes, deduplicating data, dropping columns/tables).
// Must run BEFORE AutoMigrate so that the correct indexes can be created afterwards.
//
// Каждая версия миграции выполняется в своей транзакции: DDL в SQLite
// транзакционно, обрыв внутри версии откатывается целиком. Обрыв между
// версиями безопасен: следующая версия продолжит с записанной schema_migrations.
func RunMigrations(db *gorm.DB) error {
	return RunMigrationsWithRoots(db, nil)
}

// RunMigrationsWithRoots — RunMigrations с корнями контента: v14 разрешает
// старые относительные пути по ним, а не только от текущего cwd.
//
// Тонкий диспетчер поверх пакета migrations: порядок версий V1→V14 1:1,
// поведение определяют migrations.RunV1…RunV14.
func RunMigrationsWithRoots(db *gorm.DB, contentRoots []string) error {
	if err := guardLegacyCatalogSchema(db); err != nil {
		return err
	}
	if err := migrations.RunV1(db); err != nil {
		return err
	}
	if err := migrations.RunV2(db); err != nil {
		return err
	}
	if err := migrations.RunV3(db); err != nil {
		return err
	}
	if err := migrations.RunV4(db); err != nil {
		return err
	}
	if err := migrations.RunV5(db); err != nil {
		return err
	}
	if err := migrations.RunV6(db); err != nil {
		return err
	}
	if err := migrations.RunV7(db); err != nil {
		return err
	}
	if err := migrations.RunV8(db); err != nil {
		return err
	}
	if err := migrations.RunV9(db); err != nil {
		return err
	}
	if err := migrations.RunV10(db); err != nil {
		return err
	}
	if err := migrations.RunV11(db); err != nil {
		return err
	}
	if err := migrations.RunV12(db); err != nil {
		return err
	}
	if err := migrations.RunV13(db); err != nil {
		return err
	}
	return migrations.RunV14(db, contentRoots)
}

// createMediaSourceTriggers защищает source_media_id без пересборки media.
func createMediaSourceTriggers(db *gorm.DB) error {
	exists := `NEW.source_media_id IS NOT NULL AND NOT EXISTS (
		SELECT 1 FROM media WHERE id = NEW.source_media_id)`
	queries := []string{
		`DROP TRIGGER IF EXISTS media_source_insert`,
		`CREATE TRIGGER media_source_insert BEFORE INSERT ON media
		FOR EACH ROW WHEN ` + exists + `
		BEGIN SELECT RAISE(ABORT, 'media_source_missing'); END`,
		`DROP TRIGGER IF EXISTS media_source_update`,
		`CREATE TRIGGER media_source_update BEFORE UPDATE OF source_media_id ON media
		FOR EACH ROW WHEN NEW.source_media_id IS NOT OLD.source_media_id AND ` + exists + `
		BEGIN SELECT RAISE(ABORT, 'media_source_missing'); END`,
		`DROP TRIGGER IF EXISTS media_source_delete`,
		`CREATE TRIGGER media_source_delete AFTER DELETE ON media
		FOR EACH ROW BEGIN
			UPDATE media SET source_media_id = NULL WHERE source_media_id = OLD.id;
		END`,
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, query := range queries {
			if err := tx.Exec(query).Error; err != nil {
				return fmt.Errorf("create media source trigger: %w", err)
			}
		}
		return nil
	})
}

// isUniqueViolation reports whether err is a SQLite UNIQUE/PRIMARY KEY
// constraint violation. Extended code 2067 (SQLITE_CONSTRAINT_UNIQUE); for
// drivers that only report the primary code, falls back to the message text.
func isUniqueViolation(err error) bool {
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) {
		if sqliteErr.ExtendedCode == sqlite3.ErrConstraintUnique ||
			sqliteErr.ExtendedCode == sqlite3.ErrConstraintPrimaryKey {
			return true
		}
		if sqliteErr.Code == sqlite3.ErrConstraint {
			return strings.Contains(strings.ToLower(sqliteErr.Error()), "unique")
		}
	}
	return false
}

// cascadeDelete удаляет зависимые строки по ключу column = value в
// переданной транзакции. Используется вместо ручных каскадов в
// Delete-методах MediaStore/UserStore/CollectionStore.
func cascadeDelete(tx *gorm.DB, column string, value interface{}, tables ...interface{}) error {
	for _, t := range tables {
		if err := tx.Where(column+" = ?", value).Delete(t).Error; err != nil {
			return err
		}
	}
	return nil
}
