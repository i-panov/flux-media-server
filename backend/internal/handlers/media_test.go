package handlers

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flux/internal/config"
	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/services"
)

// fakeStreamer — реализация StreamerInterface для тестов: разрешает пути
// внутри allowedPaths, файлы вне списка считает недопустимыми.
type fakeStreamer struct {
	allowedPaths []string
}

func (f *fakeStreamer) IsPathAllowed(_ context.Context, filePath string) (bool, error) {
	for _, p := range f.allowedPaths {
		if strings.HasPrefix(filePath, p) {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStreamer) ResolveStreamPath(_ context.Context, filePath string) (bool, string, error) {
	allowed, err := f.IsPathAllowed(nil, filePath)
	return allowed, filePath, err
}

func setupMediaTestApp(t *testing.T) (*fiber.App, string, repository.MediaRepository) {
	t.Helper()

	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))

	mediaRepo := repository.NewMediaRepository(db)
	libraryPath := t.TempDir()
	require.NoError(t, os.MkdirAll(libraryPath, 0755))

	handler := NewMediaHandler(mediaRepo, &fakeStreamer{allowedPaths: []string{libraryPath}}, services.NewThumbnailService(t.TempDir()), nil, nil, nil)
	app := fiber.New()
	app.Get("/api/media", handler.List)
	app.Get("/api/media/bulk", handler.Bulk)
	app.Get("/api/media/:id", handler.Get)
	app.Delete("/api/media/:id", handler.Delete)

	return app, libraryPath, mediaRepo
}

func createTestMedia(t *testing.T, repo repository.MediaRepository, libraryPath string, filename string) {
	t.Helper()
	require.NoError(t, repo.Create(context.Background(), &models.Media{
		Title:    "Test Movie",
		Type:     models.MediaTypeVideo,
		FilePath: filepath.Join(libraryPath, filename),
	}))
}

func TestMediaHandler_ListEmptyItems(t *testing.T) {
	app, _, _ := setupMediaTestApp(t)

	resp, err := app.Test(httptest.NewRequest("GET", "/api/media", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	buf := bytes.Buffer{}
	buf.ReadFrom(resp.Body)
	// Пустой список сериализуется как [], а не null.
	assert.Contains(t, buf.String(), `"items":[]`)
}

func TestMediaHandler_ListInvalidYear(t *testing.T) {
	app, _, _ := setupMediaTestApp(t)

	resp, err := app.Test(httptest.NewRequest("GET", "/api/media?year=abc", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
}

func TestMediaHandler_ListSortDesc(t *testing.T) {
	app, libraryPath, repo := setupMediaTestApp(t)
	for _, name := range []string{"first.mkv", "second.mkv", "third.mkv"} {
		createTestMedia(t, repo, libraryPath, name)
	}

	resp, err := app.Test(httptest.NewRequest("GET", "/api/media?sort=desc", nil))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, fiber.StatusOK, resp.StatusCode)

	var body struct {
		Items []struct {
			ID uint `json:"id"`
		} `json:"items"`
	}
	decodeDataResp(t, resp, &body)
	require.Len(t, body.Items, 3)
	assert.Equal(t, uint(3), body.Items[0].ID)
	assert.Equal(t, uint(2), body.Items[1].ID)
	assert.Equal(t, uint(1), body.Items[2].ID)
}

func TestMediaHandler_ListInvalidSort(t *testing.T) {
	app, _, _ := setupMediaTestApp(t)

	resp, err := app.Test(httptest.NewRequest("GET", "/api/media?sort=random", nil))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
}

func TestMediaHandler_GetInvalidID(t *testing.T) {
	app, _, _ := setupMediaTestApp(t)

	// Отрицательный id не должен превращаться в огромный uint.
	resp, err := app.Test(httptest.NewRequest("GET", "/api/media/-1", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)

	resp, err = app.Test(httptest.NewRequest("GET", "/api/media/not-a-number", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
}

func TestMediaHandler_DeleteOutsideLibrary(t *testing.T) {
	// Корзина: файл не удаляется ни внутри, ни вне библиотек —
	// стирание только при purge. Запись помечается, из списков исчезает.
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	mediaRepo := repository.NewMediaRepository(db)

	outsidePath := filepath.Join(t.TempDir(), "outside.mkv")
	require.NoError(t, os.WriteFile(outsidePath, []byte("data"), 0644))

	require.NoError(t, mediaRepo.Create(context.Background(), &models.Media{
		Title:    "Outside",
		Type:     models.MediaTypeVideo,
		FilePath: outsidePath,
	}))

	handler := NewMediaHandler(mediaRepo, &fakeStreamer{allowedPaths: []string{}}, services.NewThumbnailService(t.TempDir()), nil, nil, nil)
	app := fiber.New()
	app.Delete("/api/media/:id", handler.Delete)

	resp, err := app.Test(httptest.NewRequest("DELETE", "/api/media/1", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	// Файл вне библиотеки должен остаться на диске.
	_, err = os.Stat(outsidePath)
	require.NoError(t, err, "file outside libraries must not be removed")

	// Запись при этом в корзине: живые запросы её не видят.
	_, err = mediaRepo.FindByID(context.Background(), 1)
	require.Error(t, err)
	trashed, err := mediaRepo.FindTrashedMedia(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, "Outside", trashed.Title)
}

func TestMediaHandler_DeleteInsideLibrary(t *testing.T) {
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	mediaRepo := repository.NewMediaRepository(db)

	libraryPath := t.TempDir()
	insidePath := filepath.Join(libraryPath, "inside.mkv")
	require.NoError(t, os.WriteFile(insidePath, []byte("data"), 0644))

	require.NoError(t, mediaRepo.Create(context.Background(), &models.Media{
		Title:    "Inside",
		Type:     models.MediaTypeVideo,
		FilePath: insidePath,
	}))

	handler := NewMediaHandler(mediaRepo, &fakeStreamer{allowedPaths: []string{libraryPath}}, services.NewThumbnailService(t.TempDir()), nil, nil, nil)
	app := fiber.New()
	app.Delete("/api/media/:id", handler.Delete)

	resp, err := app.Test(httptest.NewRequest("DELETE", "/api/media/1", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	// Файл внутри библиотеки тоже цел: корзина, а не снос.
	_, err = os.Stat(insidePath)
	require.NoError(t, err, "trash keeps the file for restore")
	_, err = mediaRepo.FindTrashedMedia(context.Background(), 1)
	require.NoError(t, err)

	// Повторное удаление — 404, а не «снова в корзине»: живой записи нет.
	resp, err = app.Test(httptest.NewRequest("DELETE", "/api/media/1", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
	resp.Body.Close()
}

func TestMediaHandler_Bulk(t *testing.T) {
	app, libraryPath, repo := setupMediaTestApp(t)

	for i := 1; i <= 3; i++ {
		require.NoError(t, repo.Create(context.Background(), &models.Media{
			Title:    fmt.Sprintf("Movie %d", i),
			Type:     models.MediaTypeVideo,
			FilePath: filepath.Join(libraryPath, fmt.Sprintf("movie-%d.mkv", i)),
		}))
	}

	resp, err := app.Test(httptest.NewRequest("GET", "/api/media/bulk?ids=1,2,2,3", nil))
	require.NoError(t, err)
	require.Equal(t, fiber.StatusOK, resp.StatusCode)

	var out struct {
		Items []models.Media `json:"items"`
	}
	decodeDataResp(t, resp, &out)
	require.Len(t, out.Items, 3, "duplicates must be removed")

	resp, err = app.Test(httptest.NewRequest("GET", "/api/media/bulk?ids=1,99", nil))
	require.NoError(t, err)
	require.Equal(t, fiber.StatusOK, resp.StatusCode)
	out.Items = nil
	decodeDataResp(t, resp, &out)
	require.Len(t, out.Items, 1, "missing ids are skipped")

	resp, err = app.Test(httptest.NewRequest("GET", "/api/media/bulk?ids=99", nil))
	require.NoError(t, err)
	require.Equal(t, fiber.StatusOK, resp.StatusCode)
	out.Items = nil
	decodeDataResp(t, resp, &out)
	require.Empty(t, out.Items)
}

func TestMediaHandler_BulkInvalidIDs(t *testing.T) {
	app, _, _ := setupMediaTestApp(t)

	for _, q := range []string{"", "ids=", "ids=abc", "ids=1,abc", "ids=0", "ids=-1", "ids=1.5"} {
		url := "/api/media/bulk"
		if q != "" {
			url += "?" + q
		}
		resp, err := app.Test(httptest.NewRequest("GET", url, nil))
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode, "query %q must be rejected", q)
	}

	tooMany := "ids=" + strings.TrimSuffix(strings.Repeat("1,", 101), ",")
	resp, err := app.Test(httptest.NewRequest("GET", "/api/media/bulk?"+tooMany, nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode, "more than max ids must be rejected")
}

// setupStreamTestApp строит приложение с настоящим StreamerService и
// media-записью, указывающей на filePath (файл может не существовать).
func setupStreamTestApp(t *testing.T, libraryPath, filePath string) *fiber.App {
	t.Helper()

	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	mediaRepo := repository.NewMediaRepository(db)
	require.NoError(t, mediaRepo.Create(context.Background(), &models.Media{
		Title:    "Stream Me",
		Type:     models.MediaTypeVideo,
		FilePath: filePath,
	}))

	cfg := &config.Config{
		Storage: config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"}, Media: config.MediaConfig{VideoPath: libraryPath}}
	streamer := services.NewStreamerService(cfg)
	handler := NewMediaHandler(mediaRepo, streamer, services.NewThumbnailService(t.TempDir()), nil, nil, nil)
	app := fiber.New()
	app.Get("/api/media/:id/stream", handler.Stream)
	return app
}

func TestMediaHandler_StreamFile(t *testing.T) {
	libDir := t.TempDir()
	filePath := filepath.Join(libDir, "movie.mp4")
	content := []byte("fake mp4 content")
	require.NoError(t, os.WriteFile(filePath, content, 0644))

	app := setupStreamTestApp(t, libDir, filePath)

	resp, err := app.Test(httptest.NewRequest("GET", "/api/media/1/stream", nil))
	require.NoError(t, err)
	require.Equal(t, fiber.StatusOK, resp.StatusCode)
	assert.Equal(t, "video/mp4", resp.Header.Get("Content-Type"))

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, content, body)
}

func TestMediaHandler_StreamMissingFile(t *testing.T) {
	libDir := t.TempDir()
	filePath := filepath.Join(libDir, "gone.mp4")

	app := setupStreamTestApp(t, libDir, filePath)

	resp, err := app.Test(httptest.NewRequest("GET", "/api/media/1/stream", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)

	// Путь ФС не должен утекать в ответ.
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.NotContains(t, string(body), libDir)
	assert.NotContains(t, string(body), "gone.mp4")
}

func TestMediaHandler_StreamDenied(t *testing.T) {
	libDir := t.TempDir()
	// Файл вне зарегистрированной библиотеки.
	outsideDir := t.TempDir()
	filePath := filepath.Join(outsideDir, "secret.mp4")
	require.NoError(t, os.WriteFile(filePath, []byte("secret"), 0644))

	app := setupStreamTestApp(t, libDir, filePath)

	resp, err := app.Test(httptest.NewRequest("GET", "/api/media/1/stream", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusForbidden, resp.StatusCode)
}

func TestMediaHandler_StreamIncrementsViews(t *testing.T) {
	libDir := t.TempDir()
	filePath := filepath.Join(libDir, "movie.mp4")
	require.NoError(t, os.WriteFile(filePath, []byte("fake mp4 content"), 0644))

	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	mediaRepo := repository.NewMediaRepository(db)
	require.NoError(t, mediaRepo.Create(context.Background(), &models.Media{
		Title: "Stream Me", Type: models.MediaTypeVideo, FilePath: filePath,
	}))
	cfg := &config.Config{
		Storage: config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"}, Media: config.MediaConfig{VideoPath: libDir}}
	handler := NewMediaHandler(mediaRepo, services.NewStreamerService(cfg), services.NewThumbnailService(t.TempDir()), nil, nil, nil)
	app := fiber.New()
	app.Get("/api/media/:id/stream", handler.Stream)

	for i := 0; i < 2; i++ {
		resp, err := app.Test(httptest.NewRequest("GET", "/api/media/1/stream", nil))
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		resp.Body.Close()
	}

	media, err := mediaRepo.FindByID(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, uint64(2), media.ViewCount)
}

func TestMediaHandler_StreamRangeDoesNotIncrementViews(t *testing.T) {
	libDir := t.TempDir()
	filePath := filepath.Join(libDir, "movie.mp4")
	require.NoError(t, os.WriteFile(filePath, []byte("fake mp4 content"), 0644))

	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	mediaRepo := repository.NewMediaRepository(db)
	require.NoError(t, mediaRepo.Create(context.Background(), &models.Media{
		Title: "Stream Me", Type: models.MediaTypeVideo, FilePath: filePath,
	}))
	cfg := &config.Config{
		Storage: config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"}, Media: config.MediaConfig{VideoPath: libDir}}
	handler := NewMediaHandler(mediaRepo, services.NewStreamerService(cfg), services.NewThumbnailService(t.TempDir()), nil, nil, nil)
	app := fiber.New()
	app.Get("/api/media/:id/stream", handler.Stream)

	// Сики/ретраи плеера (Range) счётчик не трогают.
	req := httptest.NewRequest("GET", "/api/media/1/stream", nil)
	req.Header.Set("Range", "bytes=0-3")
	resp, err := app.Test(req)
	require.NoError(t, err)
	resp.Body.Close()

	media, err := mediaRepo.FindByID(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, uint64(0), media.ViewCount)

	// Старт с начала — трогает.
	resp, err = app.Test(httptest.NewRequest("GET", "/api/media/1/stream", nil))
	require.NoError(t, err)
	resp.Body.Close()
	media, err = mediaRepo.FindByID(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, uint64(1), media.ViewCount)
}

func TestMediaHandler_ListInvalidArtistID(t *testing.T) {
	app, _, _ := setupMediaTestApp(t)

	for _, raw := range []string{"abc", "0", "-1", "18446744073709551615"} {
		resp, err := app.Test(httptest.NewRequest("GET", "/api/media?artist_id="+raw, nil))
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode, "artist_id=%s", raw)
		resp.Body.Close()
	}
}
