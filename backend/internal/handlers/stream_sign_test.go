package handlers

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flux/internal/config"
	"flux/internal/middleware"
	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/services"
	"flux/internal/services/auth"
)

func setupSignedStreamTestApp(t *testing.T) (*fiber.App, string, repository.MediaRepository, repository.RefreshTokenRepository, uint) {
	t.Helper()
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	mediaRepo := repository.NewMediaRepository(db)
	libDir := t.TempDir()
	filePath := filepath.Join(libDir, "track.mp3")
	require.NoError(t, os.WriteFile(filePath, []byte("0123456789abcdef"), 0644))
	require.NoError(t, mediaRepo.Create(context.Background(), &models.Media{
		Title: "Track", Type: models.MediaTypeAudio, FilePath: filePath, Duration: 180,
	}))
	cfg := &config.Config{
		Storage: config.StorageConfig{OriginalsDir: t.TempDir(), TempDir: t.TempDir()},
		Media:   config.MediaConfig{AudioPath: libDir},
	}
	signer := auth.NewStreamSigner("", "jwt-secret-at-least-32-characters-long", time.Hour)
	userRepo := repository.NewUserRepository(db)
	require.NoError(t, userRepo.Create(context.Background(), &models.User{ID: 7, Email: "owner@test.com"}))
	refreshRepo := repository.NewRefreshTokenRepository(db)
	if err := refreshRepo.CreateSession(context.Background(), 7, "refresh-token-1", time.Now().Add(time.Hour), repository.SessionMeta{DeviceID: "dev-1"}); err != nil {
		t.Fatal(err)
	}
	handler := NewMediaHandler(mediaRepo, services.NewStreamerService(cfg), services.NewThumbnailService(t.TempDir()), signer, userRepo, refreshRepo)
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals(middleware.LocalsUserID, uint(7))
		c.Locals(middleware.LocalsSessionID, "dev-1")
		return c.Next()
	})
	app.Post("/api/media/stream-sign", handler.SignStreams)
	app.Get("/api/stream/:id", handler.SignedStream)
	return app, libDir, mediaRepo, refreshRepo, 7
}

func TestSignStreamsAndSignedStreamWithoutAuthorization(t *testing.T) {
	app, _, _, _, _ := setupSignedStreamTestApp(t)

	body := strings.NewReader(`{"media_ids":[1,999]}`)
	req := httptest.NewRequest("POST", "/api/media/stream-sign", body)
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	require.Equal(t, fiber.StatusOK, resp.StatusCode)

	var data struct {
		Items []struct {
			MediaID   uint   `json:"media_id"`
			URL       string `json:"url"`
			ExpiresAt int64  `json:"expires_at"`
		} `json:"items"`
	}
	decodeDataResp(t, resp, &data)
	require.Len(t, data.Items, 1, "несуществующий id не попадает в ответ")
	require.Equal(t, uint(1), data.Items[0].MediaID)
	require.NotZero(t, data.Items[0].ExpiresAt)
	require.Contains(t, data.Items[0].URL, "/api/stream/1?")
	require.Contains(t, data.Items[0].URL, "sid=dev-1")

	// Подписанный URL работает без Authorization.
	streamReq := httptest.NewRequest("GET", data.Items[0].URL, nil)
	streamResp, err := app.Test(streamReq)
	require.NoError(t, err)
	require.Equal(t, fiber.StatusOK, streamResp.StatusCode)
	assert.Equal(t, "0123456789abcdef", string(streamBody(t, streamResp)))
	streamResp.Body.Close()

	// Range тоже работает без заголовка.
	rangeReq := httptest.NewRequest("GET", data.Items[0].URL, nil)
	rangeReq.Header.Set("Range", "bytes=0-3")
	rangeResp, err := app.Test(rangeReq)
	require.NoError(t, err)
	require.Equal(t, fiber.StatusPartialContent, rangeResp.StatusCode)
	assert.Equal(t, "0123", string(streamBody(t, rangeResp)))
	rangeResp.Body.Close()
}

func TestSignedStreamServesSpecialFilenameCharacters(t *testing.T) {
	app, libDir, mediaRepo, _, _ := setupSignedStreamTestApp(t)
	signer := auth.NewStreamSigner("", "jwt-secret-at-least-32-characters-long", time.Hour)
	names := []string{
		"PiKi%20-%20Kawaii%20Kaiwai.mp3",
		"hash#sign?.mp3",
		"Пробел и юникод.mp3",
	}
	for _, name := range names {
		path := filepath.Join(libDir, name)
		require.NoError(t, os.WriteFile(path, []byte("0123456789abcdef"), 0644))
		media := &models.Media{
			Title: name, Type: models.MediaTypeAudio, FilePath: path, Duration: 1,
		}
		require.NoError(t, mediaRepo.Create(context.Background(), media))
		exp, sig := signer.Sign(7, "dev-1", media.ID, 180)
		streamURL := "/api/stream/" + strconv.FormatUint(uint64(media.ID), 10) +
			"?uid=7&sid=dev-1&exp=" + strconv.FormatInt(exp, 10) + "&sig=" + sig
		req := httptest.NewRequest("GET", streamURL, nil)
		req.Header.Set("Range", "bytes=0-3")
		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, fiber.StatusPartialContent, resp.StatusCode, name)
		body := streamBody(t, resp)
		resp.Body.Close()
		assert.Equal(t, "0123", string(body), name)
	}
}

func TestSignedStreamRejectsInvalidAndExpired(t *testing.T) {
	app, _, _, _, _ := setupSignedStreamTestApp(t)

	resp, err := app.Test(httptest.NewRequest("GET", "/api/stream/1", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
	resp.Body.Close()

	resp, err = app.Test(httptest.NewRequest("GET", "/api/stream/1?uid=7&exp=9999999999&sig=bad", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
	resp.Body.Close()
}

func TestSignedStreamRejectsUnknownUser(t *testing.T) {
	app, _, _, _, _ := setupSignedStreamTestApp(t)

	// Подпись валидна для uid=999, но такого пользователя нет в БД:
	// отзыв доступа должен срабатывать сразу, а не ждать exp.
	signer := auth.NewStreamSigner("", "jwt-secret-at-least-32-characters-long", time.Hour)
	exp, sig := signer.Sign(999, "dev-1", 1, 180)
	url := "/api/stream/1?uid=999&sid=dev-1&exp=" + strconv.FormatInt(exp, 10) + "&sig=" + sig
	resp, err := app.Test(httptest.NewRequest("GET", url, nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
	resp.Body.Close()
}

func TestSignedStreamRejectsValidButExpiredSignature(t *testing.T) {
	app, _, _, _, _ := setupSignedStreamTestApp(t)
	shortSigner := auth.NewStreamSigner("", "jwt-secret-at-least-32-characters-long", time.Millisecond)
	exp, sig := shortSigner.Sign(7, "dev-1", 1, 0)
	if time.Now().Unix() < exp {
		time.Sleep(time.Until(time.Unix(exp, 0)))
	}
	url := "/api/stream/1?uid=7&sid=dev-1&exp=" + strconv.FormatInt(exp, 10) + "&sig=" + sig
	resp, err := app.Test(httptest.NewRequest("GET", url, nil))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
}

func TestSignedStreamRejectsRevokedDeviceSession(t *testing.T) {
	app, _, _, refreshRepo, _ := setupSignedStreamTestApp(t)
	req := httptest.NewRequest("POST", "/api/media/stream-sign", strings.NewReader(`{"media_ids":[1]}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	var data struct {
		Items []struct {
			URL string `json:"url"`
		} `json:"items"`
	}
	decodeDataResp(t, resp, &data)
	require.Len(t, data.Items, 1)
	signedURL := data.Items[0].URL

	// После logout/revoke устройства ссылка с sid перестаёт работать сразу.
	require.NoError(t, refreshRepo.DeleteByDeviceID(context.Background(), "dev-1", 7))
	streamResp, err := app.Test(httptest.NewRequest("GET", signedURL, nil))
	require.NoError(t, err)
	defer streamResp.Body.Close()
	assert.Equal(t, fiber.StatusUnauthorized, streamResp.StatusCode)
}

func TestSignStreamsRejectsWithoutUser(t *testing.T) {
	app, _, mediaRepo, _, _ := setupSignedStreamTestApp(t)
	// Тот же хендлер, но без LocalsUserID: маршрут без AuthMiddleware.
	_ = mediaRepo
	plain := fiber.New()
	cfg := &config.Config{
		Storage: config.StorageConfig{OriginalsDir: t.TempDir(), TempDir: t.TempDir()},
		Media:   config.MediaConfig{AudioPath: t.TempDir()},
	}
	signer := auth.NewStreamSigner("", "jwt-secret-at-least-32-characters-long", time.Hour)
	handler := NewMediaHandler(mediaRepo, services.NewStreamerService(cfg), services.NewThumbnailService(t.TempDir()), signer, nil, nil)
	plain.Post("/api/media/stream-sign", handler.SignStreams)
	req := httptest.NewRequest("POST", "/api/media/stream-sign", strings.NewReader(`{"media_ids":[1]}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := plain.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
	resp.Body.Close()
	_ = app
}

func TestStreamSigningUnavailableWithoutSigner(t *testing.T) {
	_, _, mediaRepo, _, _ := setupSignedStreamTestApp(t)
	cfg := &config.Config{
		Storage: config.StorageConfig{OriginalsDir: t.TempDir(), TempDir: t.TempDir()},
		Media:   config.MediaConfig{AudioPath: t.TempDir()},
	}
	plain := fiber.New()
	handler := NewMediaHandler(mediaRepo, services.NewStreamerService(cfg), services.NewThumbnailService(t.TempDir()), nil, nil, nil)
	plain.Use(func(c *fiber.Ctx) error {
		c.Locals(middleware.LocalsUserID, uint(7))
		return c.Next()
	})
	plain.Post("/api/media/stream-sign", handler.SignStreams)
	plain.Get("/api/stream/:id", handler.SignedStream)

	req := httptest.NewRequest("POST", "/api/media/stream-sign", strings.NewReader(`{"media_ids":[1]}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := plain.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusServiceUnavailable, resp.StatusCode)
	resp.Body.Close()

	resp, err = plain.Test(httptest.NewRequest("GET", "/api/stream/1?uid=7&exp=9999999999&sig=x", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusServiceUnavailable, resp.StatusCode)
	resp.Body.Close()
}

func TestSignStreamsRejectsBadBatch(t *testing.T) {
	app, _, _, _, _ := setupSignedStreamTestApp(t)

	for _, payload := range []string{`{}`, `{"media_ids":[]}`, `{"media_ids":[0]}`, `{"media_ids":[1,2,3,4,5,6,7,8,9]}`} {
		req := httptest.NewRequest("POST", "/api/media/stream-sign", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode, payload)
		resp.Body.Close()
	}
}
