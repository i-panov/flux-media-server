package handlers

import (
	"context"
	"strconv"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/services"
)

// HTTP-слой нарезки: валидация запроса, маппинг ошибок сервиса на
// статусы и чтение/отмена задач. Сам ffmpeg здесь не запускается —
// успешный Start покрыт тестами сервиса.

func setupClipTestApp(t *testing.T) (*fiber.App, *repository.ClipStore, repository.MediaRepository) {
	t.Helper()
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))

	clips := repository.NewClipRepository(db)
	mediaRepo := repository.NewMediaRepository(db)
	service := services.NewClipService(clips, mediaRepo, t.TempDir(), t.TempDir(), nil, nil)
	t.Cleanup(service.Stop)
	handler := NewClipHandler(clips, service)

	app := fiber.New()
	app.Post("/api/media/:id/clip", handler.Create)
	app.Get("/api/clips", handler.List)
	app.Get("/api/clips/:id", handler.Get)
	app.Delete("/api/clips/:id", handler.Cancel)
	return app, clips, mediaRepo
}

func TestClipHandler_CreateValidation(t *testing.T) {
	app, _, mediaRepo := setupClipTestApp(t)
	ctx := context.Background()

	video := &models.Media{Title: "Video", Type: models.MediaTypeVideo, FilePath: "/v.mp4", Duration: 100}
	require.NoError(t, mediaRepo.Create(ctx, video))
	image := &models.Media{Title: "Pic", Type: models.MediaTypeImage, FilePath: "/p.jpg"}
	require.NoError(t, mediaRepo.Create(ctx, image))

	create := func(mediaID uint, body map[string]interface{}) int {
		return doJSON(t, app, "POST", "/api/media/"+strconv.FormatUint(uint64(mediaID), 10)+"/clip", body).Code
	}

	assert.Equal(t, fiber.StatusBadRequest, create(0, map[string]interface{}{"start": 0, "end": 1}),
		"id 0 — 400, а не path-параметр в сервисе")
	assert.Equal(t, fiber.StatusBadRequest, create(video.ID, map[string]interface{}{"start": -1, "end": 5}))
	assert.Equal(t, fiber.StatusBadRequest, create(video.ID, map[string]interface{}{"start": 5, "end": 5}))
	assert.Equal(t, fiber.StatusBadRequest, create(video.ID, map[string]interface{}{"start": 0, "end": 0.1}),
		"короче минимальной длины")
	assert.Equal(t, fiber.StatusBadRequest, create(video.ID, map[string]interface{}{"start": 0, "end": 1000}),
		"за пределами длительности")
	assert.Equal(t, fiber.StatusBadRequest, create(image.ID, map[string]interface{}{"start": 0, "end": 5}),
		"картинки не режутся")
	assert.Equal(t, fiber.StatusNotFound, create(9999, map[string]interface{}{"start": 0, "end": 5}))
}

func TestClipHandler_GetAndCancel(t *testing.T) {
	app, clips, _ := setupClipTestApp(t)
	ctx := context.Background()

	task := &models.ClipTask{
		SourceMediaID: 1, StartSeconds: 0, EndSeconds: 5,
		Title: "Фрагмент", Status: models.ClipDone,
	}
	require.NoError(t, clips.Create(ctx, task))
	id := strconv.FormatUint(uint64(task.ID), 10)

	rec := doJSON(t, app, "GET", "/api/clips/"+id, nil)
	require.Equal(t, fiber.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"status":"done"`)

	assert.Equal(t, fiber.StatusNotFound, doJSON(t, app, "GET", "/api/clips/9999", nil).Code)
	assert.Equal(t, fiber.StatusBadRequest, doJSON(t, app, "GET", "/api/clips/0", nil).Code)

	// Завершённая задача не «в работе» — отменять нечего.
	assert.Equal(t, fiber.StatusNotFound, doJSON(t, app, "DELETE", "/api/clips/"+id, nil).Code)
	assert.Equal(t, fiber.StatusBadRequest, doJSON(t, app, "DELETE", "/api/clips/0", nil).Code)

	// Список — постраничный конверт.
	rec = doJSON(t, app, "GET", "/api/clips", nil)
	require.Equal(t, fiber.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"total":1`)
}
