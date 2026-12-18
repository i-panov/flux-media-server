package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestStreamSignerSignVerify(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s := NewStreamSigner("", "jwt-secret-at-least-32-characters-long", time.Hour)
	s.nowFn = func() time.Time { return now }

	exp, sig := s.Sign(7, "dev-1", 42, 120)
	require.Equal(t, now.Add(time.Hour).Unix(), exp)
	require.True(t, s.Verify(7, "dev-1", 42, exp, sig))
	require.False(t, s.Verify(8, "dev-1", 42, exp, sig), "чужой uid")
	require.False(t, s.Verify(7, "dev-1", 43, exp, sig), "чужое media")
	require.False(t, s.Verify(7, "dev-2", 42, exp, sig), "чужая сессия")
	require.False(t, s.Verify(7, "dev-1", 42, exp, sig+"x"), "битая подпись")

	// Истёкший токен.
	s.nowFn = func() time.Time { return now.Add(time.Hour + time.Second) }
	require.False(t, s.Verify(7, "dev-1", 42, exp, sig))
}

func TestStreamSignerTTLUsesDurationAndCap(t *testing.T) {
	s := NewStreamSigner("", "jwt-secret-at-least-32-characters-long", time.Hour)
	require.Equal(t, time.Hour, s.TTLFor(60))
	require.Equal(t, 2*time.Hour+15*time.Minute, s.TTLFor(2*3600))
	require.Equal(t, maxStreamTokenTTL, s.TTLFor(30*3600))
}

func TestStreamSignerExplicitSecretDiffersFromFallback(t *testing.T) {
	a := NewStreamSigner("", "jwt-secret-at-least-32-characters-long", time.Hour)
	b := NewStreamSigner("explicit-stream-secret", "jwt-secret-at-least-32-characters-long", time.Hour)
	a.nowFn = func() time.Time { return time.Unix(1_800_000_000, 0) }
	b.nowFn = a.nowFn
	expA, sigA := a.Sign(1, "dev", 2, 0)
	expB, sigB := b.Sign(1, "dev", 2, 0)
	require.Equal(t, expA, expB)
	require.NotEqual(t, sigA, sigB)
	require.False(t, a.Verify(1, "dev", 2, expB, sigB))
}
