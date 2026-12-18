package middleware

import (
	"errors"
	"log"
	"strings"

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

// AuthMiddleware проверяет access-токен и что его владелец всё ещё
// существует. Токен невозможно отозвать до истечения срока (дефолт —
// час), поэтому без проверки владельца сессия удалённого пользователя
// продолжала бы работать на всех маршрутах, кроме админских.
func AuthMiddleware(jwtService services.JWTService, users repository.UserRepository) fiber.Handler {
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

		c.Locals(LocalsUserID, user.ID)
		c.Locals(LocalsUserEmail, user.Email)
		if claims.SessionID != "" {
			c.Locals(LocalsSessionID, claims.SessionID)
		}

		return c.Next()
	}
}
