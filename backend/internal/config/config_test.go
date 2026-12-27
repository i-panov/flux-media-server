package config

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
server:
  host: "127.0.0.1"
  port: 9090
  env: "dev"
  debug: true
  cors_origins: "https://example.com"

database:
  path: "./test.db"

auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
  jwt_expiry: 48
  code_length: 8
  code_expiry: 600
  max_otp_entries: 5000
  allowed_emails:
    - test@example.com
  allow_unknown_email: false
  smtp:
    host: "smtp.test.com"
    port: 587
    username: "test@test.com"
    password: "test-pass"
    from: "Test <test@test.com>"

scanner:
  enabled: true
  interval: 30

media:
  thumbnail_path: "./thumbnails"
`
	err := os.WriteFile(configPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	cfg, err := Load(configPath)
	assert.NoError(t, err)

	// Server
	assert.Equal(t, "127.0.0.1", cfg.Server.Host)
	assert.Equal(t, 9090, cfg.Server.Port)
	assert.True(t, cfg.Server.Debug)
	assert.Equal(t, "dev", cfg.Server.Env)
	assert.Equal(t, "https://example.com", cfg.Server.CORSOrigins)

	// Database
	assert.Equal(t, "./test.db", cfg.Database.Path)

	// Auth
	assert.Equal(t, "test-secret-that-is-at-least-32-chars", cfg.Auth.JWTSecret)
	assert.Equal(t, 48, cfg.Auth.JWTExpiry)
	assert.Equal(t, 8, cfg.Auth.CodeLength)
	assert.Equal(t, 600, cfg.Auth.CodeExpiry)
	assert.Equal(t, 5000, cfg.Auth.MaxOTPEntries)
	assert.Equal(t, []string{"test@example.com"}, cfg.Auth.AllowedEmails)
	assert.False(t, cfg.Auth.AllowUnknownEmail)

	// SMTP
	assert.Equal(t, "smtp.test.com", cfg.Auth.SMTP.Host)
	assert.Equal(t, 587, cfg.Auth.SMTP.Port)
	assert.Equal(t, "test@test.com", cfg.Auth.SMTP.Username)
	assert.Equal(t, "Test <test@test.com>", cfg.Auth.SMTP.From)

	// Scanner
	assert.True(t, cfg.Scanner.Enabled)
	assert.Equal(t, 30, cfg.Scanner.Interval)

	// Media
	assert.Equal(t, "./thumbnails", cfg.Media.ThumbnailPath)
	assert.Equal(t, "./data/images", cfg.Media.ImagePath)
}

func TestLoadConfigDefaults(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
`
	err := os.WriteFile(configPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	cfg, err := Load(configPath)
	assert.NoError(t, err)

	assert.Equal(t, 8080, cfg.Server.Port)
	assert.Equal(t, "production", cfg.Server.Env)
	assert.Equal(t, 6, cfg.Auth.CodeLength)
	assert.Equal(t, 300, cfg.Auth.CodeExpiry)
	assert.Equal(t, 1, cfg.Auth.JWTExpiry)
	assert.Equal(t, 10000, cfg.Auth.MaxOTPEntries)
	assert.Equal(t, 10, cfg.RateLimiter.Max)
	assert.Equal(t, int64(60), cfg.RateLimiter.Expiration)
	assert.Equal(t, 600, cfg.RateLimiter.ReadMax)
	assert.Equal(t, int64(60), cfg.RateLimiter.ReadExpiration)
	assert.Equal(t, 4, cfg.RateLimiter.UploadConcurrency)
	assert.True(t, cfg.Auth.SMTP.RequireTLS != nil && *cfg.Auth.SMTP.RequireTLS,
		"require_tls по умолчанию должен быть true (защита от plaintext)")
	assert.Equal(t, "./data/originals", cfg.Storage.OriginalsDir)
	assert.Equal(t, "./data/tmp", cfg.Storage.TempDir)
	assert.Equal(t, "./data/images", cfg.Media.ImagePath)
	assert.False(t, cfg.Storage.AutoCleanupOriginals)
	assert.Equal(t, 20, *cfg.Transcode.CRF)
	assert.Equal(t, "fast", cfg.Transcode.Preset)
	assert.Equal(t, 1080, cfg.Transcode.MaxHeight)
	assert.Equal(t, 1.5, cfg.Transcode.EstimateFactor)
	assert.Equal(t, 3, cfg.Transcode.MaxAttempts)
}

func TestLoadConfigReadRateLimiter(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
rate_limiter:
  max: 10
  expiration: 60
  read_max: 600
  read_expiration: 30
`
	err := os.WriteFile(configPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	cfg, err := Load(configPath)
	require.NoError(t, err)
	assert.Equal(t, 10, cfg.RateLimiter.Max)
	assert.Equal(t, int64(60), cfg.RateLimiter.Expiration)
	assert.Equal(t, 600, cfg.RateLimiter.ReadMax)
	assert.Equal(t, int64(30), cfg.RateLimiter.ReadExpiration)
}

func TestLoadConfigExplicitInsecureSMTPAllowed(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	// Явное require_tls: false (например, локальный SMTP в dev) сохраняется.
	yamlContent := `
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
  smtp:
    require_tls: false
`
	err := os.WriteFile(configPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	cfg, err := Load(configPath)
	require.NoError(t, err)
	assert.NotNil(t, cfg.Auth.SMTP.RequireTLS)
	assert.False(t, *cfg.Auth.SMTP.RequireTLS)
}

func TestLoadConfigShortSecret(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
database:
  path: "./test.db"
auth:
  jwt_secret: "too-short"
`
	err := os.WriteFile(configPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	_, err = Load(configPath)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "jwt_secret must be at least 32 characters")
}

func TestLoadConfigMissingFile(t *testing.T) {
	_, err := Load("/nonexistent/config.yaml")
	assert.Error(t, err)
}

func TestLoadConfigEmptyDatabasePath(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
`
	err := os.WriteFile(configPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	_, err = Load(configPath)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "database.path")
}

func TestLoadConfigMemoryDatabaseAllowed(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
database:
  path: ":memory:"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
`
	err := os.WriteFile(configPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	_, err = Load(configPath)
	assert.NoError(t, err)
}

func TestLoadConfigInvalidValues(t *testing.T) {
	cases := []struct {
		name    string
		yaml    string
		errPart string
	}{
		{
			name:    "port too large",
			yaml:    "server:\n  port: 70000\n",
			errPart: "server.port",
		},
		{
			name:    "port negative",
			yaml:    "server:\n  port: -1\n",
			errPart: "server.port",
		},
		{
			name:    "negative max_upload_size",
			yaml:    "server:\n  max_upload_size: -5\n",
			errPart: "server.max_upload_size",
		},
		{
			name:    "code_length too small",
			yaml:    "auth:\n  code_length: 3\n  jwt_secret: \"test-secret-that-is-at-least-32-chars\"\n",
			errPart: "auth.code_length",
		},
		{
			name:    "code_length too large",
			yaml:    "auth:\n  code_length: 13\n  jwt_secret: \"test-secret-that-is-at-least-32-chars\"\n",
			errPart: "auth.code_length",
		},
		{
			name:    "negative jwt_expiry",
			yaml:    "auth:\n  jwt_expiry: -1\n  jwt_secret: \"test-secret-that-is-at-least-32-chars\"\n",
			errPart: "auth.jwt_expiry",
		},
		{
			name:    "negative rate_limiter.max",
			yaml:    "rate_limiter:\n  max: -1\n",
			errPart: "rate_limiter.max",
		},
		{
			name:    "negative rate_limiter.read_max",
			yaml:    "rate_limiter:\n  read_max: -1\n",
			errPart: "rate_limiter.read_max",
		},
		{
			name:    "negative rate_limiter.read_expiration",
			yaml:    "rate_limiter:\n  read_expiration: -1\n",
			errPart: "rate_limiter.read_expiration",
		},
		{
			name:    "bad transcode preset",
			yaml:    "transcode:\n  preset: turbo\n",
			errPart: "transcode.preset",
		},
		{
			name:    "negative transcode max_height",
			yaml:    "transcode:\n  max_height: -1080\n",
			errPart: "transcode.max_height",
		},
		{
			name:    "lossless crf 0 rejected",
			yaml:    "transcode:\n  crf: 0\n",
			errPart: "transcode.crf",
		},
		{
			name:    "negative transcode max_attempts",
			yaml:    "transcode:\n  max_attempts: -2\n",
			errPart: "transcode.max_attempts",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			configPath := filepath.Join(tmpDir, "config.yaml")
			content := "database:\n  path: \"./test.db\"\n" + tc.yaml
			err := os.WriteFile(configPath, []byte(content), 0644)
			require.NoError(t, err)

			_, err = Load(configPath)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), tc.errPart)
		})
	}
}

func TestLoadConfigEnvOverrides(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
  smtp:
    password: "yaml-pass"
`
	err := os.WriteFile(configPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	t.Setenv("FLUX_JWT_SECRET", "env-secret-that-is-also-at-least-32-chars")
	t.Setenv("FLUX_SMTP_PASSWORD", "env-pass")

	cfg, err := Load(configPath)
	require.NoError(t, err)
	assert.Equal(t, "env-secret-that-is-also-at-least-32-chars", cfg.Auth.JWTSecret)
	assert.Equal(t, "env-pass", cfg.Auth.SMTP.Password)
}

func TestLoadConfigEnvShortSecretRejected(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
`
	err := os.WriteFile(configPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	t.Setenv("FLUX_JWT_SECRET", "short")

	_, err = Load(configPath)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "jwt_secret must be at least 32 characters")
}

func TestLoadConfigCORSValidation(t *testing.T) {
	base := `
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
`

	write := func(t *testing.T, origins string) string {
		t.Helper()
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "config.yaml")
		content := base
		if origins != "" {
			content = "server:\n  cors_origins: \"" + origins + "\"\n" + content
		}
		err := os.WriteFile(configPath, []byte(content), 0644)
		require.NoError(t, err)
		return configPath
	}

	t.Run("wildcard with specific origins rejected", func(t *testing.T) {
		_, err := Load(write(t, "*, https://x.com"))
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "cors_origins")
	})

	t.Run("wildcard alone allowed", func(t *testing.T) {
		_, err := Load(write(t, "*"))
		assert.NoError(t, err)
	})

	t.Run("specific origins allowed", func(t *testing.T) {
		_, err := Load(write(t, "https://a.com, https://b.com"))
		assert.NoError(t, err)
	})

	t.Run("empty means wildcard", func(t *testing.T) {
		_, err := Load(write(t, ""))
		assert.NoError(t, err)
	})
}

func TestLoadConfigDebugRequiresDevEnv(t *testing.T) {
	write := func(t *testing.T, debug bool, env string) string {
		t.Helper()
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "config.yaml")
		envLine := ""
		if env != "" {
			envLine = "  env: \"" + env + "\"\n"
		}
		content := "server:\n" + envLine + "  debug: " + strconv.FormatBool(debug) + "\n"
		content += `
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
`
		err := os.WriteFile(configPath, []byte(content), 0644)
		require.NoError(t, err)
		return configPath
	}

	t.Run("debug without env rejected", func(t *testing.T) {
		_, err := Load(write(t, true, ""))
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "debug")
	})

	t.Run("debug with production env rejected", func(t *testing.T) {
		_, err := Load(write(t, true, "production"))
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "debug")
	})

	t.Run("debug with dev env allowed", func(t *testing.T) {
		_, err := Load(write(t, true, "dev"))
		assert.NoError(t, err)
	})

	t.Run("no debug allowed", func(t *testing.T) {
		_, err := Load(write(t, false, ""))
		assert.NoError(t, err)
	})
}

// TestLoadConfigEnvWhitelist: server.env принимает только dev/production —
// опечатка («prod») не должна молча превращаться в production.
func TestLoadConfigEnvWhitelist(t *testing.T) {
	write := func(t *testing.T, env string) string {
		t.Helper()
		tmpDir := t.TempDir()
		configPath := filepath.Join(tmpDir, "config.yaml")
		content := "server:\n  env: \"" + env + "\"\n  debug: false\n" + `
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
`
		require.NoError(t, os.WriteFile(configPath, []byte(content), 0644))
		return configPath
	}

	t.Run("typo rejected", func(t *testing.T) {
		_, err := Load(write(t, "prod"))
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "server.env")
	})

	t.Run("production allowed", func(t *testing.T) {
		_, err := Load(write(t, "production"))
		assert.NoError(t, err)
	})

	t.Run("dev without debug allowed", func(t *testing.T) {
		_, err := Load(write(t, "dev"))
		assert.NoError(t, err)
	})

	t.Run("case insensitive", func(t *testing.T) {
		_, err := Load(write(t, "Production"))
		assert.NoError(t, err, "регистр не имеет значения")
	})
}

func TestLoadDevicePepperDefaultsToJWTSecret(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	yamlContent := `
server:
  env: "dev"
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
  smtp:
    host: "smtp.test.com"
    port: 587
    username: "test@test.com"
    password: "test-pass"
    from: "Test <test@test.com>"
`
	require.NoError(t, os.WriteFile(configPath, []byte(yamlContent), 0644))
	cfg, err := Load(configPath)
	require.NoError(t, err)
	require.NotEqual(t, "test-secret-that-is-at-least-32-chars", cfg.Auth.DevicePepper)
	require.Len(t, cfg.Auth.DevicePepper, 64)
}

func TestLoadDevicePepperExplicitAndEnv(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	yamlContent := `
server:
  env: "dev"
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
  device_pepper: "explicit-pepper-value"
  smtp:
    host: "smtp.test.com"
    port: 587
    username: "test@test.com"
    password: "test-pass"
    from: "Test <test@test.com>"
`
	require.NoError(t, os.WriteFile(configPath, []byte(yamlContent), 0644))
	cfg, err := Load(configPath)
	require.NoError(t, err)
	require.Equal(t, "explicit-pepper-value", cfg.Auth.DevicePepper)

	t.Setenv("FLUX_DEVICE_PEPPER", "env-pepper-value-16ch+")
	cfg, err = Load(configPath)
	require.NoError(t, err)
	require.Equal(t, "env-pepper-value-16ch+", cfg.Auth.DevicePepper)
}

// TestLoadDevicePepperMinLength: явно заданный короткий pepper отклоняется,
// дефолт (пусто → jwt_secret) и pepper длиной ≥16 принимаются.
func TestLoadDevicePepperMinLength(t *testing.T) {
	write := func(t *testing.T, pepperLine string) string {
		t.Helper()
		configPath := filepath.Join(t.TempDir(), "config.yaml")
		content := `
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
` + pepperLine
		require.NoError(t, os.WriteFile(configPath, []byte(content), 0644))
		return configPath
	}

	t.Run("short yaml pepper rejected", func(t *testing.T) {
		_, err := Load(write(t, "  device_pepper: \"short\"\n"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "device_pepper")
	})

	t.Run("short env pepper rejected", func(t *testing.T) {
		t.Setenv("FLUX_DEVICE_PEPPER", "x")
		_, err := Load(write(t, ""))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "device_pepper")
	})

	t.Run("16 char pepper allowed", func(t *testing.T) {
		cfg, err := Load(write(t, "  device_pepper: \"1234567890123456\"\n"))
		require.NoError(t, err)
		assert.Equal(t, "1234567890123456", cfg.Auth.DevicePepper)
	})

	t.Run("empty pepper derives from jwt_secret", func(t *testing.T) {
		cfg, err := Load(write(t, ""))
		require.NoError(t, err)
		assert.NotEqual(t, "test-secret-that-is-at-least-32-chars", cfg.Auth.DevicePepper)
		assert.Len(t, cfg.Auth.DevicePepper, 64)
	})
}

func TestLoadStreamSigningConfig(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	base := `
server:
  env: "dev"
database:
  path: ":memory:"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
`
	require.NoError(t, os.WriteFile(configPath, []byte(base), 0o644))

	t.Run("defaults", func(t *testing.T) {
		cfg, err := Load(configPath)
		require.NoError(t, err)
		assert.Empty(t, cfg.Auth.StreamSigningSecret)
		assert.Equal(t, 3600, cfg.Auth.StreamTokenTTL)
	})

	t.Run("env override and ttl", func(t *testing.T) {
		t.Setenv("FLUX_STREAM_SIGNING_SECRET", "explicit-stream-secret-123")
		t.Setenv("STREAM_SIGNING_SECRET", "legacy-stream-secret-1234")
		content := base + "  stream_token_ttl: 120\n"
		require.NoError(t, os.WriteFile(configPath, []byte(content), 0o644))
		cfg, err := Load(configPath)
		require.NoError(t, err)
		assert.Equal(t, "explicit-stream-secret-123", cfg.Auth.StreamSigningSecret)
		assert.Equal(t, 120, cfg.Auth.StreamTokenTTL)
	})

	t.Run("legacy env fallback", func(t *testing.T) {
		t.Setenv("STREAM_SIGNING_SECRET", "legacy-stream-secret-1234")
		cfg, err := Load(configPath)
		require.NoError(t, err)
		assert.Equal(t, "legacy-stream-secret-1234", cfg.Auth.StreamSigningSecret)
	})

	t.Run("short secret rejected", func(t *testing.T) {
		content := base + "  stream_signing_secret: \"short\"\n"
		require.NoError(t, os.WriteFile(configPath, []byte(content), 0o644))
		_, err := Load(configPath)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "stream_signing_secret")
	})

	t.Run("non-positive ttl rejected", func(t *testing.T) {
		content := base + "  stream_token_ttl: -1\n"
		require.NoError(t, os.WriteFile(configPath, []byte(content), 0o644))
		_, err := Load(configPath)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "stream_token_ttl")
	})
}
