package response

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestError(t *testing.T) {
	app := fiber.New()
	app.Get("/test", func(c *fiber.Ctx) error {
		return Error(c, fiber.StatusBadRequest, "invalid input")
	})

	resp, err := app.Test(httptest.NewRequest("GET", "/test", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)

	var body ErrorResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, "invalid input", body.Error)
	assert.Empty(t, body.Details)
}

func TestOK(t *testing.T) {
	app := fiber.New()
	app.Get("/map", func(c *fiber.Ctx) error {
		return OK(c, fiber.Map{"ok": true})
	})
	app.Get("/struct", func(c *fiber.Ctx) error {
		return OK(c, ErrorResponse{Error: "x"})
	})
	app.Get("/slice", func(c *fiber.Ctx) error {
		return OK(c, []int{1, 2, 3})
	})

	for _, tc := range []struct {
		path string
		want string
	}{
		{"/map", `{"data":{"ok":true}}`},
		{"/struct", `{"data":{"error":"x"}}`},
		{"/slice", `{"data":[1,2,3]}`},
	} {
		resp, err := app.Test(httptest.NewRequest("GET", tc.path, nil))
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		var raw map[string]json.RawMessage
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&raw))
		require.Contains(t, raw, "data")
		assert.JSONEq(t, tc.want, string(mustMarshal(t, raw)))
	}
}

func mustMarshal(t *testing.T, v interface{}) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return b
}

func TestClampPage(t *testing.T) {
	limit, offset := ClampPage(0, 0, 50)
	assert.Equal(t, 50, limit)
	assert.Equal(t, 0, offset)

	limit, offset = ClampPage(-5, -1, 20)
	assert.Equal(t, 20, limit)
	assert.Equal(t, 0, offset)

	limit, offset = ClampPage(1000, 10, 20)
	assert.Equal(t, MaxPageSize, limit)
	assert.Equal(t, 10, offset)
}

// ClampPageMax — ClampPage со своим потолком: список корзины отдаёт страницы
// больше MaxPageSize, остальные списки остаются на общем потолке.
func TestClampPageMax(t *testing.T) {
	limit, offset := ClampPageMax(0, -3, 1000, 1000)
	assert.Equal(t, 1000, limit)
	assert.Equal(t, 0, offset)

	limit, _ = ClampPageMax(5000, 0, 50, 1000)
	assert.Equal(t, 1000, limit)

	limit, _ = ClampPageMax(10, 0, 50, 1000)
	assert.Equal(t, 10, limit)
}

// Пустая выборка из БД приходит nil-срезом: клиентские схемы ждут массив,
// а не null.
func TestPaginatedNilItemsIsEmptyArray(t *testing.T) {
	app := fiber.New()
	app.Get("/test", func(c *fiber.Ctx) error {
		return Paginated(c, []int(nil), 0, 50, 0)
	})

	resp, err := app.Test(httptest.NewRequest("GET", "/test", nil))
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Contains(t, string(body), `"items":[]`)
}

func TestPaginated(t *testing.T) {
	app := fiber.New()
	app.Get("/test", func(c *fiber.Ctx) error {
		return Paginated(c, []int{1, 2}, int64(2), 50, 0)
	})

	resp, err := app.Test(httptest.NewRequest("GET", "/test", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var body struct {
		Data struct {
			Items  []int `json:"items"`
			Total  int64 `json:"total"`
			Limit  int   `json:"limit"`
			Offset int   `json:"offset"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, []int{1, 2}, body.Data.Items)
	assert.Equal(t, int64(2), body.Data.Total)
	assert.Equal(t, 50, body.Data.Limit)
	assert.Equal(t, 0, body.Data.Offset)
}
