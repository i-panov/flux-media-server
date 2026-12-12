package app

import (
	"fmt"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"

	"flux/internal/config"
	"flux/internal/middleware"
	"flux/internal/response"
)

// Лимитеры приложения: бюджеты, ключи и потолок параллельных загрузок.

// makeUploadKey — ключ upload/write/cover-лимитеров: по пользователю,
// а не по IP (несколько админов за одним NAT не делят бюджет).
// Замыкание из New: вынесено без изменений.
func makeUploadKey(clientKey func(*fiber.Ctx) string) func(*fiber.Ctx) string {
	return func(c *fiber.Ctx) string {
		if id, ok := middleware.GetUserID(c); ok {
			return fmt.Sprintf("user:%d", id)
		}
		return clientKey(c)
	}
}

// rateLimiters — все лимитеры приложения. Собираются в initLimiters.
type rateLimiters struct {
	auth              fiber.Handler
	device            fiber.Handler
	deviceApprove     fiber.Handler
	upload            fiber.Handler
	write             fiber.Handler
	extract           fiber.Handler
	cover             fiber.Handler
	uploadConcurrency fiber.Handler
	read              fiber.Handler
	refresh           fiber.Handler
}

// newLimiter — лимитер с единым ответом 429. У каждой группы маршрутов свой
// инстанс: бюджет и ключ не делятся с другими группами.
func newLimiter(max int, expiration time.Duration, key func(*fiber.Ctx) string) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:          max,
		Expiration:   expiration,
		KeyGenerator: key,
		LimitReached: func(c *fiber.Ctx) error {
			return response.Error(c, fiber.StatusTooManyRequests, "Rate limit exceeded, please try again later")
		},
	})
}

// initLimiters — бюджеты лимитеров и их инстансы.
func initLimiters(cfg *config.Config, clientKey, uploadKey func(*fiber.Ctx) string) *rateLimiters {
	// Auth rate limiter — parameters from config. Тот же бюджет у extract
	// и refresh: это отдельные инстансы, исчерпание одного не трогает другие.
	authMax := cfg.RateLimiter.Max
	authWindow := time.Duration(cfg.RateLimiter.Expiration) * time.Second

	// Upload limiter — upload-запросы тяжёлые (multipart-тело), их
	// нужно лимитировать отдельно от auth-роутов.
	uploadMax := cfg.RateLimiter.UploadMax
	if uploadMax <= 0 {
		uploadMax = cfg.RateLimiter.Max * 30
	}
	uploadExpiration := cfg.RateLimiter.UploadExpiration
	if uploadExpiration <= 0 {
		uploadExpiration = cfg.RateLimiter.Expiration
	}
	uploadWindow := time.Duration(uploadExpiration) * time.Second

	// Write limiter — отдельный бюджет мутаций по пользователю: SQLite
	// пускает одного писателя (_txlock=immediate), поэтому поток мелких
	// POST/PUT от одного клиента тормозит всех. Чтения/стримы не страдают.
	writeMax := cfg.RateLimiter.WriteMax
	if writeMax <= 0 {
		writeMax = cfg.RateLimiter.ReadMax / 4
		if writeMax < 30 {
			writeMax = 30
		}
	}
	writeExpiration := cfg.RateLimiter.WriteExpiration
	if writeExpiration <= 0 {
		writeExpiration = cfg.RateLimiter.ReadExpiration
	}

	// Cap параллельных upload-обработок с одного ключа: N+1-й параллельный
	// запрос получает 429, слот освобождается по завершении хендлера.
	// Дефолт продублирован из config.Load: тесты собирают Config напрямую.
	uploadConcurrencyMax := cfg.RateLimiter.UploadConcurrency
	if uploadConcurrencyMax <= 0 {
		uploadConcurrencyMax = config.DefaultUploadConcurrency
	}

	return &rateLimiters{
		auth: newLimiter(authMax, authWindow, clientKey),
		// Device-code poll идёт каждые 3 секунды, поэтому общий auth-лимит
		// (10/мин) его бы душил. 120/мин хватает нескольким ТВ за одним IP.
		device: newLimiter(120, time.Minute, clientKey),
		// Отдельный лимит на ручной ввод кода: 20/мин на IP. Polling
		// /device/token его не использует и остаётся на 120/мин.
		deviceApprove: newLimiter(20, time.Minute, clientKey),
		upload:        newLimiter(uploadMax, uploadWindow, uploadKey),
		write:         newLimiter(writeMax, time.Duration(writeExpiration)*time.Second, uploadKey),
		// Extract limiter — отдельный инстанс с бюджетом auth: им закрыты
		// запуск ffmpeg (POST) и ручная отмена (DELETE). Статус опроса и
		// готовый трек (GET) идут через read-лимитер: поллинг раз в ~1.5с
		// съедал бы строгий бюджет запуска.
		extract: newLimiter(authMax, authWindow, clientKey),
		// Cover limiter: загрузка обложки и кадр из видео (синхронный ffmpeg)
		// не должны запускаться веером даже с админским токеном.
		cover:             newLimiter(uploadMax, uploadWindow, uploadKey),
		uploadConcurrency: uploadConcurrencyCap(uploadConcurrencyMax, uploadKey),
		// Read limiter — отдельный щедрый инстанс для чтений/стримов: плеер
		// при сиках шлёт десятки range-запросов подряд, а списки/обложки/
		// сабы/прогресс опрашиваются постоянно — строгий бюджет 10/мин
		// (auth/upload/extract) их бы душил. Один токен без лимита даёт
		// неограниченный обход всей библиотеки, поэтому чтения лимитируем
		// отдельно, а не оставляем открытыми.
		read: newLimiter(cfg.RateLimiter.ReadMax, time.Duration(cfg.RateLimiter.ReadExpiration)*time.Second, clientKey),
		// Refresh/logout — отдельный bucket: автоматический refresh не должен
		// выжигать лимит OTP-входа при нескольких вкладках/NAT.
		refresh: newLimiter(authMax, authWindow, clientKey),
	}
}

// uploadConcurrencyCap ограничивает параллельные upload-ОБРАБОТКИ с одного
// ключа (авторизованный user → userID, иначе IP). Это НЕ лимит RAM: тело уже
// отбуферизовано HeaderReceived до middleware — см. комментарий выше.
// Слоты в map живут до рестарта (по одному маленькому каналу на ключ).
//
// keyFn вынесен параметром, потому что ключ uploadKey — замыкание внутри New
// (захватывает trustedProxies), а не пакетная функция; на регистрации
// передаётся uploadKey как есть.
func uploadConcurrencyCap(max int, keyFn func(*fiber.Ctx) string) fiber.Handler {
	var mu sync.Mutex
	slots := map[string]chan struct{}{}
	slotFor := func(key string) chan struct{} {
		mu.Lock()
		defer mu.Unlock()
		ch, ok := slots[key]
		if !ok {
			ch = make(chan struct{}, max)
			slots[key] = ch
		}
		return ch
	}
	return func(c *fiber.Ctx) error {
		slot := slotFor(keyFn(c))
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
			return c.Next()
		default:
			return response.Error(c, fiber.StatusTooManyRequests, "Too many concurrent uploads")
		}
	}
}
