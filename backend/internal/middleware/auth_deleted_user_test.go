package middleware_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flux/internal/middleware"
)

// Access-токен невозможно отозвать до истечения срока. Без проверки
// владельца сессия удалённого администратором пользователя продолжала
// работать на всех не-админских маршрутах ещё до часа (дефолтный TTL):
// RequireAdmin смотрит в базу, остальные маршруты — только на подпись.
func TestAuthMiddlewareRejectsTokenOfDeletedUser(t *testing.T) {
	_, userRepo, jwtService := setupTestDBAndServices(t)
	ctx := context.Background()

	// Первый пользователь становится админом — удаляемый им не будет.
	createTestUser(t, userRepo, "admin@example.com", true)
	user := createTestUser(t, userRepo, "gone@example.com", false)
	token, err := jwtService.GenerateToken(user.ID, user.Email)
	require.NoError(t, err)

	app := fiber.New()
	app.Use(middleware.AuthMiddleware(jwtService, userRepo))
	app.Get("/api/media", func(c *fiber.Ctx) error { return c.SendString("OK") })

	req := httptest.NewRequest("GET", "/api/media", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode, "пока пользователь существует, токен работает")

	require.NoError(t, userRepo.Delete(ctx, user.ID))

	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode,
		"токен удалённого пользователя больше не принимается")
}
