package auth

import (
	"flux/internal/services/library"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- OTPStore security tests ---

func TestOTPVerifyInvalidatesAfterMaxAttempts(t *testing.T) {
	s := newTestOTPStore(t, 5*time.Minute, 6, 100)

	code, err := s.Generate("a@b.c")
	require.NoError(t, err)

	// Exhaust all attempts with a wrong code.
	for i := 0; i < MaxOTPAttempts; i++ {
		assert.False(t, s.Verify("a@b.c", "000000"), "attempt %d should fail", i)
	}

	// Even the correct code must now be rejected.
	assert.False(t, s.Verify("a@b.c", code), "code must be invalidated after max attempts")

	// Перевыпуск кода разрешён и снимает блокировку перебора.
	fresh, err := s.Generate("a@b.c")
	require.NoError(t, err)
	assert.True(t, s.Verify("a@b.c", fresh), "новый код должен работать после перевыпуска")
}

func TestOTPVerifySuccessOnFirstTry(t *testing.T) {
	s := newTestOTPStore(t, 5*time.Minute, 6, 100)

	code, err := s.Generate("a@b.c")
	require.NoError(t, err)
	assert.True(t, s.Verify("a@b.c", code))

	// One-time use: second verification fails.
	assert.False(t, s.Verify("a@b.c", code))
}

func TestOTPVerifyExpired(t *testing.T) {
	// Отрицательный TTL — код истёк сразу после генерации; детерминированно
	// и без time.Sleep.
	s := newTestOTPStore(t, -time.Minute, 6, 100)

	code, err := s.Generate("a@b.c")
	require.NoError(t, err)

	assert.False(t, s.Verify("a@b.c", code))
}

// --- JWT token type tests ---

func newTestJWT() *JWTManager {
	return NewJWTService("test-secret-key-that-is-long-enough-32chars", time.Hour, 720*time.Hour)
}

func TestJWTRefreshTokenRejectedAsAccessToken(t *testing.T) {
	j := newTestJWT()

	refresh, err := j.GenerateRefreshToken(1, "a@b.c")
	require.NoError(t, err)

	// A refresh token must NOT pass access-token validation (middleware).
	_, err = j.ValidateToken(refresh)
	assert.Error(t, err, "refresh token must not be usable as access token")

	// But it passes refresh validation.
	claims, err := j.ValidateRefreshToken(refresh)
	require.NoError(t, err)
	assert.Equal(t, uint(1), claims.UserID)
	assert.Equal(t, TokenTypeRefresh, claims.Type)
}

func TestJWTAccessTokenRejectedAsRefreshToken(t *testing.T) {
	j := newTestJWT()

	access, err := j.GenerateToken(1, "a@b.c")
	require.NoError(t, err)

	_, err = j.ValidateRefreshToken(access)
	assert.Error(t, err, "access token must not be usable as refresh token")

	claims, err := j.ValidateToken(access)
	require.NoError(t, err)
	assert.Equal(t, TokenTypeAccess, claims.Type)
}

func TestJWTRejectsWrongSecret(t *testing.T) {
	j := newTestJWT()
	token, err := j.GenerateToken(1, "a@b.c")
	require.NoError(t, err)

	other := NewJWTService("another-secret-key-that-is-long-enough-32", time.Hour, time.Hour)
	_, err = other.ValidateToken(token)
	assert.Error(t, err)
}

func TestJWTExpiredToken(t *testing.T) {
	j := NewJWTService("test-secret-key-that-is-long-enough-32chars", -time.Hour, time.Hour)
	token, err := j.GenerateToken(1, "a@b.c")
	require.NoError(t, err)

	_, err = j.ValidateToken(token)
	assert.Error(t, err)
}

func TestJWTRejectsTokenWithoutType(t *testing.T) {
	j := newTestJWT()
	claims := Claims{
		UserID: 1,
		Email:  "a@b.c",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	raw, err := tok.SignedString([]byte("test-secret-key-that-is-long-enough-32chars"))
	require.NoError(t, err)

	_, err = j.ValidateToken(raw)
	assert.Error(t, err, "токен без type не должен быть access-токеном")
	_, err = j.ValidateRefreshToken(raw)
	assert.Error(t, err, "токен без type не должен быть refresh-токеном")
}

// --- Path sanitization tests ---

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"normal", "movie.mp4", false},
		{"with spaces", "my movie.mp4", false},
		{"traversal", "../../etc/passwd", true},
		{"traversal windows", `..\..\windows\system32`, true},
		{"subdirectory", "sub/dir/file.mp4", true},
		{"dotdot only", "..", true},
		{"dot only", ".", true},
		{"empty", "", true},
		{"nul byte", "file\x00.mp4", true},
		{"newline", "file\n.mp4", true},
		{"carriage return", "file\r.mp4", true},
		{"tab", "file\t.mp4", true},
		{"escape", "file\x1b.mp4", true},
		{"del", "file\x7f.mp4", true},
		{"non-utf8", "file\xff.mp4", true},
		{"unicode letters ok", "фильм_名作.mp4", false},
		{"hidden file ok", ".hidden.mp4", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := library.SanitizeFilename(tt.input)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.input, got)
			}
		})
	}
}

func TestIsSubPath(t *testing.T) {
	assert.True(t, library.IsSubPath("/data/video", "/data/video/a.mp4"))
	assert.True(t, library.IsSubPath("/data/video", "/data/video"))
	assert.False(t, library.IsSubPath("/data/video", "/data/video2/a.mp4"))
	assert.False(t, library.IsSubPath("/data/video", "/etc/passwd"))
	assert.False(t, library.IsSubPath("/data/video", "/data/video/../audio/a.mp3"))
}
