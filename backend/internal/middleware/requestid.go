package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// HeaderRequestID — заголовок, в котором клиент может передать свой
// идентификатор запроса; иначе сервер генерирует его сам.
const HeaderRequestID = "X-Request-ID"

// randomRead подменяется в тестах, чтобы проверить fallback при отказе CSPRNG.
var randomRead = rand.Read

// RequestID прокидывает идентификатор запроса в ответ и Locals("request_id"),
// чтобы access-лог и хендлеры могли связать строки одного запроса.
func RequestID() fiber.Handler {
	return func(c *fiber.Ctx) error {
		id := c.Get(HeaderRequestID)
		// Слишком длинный или содержащий управляющие/ANSI-символы внешний
		// ID не принимаем: он попадёт в лог и ответ.
		if id == "" || len(id) > 128 || !validRequestID(id) {
			var raw [16]byte
			if _, err := randomRead(raw[:]); err != nil {
				id = "unknown"
			} else {
				id = hex.EncodeToString(raw[:])
			}
		}
		c.Set(HeaderRequestID, id)
		c.Locals("request_id", id)
		return c.Next()
	}
}

func validRequestID(id string) bool {
	for i := 0; i < len(id); i++ {
		ch := id[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.' {
			continue
		}
		return false
	}
	return strings.TrimSpace(id) != ""
}
