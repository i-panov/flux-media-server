package handlers

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"
)

func TestSendFileEscapesSpecialFilename(t *testing.T) {
	dir := t.TempDir()
	name := "Movie #1 (100%)?.vtt"
	full := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(full, []byte("WEBVTT\n"), 0o644))

	app := fiber.New()
	app.Get("/sub", func(c *fiber.Ctx) error {
		return sendFile(c, full, "Subtitle not found")
	})
	resp, err := app.Test(httptest.NewRequest("GET", "/sub", nil))
	require.NoError(t, err)
	require.Equal(t, fiber.StatusOK, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "WEBVTT\n", string(body))
}
