package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"flux/internal/config"
	"flux/internal/services"
)

func shutdownWithin(t *testing.T, application *App) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		require.NoError(t, application.Shutdown(context.Background()))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Shutdown не вернулся: фоновое задание не было остановлено")
	}
}

// Shutdown обязан останавливать задания media-loader: без этого горутина
// продолжала работать после закрытия БД, а Shutdown о ней не знал.
func TestShutdownStopsMediaLoaderJobs(t *testing.T) {
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	// media-loader, который не отвечает, пока клиент не отменит запрос.
	loaderAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(func() {
		close(release)
		loaderAPI.Close()
	})

	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"},
		Server:   config.ServerConfig{Port: 0, Debug: true, MaxUploadSize: 100 << 20},
		Database: config.DatabaseConfig{Path: ":memory:"},
		Auth: config.AuthConfig{
			JWTSecret: "test-secret-that-is-at-least-32-characters-long", JWTExpiry: 24,
			CodeLength: 6, CodeExpiry: 300, MaxOTPEntries: 1000, AllowUnknownEmail: true,
		},
		Media:       config.MediaConfig{VideoPath: t.TempDir() + "/video", AudioPath: t.TempDir() + "/audio"},
		MediaLoader: config.MediaLoaderConfig{URL: loaderAPI.URL, Timeout: 3600},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)

	job, err := application.MediaLoader.Submit(services.MediaLoaderRequest{URL: "https://example.com/watch?v=1"})
	require.NoError(t, err)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("media-loader не получил запрос")
	}

	shutdownWithin(t, application)

	stopped, ok := application.MediaLoader.Get(job.ID)
	require.True(t, ok)
	require.Equal(t, "cancelled", stopped.Status)
}
