package repository

import (
	"testing"

	"github.com/stretchr/testify/require"

	"flux/internal/models"
)

// clip_source_media_id — та же связь «производное от медиа», что и
// source_media_id, но защищалась только на уровне очереди нарезки: после
// удаления источника ссылка оставалась висеть на несуществующую запись.
func TestClipSourceIntegrity(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))
	for _, trigger := range []string{"media_clip_source_insert", "media_clip_source_update", "media_clip_source_delete"} {
		require.NoError(t, db.Exec("DROP TRIGGER IF EXISTS "+trigger).Error)
	}

	// Легаси-состояние: висящая ссылка, записанная до появления триггеров.
	require.NoError(t, db.Exec(`INSERT INTO media (title, type, video_kind, file_path, clip_source_media_id)
		VALUES ('orphan', 'video', 'movie', '/orphan.mp4', 999)`).Error)

	require.NoError(t, RunMigrations(db))
	require.NoError(t, AutoMigrate(db))

	var orphan models.Media
	require.NoError(t, db.Where("file_path = ?", "/orphan.mp4").First(&orphan).Error)
	require.Nil(t, orphan.ClipSourceMediaID, "миграция обязана обнулить ссылку на несуществующий источник")

	// Триггеры не дают записать ссылку на несуществующее медиа.
	require.Error(t, db.Exec("UPDATE media SET clip_source_media_id = 999 WHERE id = ?", orphan.ID).Error,
		"ссылка на несуществующий источник отклоняется на уровне БД")

	source := models.Media{Title: "Source", Type: models.MediaTypeVideo, FilePath: "/src.mp4"}
	require.NoError(t, db.Create(&source).Error)
	clip := models.Media{Title: "Clip", Type: models.MediaTypeVideo, FilePath: "/clip.mp4", ClipSourceMediaID: &source.ID}
	require.NoError(t, db.Create(&clip).Error)

	require.NoError(t, db.Unscoped().Delete(&models.Media{}, source.ID).Error)
	var got models.Media
	require.NoError(t, db.First(&got, clip.ID).Error)
	require.Nil(t, got.ClipSourceMediaID, "удаление источника обнуляет ссылку на него")
}

func TestClipSourceTriggerRejectsMissingSource(t *testing.T) {
	db := setupCatalogDB(t)
	missing := uint(9999)
	err := db.Create(&models.Media{
		Title: "bad", Type: models.MediaTypeVideo, FilePath: "/bad.mp4", ClipSourceMediaID: &missing,
	}).Error
	require.Error(t, err, "вставка ссылки на несуществующий источник отклоняется")
	require.Contains(t, err.Error(), "media_clip_source_missing")
}
