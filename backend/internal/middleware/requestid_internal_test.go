package middleware

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequestIDRandFailure(t *testing.T) {
	old := randomRead
	randomRead = func([]byte) (int, error) { return 0, errors.New("boom") }
	t.Cleanup(func() { randomRead = old })

	app := fiber.New()
	app.Use(RequestID())
	app.Get("/", func(c *fiber.Ctx) error { return c.SendString("ok") })

	resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
	require.NoError(t, err)
	assert.Equal(t, "unknown", resp.Header.Get(HeaderRequestID))
}
