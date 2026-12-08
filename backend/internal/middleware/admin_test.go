package middleware_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"flux/internal/middleware"
	"flux/internal/models"
	"flux/internal/repository"
)

// stubUserRepo — мок UserRepository: встраиваем интерфейс и
// переопределяем только FindByID (приём из handlers/*_test.go,
// например stubLastAdminRepo в admin_users_test.go).
type stubUserRepo struct {
	repository.UserRepository
	user *models.User
	err  error
}

func (s *stubUserRepo) FindByID(_ context.Context, _ uint) (*models.User, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.user, nil
}

// newRequireAdminApp строит Fiber-приложение с RequireAdmin.
// userID == nil имитирует отсутствие сессии (AuthMiddleware
// не положил ID в Locals).
func newRequireAdminApp(repo repository.UserRepository, userID *uint) *fiber.App {
	app := fiber.New()
	app.Get("/secret",
		func(c *fiber.Ctx) error {
			if userID != nil {
				c.Locals(middleware.LocalsUserID, *userID)
			}
			return c.Next()
		},
		middleware.RequireAdmin(repo),
		func(c *fiber.Ctx) error {
			return c.SendString("OK")
		},
	)
	return app
}

func uintPtr(v uint) *uint {
	return &v
}

func TestRequireAdminNoSession(t *testing.T) {
	repo := &stubUserRepo{user: &models.User{IsAdmin: true}}
	app := newRequireAdminApp(repo, nil)

	resp, err := app.Test(httptest.NewRequest("GET", "/secret", nil))
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
}

func TestRequireAdminNonAdminForbidden(t *testing.T) {
	repo := &stubUserRepo{user: &models.User{IsAdmin: false}}
	app := newRequireAdminApp(repo, uintPtr(7))

	resp, err := app.Test(httptest.NewRequest("GET", "/secret", nil))
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, fiber.StatusForbidden, resp.StatusCode)
}

func TestRequireAdminAllowsAdmin(t *testing.T) {
	repo := &stubUserRepo{user: &models.User{IsAdmin: true}}
	app := newRequireAdminApp(repo, uintPtr(7))

	resp, err := app.Test(httptest.NewRequest("GET", "/secret", nil))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestRequireAdminDBError(t *testing.T) {
	repo := &stubUserRepo{err: errors.New("db down")}
	app := newRequireAdminApp(repo, uintPtr(7))

	resp, err := app.Test(httptest.NewRequest("GET", "/secret", nil))
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
}

func TestRequireAdminDeletedUser(t *testing.T) {
	// Пользователь удалён после выдачи токена: не 500 и не 403,
	// а 401 — сессия больше недействительна.
	repo := &stubUserRepo{err: gorm.ErrRecordNotFound}
	app := newRequireAdminApp(repo, uintPtr(7))

	resp, err := app.Test(httptest.NewRequest("GET", "/secret", nil))
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
}
