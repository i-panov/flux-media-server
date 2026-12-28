package middleware

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"flux/internal/repository"
	"flux/internal/response"
	"flux/internal/services"
)

// Ключи Locals, в которых AuthMiddleware сохраняет данные аутентифицированного
// пользователя. Типизированные ключи исключают опечатки в магических строках.
const (
	LocalsUserID    = "user_id"
	LocalsUserEmail = "user_email"
	LocalsSessionID = "session_id"
	LocalsIsAdmin   = "is_admin"
)

// Имена сессионных кук для веб-клиента. Мобильные клиенты ходят
// по Bearer-токенам из JSON, веб — по httpOnly-кукам; middleware
// принимает оба варианта, заголовок в приоритете.
const (
	CookieAccessToken  = "flux_access"
	CookieRefreshToken = "flux_refresh"
)

// GetUserID возвращает ID аутентифицированного пользователя из Locals.
func GetUserID(c *fiber.Ctx) (uint, bool) {
	userID, ok := c.Locals(LocalsUserID).(uint)
	return userID, ok
}

// GetUserEmail возвращает email аутентифицированного пользователя из Locals.
func GetUserEmail(c *fiber.Ctx) (string, bool) {
	email, ok := c.Locals(LocalsUserEmail).(string)
	return email, ok
}

// GetSessionID возвращает sid сессии из access-токена (device_id); пусто у
// токенов, выпущенных до привязки к сессии.
func GetSessionID(c *fiber.Ctx) (string, bool) {
	sessionID, ok := c.Locals(LocalsSessionID).(string)
	return sessionID, ok && sessionID != ""
}

// GetIsAdmin возвращает флаг администратора, сохранённый AuthMiddleware.
func GetIsAdmin(c *fiber.Ctx) (bool, bool) {
	admin, ok := c.Locals(LocalsIsAdmin).(bool)
	return admin, ok
}

// SessionChecker сообщает, жива ли сессия устройства пользователя.
type SessionChecker interface {
	HasActiveDeviceSession(ctx context.Context, userID uint, deviceID string) (bool, error)
}

const sessionCheckTTL = 10 * time.Second

type sessionCacheEntry struct {
	alive     bool
	expiresAt time.Time
}

// TokenFromHeaders извлекает access-токен из заголовка Authorization
// (схема Bearer) или из куки flux_access; заголовок в приоритете.
// Единая точка разбора для AuthMiddleware и HeaderReceived в app — там
// ещё нет fiber.Ctx, только сырые заголовки fasthttp.
func TokenFromHeaders(authorization, cookieHeader string) (string, error) {
	if authorization != "" {
		parts := strings.SplitN(authorization, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			return "", errAuthorizationFormat
		}
		return parts[1], nil
	}
	// Заголовка нет — веб-клиент присылает access-токен в httpOnly-куке.
	for _, part := range strings.Split(cookieHeader, ";") {
		key, value, found := strings.Cut(strings.TrimSpace(part), "=")
		if found && key == CookieAccessToken && value != "" {
			return value, nil
		}
	}
	return "", errTokenMissing
}

var (
	errAuthorizationFormat = errors.New("invalid authorization header format")
	errTokenMissing        = errors.New("missing authorization header")
)

// AuthMiddleware проверяет access-токен, владельца и (при наличии sid)
// живость сессии устройства с коротким TTL-кэшем: logout и отзыв устройства
// начинают действовать почти сразу, а не через час.
func AuthMiddleware(jwtService services.JWTService, users repository.UserRepository, sessions ...SessionChecker) fiber.Handler {
	var checker SessionChecker
	if len(sessions) > 0 {
		checker = sessions[0]
	}
	var cacheMu sync.Mutex
	cache := make(map[string]sessionCacheEntry)
	return func(c *fiber.Ctx) error {
		token, err := TokenFromHeaders(c.Get("Authorization"), string(c.Request().Header.Peek(fiber.HeaderCookie)))
		if err != nil {
			return response.Error(c, fiber.StatusUnauthorized, err.Error())
		}

		claims, err := jwtService.ValidateToken(token)
		if err != nil {
			return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired token")
		}

		user, err := users.FindByID(c.UserContext(), claims.UserID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return response.Error(c, fiber.StatusUnauthorized, "Session is no longer valid")
			}
			log.Printf("Auth: find user %d: %v", claims.UserID, err)
			return response.Error(c, fiber.StatusInternalServerError, "Internal server error")
		}

		if claims.SessionID != "" && checker != nil {
			key := fmt.Sprintf("%d|%s", user.ID, claims.SessionID)
			now := time.Now()
			cacheMu.Lock()
			entry, found := cache[key]
			cacheMu.Unlock()
			alive := entry.alive
			if !found || now.After(entry.expiresAt) {
				var err error
				alive, err = checker.HasActiveDeviceSession(c.UserContext(), user.ID, claims.SessionID)
				if err != nil {
					log.Printf("Auth: check session %d/%q: %q", user.ID, claims.SessionID, err)
					return response.Error(c, fiber.StatusInternalServerError, "Internal server error")
				}
				cacheMu.Lock()
				cache[key] = sessionCacheEntry{alive: alive, expiresAt: now.Add(sessionCheckTTL)}
				cacheMu.Unlock()
			}
			if !alive {
				return response.Error(c, fiber.StatusUnauthorized, "Session is no longer valid")
			}
		}

		c.Locals(LocalsUserID, user.ID)
		c.Locals(LocalsUserEmail, user.Email)
		c.Locals(LocalsIsAdmin, user.IsAdmin)
		if claims.SessionID != "" {
			c.Locals(LocalsSessionID, claims.SessionID)
		}

		return c.Next()
	}
}
