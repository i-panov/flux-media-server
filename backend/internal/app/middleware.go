package app

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	fiberrecover "github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/valyala/fasthttp"

	"flux/internal/config"
	"flux/internal/middleware"
	"flux/internal/repository"
	"flux/internal/services"
)

// HTTP-middleware: security headers, CORS, body-size, access-лог и
// определение IP клиента за доверенными прокси.

// makeClientKey — ключ лимитера/логгера по IP клиента с учётом доверенных
// прокси. Замыкание из New: вынесено без изменений, используется
// initMiddleware (access-лог) и initLimiters.
func makeClientKey(trustedProxies []*net.IPNet) func(*fiber.Ctx) string {
	return func(c *fiber.Ctx) string {
		return limiterKey(getClientIP(c, trustedProxies))
	}
}

// limiterKey агрегирует IPv6 до /64: клиент обычно владеет целой подсетью
// и сменой младших битов получал бы новый бюджет всех лимитеров.
func limiterKey(raw string) string {
	ip := net.ParseIP(raw)
	if ip == nil || ip.To4() != nil {
		return raw
	}
	mask := net.CIDRMask(64, 128)
	return ip.Mask(mask).String() + "/64"
}

// initMiddleware — секция middleware New: recover, RequestID,
// SecurityHeaders, access-логгер, per-route лимиты тела (HeaderReceived),
// страховка chunked-запросов, CORS. Порядок регистрации — как был в New.
func initMiddleware(fiberApp *fiber.App, cfg *config.Config, jwtService *services.JWTManager, userRepo *repository.UserStore, trustedProxies []*net.IPNet, clientKey func(*fiber.Ctx) string) {
	fiberApp.Use(fiberrecover.New())
	// Request ID — до access-логгера: лог пишет его первой колонкой.
	fiberApp.Use(middleware.RequestID())
	fiberApp.Use(middleware.SecurityHeaders(trustedProxies))

	// Свой access-логгер вместо middleware/logger: тот пишет c.IP(), то есть
	// IP прокси (шлюз docker-бриджа), потому что EnableTrustedProxyCheck не
	// включён — доверять X-Forwarded-For целиком нельзя (Fiber берёт самый
	// левый адрес, который клиент подставляет сам). Здесь IP берётся через
	// getClientIP, а формат основан на Fiber, но первой колонкой добавлен
	// request_id.
	fiberApp.Use(requestLogger(os.Stdout, clientKey))

	// Per-route лимиты тела: fasthttp буферизует тело запроса целиком ДО
	// вызова хендлеров (в памяти, O(size) на соединение — см. комментарий
	// к max_upload_size в config.example.yaml), но HeaderReceived позволяет
	// выбрать лимит по одним лишь заголовкам — до начала чтения тела.
	// Обычные роуты ограничены maxAPIBodySize (защита от DoS), upload/cover
	// получают настоящий MaxUploadSize. Остаточный риск (атакующий шлёт
	// большие тела на upload-роут до проверки auth) ограничен Concurrency
	// и upload rate limiter'ом — это плата за поддержку больших загрузок.
	//
	// ReadTimeout тоже per-route: глобальные 10 с режут ЧТЕНИЕ ТЕЛА
	// целиком, и заливка большого файла обрывалась на середине —
	// клиент видел Connection reset by peer / Write failed.
	// До чтения тела проверяем access-токен для upload/cover: иначе
	// неаутентифицированный клиент может держать соединение с телом до
	// MaxUploadSize часами. Валидному клиенту оставляем большой лимит,
	// но с разумным потолком времени.
	uploadAuthorized := func(h *fasthttp.RequestHeader) bool {
		token, err := middleware.TokenFromHeaders(string(h.Peek("Authorization")), string(h.Peek("Cookie")))
		if err != nil {
			return false
		}
		claims, err := jwtService.ValidateToken(token)
		if err != nil {
			return false
		}
		// Большой upload-лимит — только админам: requireAdmin выполняется
		// после чтения тела, поэтому роль проверяем здесь.
		user, err := userRepo.FindByID(context.Background(), claims.UserID)
		return err == nil && user.IsAdmin
	}
	fiberApp.Server().HeaderReceived = func(h *fasthttp.RequestHeader) fasthttp.RequestConfig {
		var u fasthttp.URI
		_ = u.Parse(nil, h.RequestURI()) // при ошибке path пуст → обычный лимит API (безопасный дефолт)
		method, path := normalizeRoutePath(string(h.Method()), string(u.Path()))
		if !isUploadPath(method, path) && isAuthPath(path) {
			return fasthttp.RequestConfig{
				MaxRequestBodySize: maxAuthBodySize,
				ReadTimeout:        30 * time.Second,
			}
		}
		if isUploadPath(method, path) {
			if !uploadAuthorized(h) {
				return fasthttp.RequestConfig{
					MaxRequestBodySize: maxAPIBodySize,
					ReadTimeout:        30 * time.Second,
				}
			}
			if isCoverPath(method, path) {
				return fasthttp.RequestConfig{
					MaxRequestBodySize: maxCoverBodySize,
					ReadTimeout:        uploadReadTimeout(maxCoverBodySize),
				}
			}
			return fasthttp.RequestConfig{
				MaxRequestBodySize: int(cfg.Server.MaxUploadSize),
				ReadTimeout:        uploadReadTimeout(cfg.Server.MaxUploadSize),
			}
		}
		return fasthttp.RequestConfig{MaxRequestBodySize: maxAPIBodySize}
	}

	// fasthttp буферизует тело запроса в памяти; реальные лимиты задаёт
	// HeaderReceived (см. выше) — этот middleware остаётся страховкой для
	// chunked/streamed запросов (ContentLength == -1), которые fasthttp
	// буферизует без Content-Length.
	// Исключения — по зарегистрированным путям (см. константы):
	// POST /api/media/upload и PUT /api/media/:id/cover (multipart).
	fiberApp.Use(func(c *fiber.Ctx) error {
		if isUploadPath(c.Method(), c.Path()) {
			return c.Next()
		}
		if c.Request().Header.ContentLength() == -1 {
			return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{
				"error": "Chunked/streamed request body not allowed",
			})
		}
		if int64(c.Request().Header.ContentLength()) > maxAPIBodySize {
			return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{
				"error": "Request body too large",
			})
		}
		return c.Next()
	})

	// Пустой CORSOrigins = same-origin only: middleware не регистрируем
	// вообще (fiber подменил бы пустое значение на "*"). Same-origin
	// запросам CORS-заголовки не нужны.
	if cfg.Server.CORSOrigins != "" {
		allowOrigins := cfg.Server.CORSOrigins
		fiberApp.Use(cors.New(cors.Config{
			AllowOrigins: allowOrigins,
			// PATCH — переименование устройства; браузер сверяет метод
			// preflight с этим списком и не шлёт запрос, если метода в нём нет.
			AllowMethods:     "GET, POST, PUT, DELETE, PATCH, OPTIONS",
			AllowHeaders:     "Origin, Content-Type, Accept, Authorization",
			AllowCredentials: allowOrigins != "*",
		}))
	}
}

// requestLogger — access-лог, формат основан на middleware/logger Fiber, но
// первой колонкой добавлен request_id, а IP берётся через getClientIP, то есть
// с учётом trusted_proxies. Пишем напрямую в stdout: log.Printf добавил бы
// свой префикс даты к уже готовой строке.
func requestLogger(out io.Writer, clientIP func(*fiber.Ctx) string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		stop := time.Now()

		msg := "-"
		if err != nil {
			msg = err.Error()
		}
		requestID, _ := c.Locals("request_id").(string)
		if requestID == "" {
			requestID = "-"
		}
		fmt.Fprintf(out, "%s | %s | %d | %13v | %s | %s | %s | %s\n",
			requestID,
			stop.Format("15:04:05"),
			c.Response().StatusCode(),
			stop.Sub(start),
			clientIP(c),
			c.Method(),
			c.Path(),
			msg,
		)
		return err
	}
}

// getClientIP возвращает IP клиента для rate limiter и access-лога.
// X-Forwarded-For /
// X-Real-IP принимаются только если непосредственный peer входит в
// trusted_proxies: иначе клиент подделает IP и получит уникальный ключ
// на каждый запрос. Пустой список — заголовки игнорируются.
func getClientIP(c *fiber.Ctx, trusted []*net.IPNet) string {
	peer := net.ParseIP(c.IP())
	if len(trusted) == 0 || peer == nil || !ipTrusted(peer, trusted) {
		return c.IP()
	}
	// Идём по X-Forwarded-For справа налево: правый адрес добавил
	// ближайший доверенный прокси, левые мог подставить клиент.
	parts := strings.Split(c.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		ip := net.ParseIP(strings.TrimSpace(parts[i]))
		if ip == nil {
			continue
		}
		if !ipTrusted(ip, trusted) {
			return ip.String()
		}
	}
	// X-Real-IP не используем: прокси не обязан его санитизировать,
	// а клиент получает произвольный ключ лимитера.
	return c.IP()
}

func parseTrustedProxies(raw string) []*net.IPNet {
	var result []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		if !strings.Contains(value, "/") {
			if ip := net.ParseIP(value); ip != nil {
				bits := 32
				if ip.To4() == nil {
					bits = 128
				}
				value = fmt.Sprintf("%s/%d", ip.String(), bits)
			}
		}
		if _, network, err := net.ParseCIDR(value); err == nil {
			// Слишком широкий префикс делает X-Forwarded-For клиентским:
			// любой сможет подставить IP и обойти все лимитеры.
			ones, bits := network.Mask.Size()
			if (bits == 32 && ones < 8) || (bits == 128 && ones < 16) {
				log.Printf("trusted_proxies: ignoring too broad network %q (%d/%d): X-Forwarded-For would be client-controlled", value, ones, bits)
				continue
			}
			result = append(result, network)
			continue
		}
		log.Printf("trusted_proxies: ignoring invalid entry %q", value)
	}
	return result
}

func ipTrusted(ip net.IP, trusted []*net.IPNet) bool {
	for _, network := range trusted {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
