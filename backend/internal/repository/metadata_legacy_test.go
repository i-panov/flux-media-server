package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"flux/internal/models"
)

// Старые базы получали media.metadata_id как внешний ключ на metadata
// (AutoMigrate тех версий). DROP TABLE metadata после этого валит
// INSERT INTO media, поэтому таблица в старых базах остаётся мёртвым
// балластом, а код её больше не трогает. Тест фиксирует, что такая база
// продолжает работать после всех миграций.
func TestLegacyMetadataFKSurvivesWithoutMetadataUsage(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)

	// Схема старой версии: спутник 1:1 и внешний ключ из media.
	require.NoError(t, db.Exec(`CREATE TABLE metadata (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT, poster_url TEXT, rating REAL DEFAULT 0, created_at DATETIME)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE media (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT, type TEXT, file_path TEXT,
		metadata_id INTEGER REFERENCES metadata(id) ON DELETE SET NULL)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO metadata (title, poster_url, rating) VALUES ('Meta', '/p.jpg', 8.5)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO media (title, type, file_path, metadata_id) VALUES ('Old', 'video', '/old.mp4', 1)`).Error)

	require.NoError(t, RunMigrations(db))
	require.NoError(t, AutoMigrate(db))

	// Таблица остаётся: её удаление сломало бы вставку из-за FK.
	var tables int64
	require.NoError(t, db.Raw(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='metadata'`).Scan(&tables).Error)
	require.Equal(t, int64(1), tables, "таблица metadata в старых базах не удаляется")
	// Старая строка цела и не мешает: колонку metadata_id никто не читает.
	var old models.Media
	require.NoError(t, db.Where("file_path = ?", "/old.mp4").First(&old).Error)

	// Новые записи и полный purge работают на такой схеме.
	store := NewMediaRepository(db)
	ctx := context.Background()
	media := &models.Media{Title: "New", Type: models.MediaTypeVideo, FilePath: "/new.mp4"}
	require.NoError(t, store.Create(ctx, media))
	require.NoError(t, store.Delete(ctx, media.ID))
	require.NoError(t, store.PurgeMedia(ctx, media.ID))

	var left int64
	require.NoError(t, db.Model(&models.Media{}).Unscoped().Where("id = ?", media.ID).Count(&left).Error)
	require.Zero(t, left, "purge удаляет строку на легаси-схеме")
}
