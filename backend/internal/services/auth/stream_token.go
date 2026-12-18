package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"time"
)

// streamSigningContext — domain separation: ключ по умолчанию выводится из
// jwt_secret, но не совпадает с ключом подписи JWT.
const streamSigningContext = "flux-stream-signing-v1"

const maxStreamTokenTTL = 24 * time.Hour

// StreamSigner выпускает и проверяет stateless signed URL для /api/stream/:id.
// Подпись покрывает userId, sessionID (sid сессии устройства), mediaId и exp;
// БД/Redis для самой подписи не нужны, а живучесть сессии проверяет хендлер.
type StreamSigner struct {
	key   []byte
	ttl   time.Duration
	nowFn func() time.Time
}

func NewStreamSigner(signingSecret, jwtSecret string, ttl time.Duration) *StreamSigner {
	key := []byte(signingSecret)
	if signingSecret == "" {
		mac := hmac.New(sha256.New, []byte(jwtSecret))
		_, _ = mac.Write([]byte(streamSigningContext))
		key = mac.Sum(nil)
	}
	if ttl <= 0 {
		ttl = time.Hour
	}
	return &StreamSigner{key: key, ttl: ttl, nowFn: time.Now}
}

// TTLFor возвращает срок жизни ссылки: базовый TTL или duration + 15 минут
// для длинного трека, но не больше суток.
func (s *StreamSigner) TTLFor(durationSeconds int) time.Duration {
	ttl := s.ttl
	if durationSeconds > 0 {
		need := time.Duration(durationSeconds+15*60) * time.Second
		if need > ttl {
			ttl = need
		}
	}
	if ttl > maxStreamTokenTTL {
		ttl = maxStreamTokenTTL
	}
	return ttl
}

// Sign возвращает exp (unix seconds) и base64url-подпись для пользователя,
// сессии/медиа. Пустой sessionID допустим для legacy-сессий.
func (s *StreamSigner) Sign(userID uint, sessionID string, mediaID uint, durationSeconds int) (int64, string) {
	exp := s.nowFn().Add(s.TTLFor(durationSeconds)).Unix()
	return exp, s.signature(userID, sessionID, mediaID, exp)
}

func (s *StreamSigner) signature(userID uint, sessionID string, mediaID uint, exp int64) string {
	mac := hmac.New(sha256.New, s.key)
	_, _ = fmt.Fprintf(mac, "v1|%d|%s|%d|%d", userID, sessionID, mediaID, exp)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Verify проверяет подпись и срок действия. Сравнение константное по времени.
func (s *StreamSigner) Verify(userID uint, sessionID string, mediaID uint, exp int64, sig string) bool {
	if exp <= s.nowFn().Unix() {
		return false
	}
	expected := s.signature(userID, sessionID, mediaID, exp)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(sig)) == 1
}
