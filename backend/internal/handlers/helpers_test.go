package handlers

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// repoError обязан различать «не найдено» и сбой хранилища: 404 не должен
// маскировать поломку БД, а 500 — притворяться отсутствующей записью.
func TestRepoErrorStatuses(t *testing.T) {
	app := fiber.New()
	app.Get("/missing", func(c *fiber.Ctx) error {
		return repoError(c, gorm.ErrRecordNotFound, "not found", "db failed")
	})
	app.Get("/broken", func(c *fiber.Ctx) error {
		return repoError(c, errors.New("disk I/O error"), "not found", "db failed")
	})

	resp, err := app.Test(httptest.NewRequest("GET", "/missing", nil))
	require.NoError(t, err)
	require.Equal(t, fiber.StatusNotFound, resp.StatusCode)

	resp, err = app.Test(httptest.NewRequest("GET", "/broken", nil))
	require.NoError(t, err)
	require.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
}
