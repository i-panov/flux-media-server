package app

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

// Лимиты тела запроса и классификация маршрутов: body-size middleware
// должен видеть те же пути, что и роутер, поэтому предикаты лежат рядом
// с лимитами.

// maxAPIBodySize caps request bodies for all non-upload endpoints (JSON API).
// JSON-запросы на два порядка меньше: 512 КБ хватает самым большим bulk-
// операциям и тексту lyrics, а 256 соединений дают максимум ~128 МБ RAM
// вместо ~1 ГБ при прежних 4 МБ.
const maxAPIBodySize = 512 << 10 // 512 KB

// maxAuthBodySize — отдельный узкий лимит для публичных /api/auth/*:
// неаутентифицированный клиент не должен занимать мегабайты до того,
// как сработает rate limiter (он выполняется уже после чтения тела).
const maxAuthBodySize = 64 << 10 // 64 KB

// maxCoverBodySize — предел тела загрузки обложки: реальный лимит
// изображения 10 МБ (см. thumb.UploadCover) плюс запас на multipart.
const maxCoverBodySize = 12 << 20 // 12 MB

// minUploadSpeedFloor — минимальная скорость заливки, из которой считаем
// ReadTimeout для upload-роутов: MaxUploadSize должен успеть залиться
// даже по медленной связи. Глобальные 10 секунд рвали соединение
// посреди больших файлов (клиент видел Connection reset by peer /
// Write failed). Slowloris через это окно не пролезет: upload-роуты
// требуют auth (requireAdmin), плюс Concurrency и rate limiter.
const minUploadSpeedFloor = 50 << 10 // 50 KB/s

// uploadReadTimeout — сколько даём на чтение тела загрузки: время
// прокачки MaxUploadSize на полу minUploadSpeedFloor плюс минута запаса
// на медленный старт. Нулевой/крошечный лимит — минимум 10 минут.
func uploadReadTimeout(maxUploadSize int64) time.Duration {
	const minTimeout = 10 * time.Minute
	if maxUploadSize <= 0 {
		return minTimeout
	}
	seconds := maxUploadSize/minUploadSpeedFloor + 60
	timeout := time.Duration(seconds) * time.Second
	if timeout < minTimeout {
		return minTimeout
	}
	return timeout
}

// Пути upload/cover: используются и в body-size middleware, и при
// регистрации роутов ниже — держать синхронными.
const (
	apiMediaRoute     = "/api/media"
	uploadRouteSuffix = "/upload" // POST /api/media/upload
	coverRouteSuffix  = "/cover"  // PUT /api/media/:id/cover
)

// isUploadPath определяет запросы, которым разрешены большие тела
// (multipart upload и смена обложки). Единая точка для HeaderReceived
// (лимит применяется до чтения тела) и body-size middleware.
//
// Путь нормализуется: Fiber по умолчанию роутит без учёта регистра и
// хвостового слэша, поэтому предикат обязан видеть те же пути, что роутер.
func isUploadPath(method, path string) bool {
	return isUploadOnlyPath(method, path) || isCoverPath(method, path)
}

// isUploadOnlyPath — именно multipart-загрузка (не обложки).
func isUploadOnlyPath(method, path string) bool {
	method, path = normalizeRoutePath(method, path)
	return method == fiber.MethodPost && path == apiMediaRoute+uploadRouteSuffix
}

// isCoverPath — загрузка обложки медиа или артиста.
func isCoverPath(method, path string) bool {
	method, path = normalizeRoutePath(method, path)
	if method == fiber.MethodPost &&
		strings.HasPrefix(path, "/api/artists/") &&
		strings.HasSuffix(path, coverRouteSuffix) {
		return true
	}
	return method == fiber.MethodPut &&
		strings.HasPrefix(path, apiMediaRoute+"/") && strings.HasSuffix(path, coverRouteSuffix)
}

func normalizeRoutePath(method, path string) (string, string) {
	return strings.ToUpper(method), strings.ToLower(strings.TrimSuffix(path, "/"))
}

// isWriteExemptPath — тяжёлые операции со своим бюджетом: multipart-загрузка,
// извлечение и нарезка (ffmpeg). Cover сюда не входит: отдельного лимитера
// у него не было, теперь он считается обычной мутацией + cover-лимитером.
func isWriteExemptPath(method, path string) bool {
	method, path = normalizeRoutePath(method, path)
	if isUploadOnlyPath(method, path) {
		return true
	}
	if !strings.HasPrefix(path, apiMediaRoute+"/") {
		return false
	}
	if path == apiMediaRoute+"/stream-sign" {
		return method == fiber.MethodPost
	}
	if strings.HasPrefix(path, apiMediaRoute+"/extract/") ||
		strings.HasSuffix(path, "/extract") {
		return true
	}
	return method == fiber.MethodPost && strings.HasSuffix(path, "/clip")
}

// isAuthPath — публичные auth-роуты: им хватает узкого лимита тела.
func isAuthPath(path string) bool {
	_, path = normalizeRoutePath("", path)
	return path == "/api/auth" || strings.HasPrefix(path, "/api/auth/")
}
