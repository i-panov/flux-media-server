package jobs

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"flux/internal/models"
	"flux/internal/repository"
)

func TestClipServiceValidation(t *testing.T) {
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	media := models.Media{Title: "Фильм", Type: models.MediaTypeVideo, FilePath: "/tmp/film.mp4", Duration: 100}
	require.NoError(t, db.Create(&media).Error)
	image := models.Media{Title: "Мем", Type: models.MediaTypeImage, FilePath: "/tmp/meme.png"}
	require.NoError(t, db.Create(&image).Error)

	service := NewClipService(
		repository.NewClipRepository(db), repository.NewMediaRepository(db),
		filepath.Join(t.TempDir(), "originals"), filepath.Join(t.TempDir(), "audio"), nil, nil,
	)
	_, err = service.Start(context.Background(), media.ID, -1, 5, "")
	require.Error(t, err)
	_, err = service.Start(context.Background(), media.ID, 10, 10, "")
	require.Error(t, err)
	_, err = service.Start(context.Background(), media.ID, 10, 10.2, "")
	require.Error(t, err)
	_, err = service.Start(context.Background(), media.ID, 10, 200, "")
	require.Error(t, err)
	_, err = service.Start(context.Background(), image.ID, 0, 5, "")
	require.Error(t, err)
	_, err = service.Start(context.Background(), 99999, 0, 5, "")
	require.Error(t, err)
}

func TestClipSourceDoesNotShadowExtractedAudio(t *testing.T) {
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	source := models.Media{Title: "Источник", Type: models.MediaTypeVideo, FilePath: "/tmp/src.mp4", Duration: 60}
	require.NoError(t, db.Create(&source).Error)
	// Фрагмент видео ссылается на источник только через clip-колонку.
	clip := models.Media{Title: "Фрагмент", Type: models.MediaTypeVideo, FilePath: "/tmp/clip.mp4"}
	require.NoError(t, db.Create(&clip).Error)
	repo := repository.NewMediaRepository(db)
	require.NoError(t, repo.SetClipSourceMediaID(context.Background(), clip.ID, source.ID))
	// Извлечённого аудио ещё нет — поиск обязан вернуть not found.
	_, err = repo.FindBySourceMediaID(context.Background(), source.ID)
	require.Error(t, err)
	extracted := models.Media{Title: "Трек", Type: models.MediaTypeAudio, FilePath: "/tmp/src.m4a"}
	require.NoError(t, db.Create(&extracted).Error)
	require.NoError(t, db.Model(&extracted).Update("source_media_id", source.ID).Error)
	found, err := repo.FindBySourceMediaID(context.Background(), source.ID)
	require.NoError(t, err)
	require.Equal(t, extracted.ID, found.ID)
}

func TestClipCancelIgnoresFinishedTask(t *testing.T) {
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	task := models.ClipTask{
		SourceMediaID: 1, StartSeconds: 0, EndSeconds: 1,
		Status: models.ClipDone, OutputMediaID: 42,
	}
	require.NoError(t, db.Create(&task).Error)
	service := NewClipService(
		repository.NewClipRepository(db), repository.NewMediaRepository(db),
		filepath.Join(t.TempDir(), "originals"), filepath.Join(t.TempDir(), "audio"), nil, nil,
	)
	require.False(t, service.Cancel(task.ID))
	stored, err := repository.NewClipRepository(db).Get(context.Background(), task.ID)
	require.NoError(t, err)
	require.Equal(t, models.ClipDone, stored.Status)
	require.Equal(t, uint(42), stored.OutputMediaID)
}

func TestClipCancelActiveTask(t *testing.T) {
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	task := models.ClipTask{
		SourceMediaID: 1, StartSeconds: 0, EndSeconds: 1,
		Status: models.ClipProcessing,
	}
	require.NoError(t, db.Create(&task).Error)
	service := NewClipService(
		repository.NewClipRepository(db), repository.NewMediaRepository(db),
		filepath.Join(t.TempDir(), "originals"), filepath.Join(t.TempDir(), "audio"), nil, nil,
	)
	require.True(t, service.Cancel(task.ID))
	stored, err := repository.NewClipRepository(db).Get(context.Background(), task.ID)
	require.NoError(t, err)
	require.Equal(t, models.ClipError, stored.Status)
	require.Equal(t, "cancelled", stored.Error)
	// Повторная отмена идемпотентна: задача уже отменена.
	require.True(t, service.Cancel(task.ID))
}

type clipUploadStub struct {
	mediaRepo repository.MediaRepository
	mediaID   uint
	path      string
}

func (s *clipUploadStub) Enqueue(in UploadJobInput) (uint64, error) {
	s.path = in.FilePath
	media := &models.Media{
		Title: in.Filename, Filename: in.Filename, Type: models.MediaTypeAudio,
		FilePath: in.FilePath, FileSize: 1, FileHash: "clip-hash", QuickHash: "clip-q",
	}
	if err := s.mediaRepo.Create(context.Background(), media); err != nil {
		return 0, err
	}
	s.mediaID = media.ID
	return 1, nil
}

func (s *clipUploadStub) Status(id uint64) (UploadJobStatus, bool) {
	if id != 1 || s.mediaID == 0 {
		return UploadJobStatus{}, false
	}
	return UploadJobStatus{Status: UploadJobDone, MediaID: s.mediaID}, true
}

func (s *clipUploadStub) Cancel(uint64) error { return nil }

func TestClipAudioPublishesIntoAudioLibrary(t *testing.T) {
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	sourceFile := makeTestAudio(t, t.TempDir())
	source := models.Media{
		Title: "Источник", Type: models.MediaTypeAudio,
		FilePath: sourceFile, Duration: 1,
	}
	require.NoError(t, db.Create(&source).Error)
	audioDir := filepath.Join(t.TempDir(), "audio")
	stub := &clipUploadStub{mediaRepo: repository.NewMediaRepository(db)}
	service := NewClipService(
		repository.NewClipRepository(db), repository.NewMediaRepository(db),
		filepath.Join(t.TempDir(), "originals"), audioDir, nil, stub,
	)
	task, err := service.Start(context.Background(), source.ID, 0, 0.5, "Клип\nс табом\t")
	require.NoError(t, err)
	clips := repository.NewClipRepository(db)
	require.Eventually(t, func() bool {
		stored, err := clips.Get(context.Background(), task.ID)
		return err == nil && stored.Status == models.ClipDone
	}, 15*time.Second, 50*time.Millisecond)
	defer service.Stop()

	require.NotEmpty(t, stub.path)
	require.Equal(t, audioDir, filepath.Dir(stub.path), "аудиоклип должен публиковаться в audio_path, а не в карантин")
	_, err = os.Stat(stub.path)
	require.NoError(t, err)
	require.NotContains(t, filepath.Base(stub.path), "\n")
	media, err := repository.NewMediaRepository(db).FindByID(context.Background(), stub.mediaID)
	require.NoError(t, err)
	require.Equal(t, stub.path, media.FilePath)
}
