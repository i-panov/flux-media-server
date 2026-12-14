package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"flux/internal/config"
	"flux/internal/models"
	"flux/internal/repository"
)

// Истёкшие запросы device-входа удаляет фоновый проход приложения. Раньше
// чистка была только ленивой — при запросе нового кода, и только в
// статусах pending/approved: consumed-записи не удалялись никогда.
func TestAppPurgesExpiredDeviceAuths(t *testing.T) {
	oldInterval := refreshTokensPurgeInterval
	refreshTokensPurgeInterval = 20 * time.Millisecond
	t.Cleanup(func() { refreshTokensPurgeInterval = oldInterval })

	dbPath := filepath.Join(t.TempDir(), "purge.db")
	seed, err := repository.InitDB(dbPath)
	require.NoError(t, err)
	require.NoError(t, repository.RunMigrations(seed))
	require.NoError(t, repository.AutoMigrate(seed))
	devices := repository.NewDeviceAuthRepository(seed, "test-pepper")
	expired, err := devices.Create(context.Background(),
		devices.HashCode("device"), devices.HashCode("123456"), "tv", "TV", "tv",
		time.Now().Add(-time.Minute), 3)
	require.NoError(t, err)
	require.NoError(t, seed.Model(expired).Update("status", models.DeviceAuthConsumed).Error)
	seedSQL, err := seed.DB()
	require.NoError(t, err)
	require.NoError(t, seedSQL.Close())

	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"},
		Server:   config.ServerConfig{Port: 0, Debug: true, MaxUploadSize: 100 << 20},
		Database: config.DatabaseConfig{Path: dbPath},
		Auth: config.AuthConfig{
			JWTSecret: "test-secret-that-is-at-least-32-characters-long", JWTExpiry: 24,
			CodeLength: 6, CodeExpiry: 300, MaxOTPEntries: 1000, AllowUnknownEmail: true,
		},
		Media: config.MediaConfig{VideoPath: t.TempDir() + "/video", AudioPath: t.TempDir() + "/audio"},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, application.Shutdown(context.Background())) })

	// Наблюдаем за базой приложения через отдельное соединение.
	observer, err := repository.InitDB(dbPath)
	require.NoError(t, err)
	observerSQL, err := observer.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, observerSQL.Close()) })

	require.Eventually(t, func() bool {
		var remaining int64
		if err := observer.Model(&models.DeviceAuth{}).Count(&remaining).Error; err != nil {
			return false
		}
		return remaining == 0
	}, 5*time.Second, 20*time.Millisecond, "истёкший запрос device-входа не был удалён")
}
