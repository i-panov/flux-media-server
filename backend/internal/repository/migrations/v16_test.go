package migrations

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"flux/internal/models"
)

// legacyMedia повторяет старую схему media: с колонками превью и обложки.
// AutoMigrate создаёт DDL в том же квотированном виде, что и на реальной
// базе (обратные кавычки), поэтому тест ловит расхождения с настоящей БД.
type legacyMedia struct {
	ID           uint   `gorm:"primaryKey"`
	Title        string `gorm:"size:255"`
	ThumbnailURL string
	CoverURL     string
}

func (legacyMedia) TableName() string { return "media" }

func newMigrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared&_foreign_keys=on"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	return db
}

func TestRunV16DropsPreviewColumnsKeepingData(t *testing.T) {
	db := newMigrationTestDB(t)

	require.NoError(t, db.AutoMigrate(&legacyMedia{}))
	require.NoError(t, db.Exec(`CREATE INDEX idx_media_title_probe ON media(title)`).Error)
	require.NoError(t, db.Create(&legacyMedia{
		Title:        "Клип",
		ThumbnailURL: "/api/media/1/thumb",
		CoverURL:     "/api/media/1/cover",
	}).Error)

	require.NoError(t, runVersionForTest(db, 16, v16))

	// Колонки убраны.
	hasThumb, err := tableHasColumn(db, "media", "thumbnail_url")
	require.NoError(t, err)
	require.False(t, hasThumb)
	hasCover, err := tableHasColumn(db, "media", "cover_url")
	require.NoError(t, err)
	require.False(t, hasCover)

	// Данные и индексы на месте.
	var title string
	require.NoError(t, db.Raw(`SELECT title FROM media WHERE id = 1`).Scan(&title).Error)
	require.Equal(t, "Клип", title)
	var indexCount int64
	require.NoError(t, db.Raw(
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_media_title_probe'`,
	).Scan(&indexCount).Error)
	require.Equal(t, int64(1), indexCount,
		"DROP COLUMN не должен сносить посторонние индексы")

	// Повторный запуск — no-op.
	require.NoError(t, runVersionForTest(db, 16, v16))
}

func TestRunV16NoopOnFreshSchema(t *testing.T) {
	db := newMigrationTestDB(t)

	require.NoError(t, db.Exec(`CREATE TABLE media (id INTEGER PRIMARY KEY, title TEXT)`).Error)
	require.NoError(t, runVersionForTest(db, 16, v16))
	require.NoError(t, runVersionForTest(db, 16, v16), "повторный запуск — no-op")
}

func TestRunV16KeepsForeignKeyChildren(t *testing.T) {
	db := newMigrationTestDB(t)

	require.NoError(t, db.AutoMigrate(&legacyMedia{}))
	require.NoError(t, db.Exec(`CREATE TABLE favorites (
		id INTEGER PRIMARY KEY,
		media_id INTEGER REFERENCES media(id)
	)`).Error)
	require.NoError(t, db.Create(&legacyMedia{Title: "Фильм"}).Error)
	require.NoError(t, db.Exec(`INSERT INTO favorites (id, media_id) VALUES (1, 1)`).Error)

	require.NoError(t, runVersionForTest(db, 16, v16))

	var count int64
	require.NoError(t, db.Raw(`SELECT COUNT(*) FROM favorites WHERE media_id = 1`).Scan(&count).Error)
	require.Equal(t, int64(1), count, "дочерние строки не должны пострадать")
}

func TestRunV16RecordsVersion(t *testing.T) {
	db := newMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&legacyMedia{}))

	require.NoError(t, runVersionForTest(db, 16, v16))

	require.Contains(t, appliedVersions(t, db), uint(16))
	_ = models.SchemaMigration{}
}
