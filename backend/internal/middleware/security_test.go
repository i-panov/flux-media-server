package middleware_test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flux/internal/middleware"
)

// mustParseCIDR парсит CIDR для тестов доверенных пиров.
func mustParseCIDR(t *testing.T, cidr string) *net.IPNet {
	t.Helper()
	_, network, err := net.ParseCIDR(cidr)
	require.NoError(t, err)
	return network
}

// newSecurityTestApp строит минимальное Fiber-приложение с
// SecurityHeaders — тот же конструкт, что в auth_test.go.
func newSecurityTestApp(trusted []*net.IPNet) *fiber.App {
	app := fiber.New()
	app.Use(middleware.SecurityHeaders(trusted))
	app.Get("/ping", func(c *fiber.Ctx) error {
		return c.SendString("pong")
	})
	return app
}

func doSecurityPing(t *testing.T, app *fiber.App, mutate func(*http.Request)) *http.Response {
	t.Helper()
	req := httptest.NewRequest("GET", "/ping", nil)
	if mutate != nil {
		mutate(req)
	}
	resp, err := app.Test(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestSecurityHeadersBase(t *testing.T) {
	resp := doSecurityPing(t, newSecurityTestApp(nil), nil)

	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", resp.Header.Get("X-Frame-Options"))
	assert.Equal(t, "no-referrer", resp.Header.Get("Referrer-Policy"))
	assert.Equal(t, "camera=(), microphone=(), geolocation=()", resp.Header.Get("Permissions-Policy"))

	csp := resp.Header.Get("Content-Security-Policy")
	require.NotEmpty(t, csp)
	assert.Contains(t, csp, "frame-ancestors 'none'")
	assert.Contains(t, csp, "script-src 'self'")
	assert.NotContains(t, csp, "script-src 'self' 'unsafe-inline'")

	assert.Empty(t, resp.Header.Get("Strict-Transport-Security"), "на обычном HTTP HSTS быть не должно")
}

// TestSecurityHeadersNoHSTSOnPlainHTTP: даже за доверенным пиром
// обычный HTTP-запрос без X-Forwarded-Proto HSTS не получает —
// одного доверия пиру недостаточно.
func TestSecurityHeadersNoHSTSOnPlainHTTP(t *testing.T) {
	trusted := []*net.IPNet{mustParseCIDR(t, "0.0.0.0/0")}
	resp := doSecurityPing(t, newSecurityTestApp(trusted), nil)

	assert.Empty(t, resp.Header.Get("Strict-Transport-Security"))
}

// TestSecurityHeadersHSTSBehindTrustedProxy: HSTS выдаётся, когда
// X-Forwarded-Proto=https пришёл за доверенным пиром.
// В app.Test c.IP() — 0.0.0.0, поэтому доверенной сетью берём
// 0.0.0.0/0, а недоверенной — непересекающуюся 10.0.0.0/8.
func TestSecurityHeadersHSTSBehindTrustedProxy(t *testing.T) {
	trusted := []*net.IPNet{mustParseCIDR(t, "0.0.0.0/0")}
	resp := doSecurityPing(t, newSecurityTestApp(trusted), func(req *http.Request) {
		req.Header.Set("X-Forwarded-Proto", "https")
	})

	assert.Equal(t, "max-age=31536000; includeSubDomains", resp.Header.Get("Strict-Transport-Security"))
}

// TestSecurityHeadersNoHSTSOnSpoofedProto: X-Forwarded-Proto=https
// за НЕдоверенным пиром HSTS не даёт — иначе заголовок можно
// навязать прямым HTTP-запросом в обход TLS.
func TestSecurityHeadersNoHSTSOnSpoofedProto(t *testing.T) {
	withProto := func(req *http.Request) {
		req.Header.Set("X-Forwarded-Proto", "https")
	}

	// Доверенных пиров нет вообще.
	resp := doSecurityPing(t, newSecurityTestApp(nil), withProto)
	assert.Empty(t, resp.Header.Get("Strict-Transport-Security"),
		"без доверенных пиров X-Forwarded-Proto доверять нельзя")

	// Доверенная сеть пира не покрывает.
	resp = doSecurityPing(t, newSecurityTestApp([]*net.IPNet{mustParseCIDR(t, "10.0.0.0/8")}), withProto)
	assert.Empty(t, resp.Header.Get("Strict-Transport-Security"),
		"X-Forwarded-Proto вне доверенной сети доверять нельзя")
}

// TestSecurityHeadersNoHSTSOnPlainProtoValue: доверенный пир,
// но явное X-Forwarded-Proto=http — HSTS нет.
func TestSecurityHeadersNoHSTSOnPlainProtoValue(t *testing.T) {
	trusted := []*net.IPNet{mustParseCIDR(t, "0.0.0.0/0")}
	resp := doSecurityPing(t, newSecurityTestApp(trusted), func(req *http.Request) {
		req.Header.Set("X-Forwarded-Proto", "http")
	})

	assert.Empty(t, resp.Header.Get("Strict-Transport-Security"))
}

// Прямое TLS-соединение (первая ветка условия в SecurityHeaders,
// c.Context().IsTLS()) в app.Test не симулируется — fasthttp-тестовое
// соединение всегда plaintext. Ветка тривиальна (один предикат) и
// покрыта тем же ассёртом значения заголовка, что и прокси-путь выше.
