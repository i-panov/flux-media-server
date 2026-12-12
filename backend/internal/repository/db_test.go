package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flux/internal/models"
)

func TestInitDB(t *testing.T) {
	db, err := InitDB(":memory:")
	assert.NoError(t, err)
	assert.NotNil(t, db)

	// Verify the connection is usable
	sqlDB, err := db.DB()
	require.NoError(t, err)
	assert.NoError(t, sqlDB.Ping())
}

func TestAutoMigrate(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)

	err = AutoMigrate(db)
	assert.NoError(t, err)

	// Verify tables were created
	var tables []string
	err = db.Raw("SELECT name FROM sqlite_master WHERE type='table' ORDER BY name").Scan(&tables).Error
	assert.NoError(t, err)

	tableSet := make(map[string]bool)
	for _, t := range tables {
		tableSet[t] = true
	}

	assert.True(t, tableSet["media"])
	// Модели Metadata больше нет: на свежих базах таблица не создаётся.
	// (В старых она остаётся — удалять нельзя из-за внешнего ключа.)
	assert.False(t, tableSet["metadata"])
	assert.True(t, tableSet["users"])
	assert.True(t, tableSet["watch_progresses"])
	assert.True(t, tableSet["favorites"])
	assert.True(t, tableSet["collections"])
	assert.True(t, tableSet["collection_items"])
	assert.True(t, tableSet["lyrics"])
	assert.True(t, tableSet["artists"])
	assert.True(t, tableSet["media_artists"])
}

// Regression test: the media_artists JOIN in the Artists preload must not
// reference columns outside the query scope (GORM generates the preload as a
// separate SELECT; adding ORDER BY on the join table without a JOIN fails).
func TestMediaStore_PreloadArtistsWithJoinOrder(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))

	store := NewMediaRepository(db)
	ctx := context.Background()

	a1, err := NewArtistRepository(db).FindOrCreateByName(ctx, "Artist A")
	require.NoError(t, err)
	a2, err := NewArtistRepository(db).FindOrCreateByName(ctx, "Artist B")
	require.NoError(t, err)

	media := &models.Media{
		Title:    "Track",
		Type:     models.MediaTypeAudio,
		FilePath: "/audio/track.mp3",
	}
	require.NoError(t, store.Create(ctx, media))

	// Insert join rows with explicit positions.
	require.NoError(t, db.Exec("INSERT INTO media_artists (media_id, artist_id, position) VALUES (?, ?, 0), (?, ?, 1)",
		media.ID, a2.ID, media.ID, a1.ID).Error)

	// FindAll must succeed (no "no such column: media_artists.position").
	list, _, err := store.FindAll(ctx, MediaFilters{Type: models.MediaTypeAudio}, 10, 0)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Len(t, list[0].Artists, 2, "both artists must be loaded")
	// Position 0 = Artist B, position 1 = Artist A.
	assert.Equal(t, "Artist B", list[0].Artists[0].Name, "first artist must be position 0")
	assert.Equal(t, "Artist A", list[0].Artists[1].Name, "second artist must be position 1")

	// FindByID must also succeed.
	got, err := store.FindByID(ctx, media.ID)
	require.NoError(t, err)
	require.Len(t, got.Artists, 2)
	assert.Equal(t, "Artist B", got.Artists[0].Name)
}

// Regression test: an artist linked to multiple media must NOT be
// duplicated when preloading. The old GORM many2many Preload with a
// manual JOIN media_artists caused a cartesian product — each artist
// appeared once per media_artists row across ALL media, not just the
// current one.
func TestMediaStore_ArtistsNotDuplicatedAcrossMedia(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))

	store := NewMediaRepository(db)
	ctx := context.Background()

	shared, err := NewArtistRepository(db).FindOrCreateByName(ctx, "Shared Artist")
	require.NoError(t, err)
	other, err := NewArtistRepository(db).FindOrCreateByName(ctx, "Other Artist")
	require.NoError(t, err)

	m1 := &models.Media{Title: "Track1", Type: models.MediaTypeAudio, FilePath: "/a/1.mp3"}
	require.NoError(t, store.Create(ctx, m1))
	m2 := &models.Media{Title: "Track2", Type: models.MediaTypeAudio, FilePath: "/a/2.mp3"}
	require.NoError(t, store.Create(ctx, m2))

	// m1: Shared (pos 0) + Other (pos 1); m2: Shared (pos 0).
	require.NoError(t, db.Exec(
		"INSERT INTO media_artists (media_id, artist_id, position) VALUES (?,?,0),(?,?,1),(?,?,0)",
		m1.ID, shared.ID, m1.ID, other.ID, m2.ID, shared.ID,
	).Error)

	list, _, err := store.FindAll(ctx, MediaFilters{}, 10, 0)
	require.NoError(t, err)
	require.Len(t, list, 2)

	// m1 must have exactly 2 artists (not 3).
	require.Len(t, list[0].Artists, 2, "m1 should have 2 artists, not duplicated")
	assert.Equal(t, "Shared Artist", list[0].Artists[0].Name)
	assert.Equal(t, "Other Artist", list[0].Artists[1].Name)

	// m2 must have exactly 1 artist (not 2).
	require.Len(t, list[1].Artists, 1, "m2 should have 1 artist, not duplicated")
	assert.Equal(t, "Shared Artist", list[1].Artists[0].Name)

	// FindByID must also be correct.
	got, err := store.FindByID(ctx, m1.ID)
	require.NoError(t, err)
	require.Len(t, got.Artists, 2)
}

// Regression test: старые БД несут legacy unique-индекс на
// media.file_path (снят из модели ради soft-delete). Без дропа файл
// после удаления записи уже не импортировался: поиск его не видел,
// а INSERT бился об UNIQUE на каждом старте скана.
func TestRunMigrationsDropsLegacyUniqueFilePathIndex(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))

	// Эмулируем старую схему: вешаем уникальный индекс поверх.
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_legacy_fp ON media(file_path)").Error)

	store := NewMediaRepository(db)
	ctx := context.Background()

	// Создаём и soft-delete'им запись — как удаление трека в UI.
	m := &models.Media{Title: "Old", Type: models.MediaTypeAudio, FilePath: "/a.mp3"}
	require.NoError(t, store.Create(ctx, m))
	require.NoError(t, store.Delete(ctx, m.ID))

	// Прогоняем миграции заново (идемпотентно) и проверяем вставку.
	require.NoError(t, RunMigrations(db))
	require.NoError(t, AutoMigrate(db))

	// Прямой ассёрт: уникального индекса по file_path больше нет вообще
	// (а не только «вставка проходит»).
	var indexes []struct {
		Name   string
		Unique bool `gorm:"column:unique"`
	}
	require.NoError(t, db.Raw("PRAGMA index_list(media)").Scan(&indexes).Error)
	for _, idx := range indexes {
		if !idx.Unique {
			continue
		}
		var cols []struct {
			Name string
		}
		require.NoError(t, db.Raw("PRAGMA index_info("+idx.Name+")").Scan(&cols).Error)
		assert.False(
			t,
			len(cols) == 1 && cols[0].Name == "file_path",
			"legacy unique index %s still present", idx.Name,
		)
	}

	fresh := &models.Media{Title: "New", Type: models.MediaTypeAudio, FilePath: "/a.mp3"}
	require.NoError(t, store.Create(ctx, fresh))

	// FindByPath — дедуп-видимый (Unscoped): находит строку по пути
	// даже если она в корзине — сканер по этому пропустит дубль.
	// Какую из двух вернёт при дубле — не детерминировано и не важно:
	// оба исхода безопасны (живая обновится / trashed пропустится).
	found, err := store.FindByPath(ctx, "/a.mp3")
	require.NoError(t, err)
	assert.Equal(t, "/a.mp3", found.FilePath)
}

// Regression: до канонизации каталогов сканер писал относительные пути
// (`data/video/x.mkv`). После перехода на абсолютные конфиг-пути такие
// строки перестают находиться, sweep их не видит, а скан создаёт дубли.
func TestRunMigrationsNormalizesLegacyRelativePaths(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))

	ctx := context.Background()
	media := &models.Media{
		Title: "Legacy", Type: models.MediaTypeVideo,
		FilePath: "data/video/legacy.mkv", Filename: "legacy.mkv", FileHash: "h",
	}
	require.NoError(t, db.WithContext(ctx).Create(media).Error)
	sub := &models.Subtitle{MediaID: media.ID, Lang: "rus", Path: "data/video/legacy.rus.vtt"}
	require.NoError(t, db.Create(sub).Error)
	task := &models.TranscodeTask{
		SourcePath: "data/originals/legacy.mkv", Filename: "legacy.mkv", Status: "done",
	}
	require.NoError(t, db.Create(task).Error)
	upload := &models.UploadTask{
		FilePath: "data/audio/track.mp3", Filename: "track.mp3",
		MediaType: models.MediaTypeAudio, Status: "queued",
	}
	require.NoError(t, db.Create(upload).Error)

	require.NoError(t, RunMigrations(db))

	abs := func(rel string) string {
		p, absErr := filepath.Abs(rel)
		require.NoError(t, absErr)
		return filepath.Clean(p)
	}

	var gotMedia models.Media
	require.NoError(t, db.First(&gotMedia, media.ID).Error)
	assert.Equal(t, abs("data/video/legacy.mkv"), gotMedia.FilePath)

	var gotSub models.Subtitle
	require.NoError(t, db.First(&gotSub, sub.ID).Error)
	assert.Equal(t, abs("data/video/legacy.rus.vtt"), gotSub.Path)

	var gotTask models.TranscodeTask
	require.NoError(t, db.First(&gotTask, task.ID).Error)
	assert.Equal(t, abs("data/originals/legacy.mkv"), gotTask.SourcePath)

	var gotUpload models.UploadTask
	require.NoError(t, db.First(&gotUpload, upload.ID).Error)
	assert.Equal(t, abs("data/audio/track.mp3"), gotUpload.FilePath)

	// Повторный прогон ничего не меняет (идемпотентность).
	require.NoError(t, RunMigrations(db))
	var again models.Media
	require.NoError(t, db.First(&again, media.ID).Error)
	assert.Equal(t, gotMedia.FilePath, again.FilePath)
}

// Смена cwd: старый относительный путь должен разрешиться по корню контента,
// даже если от текущего cwd такого файла нет.
func TestRunMigrationsResolvesLegacyPathByContentRoot(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))

	root := t.TempDir()
	file := filepath.Join(root, "movie.mkv")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))
	media := &models.Media{
		Title: "Moved cwd", Type: models.MediaTypeVideo,
		FilePath: "data/video/movie.mkv", Filename: "movie.mkv", FileHash: "h-root",
	}
	require.NoError(t, db.Create(media).Error)

	require.NoError(t, RunMigrationsWithRoots(db, []string{root}))

	var got models.Media
	require.NoError(t, db.First(&got, media.ID).Error)
	assert.Equal(t, file, got.FilePath)
}
