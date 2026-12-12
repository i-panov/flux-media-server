package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flux/internal/models"
	"flux/internal/repository"
)

// HTTP-слой тегов: список, CRUD, bulk и теги сущностей. Репозиторий
// покрыт отдельно (repository/tag_test.go); здесь проверяются статусы,
// конверт ответов и разбор ошибок mapError.

func setupTagTestApp(t *testing.T) (*fiber.App, *repository.TagStore, *repository.MediaStore) {
	t.Helper()
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))

	tags := repository.NewTagRepository(db)
	mediaRepo := repository.NewMediaRepository(db)
	handler := NewTagHandler(tags)

	app := fiber.New()
	app.Get("/api/tags", handler.List)
	app.Post("/api/tags", handler.Create)
	app.Put("/api/tags/:id", handler.Update)
	app.Delete("/api/tags/:id", handler.Delete)
	app.Post("/api/tags/bulk", handler.BulkMediaTags)
	app.Get("/api/media/:id/tags", handler.MediaTags)
	app.Put("/api/media/:id/tags", handler.SetMediaTags)
	app.Get("/api/works/:id/tags", handler.WorkTags)
	app.Put("/api/works/:id/tags", handler.SetWorkTags)
	app.Get("/api/franchises/:id/tags", handler.FranchiseTags)
	app.Put("/api/franchises/:id/tags", handler.SetFranchiseTags)
	return app, tags, mediaRepo
}

func tagJSON(t *testing.T, v interface{}) *bytes.Reader {
	t.Helper()
	body, err := json.Marshal(v)
	require.NoError(t, err)
	return bytes.NewReader(body)
}

func doJSON(t *testing.T, app *fiber.App, method, path string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var req = httptest.NewRequest(method, path, nil)
	if body != nil {
		req = httptest.NewRequest(method, path, tagJSON(t, body))
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := app.Test(req)
	require.NoError(t, err)
	recorder := httptest.NewRecorder()
	recorder.Code = resp.StatusCode
	_, _ = recorder.Body.ReadFrom(resp.Body)
	_ = resp.Body.Close()
	for key, values := range resp.Header {
		for _, value := range values {
			recorder.Header().Add(key, value)
		}
	}
	return recorder
}

func decodeTags(t *testing.T, rec *httptest.ResponseRecorder) []models.Tag {
	t.Helper()
	var env struct {
		Data []models.Tag `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
	return env.Data
}

func TestTagHandler_ListAndFilter(t *testing.T) {
	app, tags, _ := setupTagTestApp(t)
	ctx := context.Background()
	require.NoError(t, tags.Create(ctx, &models.Tag{Group: models.TagGroupGenre, Slug: "drama", Name: "Драма"}))
	require.NoError(t, tags.Create(ctx, &models.Tag{Group: models.TagGroupGenre, Slug: "comedy", Name: "Комедия"}))

	all := decodeTags(t, doJSON(t, app, "GET", "/api/tags", nil))
	require.Len(t, all, 5, "3 системных format-тега + 2 жанра")

	genres := decodeTags(t, doJSON(t, app, "GET", "/api/tags?group=genre", nil))
	require.Len(t, genres, 2)
	assert.Equal(t, models.TagGroupGenre, genres[0].Group)

	assert.Equal(t, fiber.StatusBadRequest,
		doJSON(t, app, "GET", "/api/tags?group=bogus", nil).Code)
}

func TestTagHandler_CreateUpdateDelete(t *testing.T) {
	app, _, _ := setupTagTestApp(t)

	rec := doJSON(t, app, "POST", "/api/tags", map[string]string{
		"group": "genre", "slug": "thriller", "name": "Триллер",
	})
	require.Equal(t, fiber.StatusCreated, rec.Code, rec.Body.String())
	var created struct {
		Data models.Tag `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	require.NotZero(t, created.Data.ID)

	// Повтор слага в той же группе — 409, не 500.
	assert.Equal(t, fiber.StatusConflict, doJSON(t, app, "POST", "/api/tags", map[string]string{
		"group": "genre", "slug": "thriller", "name": "Другой",
	}).Code)
	// Неизвестная группа и пустые поля — 400.
	assert.Equal(t, fiber.StatusBadRequest, doJSON(t, app, "POST", "/api/tags", map[string]string{
		"group": "mood", "slug": "x", "name": "X",
	}).Code)
	assert.Equal(t, fiber.StatusBadRequest, doJSON(t, app, "POST", "/api/tags", map[string]string{
		"group": "genre", "slug": "", "name": "X",
	}).Code)

	id := strconv.FormatUint(uint64(created.Data.ID), 10)
	rec = doJSON(t, app, "PUT", "/api/tags/"+id, map[string]string{
		"group": "genre", "slug": "thriller", "name": "Триллер (обновлён)",
	})
	require.Equal(t, fiber.StatusOK, rec.Code, rec.Body.String())
	var updated struct {
		Data models.Tag `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &updated))
	assert.Equal(t, "Триллер (обновлён)", updated.Data.Name)

	// Смена группы запрещена — 400.
	assert.Equal(t, fiber.StatusBadRequest, doJSON(t, app, "PUT", "/api/tags/"+id, map[string]string{
		"group": "format", "slug": "thriller", "name": "Триллер",
	}).Code)

	assert.Equal(t, fiber.StatusNoContent, doJSON(t, app, "DELETE", "/api/tags/"+id, nil).Code)
	assert.Equal(t, fiber.StatusNotFound, doJSON(t, app, "DELETE", "/api/tags/"+id, nil).Code)
	assert.Equal(t, fiber.StatusBadRequest, doJSON(t, app, "DELETE", "/api/tags/0", nil).Code)
}

func TestTagHandler_BulkMediaTags(t *testing.T) {
	app, tags, mediaRepo := setupTagTestApp(t)
	ctx := context.Background()
	require.NoError(t, tags.Create(ctx, &models.Tag{Group: models.TagGroupGenre, Slug: "action", Name: "Экшен"}))
	var tag models.Tag
	rows, err := tags.List(ctx, models.TagGroupGenre)
	require.NoError(t, err)
	for _, row := range rows {
		if row.Slug == "action" {
			tag = row
		}
	}
	require.NotZero(t, tag.ID)

	media := &models.Media{Title: "Film", Type: models.MediaTypeVideo, FilePath: "/a.mkv"}
	require.NoError(t, mediaRepo.Create(ctx, media))

	rec := doJSON(t, app, "POST", "/api/tags/bulk", map[string]interface{}{
		"media_ids": []uint{media.ID}, "tag_id": tag.ID, "add": true,
	})
	require.Equal(t, fiber.StatusOK, rec.Code, rec.Body.String())
	var affected struct {
		Data struct {
			Affected int `json:"affected"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &affected))
	assert.Equal(t, 1, affected.Data.Affected)

	// Снятие тега.
	rec = doJSON(t, app, "POST", "/api/tags/bulk", map[string]interface{}{
		"media_ids": []uint{media.ID}, "tag_id": tag.ID, "add": false,
	})
	require.Equal(t, fiber.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"affected":1`)

	// Валидация запроса и чужие/несуществующие сущности.
	assert.Equal(t, fiber.StatusBadRequest, doJSON(t, app, "POST", "/api/tags/bulk", map[string]interface{}{
		"media_ids": []uint{}, "tag_id": tag.ID,
	}).Code)
	assert.Equal(t, fiber.StatusBadRequest, doJSON(t, app, "POST", "/api/tags/bulk", map[string]interface{}{
		"media_ids": make([]uint, maxBulkTagMedia+1), "tag_id": tag.ID,
	}).Code)
	assert.Equal(t, fiber.StatusNotFound, doJSON(t, app, "POST", "/api/tags/bulk", map[string]interface{}{
		"media_ids": []uint{999}, "tag_id": tag.ID, "add": true,
	}).Code)
}

func TestTagHandler_EntityTags(t *testing.T) {
	app, tags, mediaRepo := setupTagTestApp(t)
	ctx := context.Background()
	require.NoError(t, tags.Create(ctx, &models.Tag{Group: models.TagGroupGenre, Slug: "drama", Name: "Драма"}))
	rows, err := tags.List(ctx, models.TagGroupGenre)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	tag := rows[0]

	media := &models.Media{Title: "Film", Type: models.MediaTypeVideo, FilePath: "/a.mkv"}
	require.NoError(t, mediaRepo.Create(ctx, media))
	mediaID := strconv.FormatUint(uint64(media.ID), 10)

	// Пустые теги — пустой массив, а не null.
	rec := doJSON(t, app, "GET", "/api/media/"+mediaID+"/tags", nil)
	require.Equal(t, fiber.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"data":[]`)

	rec = doJSON(t, app, "PUT", "/api/media/"+mediaID+"/tags", map[string]interface{}{
		"tag_ids": []uint{tag.ID},
	})
	require.Equal(t, fiber.StatusOK, rec.Code, rec.Body.String())
	mediaTags := decodeTags(t, rec)
	require.Len(t, mediaTags, 1)
	assert.Equal(t, "drama", mediaTags[0].Slug)

	// Снятие всех тегов.
	rec = doJSON(t, app, "PUT", "/api/media/"+mediaID+"/tags", map[string]interface{}{
		"tag_ids": []uint{},
	})
	require.Equal(t, fiber.StatusOK, rec.Code)
	assert.Empty(t, decodeTags(t, rec))

	// Изображениям теги запрещены — 400 от репозитория через mapError.
	image := &models.Media{Title: "Pic", Type: models.MediaTypeImage, FilePath: "/p.jpg"}
	require.NoError(t, mediaRepo.Create(ctx, image))
	imageID := strconv.FormatUint(uint64(image.ID), 10)
	assert.Equal(t, fiber.StatusBadRequest, doJSON(t, app, "PUT", "/api/media/"+imageID+"/tags", map[string]interface{}{
		"tag_ids": []uint{tag.ID},
	}).Code)

	// Несуществующее медиа — 404.
	assert.Equal(t, fiber.StatusNotFound, doJSON(t, app, "PUT", "/api/media/999/tags", map[string]interface{}{
		"tag_ids": []uint{tag.ID},
	}).Code)
}
