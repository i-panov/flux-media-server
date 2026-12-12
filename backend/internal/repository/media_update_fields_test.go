package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flux/internal/models"
)

// Регрессия: файл по тому же пути заменили медиа другого типа (audio →
// video и обратно). Сканер менял media.type, но video_kind оставался
// прежним, и триггер media_video_kind отклонял всю запись — она навсегда
// сохраняла старый тип, а каждый скан заново хэшировал файл.
func TestMediaStore_UpdateKeepsVideoKindConsistentOnTypeChange(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))
	repo := NewMediaRepository(db)
	ctx := context.Background()

	audio := &models.Media{Title: "track", Type: models.MediaTypeAudio, FilePath: "/lib/track.mp3"}
	require.NoError(t, db.Create(audio).Error)

	loaded, err := repo.FindByPathBasic(ctx, audio.FilePath)
	require.NoError(t, err)
	loaded.Type = models.MediaTypeVideo
	require.NoError(t, repo.Update(ctx, loaded), "замена аудио на видео должна сохраняться")

	upgraded, err := repo.FindByPathBasic(ctx, audio.FilePath)
	require.NoError(t, err)
	assert.Equal(t, models.MediaTypeVideo, upgraded.Type)
	require.NotNil(t, upgraded.VideoKind, "у видео video_kind обязан быть заполнен")
	assert.Equal(t, models.VideoKindMovie, *upgraded.VideoKind)

	// Обратная замена: у не-видео video_kind обязан стать NULL.
	downgraded, err := repo.FindByPathBasic(ctx, audio.FilePath)
	require.NoError(t, err)
	downgraded.Type = models.MediaTypeAudio
	require.NoError(t, repo.Update(ctx, downgraded), "замена видео на аудио должна сохраняться")

	stored, err := repo.FindByPathBasic(ctx, audio.FilePath)
	require.NoError(t, err)
	assert.Equal(t, models.MediaTypeAudio, stored.Type)
	assert.Nil(t, stored.VideoKind)
}

// Тот же тип у частично заполненной структуры не должен трогать
// video_kind: иначе Update без предзагруженного поля превращал бы
// эпизод обратно в фильм.
func TestMediaStore_UpdateSameTypeKeepsVideoKind(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))
	repo := NewMediaRepository(db)
	ctx := context.Background()

	episode := models.VideoKindEpisode
	video := &models.Media{
		Title: "ep", Type: models.MediaTypeVideo, FilePath: "/lib/ep.mp4", VideoKind: &episode,
	}
	require.NoError(t, db.Create(video).Error)

	// Частичная структура: тип тот же, video_kind не загружен (nil).
	partial := &models.Media{ID: video.ID, Type: models.MediaTypeVideo, Duration: 42}
	require.NoError(t, repo.Update(ctx, partial))

	stored, err := repo.FindByPathBasic(ctx, video.FilePath)
	require.NoError(t, err)
	require.NotNil(t, stored.VideoKind)
	assert.Equal(t, models.VideoKindEpisode, *stored.VideoKind)
	assert.Equal(t, 42, stored.Duration)
}

// Регрессия: сканер заполнял album_artist/composer/track_number/disc_number
// у существующей записи, но updateMediaTx не включал эти поля в updates —
// значения молча терялись при любом перескане.
func TestMediaStore_UpdatePersistsTrackFields(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))
	repo := NewMediaRepository(db)
	ctx := context.Background()

	track := &models.Media{Title: "song", Type: models.MediaTypeAudio, FilePath: "/lib/song.flac"}
	require.NoError(t, db.Create(track).Error)

	loaded, err := repo.FindByPathBasic(ctx, track.FilePath)
	require.NoError(t, err)
	loaded.AlbumArtist = "Оркестр"
	loaded.Composer = "Композитор"
	loaded.TrackNumber = 7
	loaded.DiscNumber = 2
	require.NoError(t, repo.Update(ctx, loaded))

	stored, err := repo.FindByPathBasic(ctx, track.FilePath)
	require.NoError(t, err)
	assert.Equal(t, "Оркестр", stored.AlbumArtist)
	assert.Equal(t, "Композитор", stored.Composer)
	assert.Equal(t, 7, stored.TrackNumber)
	assert.Equal(t, 2, stored.DiscNumber)
}
