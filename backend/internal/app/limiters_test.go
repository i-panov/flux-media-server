package app

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flux/internal/response"
)

// Все лимитеры обязаны отвечать одинаково — в стандартном конверте ошибок:
// клиенты разбирают 429 так же, как любой другой ответ с ошибкой.
func TestNewLimiterAnswers429InStandardEnvelope(t *testing.T) {
	app := fiber.New()
	app.Use(newLimiter(1, time.Minute, func(*fiber.Ctx) string { return "test-key" }))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendString("OK") })

	resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	resp.Body.Close()

	resp, err = app.Test(httptest.NewRequest("GET", "/", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusTooManyRequests, resp.StatusCode)
	var body response.ErrorResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, "Rate limit exceeded, please try again later", body.Error)
	resp.Body.Close()
}
