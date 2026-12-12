package handlers

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flux/internal/models"
	"flux/internal/repository"
)

// paged — форма постраничного ответа (response.Paginated) для тестов.
type paged[T any] struct {
	Items  []T   `json:"items"`
	Total  int64 `json:"total"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
}

// decodeMediaPage читает страницу медиа из ответа (response.Paginated).
func decodeMediaPage(t *testing.T, resp *http.Response) []models.Media {
	t.Helper()
	var page paged[models.Media]
	decodeDataResp(t, resp, &page)
	return page.Items
}

func unmarshalMediaPage(t *testing.T, data []byte) []models.Media {
	t.Helper()
	var page paged[models.Media]
	unmarshalData(t, data, &page)
	return page.Items
}

// Все растущие списки отдают страницы единым конвертом: раньше эти
// эндпоинты возвращали всё подряд, а клипы и импорты — жёсткие 30 последних
// без способа получить остальные.
func TestListEndpointsArePaginated(t *testing.T) {
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	ctx := context.Background()
	mediaRepo := repository.NewMediaRepository(db)
	colRepo := repository.NewCollectionRepository(db)
	itemRepo := repository.NewCollectionItemRepository(db)
	collectionHandler := NewCollectionHandler(colRepo, itemRepo, mediaRepo)
	catalogHandler := NewCatalogHandler(repository.NewWorkRepository(db), repository.NewFranchiseRepository(db))
	clipRepo := repository.NewClipRepository(db)
	importRepo := repository.NewImportRepository(db)

	// По три записи в каждом списке.
	for i := 1; i <= 3; i++ {
		require.NoError(t, colRepo.Create(ctx, &models.Collection{Name: "Коллекция", UserID: 1}))
		work := models.Work{Kind: models.WorkKindFilmSeries, Title: "Произведение " + string(rune('A'+i))}
		require.NoError(t, db.Create(&work).Error)
		require.NoError(t, db.Create(&models.Franchise{Name: "Франшиза " + string(rune('A'+i))}).Error)
		name := "Артист " + string(rune('A'+i))
		require.NoError(t, db.Create(&models.Artist{Name: name, NameNorm: models.NormArtistName(name)}).Error)
		require.NoError(t, db.Create(&models.ClipTask{
			SourceMediaID: 1, StartSeconds: 0, EndSeconds: 1, Title: "Фрагмент", Status: models.ClipDone,
		}).Error)
		require.NoError(t, importRepo.Create(ctx, &models.ImportJob{
			SourceURL: "https://example.com/series", Scope: "series", Title: "Сериал", Status: models.ImportDone,
		}, nil))
		media := models.Media{Title: "Фильм", Type: models.MediaTypeVideo, FilePath: "/lib/" + string(rune('a'+i)) + ".mkv"}
		require.NoError(t, mediaRepo.Create(ctx, &media))
		require.NoError(t, itemRepo.Add(ctx, &models.CollectionItem{CollectionID: 1, MediaID: media.ID, Position: i}))
	}

	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("user_id", uint(1))
		return c.Next()
	})
	app.Get("/api/collections", collectionHandler.List)
	app.Get("/api/collections/:id/items", collectionHandler.ListItems)
	app.Get("/api/works", catalogHandler.ListWorks)
	app.Get("/api/franchises", catalogHandler.ListFranchises)
	app.Get("/api/artists", NewArtistHandler(repository.NewArtistRepository(db), t.TempDir()).List)
	app.Get("/api/clips", NewClipHandler(clipRepo, nil).List)
	app.Get("/api/import", NewImportHandler(nil, importRepo, nil).List)

	type idOnly struct {
		ID uint `json:"id"`
	}
	get := func(t *testing.T, path string) paged[idOnly] {
		t.Helper()
		resp, err := app.Test(httptest.NewRequest("GET", path, nil))
		require.NoError(t, err)
		require.Equal(t, fiber.StatusOK, resp.StatusCode, path)
		var page paged[idOnly]
		decodeDataResp(t, resp, &page)
		return page
	}

	// newestFirst — списки «новые сверху» (id DESC), остальные — по id.
	for _, tc := range []struct {
		path        string
		newestFirst bool
	}{
		{"/api/collections", false},
		{"/api/collections/1/items", false},
		{"/api/works", false},
		{"/api/franchises", false},
		{"/api/artists", false},
		{"/api/clips", true},
		{"/api/import", true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			page := get(t, tc.path)
			require.Len(t, page.Items, 3)
			assert.Equal(t, int64(3), page.Total)
			assert.Equal(t, defaultPageSize, page.Limit, "без limit — страница по умолчанию")
			assert.Equal(t, 0, page.Offset)

			page = get(t, tc.path+"?limit=2&offset=1")
			require.Len(t, page.Items, 2)
			assert.Equal(t, int64(3), page.Total, "total — по всей выборке, а не по странице")
			assert.Equal(t, 2, page.Limit)
			assert.Equal(t, 1, page.Offset)
			first, second := uint(2), uint(3)
			if tc.newestFirst {
				first, second = uint(2), uint(1)
			}
			assert.Equal(t, []uint{first, second}, []uint{page.Items[0].ID, page.Items[1].ID})
		})
	}
}

func TestPaginatedListBeyondEndIsEmptyArray(t *testing.T) {
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))

	app := fiber.New()
	app.Get("/api/artists", NewArtistHandler(repository.NewArtistRepository(db), t.TempDir()).List)

	resp, err := app.Test(httptest.NewRequest("GET", "/api/artists", nil))
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Contains(t, string(body), `"items":[]`, "пустой список — массив, а не null")
}
