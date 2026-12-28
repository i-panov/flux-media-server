package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flux/internal/config"
	"flux/internal/middleware"
	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/response"
	"flux/internal/services/auth"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"},
		Server:   config.ServerConfig{Port: 0, Debug: true, MaxUploadSize: 100 << 20},
		Database: config.DatabaseConfig{Path: ":memory:"},
		Auth: config.AuthConfig{
			JWTSecret:         "test-secret-that-is-at-least-32-characters-long",
			JWTExpiry:         24,
			CodeLength:        6,
			CodeExpiry:        300,
			MaxOTPEntries:     1000,
			AllowUnknownEmail: true,
		},
		Media: config.MediaConfig{VideoPath: t.TempDir() + "/video", AudioPath: t.TempDir() + "/audio"},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)
	t.Cleanup(func() { application.Shutdown(context.Background()) })
	return application
}

func TestStorageAutoCleanupSettingOverridesConfig(t *testing.T) {
	base := t.TempDir()
	dbPath := filepath.Join(base, "test.db")

	// Готовим персистентную настройку до старта приложения.
	db, err := repository.InitDB(dbPath)
	require.NoError(t, err)
	require.NoError(t, repository.RunMigrations(db))
	require.NoError(t, repository.AutoMigrate(db))
	settings := repository.NewSettingRepository(db)
	require.NoError(t, settings.SetBool(context.Background(), repository.SettingAutoCleanupOriginals, true))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	cfg := &config.Config{
		Server:   config.ServerConfig{Port: 0, Debug: true, MaxUploadSize: 100 << 20},
		Database: config.DatabaseConfig{Path: dbPath},
		Auth: config.AuthConfig{
			JWTSecret:         "test-secret-that-is-at-least-32-characters-long",
			JWTExpiry:         24,
			CodeLength:        6,
			CodeExpiry:        300,
			MaxOTPEntries:     1000,
			AllowUnknownEmail: true,
		},
		Media: config.MediaConfig{
			VideoPath: filepath.Join(base, "video"),
			AudioPath: filepath.Join(base, "audio"),
		},
		Storage: config.StorageConfig{
			OriginalsDir:         filepath.Join(base, "originals"),
			TempDir:              filepath.Join(base, "tmp"),
			AutoCleanupOriginals: false,
		},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)
	t.Cleanup(func() { application.Shutdown(context.Background()) })

	assert.True(t, application.TranscodeQueue.AutoCleanup(),
		"сохранённая настройка должна перекрывать auto_cleanup_originals из конфига")
}

func jsonBody(t *testing.T, v interface{}) io.Reader {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return bytes.NewReader(b)
}

func parseResp(t *testing.T, resp *http.Response, v interface{}) {
	t.Helper()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	if v != nil {
		require.NoError(t, json.Unmarshal(body, v), "body: %s", string(body))
	}
}

// parseDataResp — то же, что parseResp, но разворачивает единый конверт
// {"data": ...} успешных ответов (см. response.OK).
func parseDataResp(t *testing.T, resp *http.Response, v interface{}) {
	t.Helper()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	if v != nil {
		var env struct {
			Data json.RawMessage `json:"data"`
		}
		require.NoError(t, json.Unmarshal(body, &env), "body: %s", string(body))
		require.NotEmpty(t, env.Data, "expected data envelope, body: %s", string(body))
		require.NoError(t, json.Unmarshal(env.Data, v), "data: %s", string(env.Data))
	}
}

func testReq(method, uri string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, uri, body)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func getAuthToken(t *testing.T, application *App, email string) string {
	t.Helper()
	code, err := application.OTPStore.Generate(email)
	require.NoError(t, err)

	b, _ := json.Marshal(map[string]string{"email": email, "code": code})
	req := testReq("POST", "/api/auth/verify-code", bytes.NewReader(b))

	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	require.Equal(t, fiber.StatusOK, resp.StatusCode)

	var body map[string]interface{}
	parseDataResp(t, resp, &body)
	return body["token"].(string)
}

func authReq(method, uri, token string) *http.Request {
	req := testReq(method, uri, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

// --- Health check ---

func TestHealthEndpoint(t *testing.T) {
	application := newTestApp(t)

	resp, err := application.Fiber.Test(httptest.NewRequest("GET", "/api/health", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var body map[string]interface{}
	parseDataResp(t, resp, &body)
	assert.Equal(t, "ok", body["status"])
	assert.NotEmpty(t, body["version"])
	assert.Greater(t, body["max_upload_size"], float64(0))
}

func TestLegacyHealthEndpointGone(t *testing.T) {
	application := newTestApp(t)

	resp, err := application.Fiber.Test(httptest.NewRequest("GET", "/health", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
}

// --- Security headers ---

func TestSecurityHeaders(t *testing.T) {
	application := newTestApp(t)

	resp, err := application.Fiber.Test(httptest.NewRequest("GET", "/api/health", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", resp.Header.Get("X-Frame-Options"))
	assert.Equal(t, "no-referrer", resp.Header.Get("Referrer-Policy"))
	assert.Equal(t, "camera=(), microphone=(), geolocation=()", resp.Header.Get("Permissions-Policy"))
	assert.Empty(t, resp.Header.Get("Strict-Transport-Security"), "HSTS только на HTTPS")
}

func TestCSPHasNoUnsafeInlineScripts(t *testing.T) {
	application := newTestApp(t)

	resp, err := application.Fiber.Test(httptest.NewRequest("GET", "/api/health", nil))
	require.NoError(t, err)
	csp := resp.Header.Get("Content-Security-Policy")
	assert.NotContains(t, csp, "script-src 'self' 'unsafe-inline'")
	assert.Contains(t, csp, "script-src 'self'")
}

func TestRequestIDHeader(t *testing.T) {
	application := newTestApp(t)

	req := httptest.NewRequest("GET", "/api/health", nil)
	req.Header.Set("X-Request-ID", "test-request-id")
	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Equal(t, "test-request-id", resp.Header.Get("X-Request-ID"))
}

func TestRequestIDGenerated(t *testing.T) {
	application := newTestApp(t)

	resp, err := application.Fiber.Test(httptest.NewRequest("GET", "/api/health", nil))
	require.NoError(t, err)
	assert.NotEmpty(t, resp.Header.Get("X-Request-ID"))
}

func TestRequestIDTooLongIsReplaced(t *testing.T) {
	application := newTestApp(t)

	tooLong := strings.Repeat("a", 129)
	req := httptest.NewRequest("GET", "/api/health", nil)
	req.Header.Set("X-Request-ID", tooLong)
	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)

	got := resp.Header.Get("X-Request-ID")
	assert.NotEqual(t, tooLong, got)
	assert.Len(t, got, 32)
	assert.Regexp(t, "^[0-9a-f]{32}$", got)
}

// --- CORS ---

func TestCORSWithoutConfigNoHeader(t *testing.T) {
	application := newTestApp(t) // CORSOrigins пуст → middleware не регистрируется

	req := httptest.NewRequest("GET", "/api/health", nil)
	req.Header.Set("Origin", "https://example.com")
	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Empty(t, resp.Header.Get("Access-Control-Allow-Origin"),
		"без конфига CORS-заголовка быть не должно (same-origin only)")
	resp.Body.Close()
}

func TestCORSPreflightWithoutConfigNoHeader(t *testing.T) {
	application := newTestApp(t) // CORSOrigins пуст → middleware не регистрируется

	req := httptest.NewRequest("OPTIONS", "/api/health", nil)
	req.Header.Set("Origin", "https://example.com")
	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	// Конкретные 4xx зависят от порядка middleware/матчинга метода,
	// инвариант — отсутствие CORS-заголовков и НЕ-2xx (не preflight-успех).
	assert.Contains(t, []int{401, 404, 405}, resp.StatusCode)
	assert.Empty(t, resp.Header.Get("Access-Control-Allow-Origin"),
		"preflight без конфига не обслуживается CORS-middleware")
	resp.Body.Close()
}

func TestCORSWithConfigSetsHeader(t *testing.T) {
	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"},
		Server:   config.ServerConfig{Port: 0, Debug: true, MaxUploadSize: 100 << 20, CORSOrigins: "https://example.com"},
		Database: config.DatabaseConfig{Path: ":memory:"},
		Auth: config.AuthConfig{
			JWTSecret:         "test-secret-that-is-at-least-32-characters-long",
			JWTExpiry:         24,
			CodeLength:        6,
			CodeExpiry:        300,
			MaxOTPEntries:     1000,
			AllowUnknownEmail: true,
		},
		Media: config.MediaConfig{VideoPath: t.TempDir() + "/video", AudioPath: t.TempDir() + "/audio"},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)
	t.Cleanup(func() { application.Shutdown(context.Background()) })

	req := httptest.NewRequest("GET", "/api/health", nil)
	req.Header.Set("Origin", "https://example.com")
	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com", resp.Header.Get("Access-Control-Allow-Origin"))
	resp.Body.Close()
}

// Браузер сверяет метод preflight с Access-Control-Allow-Methods: метод,
// которого нет в списке, отклоняется на стороне клиента ещё до запроса.
// Инвариант: каждый метод, который регистрирует роутер, обязан проходить
// preflight — иначе кросс-доменный веб-клиент теряет этот маршрут (PATCH
// переименования устройства в списке отсутствовал).
func TestCORSPreflightAllowsEveryRegisteredMethod(t *testing.T) {
	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"},
		Server:   config.ServerConfig{Port: 0, Debug: true, MaxUploadSize: 100 << 20, CORSOrigins: "https://example.com"},
		Database: config.DatabaseConfig{Path: ":memory:"},
		Auth: config.AuthConfig{
			JWTSecret: "test-secret-that-is-at-least-32-characters-long", JWTExpiry: 24,
			CodeLength: 6, CodeExpiry: 300, MaxOTPEntries: 1000, AllowUnknownEmail: true,
		},
		Media: config.MediaConfig{VideoPath: t.TempDir() + "/video", AudioPath: t.TempDir() + "/audio"},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)
	t.Cleanup(func() { application.Shutdown(context.Background()) })

	registered := map[string]bool{}
	for _, route := range application.Fiber.GetRoutes() {
		// HEAD/TRACE/CONNECT Fiber региструет служебно для каждого маршрута;
		// браузеры не шлют их через fetch (HEAD не требует preflight).
		if strings.HasPrefix(route.Path, "/api") && route.Method != fiber.MethodHead &&
			route.Method != fiber.MethodTrace && route.Method != "CONNECT" {
			registered[route.Method] = true
		}
	}
	require.Contains(t, registered, fiber.MethodPatch, "PATCH-маршруты есть — иначе тест ничего не проверяет")

	for method := range registered {
		req := httptest.NewRequest(fiber.MethodOptions, "/api/auth/me", nil)
		req.Header.Set("Origin", "https://example.com")
		req.Header.Set(fiber.HeaderAccessControlRequestMethod, method)
		resp, err := application.Fiber.Test(req)
		require.NoError(t, err)
		require.Equal(t, fiber.StatusNoContent, resp.StatusCode, "preflight для %s", method)
		allow := "," + strings.ReplaceAll(resp.Header.Get(fiber.HeaderAccessControlAllowMethods), " ", "") + ","
		assert.Contains(t, allow, ","+method+",",
			"метод %s отсутствует в Access-Control-Allow-Methods: %q", method, allow)
		resp.Body.Close()
	}
}

// --- Auth flow ---

func TestAuthRequestCode(t *testing.T) {
	application := newTestApp(t)

	b, _ := json.Marshal(map[string]string{"email": "test@example.com"})
	req := testReq("POST", "/api/auth/request-code", bytes.NewReader(b))

	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var body map[string]interface{}
	parseDataResp(t, resp, &body)
	assert.Equal(t, "Code sent successfully", body["message"])
}

func TestAuthRequestCodeUnknownEmail(t *testing.T) {
	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"},
		Database: config.DatabaseConfig{Path: ":memory:"},
		Auth: config.AuthConfig{
			JWTSecret:         "test-secret-that-is-at-least-32-characters-long",
			CodeLength:        6,
			CodeExpiry:        300,
			MaxOTPEntries:     1000,
			AllowedEmails:     []string{"admin@example.com"},
			AllowUnknownEmail: false,
		},
		Media: config.MediaConfig{VideoPath: t.TempDir() + "/video", AudioPath: t.TempDir() + "/audio"},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)
	t.Cleanup(func() { application.Shutdown(context.Background()) })

	b, _ := json.Marshal(map[string]string{"email": "unknown@example.com"})
	req := testReq("POST", "/api/auth/request-code", bytes.NewReader(b))

	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	// Не раскрываем существование email в allowlist — ответ как при успехе.
	var body map[string]interface{}
	parseDataResp(t, resp, &body)
	assert.Equal(t, "Code sent successfully", body["message"])
}

func TestAuthVerifyCode(t *testing.T) {
	application := newTestApp(t)

	code, err := application.OTPStore.Generate("test@example.com")
	require.NoError(t, err)

	b, _ := json.Marshal(map[string]string{"email": "test@example.com", "code": code})
	req := testReq("POST", "/api/auth/verify-code", bytes.NewReader(b))

	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var body map[string]interface{}
	parseDataResp(t, resp, &body)
	assert.NotEmpty(t, body["token"])

	user, ok := body["user"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "test@example.com", user["email"])
}

func TestAuthVerifyCodeInvalid(t *testing.T) {
	application := newTestApp(t)

	b, _ := json.Marshal(map[string]string{"email": "test@example.com", "code": "000000"})
	req := testReq("POST", "/api/auth/verify-code", bytes.NewReader(b))

	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)

	var body response.ErrorResponse
	parseResp(t, resp, &body)
	assert.Equal(t, "Invalid or expired code", body.Error)
}

// --- Protected routes ---

func TestProtectedRouteNoToken(t *testing.T) {
	application := newTestApp(t)

	req := httptest.NewRequest("GET", "/api/auth/me", nil)
	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
}

func TestProtectedRouteInvalidToken(t *testing.T) {
	application := newTestApp(t)

	req := httptest.NewRequest("GET", "/api/auth/me", nil)
	req.Header.Set("Authorization", "Bearer invalid-token")
	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
}

func TestAuthMe(t *testing.T) {
	application := newTestApp(t)
	token := getAuthToken(t, application, "me@example.com")

	resp, err := application.Fiber.Test(authReq("GET", "/api/auth/me", token))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var body map[string]interface{}
	parseDataResp(t, resp, &body)
	assert.Equal(t, "me@example.com", body["email"])
}

// --- Media ---

func TestMediaListEmpty(t *testing.T) {
	application := newTestApp(t)
	token := getAuthToken(t, application, "user@example.com")

	resp, err := application.Fiber.Test(authReq("GET", "/api/media", token))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var body map[string]interface{}
	parseDataResp(t, resp, &body)
	assert.Equal(t, float64(0), body["total"])
}

// assertBodyRejected принимает оба поведения потокового fasthttp:
// ошибку чтения на этапе body-stream или HTTP 413 до/во время чтения.
func assertBodyRejected(t *testing.T, resp *http.Response, err error) {
	t.Helper()
	if err != nil {
		assert.Contains(t, err.Error(), "body size exceeds")
		return
	}
	if resp != nil {
		defer resp.Body.Close()
		// Потоковое тело может не читаться до auth/парсинга: тогда ответ
		// 400/401 без буферизации тела — тело всё равно не принято.
		assert.Contains(t, []int{
			fiber.StatusBadRequest,
			fiber.StatusUnauthorized,
			fiber.StatusRequestEntityTooLarge,
		}, resp.StatusCode)
		return
	}
	t.Fatal("expected body rejection")
}

// --- Body-size middleware ---

func TestBodySizeLimitRejectsLargeBodies(t *testing.T) {
	application := newTestApp(t)

	// 5 MB > maxAPIBodySize (512 KB) и maxAuthBodySize (64 KB) — fasthttp
	// отклоняет тело на этапе чтения (per-route лимит из HeaderReceived)
	// и пишет 413 клиенту; Fiber.Test в этом случае возвращает ошибку
	// вместо ответа.
	body := bytes.NewReader(make([]byte, 5<<20))
	req := testReq("POST", "/api/auth/request-code", body)
	resp, err := application.Fiber.Test(req)
	assertBodyRejected(t, resp, err)
}

func TestBodySizeLimitAuthRoutesNarrower(t *testing.T) {
	application := newTestApp(t)

	// 128 КБ проходит общий API-лимит, но не узкий auth-лимит (64 КБ):
	// публичный эндпоинт не должен буферизовать мегабайты до rate limiter'а.
	body := bytes.NewReader(make([]byte, 128<<10))
	req := testReq("POST", "/api/auth/request-code", body)
	resp, err := application.Fiber.Test(req)
	assertBodyRejected(t, resp, err)
}

func TestBodySizeLimitAppliesToGenericAPI(t *testing.T) {
	application := newTestApp(t)

	// 600 КБ > maxAPIBodySize (512 КБ), но < maxUploadSize: обычный
	// API-роут режется на чтении до хендлера.
	body := bytes.NewReader(make([]byte, 600<<10))
	req := testReq("POST", "/api/media/check-hash", body)
	resp, err := application.Fiber.Test(req)
	assertBodyRejected(t, resp, err)
}

func TestBodySizeLimitAllowsNormalBodies(t *testing.T) {
	application := newTestApp(t)

	b, _ := json.Marshal(map[string]string{"email": "small@example.com"})
	req := testReq("POST", "/api/auth/request-code", bytes.NewReader(b))
	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestBodySizeLimitUploadRouteExempt(t *testing.T) {
	application := newTestApp(t)

	// Без access-токена upload-роут получает обычный лимит API уже
	// на чтении тела: 413, а не часы буферизации до 401.
	body := bytes.NewReader(make([]byte, 5<<20))
	req := testReq("POST", "/api/media/upload", body)
	resp, err := application.Fiber.Test(req)
	assertBodyRejected(t, resp, err)
}

func TestBodySizeLimitCoverRouteExempt(t *testing.T) {
	application := newTestApp(t)

	// Cover без access-токена тоже ограничен на чтении.
	body := bytes.NewReader(make([]byte, 5<<20))
	req := testReq("PUT", "/api/media/1/cover", body)
	resp, err := application.Fiber.Test(req)
	assertBodyRejected(t, resp, err)
}

// Per-route лимиты через HeaderReceived: upload-роут принимает тела
// больше глобального fallback (25 МБ), не-upload роуты ограничены
// maxAPIBodySize (512 КБ, auth — 64 КБ) на уровне fasthttp (до обработчиков).
func TestHeaderReceivedPerRouteBodyLimits(t *testing.T) {
	application := newTestApp(t) // MaxUploadSize: 100 MB

	// 26 MB > globalBodyLimit (25 MB): upload-роут должен пропустить
	// (лимит MaxUploadSize), не-upload — быть отклонён на чтении.
	body := bytes.NewReader(make([]byte, 26<<20))

	req := testReq("POST", "/api/media/upload", body)
	resp, err := application.Fiber.Test(req)
	if err != nil {
		assert.Contains(t, err.Error(), "body size exceeds")
	} else {
		defer resp.Body.Close()
		// Потоковое тело не читается до AuthMiddleware: 401 без буферизации
		// 26 МБ тоже корректен; если читается — только 413.
		assert.Contains(t, []int{fiber.StatusUnauthorized, fiber.StatusRequestEntityTooLarge}, resp.StatusCode)
	}

	body = bytes.NewReader(make([]byte, 26<<20))
	req = testReq("POST", "/api/auth/request-code", body)
	resp, err = application.Fiber.Test(req)
	assertBodyRejected(t, resp, err)
}

func TestIsUploadPath(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		want         bool
	}{
		{fiber.MethodPost, "/api/media/upload", true},
		{fiber.MethodPost, "/api/media/upload/", true},
		{fiber.MethodPost, "/API/MEDIA/UPLOAD", true},
		{fiber.MethodPut, "/api/media/1/cover", true},
		{fiber.MethodPut, "/api/media/cover", true},
		{fiber.MethodGet, "/api/media/upload", false},
		{fiber.MethodPost, "/api/media/1/cover", false},
		{fiber.MethodPut, "/api/media/1/thumbnail", false},
		{fiber.MethodPost, "/api/auth/request-code", false},
	} {
		assert.Equal(t, tc.want, isUploadPath(tc.method, tc.path), "%s %s", tc.method, tc.path)
	}
}

// --- Metadata admin protection ---

func TestMetadataRoutesRequireAdmin(t *testing.T) {
	application := newTestApp(t)
	// Первый зарегистрированный пользователь становится админом — создаём
	// его заранее, чтобы regular@example.com точно не был админом.
	getAuthToken(t, application, "admin@example.com")
	token := getAuthToken(t, application, "regular@example.com")

	for _, tc := range []struct {
		method string
		uri    string
	}{
		{"POST", "/api/metadata/1/refresh"},
		{"PUT", "/api/metadata/1"},
		{"PUT", "/api/media/1/lyrics"},
	} {
		resp, err := application.Fiber.Test(authReq(tc.method, tc.uri, token))
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusForbidden, resp.StatusCode, "%s %s", tc.method, tc.uri)
	}
}

// --- OTPStore limits ---

func TestOTPStoreFull(t *testing.T) {
	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"},
		Database: config.DatabaseConfig{Path: ":memory:"},
		Auth: config.AuthConfig{
			JWTSecret:     "test-secret-that-is-at-least-32-characters-long",
			CodeLength:    6,
			CodeExpiry:    300,
			MaxOTPEntries: 2,
		},
		Media: config.MediaConfig{VideoPath: t.TempDir() + "/video", AudioPath: t.TempDir() + "/audio"},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)
	t.Cleanup(func() { application.Shutdown(context.Background()) })

	_, err = application.OTPStore.Generate("a@test.com")
	require.NoError(t, err)
	_, err = application.OTPStore.Generate("b@test.com")
	require.NoError(t, err)

	_, err = application.OTPStore.Generate("c@test.com")
	assert.NoError(t, err, "при переполнении вытесняется самая старая запись")
	assert.False(t, application.OTPStore.Verify("a@test.com", "000000"))
}

// --- Rate limiter ---

func TestAuthRateLimiter(t *testing.T) {
	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"},
		Server:   config.ServerConfig{Port: 0, Debug: true},
		Database: config.DatabaseConfig{Path: ":memory:"},
		Auth: config.AuthConfig{
			JWTSecret:         "test-secret-that-is-at-least-32-characters-long",
			CodeLength:        6,
			CodeExpiry:        300,
			MaxOTPEntries:     1000,
			AllowUnknownEmail: true,
		},
		RateLimiter: config.RateLimiterConfig{Max: 3, Expiration: 60},
		Media:       config.MediaConfig{VideoPath: t.TempDir() + "/video", AudioPath: t.TempDir() + "/audio"},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)
	t.Cleanup(func() { application.Shutdown(context.Background()) })

	// Первые Max запросов проходят...
	for i := 0; i < 3; i++ {
		b, _ := json.Marshal(map[string]string{"email": "ratelimit@example.com"})
		req := testReq("POST", "/api/auth/request-code", bytes.NewReader(b))
		resp, err := application.Fiber.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusOK, resp.StatusCode, "request %d should pass", i+1)
		resp.Body.Close()
	}

	// ...а следующий получает 429.
	b, _ := json.Marshal(map[string]string{"email": "ratelimit@example.com"})
	req := testReq("POST", "/api/auth/request-code", bytes.NewReader(b))
	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusTooManyRequests, resp.StatusCode)
}

func TestUploadRateLimiter(t *testing.T) {
	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"},
		Server:   config.ServerConfig{Port: 0, Debug: true, MaxUploadSize: 100 << 20},
		Database: config.DatabaseConfig{Path: ":memory:"},
		Auth: config.AuthConfig{
			JWTSecret:         "test-secret-that-is-at-least-32-characters-long",
			JWTExpiry:         24,
			CodeLength:        6,
			CodeExpiry:        300,
			MaxOTPEntries:     1000,
			AllowUnknownEmail: true,
		},
		RateLimiter: config.RateLimiterConfig{Max: 2, Expiration: 60, UploadMax: 2, UploadExpiration: 60},
		Media:       config.MediaConfig{VideoPath: t.TempDir() + "/video", AudioPath: t.TempDir() + "/audio"},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)
	t.Cleanup(func() { application.Shutdown(context.Background()) })

	token := getAuthToken(t, application, "uploader@example.com")

	// Первые Max запросов проходят (но без файла — 400, а не 429).
	for i := 0; i < 2; i++ {
		req := authReq("POST", "/api/media/upload", token)
		resp, err := application.Fiber.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode, "request %d should reach handler", i+1)
		resp.Body.Close()
	}

	// ...а следующий получает 429 от upload-лимитера.
	req := authReq("POST", "/api/media/upload", token)
	resp, err := application.Fiber.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusTooManyRequests, resp.StatusCode)
}

func TestUploadConcurrencyCap(t *testing.T) {
	const maxSlots = 2

	// Изолированная проверка middleware: блокирующий хендлер держит слоты,
	// ключ берём из заголовка — один ключ делят, разные не пересекаются.
	entered := make(chan struct{}, 8)
	release := make(chan struct{})
	probe := fiber.New()
	keyFn := func(c *fiber.Ctx) string { return "probe:" + c.Get("X-Probe-Key") }
	probe.Post("/upload",
		uploadConcurrencyCap(maxSlots, keyFn),
		func(c *fiber.Ctx) error {
			entered <- struct{}{}
			<-release
			return c.SendStatus(fiber.StatusOK)
		},
	)

	type outcome struct {
		resp *http.Response
		err  error
	}
	doPost := func(key string) chan outcome {
		out := make(chan outcome, 1)
		go func() {
			req := httptest.NewRequest("POST", "/upload", nil)
			req.Header.Set("X-Probe-Key", key)
			resp, err := probe.Test(req)
			out <- outcome{resp: resp, err: err}
		}()
		return out
	}
	syncPost := func(key string) *http.Response {
		t.Helper()
		req := httptest.NewRequest("POST", "/upload", nil)
		req.Header.Set("X-Probe-Key", key)
		resp, err := probe.Test(req)
		require.NoError(t, err)
		return resp
	}

	// Занимаем все слоты одним ключом...
	first := doPost("a")
	second := doPost("a")
	<-entered
	<-entered

	// ...N+1-й параллельный запрос с того же ключа получает 429.
	resp := syncPost("a")
	assert.Equal(t, fiber.StatusTooManyRequests, resp.StatusCode)
	resp.Body.Close()

	// ...а с другого ключа проходит (слоты per-key).
	third := doPost("b")
	<-entered

	// Хендлеры отпускают слоты: все трое завершаются 200...
	close(release)
	for _, out := range []chan outcome{first, second, third} {
		o := <-out
		require.NoError(t, o.err)
		assert.Equal(t, fiber.StatusOK, o.resp.StatusCode)
		o.resp.Body.Close()
	}

	// ...и слот освободился: новый запрос с тем же ключом снова проходит
	// (release закрыт — хендлер не блокируется).
	resp = syncPost("a")
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	resp.Body.Close()

	// Интеграция (конструкт зеркалит TestUploadRateLimiter): middleware висит
	// на upload-роуте после uploadRateLimiter и не мешает одиночным запросам.
	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"},
		Server:   config.ServerConfig{Port: 0, Debug: true, MaxUploadSize: 100 << 20},
		Database: config.DatabaseConfig{Path: ":memory:"},
		Auth: config.AuthConfig{
			JWTSecret:         "test-secret-that-is-at-least-32-characters-long",
			JWTExpiry:         24,
			CodeLength:        6,
			CodeExpiry:        300,
			MaxOTPEntries:     1000,
			AllowUnknownEmail: true,
		},
		RateLimiter: config.RateLimiterConfig{Max: 100, Expiration: 60, UploadMax: 100, UploadExpiration: 60},
		Media:       config.MediaConfig{VideoPath: t.TempDir() + "/video", AudioPath: t.TempDir() + "/audio"},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)
	t.Cleanup(func() { application.Shutdown(context.Background()) })

	token := getAuthToken(t, application, "concurrency@example.com")

	// Одиночные upload-запросы проходят cap и доходят до хендлера
	// (400 без файла, а не 429).
	for i := 0; i < 3; i++ {
		req := authReq("POST", "/api/media/upload", token)
		resp, err := application.Fiber.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode, "request %d should reach handler", i+1)
		resp.Body.Close()
	}

	// POST /api/admin/downloads под тем же cap: одиночный запрос не 429.
	dlReq := authReq("POST", "/api/admin/downloads", token)
	resp, err = application.Fiber.Test(dlReq)
	require.NoError(t, err)
	assert.NotEqual(t, fiber.StatusTooManyRequests, resp.StatusCode, "downloads route should not be concurrency-capped on a single request")
	resp.Body.Close()
}

func TestReadRateLimiter(t *testing.T) {
	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: t.TempDir() + "/originals", TempDir: t.TempDir() + "/tmp"},
		Server:   config.ServerConfig{Port: 0, Debug: true, MaxUploadSize: 100 << 20},
		Database: config.DatabaseConfig{Path: ":memory:"},
		Auth: config.AuthConfig{
			JWTSecret:         "test-secret-that-is-at-least-32-characters-long",
			JWTExpiry:         24,
			CodeLength:        6,
			CodeExpiry:        300,
			MaxOTPEntries:     1000,
			AllowUnknownEmail: true,
		},
		RateLimiter: config.RateLimiterConfig{Max: 100, Expiration: 60, ReadMax: 2, ReadExpiration: 60},
		Media:       config.MediaConfig{VideoPath: t.TempDir() + "/video", AudioPath: t.TempDir() + "/audio"},
	}
	application, err := New(cfg, "test")
	require.NoError(t, err)
	t.Cleanup(func() { application.Shutdown(context.Background()) })

	token := getAuthToken(t, application, "reader@example.com")

	// Общий бакет: запросы к РАЗНЫМ read-ручкам тратят один лимит.
	resp, err := application.Fiber.Test(authReq("GET", "/api/media", token))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode, "GET /api/media should pass")
	resp.Body.Close()

	resp, err = application.Fiber.Test(authReq("GET", "/api/favorites", token))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode, "GET /api/favorites should pass")
	resp.Body.Close()

	// ...а следующий (любой из них) получает 429 от read-лимитера.
	resp, err = application.Fiber.Test(authReq("GET", "/api/media", token))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusTooManyRequests, resp.StatusCode)
	resp.Body.Close()

	// Мутация и health под read-бакет не попадают.
	resp, err = application.Fiber.Test(httptest.NewRequest("GET", "/api/health", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	resp.Body.Close()
	mutReq := testReq("POST", "/api/collections", jsonBody(t, map[string]string{"name": "rl-test"}))
	mutReq.Header.Set("Authorization", "Bearer "+token)
	resp, err = application.Fiber.Test(mutReq)
	require.NoError(t, err)
	assert.NotEqual(t, fiber.StatusTooManyRequests, resp.StatusCode)
	resp.Body.Close()
}

func TestGetClientIPTrustedProxy(t *testing.T) {
	trusted := parseTrustedProxies("10.0.0.0/8")
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error {
		c.Context().SetRemoteAddr(&net.TCPAddr{IP: net.ParseIP("10.1.2.3")})
		c.Request().Header.Set("X-Forwarded-For", "203.0.113.9, 10.1.2.3")
		return c.SendString(getClientIP(c, trusted))
	})
	resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "203.0.113.9", string(body))
}

func TestGetClientIPUntrustedProxyIgnoresHeader(t *testing.T) {
	trusted := parseTrustedProxies("10.0.0.0/8")
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error {
		c.Context().SetRemoteAddr(&net.TCPAddr{IP: net.ParseIP("192.0.2.5")})
		c.Request().Header.Set("X-Forwarded-For", "203.0.113.9")
		return c.SendString(getClientIP(c, trusted))
	})
	resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "192.0.2.5", string(body))
}

func TestRequestLoggerUsesTrustedProxyClientIP(t *testing.T) {
	var buf bytes.Buffer
	trusted := parseTrustedProxies("10.0.0.0/8")
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Context().SetRemoteAddr(&net.TCPAddr{IP: net.ParseIP("10.1.2.3")})
		c.Request().Header.Set("X-Forwarded-For", "203.0.113.9, 10.1.2.3")
		return c.Next()
	})
	app.Use(middleware.RequestID())
	app.Use(requestLogger(&buf, func(c *fiber.Ctx) string {
		return getClientIP(c, trusted)
	}))
	app.Get("/", func(c *fiber.Ctx) error {
		return c.SendString("ok")
	})

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Request-ID", "test-log-id")
	resp, err := app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	logLine := buf.String()
	assert.Contains(t, logLine, "test-log-id")
	assert.Contains(t, logLine, "203.0.113.9")
	assert.NotContains(t, logLine, "10.1.2.3")
	assert.Contains(t, logLine, "| GET | / | -")
}

// Инвариант: всё, кроме health и публичных auth-роутов, без токена даёт 401.
// Проверка построена на зарегистрированных маршрутах, а не на списке в коде:
// новый публичный/закрытый роут не проскочит незамеченным.
func TestAllAPIRoutesRequireAuth(t *testing.T) {
	application := newTestApp(t)
	public := map[string]bool{
		"GET /api/health":               true,
		"HEAD /api/health":              true,
		"POST /api/auth/request-code":   true,
		"POST /api/auth/verify-code":    true,
		"POST /api/auth/refresh":        true,
		"POST /api/auth/logout-refresh": true,
		"POST /api/auth/device/code":    true,
		"POST /api/auth/device/token":   true,
		"GET /api/stream/:id":           true,
		"HEAD /api/stream/:id":          true,
	}
	param := regexp.MustCompile(`:[A-Za-z_]+`)
	checked := 0
	for _, route := range application.Fiber.GetRoutes() {
		if !strings.HasPrefix(route.Path, "/api") || strings.Contains(route.Path, "*") {
			continue
		}
		switch route.Method {
		case fiber.MethodGet, fiber.MethodHead, fiber.MethodPost,
			fiber.MethodPut, fiber.MethodPatch, fiber.MethodDelete:
		default:
			// GetRoutes отдаёт и служебные USE-записи группы.
			continue
		}
		key := route.Method + " " + route.Path
		if public[key] {
			continue
		}
		path := param.ReplaceAllString(route.Path, "1")
		resp, err := application.Fiber.Test(testReq(route.Method, path, nil))
		require.NoError(t, err, key)
		assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode, key)
		checked++
	}
	assert.Greater(t, checked, 30, "маршруты должны быть зарегистрированы")
}

func TestSignedStreamRouteIsPublicWithValidSignature(t *testing.T) {
	base := t.TempDir()
	dbPath := filepath.Join(base, "test.db")
	audioDir := filepath.Join(base, "audio")
	require.NoError(t, os.MkdirAll(audioDir, 0o750))
	trackPath := filepath.Join(audioDir, "track.mp3")
	require.NoError(t, os.WriteFile(trackPath, []byte("0123456789abcdef"), 0o644))

	db, err := repository.InitDB(dbPath)
	require.NoError(t, err)
	require.NoError(t, repository.RunMigrations(db))
	require.NoError(t, repository.AutoMigrate(db))
	mediaRepo := repository.NewMediaRepository(db)
	require.NoError(t, mediaRepo.Create(context.Background(), &models.Media{
		Title: "Track", Type: models.MediaTypeAudio, FilePath: trackPath, Duration: 180,
	}))
	userRepo := repository.NewUserRepository(db)
	require.NoError(t, userRepo.Create(context.Background(), &models.User{ID: 7, Email: "owner@test.com"}))
	refreshRepo := repository.NewRefreshTokenRepository(db)
	require.NoError(t, refreshRepo.CreateSession(context.Background(), 7, "refresh-token-1", time.Now().Add(time.Hour), repository.SessionMeta{DeviceID: "dev-1"}))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	cfg := &config.Config{
		Storage:  config.StorageConfig{OriginalsDir: filepath.Join(base, "originals"), TempDir: filepath.Join(base, "tmp")},
		Server:   config.ServerConfig{Port: 0, Debug: true, MaxUploadSize: 100 << 20},
		Database: config.DatabaseConfig{Path: dbPath},
		Auth: config.AuthConfig{
			JWTSecret:         "test-secret-that-is-at-least-32-characters-long",
			JWTExpiry:         24,
			CodeLength:        6,
			CodeExpiry:        300,
			MaxOTPEntries:     1000,
			AllowUnknownEmail: true,
		},
		Media: config.MediaConfig{VideoPath: filepath.Join(base, "video"), AudioPath: audioDir},
	}
	application, err := New(cfg, "test", ConsoleMode())
	require.NoError(t, err)
	t.Cleanup(func() { application.Shutdown(context.Background()) })

	signer := auth.NewStreamSigner("", cfg.Auth.JWTSecret, time.Hour)
	exp, sig := signer.Sign(7, "dev-1", 1, 180)
	url := "/api/stream/1?uid=7&sid=dev-1&exp=" + strconv.FormatInt(exp, 10) + "&sig=" + sig
	resp, err := application.Fiber.Test(httptest.NewRequest("GET", url, nil))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "0123456789abcdef", string(body))
}

func TestShouldWarnOpenRegistration(t *testing.T) {
	cases := map[string]struct {
		allow bool
		count int64
		want  bool
	}{
		"open and empty warns":       {allow: true, count: 0, want: true},
		"open with users is quiet":   {allow: true, count: 3, want: false},
		"closed and empty is quiet":  {allow: false, count: 0, want: false},
		"closed with users is quiet": {allow: false, count: 5, want: false},
	}
	for name, tc := range cases {
		require.Equal(t, tc.want, shouldWarnOpenRegistration(tc.allow, tc.count), name)
	}
}
