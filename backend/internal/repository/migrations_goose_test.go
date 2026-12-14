package repository

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"flux/internal/models"
	"flux/internal/repository/migrations"
)

// Чистая БД: goose применяет v1…v16 и SQL-baseline v17, который до
// AutoMigrate создаёт текущую схему целиком. Повторный запуск — no-op.
func TestMigrationsBaselineCreatesFreshSchema(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)

	require.NoError(t, RunMigrations(db))

	for _, table := range []string{"media", "users", "collections", "works", "upload_tasks", "transcode_tasks", "extract_tasks"} {
		require.True(t, db.Migrator().HasTable(table), "baseline должен создать таблицу %s", table)
	}
	var triggers int64
	require.NoError(t, db.Raw(`SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name LIKE 'media_%'`).Scan(&triggers).Error)
	require.Greater(t, triggers, int64(0), "baseline должен создать триггеры media")

	var versions int64
	require.NoError(t, db.Model(&models.SchemaMigration{}).Count(&versions).Error)
	require.Equal(t, int64(migrations.LatestVersion), versions)
	require.Contains(t, appliedVersionList(t, db), migrations.BaselineVersion)

	// Idempotent: второй прогон не добавляет строк и не падает.
	require.NoError(t, RunMigrations(db))
	var versionsAgain int64
	require.NoError(t, db.Model(&models.SchemaMigration{}).Count(&versionsAgain).Error)
	require.Equal(t, versions, versionsAgain)

	// После baseline AutoMigrate должен быть безопасным no-op/дополнением.
	require.NoError(t, AutoMigrate(db))
}

// Существующая установка со старой неполной схемой: baseline помечается
// применённым без выполнения SQL (иначе CREATE INDEX/TRIGGER по колонкам,
// которых ещё нет в media, упал бы до AutoMigrate). Легаси-версии до 16
// доигрываются идемпотентно.
func TestMigrationsExistingInstallSkipsBaseline(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)

	require.NoError(t, db.Exec(`CREATE TABLE media (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT, type TEXT, file_path TEXT)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO media (title, type, file_path) VALUES ('Old', 'video', '/old.mp4')`).Error)
	// Старая schema_migrations: версии 1…15 применены прошлым кодом.
	require.NoError(t, db.Exec(`CREATE TABLE schema_migrations (
		version integer PRIMARY KEY, applied_at datetime)`).Error)
	for v := 1; v <= 15; v++ {
		require.NoError(t, db.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, CURRENT_TIMESTAMP)`, v).Error)
	}

	require.NoError(t, RunMigrations(db))

	var versions int64
	require.NoError(t, db.Model(&models.SchemaMigration{}).Count(&versions).Error)
	require.Equal(t, int64(migrations.LatestVersion), versions)
	require.Contains(t, appliedVersionList(t, db), migrations.BaselineVersion)

	// Baseline не выполнялся: media осталась старой схемой без новых колонок.
	require.False(t, db.Migrator().HasColumn(&models.Media{}, "video_kind"))
	// AutoMigrate доводит старую схему до текущей, данные целы.
	require.NoError(t, AutoMigrate(db))
	var count int64
	require.NoError(t, db.Table("media").Where("file_path = ?", "/old.mp4").Count(&count).Error)
	require.Equal(t, int64(1), count)
}

func appliedVersionList(t *testing.T, db *gorm.DB) []int64 {
	t.Helper()
	var versions []int64
	require.NoError(t, db.Model(&models.SchemaMigration{}).Order("version").Pluck("version", &versions).Error)
	return versions
}
