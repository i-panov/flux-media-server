package migrations

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"flux/internal/models"
)

func TestRunV16RemovesThumbnailAndCoverColumns(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared&_foreign_keys=on"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })

	// Старая схема: media с колонками thumbnail_url/cover_url.
	require.NoError(t, db.Exec(`CREATE TABLE media (
		id INTEGER PRIMARY KEY,
		title TEXT,
		thumbnail_url TEXT,
		cover_url TEXT
	)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO media (id, title, thumbnail_url, cover_url) VALUES (1, 'x', '/api/media/1/thumb', '/api/media/1/cover')`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY AUTOINCREMENT, applied_at DATETIME)`).Error)

	require.NoError(t, RunV16(db))

	// Колонки убраны.
	ok, _ := columnExists(db, "media", "thumbnail_url")
	require.False(t, ok)
	ok2, _ := columnExists(db, "media", "cover_url")
	require.False(t, ok2)
	// Данные сохранены.
	var title string
	require.NoError(t, db.Raw("SELECT title FROM media WHERE id=1").Scan(&title).Error)
	require.Equal(t, "x", title)
	// Версия зафиксирована.
	var n int64
	require.NoError(t, db.Model(&models.SchemaMigration{}).Where("version = ?", 16).Count(&n).Error)
	require.Equal(t, int64(1), n)
}

func TestRunV16IdempotentOnFreshSchema(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared&_foreign_keys=on"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })

	require.NoError(t, db.Exec(`CREATE TABLE media (id INTEGER PRIMARY KEY, title TEXT)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY AUTOINCREMENT, applied_at DATETIME)`).Error)

	require.NoError(t, RunV16(db))

	// Повторный запуск — no-op.
	require.NoError(t, RunV16(db))
}
