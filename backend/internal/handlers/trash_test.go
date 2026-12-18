package handlers

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gorm.io/gorm"

	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/services"
)

func setupTrashTestApp(t *testing.T) (*fiber.App, string, *gorm.DB) {
	t.Helper()

	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))

	mediaRepo := repository.NewMediaRepository(db)
	colRepo := repository.NewCollectionRepository(db)
	libraryPath := t.TempDir()

	trash := NewTrashHandler(
		mediaRepo,
		colRepo,
		&fakeStreamer{allowedPaths: []string{libraryPath}},
		services.NewThumbnailService(t.TempDir()),
		repository.NewSubtitleRepository(db),
	)
	mediaHandler := NewMediaHandler(mediaRepo, &fakeStreamer{allowedPaths: []string{libraryPath}}, services.NewThumbnailService(t.TempDir()), nil, nil, nil)
	colHandler := NewCollectionHandler(colRepo, repository.NewCollectionItemRepository(db), mediaRepo)

	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("user_id", uint(1))
		return c.Next()
	})
	app.Post("/api/collections", colHandler.Create)
	app.Get("/api/media/:id", mediaHandler.Get)
	app.Delete("/api/media/:id", mediaHandler.Delete)
	app.Delete("/api/collections/:id", colHandler.Delete)
	app.Get("/api/collections/:id/stats", trash.Stats)
	app.Get("/api/trash", trash.List)
	app.Delete("/api/trash", trash.Empty)
	app.Post("/api/trash/media/:id/restore", trash.RestoreMedia)
	app.Delete("/api/trash/media/:id", trash.PurgeMedia)
	app.Post("/api/trash/collections/:id/restore", trash.RestoreCollection)
	app.Delete("/api/trash/collections/:id", trash.PurgeCollection)

	return app, libraryPath, db
}

// Список корзины отдавался целиком: после массового удаления один запрос
// возвращал всю корзину. Теперь — страницами, со счётчиками по всей корзине.
func TestTrash_ListPaginatedWithTotals(t *testing.T) {
	app, libraryPath, db := setupTrashTestApp(t)
	mediaRepo := repository.NewMediaRepository(db)
	ctx := context.Background()
	for i := 1; i <= 5; i++ {
		require.NoError(t, mediaRepo.Create(ctx, &models.Media{
			Title:    fmt.Sprintf("Film %d", i),
			Type:     models.MediaTypeVideo,
			FilePath: filepath.Join(libraryPath, fmt.Sprintf("film-%d.mkv", i)),
		}))
		require.NoError(t, mediaRepo.Delete(ctx, uint(i)))
	}

	list := func(query string) TrashListResponse {
		resp, err := app.Test(httptest.NewRequest("GET", "/api/trash"+query, nil))
		require.NoError(t, err)
		require.Equal(t, fiber.StatusOK, resp.StatusCode)
		var trash TrashListResponse
		decodeDataResp(t, resp, &trash)
		return trash
	}

	page := list("?limit=2&offset=1")
	assert.Len(t, page.Media, 2)
	assert.Equal(t, int64(5), page.MediaTotal, "счётчик — по всей корзине, а не по странице")
	assert.Equal(t, int64(0), page.CollectionsTotal)

	// limit выше потолка обрезается, а не снимает ограничение.
	assert.LessOrEqual(t, len(list("?limit=100000").Media), trashListMaxLimit)

	// Некорректные limit/offset — не ошибка, а страница по умолчанию: так же,
	// как в остальных списках (response.ClampPage).
	fallback := list("?limit=abc&offset=-1")
	assert.Len(t, fallback.Media, 5)
}

// Без limit клиент без пагинации получает не всю корзину, а не больше
// потолка последних удалений.
func TestTrash_ListDefaultIsCapped(t *testing.T) {
	app, _, db := setupTrashTestApp(t)
	rows := make([]models.Media, 0, trashListMaxLimit+5)
	deleted := gorm.DeletedAt{Time: time.Now().UTC(), Valid: true}
	for i := 0; i < trashListMaxLimit+5; i++ {
		rows = append(rows, models.Media{
			Title: "Track", Type: models.MediaTypeAudio,
			FilePath: fmt.Sprintf("/lib/%d.mp3", i), DeletedAt: deleted,
		})
	}
	require.NoError(t, db.CreateInBatches(rows, 200).Error)

	resp, err := app.Test(httptest.NewRequest("GET", "/api/trash", nil))
	require.NoError(t, err)
	require.Equal(t, fiber.StatusOK, resp.StatusCode)
	var trash TrashListResponse
	decodeDataResp(t, resp, &trash)
	assert.Len(t, trash.Media, trashListMaxLimit)
	assert.Equal(t, int64(trashListMaxLimit+5), trash.MediaTotal)
}

func TestTrash_FullCycle(t *testing.T) {
	app, libraryPath, db := setupTrashTestApp(t)

	// Медиа с реальным файлом в библиотеке.
	videoPath := filepath.Join(libraryPath, "film.mkv")
	require.NoError(t, os.WriteFile(videoPath, []byte("data"), 0644))
	repo := repository.NewMediaRepository(db)
	require.NoError(t, repo.Create(context.Background(), &models.Media{
		Title:    "Film",
		Type:     models.MediaTypeVideo,
		FilePath: videoPath,
	}))

	// Коллекция с сезоном.
	colBody := `{"name":"Сериал","type":"video"}`
	req := httptest.NewRequest("POST", "/api/collections", bytes.NewReader([]byte(colBody)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	require.Equal(t, 201, resp.StatusCode)
	var root models.Collection
	decodeDataResp(t, resp, &root)

	// В корзину оба.
	req = httptest.NewRequest("DELETE", "/api/media/1", nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)
	req = httptest.NewRequest("DELETE", "/api/collections/"+strconv.Itoa(int(root.ID)), nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	// Файл цел (корзина, не снос).
	_, err = os.Stat(videoPath)
	require.NoError(t, err, "trash keeps the file")

	// Список корзины: оба плоским списком.
	req = httptest.NewRequest("GET", "/api/trash", nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	var trash TrashListResponse
	decodeDataResp(t, resp, &trash)
	assert.Len(t, trash.Media, 1)
	assert.Len(t, trash.Collections, 1)

	// Живой GET медиа — 404.
	req = httptest.NewRequest("GET", "/api/media/1", nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 404, resp.StatusCode)

	// Восстановление медиа.
	req = httptest.NewRequest("POST", "/api/trash/media/1/restore", nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)
	req = httptest.NewRequest("GET", "/api/media/1", nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	// Purge коллекции: второй purge — 404.
	req = httptest.NewRequest("DELETE", "/api/trash/collections/"+strconv.Itoa(int(root.ID)), nil)
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)
	resp, err = app.Test(httptest.NewRequest("DELETE", "/api/trash/collections/"+strconv.Itoa(int(root.ID)), nil))
	require.NoError(t, err)
	assert.Equal(t, 404, resp.StatusCode)
}

func TestTrash_PurgeMediaRemovesFile(t *testing.T) {
	app, libraryPath, db := setupTrashTestApp(t)

	videoPath := filepath.Join(libraryPath, "gone.mkv")
	require.NoError(t, os.WriteFile(videoPath, []byte("data"), 0644))
	ctx := context.Background()

	mediaRepo := repository.NewMediaRepository(db)
	require.NoError(t, mediaRepo.Create(ctx, &models.Media{
		Title: "Gone", Type: models.MediaTypeVideo, FilePath: videoPath,
	}))
	require.NoError(t, mediaRepo.Delete(ctx, 1))

	req := httptest.NewRequest("DELETE", "/api/trash/media/1", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	_, err = os.Stat(videoPath)
	assert.True(t, os.IsNotExist(err), "purge стирает файл с диска")
}

func TestTrash_PurgeMediaRemovesSubs(t *testing.T) {
	app, libraryPath, db := setupTrashTestApp(t)

	videoPath := filepath.Join(libraryPath, "subbed.mkv")
	require.NoError(t, os.WriteFile(videoPath, []byte("data"), 0644))
	subPath := filepath.Join(libraryPath, "subbed.rus.vtt")
	require.NoError(t, os.WriteFile(subPath, []byte("WEBVTT"), 0644))
	ctx := context.Background()

	mediaRepo := repository.NewMediaRepository(db)
	require.NoError(t, mediaRepo.Create(ctx, &models.Media{
		Title: "Subbed", Type: models.MediaTypeVideo, FilePath: videoPath,
	}))
	subRepo := repository.NewSubtitleRepository(db)
	require.NoError(t, subRepo.ReplaceForMedia(ctx, 1, []models.Subtitle{{Lang: "rus", Path: subPath}}))
	require.NoError(t, mediaRepo.Delete(ctx, 1))

	req := httptest.NewRequest("DELETE", "/api/trash/media/1", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	_, err = os.Stat(subPath)
	assert.True(t, os.IsNotExist(err), "purge стирает сайдкары субтитров")
	subs, err := subRepo.ListByMedia(ctx, 1)
	require.NoError(t, err)
	assert.Empty(t, subs)
}

func TestTrash_PurgeMediaKeepsForeignSubFile(t *testing.T) {
	app, libraryPath, db := setupTrashTestApp(t)

	videoPath := filepath.Join(libraryPath, "v.mkv")
	require.NoError(t, os.WriteFile(videoPath, []byte("data"), 0644))
	// Строка указывает за пределы библиотеки: файл трогать нельзя.
	foreignPath := filepath.Join(t.TempDir(), "foreign.rus.vtt")
	require.NoError(t, os.WriteFile(foreignPath, []byte("WEBVTT"), 0644))
	ctx := context.Background()

	mediaRepo := repository.NewMediaRepository(db)
	require.NoError(t, mediaRepo.Create(ctx, &models.Media{
		Title: "V", Type: models.MediaTypeVideo, FilePath: videoPath,
	}))
	subRepo := repository.NewSubtitleRepository(db)
	require.NoError(t, subRepo.ReplaceForMedia(ctx, 1, []models.Subtitle{{Lang: "rus", Path: foreignPath}}))
	require.NoError(t, mediaRepo.Delete(ctx, 1))

	req := httptest.NewRequest("DELETE", "/api/trash/media/1", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	_, err = os.Stat(foreignPath)
	assert.NoError(t, err, "чужой файл должен уцелеть")
}

func TestTrash_Stats(t *testing.T) {
	app, _, db := setupTrashTestApp(t)

	mkCol := func(name string, parent *uint) uint {
		payload := `{"name":"` + name + `","type":"video"`
		if parent != nil {
			payload += `,"parent_id":` + strconv.Itoa(int(*parent))
		}
		payload += `}`
		req := httptest.NewRequest("POST", "/api/collections", bytes.NewReader([]byte(payload)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, 201, resp.StatusCode)
		var col models.Collection
		decodeDataResp(t, resp, &col)
		return col.ID
	}
	root := mkCol("Сериал", nil)
	season := mkCol("S01", &root)

	mediaRepo := repository.NewMediaRepository(db)
	itemRepo := repository.NewCollectionItemRepository(db)
	ctx := context.Background()
	require.NoError(t, mediaRepo.Create(ctx, &models.Media{Title: "Ep1", Type: models.MediaTypeVideo, FilePath: "/e1.mkv"}))
	require.NoError(t, mediaRepo.Create(ctx, &models.Media{Title: "Ep2", Type: models.MediaTypeVideo, FilePath: "/e2.mkv"}))
	require.NoError(t, mediaRepo.Create(ctx, &models.Media{Title: "Film", Type: models.MediaTypeVideo, FilePath: "/f.mkv"}))
	_, err := itemRepo.AddItemAtomic(ctx, season, 1)
	require.NoError(t, err)
	_, err = itemRepo.AddItemAtomic(ctx, season, 2)
	require.NoError(t, err)
	// Элемент самого корня тоже считается (иначе confirm занижает,
	// а purge сносит больше показанного).
	_, err = itemRepo.AddItemAtomic(ctx, root, 3)
	require.NoError(t, err)

	req := httptest.NewRequest("GET", "/api/collections/"+strconv.Itoa(int(root))+"/stats", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	var stats map[string]int64
	decodeDataResp(t, resp, &stats)
	assert.Equal(t, int64(1), stats["subcollections"])
	assert.Equal(t, int64(3), stats["items"])
}

// TestTrash_PurgeAutoTrashedKeepsFile: AutoTrashed-запись появилась из-за
// пропажи файла, а не по воле пользователя. К моменту purge файл мог
// вернуться — удалять его нельзя, иначе «Очистить корзину» сносит живые файлы.
func TestTrash_PurgeAutoTrashedKeepsFile(t *testing.T) {
	app, libraryPath, db := setupTrashTestApp(t)
	ctx := context.Background()

	videoPath := filepath.Join(libraryPath, "returned.mkv")
	require.NoError(t, os.WriteFile(videoPath, []byte("data"), 0644))

	mediaRepo := repository.NewMediaRepository(db)
	media := &models.Media{Title: "Returned", Type: models.MediaTypeVideo, FilePath: videoPath}
	require.NoError(t, mediaRepo.Create(ctx, media))
	require.NoError(t, mediaRepo.TrashMissing(ctx, media.ID))

	req := httptest.NewRequest("DELETE", "/api/trash/media/"+strconv.Itoa(int(media.ID)), nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	_, err = os.Stat(videoPath)
	assert.NoError(t, err, "purge AutoTrashed не должен удалять вернувшийся файл")
}

// TestTrash_PurgeKeepsFileReferencedByAnotherRow: даже пользовательская
// корзина не должна удалять файл, если на тот же путь уже ссылается другая
// запись (замена файла, ручное создание). Иначе purge старой строки снесёт
// живые данные.
func TestTrash_PurgeKeepsFileReferencedByAnotherRow(t *testing.T) {
	app, libraryPath, db := setupTrashTestApp(t)
	ctx := context.Background()

	videoPath := filepath.Join(libraryPath, "shared-path.mkv")
	require.NoError(t, os.WriteFile(videoPath, []byte("data"), 0644))

	mediaRepo := repository.NewMediaRepository(db)
	old := &models.Media{Title: "Old", Type: models.MediaTypeVideo, FilePath: videoPath}
	require.NoError(t, mediaRepo.Create(ctx, old))
	require.NoError(t, mediaRepo.Delete(ctx, old.ID))

	live := &models.Media{Title: "Live", Type: models.MediaTypeVideo, FilePath: videoPath}
	require.NoError(t, mediaRepo.Create(ctx, live))

	req := httptest.NewRequest("DELETE", "/api/trash/media/"+strconv.Itoa(int(old.ID)), nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	_, err = os.Stat(videoPath)
	assert.NoError(t, err, "файл живой записи не должен удаляться purge-ем старой")
}

// TestTrash_RestoreMediaMissingFile: восстановление записи без файла
// вернуло бы в библиотеку заведомо битую строку — отвечаем 409.
func TestTrash_RestoreMediaMissingFile(t *testing.T) {
	app, libraryPath, db := setupTrashTestApp(t)
	ctx := context.Background()

	videoPath := filepath.Join(libraryPath, "missing.mkv")
	require.NoError(t, os.WriteFile(videoPath, []byte("data"), 0644))
	repo := repository.NewMediaRepository(db)
	media := &models.Media{Title: "Missing", Type: models.MediaTypeVideo, FilePath: videoPath}
	require.NoError(t, repo.Create(ctx, media))
	require.NoError(t, repo.Delete(ctx, media.ID))
	require.NoError(t, os.Remove(videoPath))

	resp, err := app.Test(httptest.NewRequest("POST", "/api/trash/media/"+strconv.Itoa(int(media.ID))+"/restore", nil))
	require.NoError(t, err)
	assert.Equal(t, 409, resp.StatusCode)
}
