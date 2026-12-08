package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// streamBody читает тело ответа целиком.
func streamBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return body
}

// assertJSONError проверяет инвариант sendFile: отсутствующий файл —
// это JSON-ошибка response.Error, а не текст fasthttp (который
// содержал бы путь ФС). Возвращает значение поля "error".
func assertJSONError(t *testing.T, resp *http.Response, wantStatus int, wantMsg string) string {
	t.Helper()
	defer resp.Body.Close()
	assert.Equal(t, wantStatus, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("Content-Type"), "application/json",
		"ошибка обязана быть JSON, а не текстом fasthttp")

	var parsed map[string]string
	require.NoError(t, json.Unmarshal(streamBody(t, resp), &parsed), "тело обязано быть JSON-объектом")
	msg, ok := parsed["error"]
	require.True(t, ok, "в теле обязано быть поле error")
	assert.Equal(t, wantMsg, msg)
	return msg
}

// TestStreamFullOKStableHeaders: обычный 200 со стабильными заголовками.
func TestStreamFullOKStableHeaders(t *testing.T) {
	libDir := t.TempDir()
	content := []byte(strings.Repeat("0123456789abcdef", 16)) // 256 байт
	filePath := filepath.Join(libDir, "movie.mp4")
	require.NoError(t, os.WriteFile(filePath, content, 0644))

	app := setupStreamTestApp(t, libDir, filePath)

	resp, err := app.Test(httptest.NewRequest("GET", "/api/media/1/stream", nil))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, fiber.StatusOK, resp.StatusCode)
	assert.Equal(t, "video/mp4", resp.Header.Get("Content-Type"))
	assert.Equal(t, "256", resp.Header.Get("Content-Length"))
	assert.Equal(t, content, streamBody(t, resp))
}

// TestStreamRangePartialContent: range-запрос — 206 + Content-Range,
// тело — запрошенный отрезок.
func TestStreamRangePartialContent(t *testing.T) {
	libDir := t.TempDir()
	content := []byte(strings.Repeat("0123456789abcdef", 16)) // 256 байт
	filePath := filepath.Join(libDir, "movie.mp4")
	require.NoError(t, os.WriteFile(filePath, content, 0644))

	app := setupStreamTestApp(t, libDir, filePath)

	req := httptest.NewRequest("GET", "/api/media/1/stream", nil)
	req.Header.Set("Range", "bytes=0-3")
	resp, err := app.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, fiber.StatusPartialContent, resp.StatusCode)
	assert.Equal(t, "bytes 0-3/256", resp.Header.Get("Content-Range"))
	assert.Equal(t, content[:4], streamBody(t, resp))
}

// TestStreamMissingFileIsJSONWithoutFSPath: файл записи удалён с диска —
// 404 JSON «File not found», путь ФС не утекает ни в тело, ни в заголовки.
func TestStreamMissingFileIsJSONWithoutFSPath(t *testing.T) {
	libDir := t.TempDir()
	filePath := filepath.Join(libDir, "gone.mp4")

	app := setupStreamTestApp(t, libDir, filePath)

	resp, err := app.Test(httptest.NewRequest("GET", "/api/media/1/stream", nil))
	require.NoError(t, err)

	rawResp := resp
	body := streamBody(t, rawResp)
	rawResp.Body.Close()
	require.Equal(t, fiber.StatusNotFound, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("Content-Type"), "application/json")

	var parsed map[string]string
	require.NoError(t, json.Unmarshal(body, &parsed), "тело обязано быть JSON, а не текстом fasthttp")
	assert.Equal(t, "File not found", parsed["error"])
	assert.NotContains(t, string(body), libDir, "путь ФС не должен утекать в тело")
	assert.NotContains(t, string(body), "gone.mp4", "имя файла не должно утекать в тело")
	for key, values := range resp.Header {
		for _, value := range values {
			assert.NotContains(t, value, libDir, "путь ФС не должен утекать в заголовок %s", key)
		}
	}
}

// TestStreamUnknownID404JSON: несуществующая запись — 404 JSON
// «Media not found», тоже без утечек и без текста fasthttp.
func TestStreamUnknownID404JSON(t *testing.T) {
	libDir := t.TempDir()

	app := setupStreamTestApp(t, libDir, filepath.Join(libDir, "movie.mp4"))

	resp, err := app.Test(httptest.NewRequest("GET", "/api/media/999/stream", nil))
	require.NoError(t, err)

	assertJSONError(t, resp, fiber.StatusNotFound, "Media not found")
}
