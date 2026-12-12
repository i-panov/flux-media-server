package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"flux/internal/models"
)

func TestMediaStore_TrashRestorePurge(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))

	store := NewMediaRepository(db)
	ctx := context.Background()

	require.NoError(t, db.Create(&models.Media{Title: "T", Type: models.MediaTypeVideo, FilePath: "/a.mkv"}).Error)

	// В корзину: живые не видят, trashed видна.
	require.NoError(t, store.Delete(ctx, 1))
	_, err = store.FindByID(ctx, 1)
	assert.Error(t, err)
	trashed, err := store.TrashedMedia(ctx, 0, 0)
	require.NoError(t, err)
	require.Len(t, trashed, 1)

	// Восстановление: запись та же (id сохранён).
	require.NoError(t, store.RestoreMedia(ctx, 1))
	got, err := store.FindByID(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, "T", got.Title)

	// Purge: строки нет даже Unscoped.
	require.NoError(t, store.Delete(ctx, 1))
	require.NoError(t, store.PurgeMedia(ctx, 1))
	_, err = store.FindTrashedMedia(ctx, 1)
	assert.Error(t, err)
}

// Delete несуществующей или уже удалённой записи — не успех: иначе
// повторный DELETE и опечатка в id выглядели как «медиа ушло в корзину».
func TestMediaStore_DeleteMissingIsNotFound(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))

	store := NewMediaRepository(db)
	ctx := context.Background()
	require.NoError(t, db.Create(&models.Media{Title: "T", Type: models.MediaTypeVideo, FilePath: "/a.mkv"}).Error)

	assert.ErrorIs(t, store.Delete(ctx, 42), gorm.ErrRecordNotFound)

	require.NoError(t, store.Delete(ctx, 1))
	assert.ErrorIs(t, store.Delete(ctx, 1), gorm.ErrRecordNotFound, "повторное удаление уже удалённого")
}

func TestMediaStore_RestorePathConflict(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))

	store := NewMediaRepository(db)
	ctx := context.Background()

	require.NoError(t, db.Create(&models.Media{Title: "Old", Type: models.MediaTypeVideo, FilePath: "/a.mkv"}).Error)
	require.NoError(t, store.Delete(ctx, 1))
	// Пока лежало в корзине, путь заняли заново.
	require.NoError(t, db.Create(&models.Media{Title: "New", Type: models.MediaTypeVideo, FilePath: "/a.mkv"}).Error)

	assert.ErrorIs(t, store.RestoreMedia(ctx, 1), ErrPathConflict)
}

func TestMediaStore_RestoreLiveIsNotFound(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))

	store := NewMediaRepository(db)
	ctx := context.Background()

	require.NoError(t, db.Create(&models.Media{Title: "Live", Type: models.MediaTypeVideo, FilePath: "/l.mkv"}).Error)

	// Восстановление живой строки — 404-логика, а не молчаливый 200.
	assert.ErrorIs(t, store.RestoreMedia(ctx, 1), ErrNotInTrash)
}

// Purge сносит и строки subtitles (FK-каскада нет на старых БД,
// как и у Lyrics — чистим вручную в том же стиле).
func TestMediaStore_PurgeRemovesSubtitles(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))

	store := NewMediaRepository(db)
	ctx := context.Background()

	m := &models.Media{Title: "M", Type: models.MediaTypeVideo, FilePath: "/m.mkv"}
	require.NoError(t, store.Create(ctx, m))
	require.NoError(t, db.Create(&models.Subtitle{MediaID: m.ID, Lang: "en", Path: "/m.en.vtt"}).Error)
	require.NoError(t, db.Create(&models.Lyrics{MediaID: m.ID, LyricsText: "la"}).Error)

	require.NoError(t, store.PurgeMedia(ctx, m.ID))

	var subs int64
	require.NoError(t, db.Model(&models.Subtitle{}).Where("media_id = ?", m.ID).Count(&subs).Error)
	assert.Zero(t, subs, "subtitles-сироты после purge нет")
}
