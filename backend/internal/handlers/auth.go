package handlers

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"flux/internal/config"
	"flux/internal/email"
	"flux/internal/middleware"
	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/response"
	"flux/internal/services"
)

type AuthHandler struct {
	// trustedProxies — сети, от которых принимается X-Forwarded-Host:
	// иначе logout за прокси с переписанным Host получал бы 403.
	trustedProxies []*net.IPNet
	userRepo       repository.UserRepository
	refreshTokenDB repository.RefreshTokenRepository
	deviceAuthRepo repository.DeviceAuthRepository
	otpStore       services.OTPStoreInterface
	jwtService     services.JWTService
	smtpClient     *email.SMTPClient
	config         *config.Config
}

func NewAuthHandler(
	userRepo repository.UserRepository,
	refreshTokenRepo repository.RefreshTokenRepository,
	deviceAuthRepo repository.DeviceAuthRepository,
	otpStore services.OTPStoreInterface,
	jwtService services.JWTService,
	smtpClient *email.SMTPClient,
	trustedProxies []*net.IPNet,
	config *config.Config,
) *AuthHandler {
	return &AuthHandler{
		userRepo:       userRepo,
		refreshTokenDB: refreshTokenRepo,
		deviceAuthRepo: deviceAuthRepo,
		otpStore:       otpStore,
		jwtService:     jwtService,
		smtpClient:     smtpClient,
		trustedProxies: trustedProxies,
		config:         config,
	}
}

type RequestCodeRequest struct {
	Email string `json:"email"`
}

type VerifyCodeRequest struct {
	Email      string `json:"email"`
	Code       string `json:"code"`
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
}

// checkSameOrigin защищает эндпоинты, выставляющие сессионные куки,
// от login CSRF: SameSite=Lax не мешает кросс-сайтовому ответу положить
// куки в браузер жертвы, он лишь не отправляет куки в кросс-сайтовых
// запросах. Поэтому запрос с Origin/Referer чужого хоста отклоняется,
// а клиенты без этих заголовков (нативные приложения, curl) пропускаются.
// Сравнение идёт с Host запроса: предполагается прямое подключение без
// переписывающего Host прокси (поддержки прокси в сервере пока нет);
// при её появлении проверку нужно пересмотреть.
func (h *AuthHandler) checkSameOrigin(c *fiber.Ctx) bool {
	publicHost := ""
	if h.config.Server.PublicURL != "" {
		if u, err := url.Parse(h.config.Server.PublicURL); err == nil {
			publicHost = u.Host
		}
	}
	hosts := []string{c.Get(fiber.HeaderHost)}
	// X-Forwarded-Host доверяем только от прокси из trusted_proxies:
	// прямой клиент иначе подделал бы Origin.
	if len(h.trustedProxies) > 0 {
		if peer := net.ParseIP(c.IP()); peer != nil {
			for _, network := range h.trustedProxies {
				if network.Contains(peer) {
					if forwarded := c.Get("X-Forwarded-Host"); forwarded != "" {
						hosts = append(hosts, forwarded)
					}
					break
				}
			}
		}
	}
	match := func(raw string) bool {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return false
		}
		for _, host := range hosts {
			if strings.EqualFold(u.Host, host) {
				return true
			}
		}
		return publicHost != "" && strings.EqualFold(u.Host, publicHost)
	}
	if origin := c.Get("Origin"); origin != "" {
		return match(origin)
	}
	if referer := c.Get("Referer"); referer != "" {
		return match(referer)
	}
	return true
}

// setSessionCookies сохраняет пару токенов в httpOnly-куки для веб-клиента.
// JSON с токенами отдаётся как раньше — мобильные клиенты ходят по Bearer.
// SameSite=Lax не даёт чужому сайту отправлять эти куки, но не мешает
// кросс-сайтовому ответу их выставить — от login CSRF verify-code прикрыт
// проверкой Origin/Referer в checkSameOrigin.
func (h *AuthHandler) setSessionCookies(c *fiber.Ctx, accessToken, refreshToken string) {
	secure := h.config.Server.CookieSecure
	c.Cookie(&fiber.Cookie{
		Name:     middleware.CookieAccessToken,
		Value:    accessToken,
		Path:     "/",
		MaxAge:   h.config.Auth.JWTExpiry * 3600,
		HTTPOnly: true,
		Secure:   secure,
		SameSite: fiber.CookieSameSiteLaxMode,
	})
	c.Cookie(&fiber.Cookie{
		Name:     middleware.CookieRefreshToken,
		Value:    refreshToken,
		Path:     "/api/auth",
		MaxAge:   h.config.Auth.RefreshExpiry * 3600,
		HTTPOnly: true,
		Secure:   secure,
		SameSite: fiber.CookieSameSiteLaxMode,
	})
}

// clearSessionCookies гасит обе сессионные куки. Истёкшее значение ставится
// с тем же Path, что при установке (у refresh-куки — /api/auth),
// иначе браузер проигнорирует удаление.
func (h *AuthHandler) clearSessionCookies(c *fiber.Ctx) {
	secure := h.config.Server.CookieSecure
	paths := map[string]string{
		middleware.CookieAccessToken:  "/",
		middleware.CookieRefreshToken: "/api/auth",
	}
	for name, path := range paths {
		c.Cookie(&fiber.Cookie{
			Name:     name,
			Value:    "",
			Path:     path,
			MaxAge:   -1,
			Expires:  time.Unix(0, 0).UTC(),
			HTTPOnly: true,
			Secure:   secure,
			SameSite: fiber.CookieSameSiteLaxMode,
		})
	}
}

// randomUserCode возвращает 6 цифр. 24-битное значение с отбраковкой
// больше миллиона даёт равномерное распределение без modulo-смещения.
func randomUserCode() (string, error) {
	raw := make([]byte, 4)
	for {
		if _, err := rand.Read(raw); err != nil {
			return "", err
		}
		value := binary.BigEndian.Uint32(raw) & 0xFFFFFF
		if value < 1_000_000 {
			return fmt.Sprintf("%06d", value), nil
		}
	}
}

func hashPrefix(hash string) string {
	if len(hash) > 8 {
		return hash[:8]
	}
	return hash
}

// normalizeUserCode принимает код с пробелами/дефисами и цифровую
// клавиатуру: "482 913" -> "482913".
func normalizeUserCode(value string) string {
	var digits strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	return digits.String()
}

func randomDeviceCode() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// ErrInvalidDeviceID — device_id из тела не прошёл проверку формата.
var ErrInvalidDeviceID = errors.New("invalid device id")

// normalizeEmail приводит адрес к каноническому виду: без пробелов по
// краям, в нижнем регистре, без display-name. Парсинг заодно отвергает
// мусор и управляющие символы (SMTP header injection). Общий для
// request-code и verify-code: код выпускается по каноническому адресу,
// и сверяться должен он же.
func normalizeEmail(raw string) (string, error) {
	addr, err := mail.ParseAddress(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	return strings.ToLower(addr.Address), nil
}

// maxDeviceIDLength ограничивает device_id: SQLite не enforced длину,
// а мегабайтная строка раздувает БД и ломает группировку в ListDevices.
const maxDeviceIDLength = 128

// normalizeDeviceID валидирует клиентский device_id. Пустая строка —
// валидный «сгенерировать новый идентификатор».
func normalizeDeviceID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" {
		return "", nil
	}
	if len(id) > maxDeviceIDLength {
		return "", ErrInvalidDeviceID
	}
	for _, r := range id {
		ok := r >= 'a' && r <= 'z' ||
			r >= 'A' && r <= 'Z' ||
			r >= '0' && r <= '9' ||
			strings.ContainsRune("-_.:", r)
		if !ok {
			return "", ErrInvalidDeviceID
		}
	}
	return id, nil
}

func normalizeDeviceLabel(name, platform string) (string, string) {
	name = strings.TrimSpace(name)
	platform = strings.ToLower(strings.TrimSpace(platform))
	if runes := []rune(name); len(runes) > 120 {
		name = string(runes[:120])
	}
	if runes := []rune(platform); len(runes) > 32 {
		platform = string(runes[:32])
	}
	if name == "" {
		switch platform {
		case "androidtv", "tv":
			name = "Android TV"
		case "ios":
			name = "iPhone / iPad"
		case "android":
			name = "Android"
		default:
			name = "Устройство"
		}
	}
	if platform == "" {
		platform = "unknown"
	}
	return name, platform
}

func (h *AuthHandler) issueSession(c *fiber.Ctx, user *models.User, deviceID, name, platform string) (map[string]any, error) {
	ctx := c.UserContext()
	if deviceID == "" {
		var err error
		deviceID, err = randomDeviceCode()
		if err != nil {
			return nil, err
		}
	}
	tokens, err := h.jwtService.GenerateTokenPairForSession(user.ID, user.Email, deviceID)
	if err != nil {
		return nil, err
	}
	name = h.uniqueDeviceName(ctx, user.ID, deviceID, name)
	refreshExpiry := time.Duration(h.config.Auth.RefreshExpiry) * time.Hour
	if err := h.refreshTokenDB.CreateSession(ctx, user.ID, tokens.RefreshToken, time.Now().Add(refreshExpiry), repository.SessionMeta{
		DeviceID:   deviceID,
		DeviceName: name,
		Platform:   platform,
	}); err != nil {
		return nil, err
	}
	h.setSessionCookies(c, tokens.AccessToken, tokens.RefreshToken)
	return map[string]any{
		"token":         tokens.AccessToken,
		"refresh_token": tokens.RefreshToken,
		"user": fiber.Map{
			"id":       user.ID,
			"email":    user.Email,
			"is_admin": user.IsAdmin,
		},
	}, nil
}

func (h *AuthHandler) deviceLabelForRequest(c *fiber.Ctx, name, platform string) (string, string) {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(platform) == "" {
		uaName, uaPlatform := deviceLabelFromUserAgent(c.Get("User-Agent"))
		if strings.TrimSpace(name) == "" {
			name = uaName
		}
		if strings.TrimSpace(platform) == "" {
			platform = uaPlatform
		}
	}
	return normalizeDeviceLabel(name, platform)
}

// uniqueDeviceName не даёт двум устройствам одного пользователя
// называться одинаково: иначе список сессий снова превращается в кашу.
func (h *AuthHandler) uniqueDeviceName(ctx context.Context, userID uint, deviceID, requested string) string {
	name := strings.TrimSpace(requested)
	if name == "" {
		name = "Устройство"
	}
	tokens, err := h.refreshTokenDB.ListByUserID(ctx, userID)
	if err != nil {
		return name
	}
	used := make(map[string]struct{}, len(tokens))
	for _, token := range tokens {
		if token.DeviceID == "" || token.DeviceID == deviceID {
			continue
		}
		used[strings.ToLower(token.DeviceName)] = struct{}{}
	}
	base := name
	for i := 2; ; i++ {
		if _, taken := used[strings.ToLower(name)]; !taken {
			return name
		}
		name = fmt.Sprintf("%s (%d)", base, i)
	}
}

func (h *AuthHandler) verificationBaseURL(c *fiber.Ctx) string {
	if h.config.Server.PublicURL != "" {
		return h.config.Server.PublicURL
	}
	scheme := c.Protocol()
	host := c.Get("Host")
	return fmt.Sprintf("%s://%s", scheme, host)
}

type DeviceCodeRequest struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
}

// DeviceCode создаёт одноразовый код для входа на ТВ/приставке. Сырые
// коды возвращаются только здесь; в БД лежат хеши.
func (h *AuthHandler) DeviceCode(c *fiber.Ctx) error {
	var req DeviceCodeRequest
	if err := c.BodyParser(&req); err != nil && len(c.Body()) > 0 {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body")
	}
	name, platform := normalizeDeviceLabel(req.DeviceName, req.Platform)
	deviceCode, err := randomDeviceCode()
	if err != nil {
		return response.Error(c, fiber.StatusInternalServerError, "Failed to generate device code")
	}
	expiresIn := h.config.Auth.CodeExpiry
	if expiresIn < 120 {
		expiresIn = 120
	}
	deviceID, err := normalizeDeviceID(req.DeviceID)
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid device_id")
	}
	if deviceID == "" {
		deviceID, err = randomDeviceCode()
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "Failed to generate device id")
		}
	}
	interval := 3
	// 6 цифр дают заметно больше коллизий, чем прежние 8 символов.
	// user_code_hash unique: при совпадении пробуем ещё раз, не отдавая 500.
	var userCode string
	for attempt := 0; attempt < 8; attempt++ {
		userCode, err = randomUserCode()
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "Failed to generate user code")
		}
		_, err = h.deviceAuthRepo.Create(
			c.UserContext(),
			h.deviceAuthRepo.HashCode(deviceCode),
			h.deviceAuthRepo.HashCode(userCode),
			deviceID,
			name,
			platform,
			time.Now().Add(time.Duration(expiresIn)*time.Second),
			interval,
		)
		if err == nil {
			break
		}
		if !strings.Contains(strings.ToLower(err.Error()), "unique") {
			break
		}
	}
	if err != nil {
		log.Printf("device code: create: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to create device code")
	}
	base := h.verificationBaseURL(c)
	verification := base + "/activate"
	return response.OK(c, fiber.Map{
		"device_code":               deviceCode,
		"user_code":                 userCode,
		"verification_uri":          verification,
		"verification_uri_complete": verification + "#code=" + url.QueryEscape(userCode),
		"expires_in":                expiresIn,
		"interval":                  interval,
	})
}

type DeviceUserCodeRequest struct {
	UserCode string `json:"user_code"`
}

func (h *AuthHandler) InspectDevice(c *fiber.Ctx) error {
	if _, ok := middleware.GetUserID(c); !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}
	var req DeviceUserCodeRequest
	if err := c.BodyParser(&req); err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body")
	}
	code := normalizeUserCode(req.UserCode)
	if code == "" {
		return response.Error(c, fiber.StatusBadRequest, "user_code is required")
	}
	if len(code) != 6 {
		return response.Error(c, fiber.StatusBadRequest, "user_code must be 6 digits")
	}
	hash := h.deviceAuthRepo.HashCode(code)
	record, err := h.deviceAuthRepo.FindPendingByUserCode(c.UserContext(), hash)
	if err != nil {
		log.Printf("device inspect: hash=%s status=not-found", hashPrefix(hash))
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.Error(c, fiber.StatusNotFound, "Code not found or already used")
		}
		return response.Error(c, fiber.StatusInternalServerError, "Failed to inspect code")
	}
	log.Printf("device inspect: hash=%s status=%s", hashPrefix(hash), record.Status)
	if time.Now().After(record.ExpiresAt) {
		return response.Error(c, fiber.StatusGone, "Code expired")
	}
	return response.OK(c, fiber.Map{
		"device_name": record.DeviceName,
		"platform":    record.Platform,
		"expires_at":  record.ExpiresAt,
		// Inspect — не сессия, но контракт shared требует булев флаг.
		"current": false,
	})
}

func (h *AuthHandler) ApproveDevice(c *fiber.Ctx) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}
	var req DeviceUserCodeRequest
	if err := c.BodyParser(&req); err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body")
	}
	code := normalizeUserCode(req.UserCode)
	if code == "" {
		return response.Error(c, fiber.StatusBadRequest, "user_code is required")
	}
	if len(code) != 6 {
		return response.Error(c, fiber.StatusBadRequest, "user_code must be 6 digits")
	}
	hash := h.deviceAuthRepo.HashCode(code)
	record, err := h.deviceAuthRepo.Approve(c.UserContext(), hash, userID)
	if err != nil {
		log.Printf("device approve: hash=%s user=%d err=%v", hashPrefix(hash), userID, err)
		if errors.Is(err, repository.ErrDeviceCodeInvalid) {
			return response.Error(c, fiber.StatusNotFound, "Code not found, expired or already used")
		}
		return response.Error(c, fiber.StatusInternalServerError, "Failed to approve device")
	}
	log.Printf("device approve: hash=%s user=%d status=%s", hashPrefix(hash), userID, record.Status)
	return response.OK(c, fiber.Map{
		"approved":    true,
		"device_name": record.DeviceName,
		"platform":    record.Platform,
	})
}

type DeviceTokenRequest struct {
	DeviceCode string `json:"device_code"`
}

func (h *AuthHandler) DeviceToken(c *fiber.Ctx) error {
	if !h.checkSameOrigin(c) {
		return response.Error(c, fiber.StatusForbidden, "Cross-origin request rejected")
	}
	var req DeviceTokenRequest
	if err := c.BodyParser(&req); err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body")
	}
	if req.DeviceCode == "" {
		return response.Error(c, fiber.StatusBadRequest, "device_code is required")
	}
	ctx := c.UserContext()
	record, err := h.deviceAuthRepo.FindByDeviceCode(ctx, h.deviceAuthRepo.HashCode(req.DeviceCode))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return reaction(c, fiber.StatusBadRequest, "invalid_grant")
		}
		return response.Error(c, fiber.StatusInternalServerError, "Failed to poll device code")
	}
	if time.Now().After(record.ExpiresAt) && record.Status != models.DeviceAuthConsumed {
		return reaction(c, fiber.StatusOK, "expired")
	}
	switch record.Status {
	case models.DeviceAuthPending:
		return response.OK(c, fiber.Map{"status": "pending", "interval": record.IntervalSeconds})
	case models.DeviceAuthApproved:
		consumed, err := h.deviceAuthRepo.Consume(ctx, record.DeviceCodeHash)
		if err != nil {
			return reaction(c, fiber.StatusOK, "expired")
		}
		if consumed.UserID == nil {
			return reaction(c, fiber.StatusBadRequest, "invalid_grant")
		}
		user, err := h.userRepo.FindByID(ctx, *consumed.UserID)
		if err != nil {
			return reaction(c, fiber.StatusBadRequest, "invalid_grant")
		}
		payload, err := h.issueSession(c, user, consumed.DeviceID, consumed.DeviceName, consumed.Platform)
		if err != nil {
			log.Printf("device token: issue session: %v", err)
			return response.Error(c, fiber.StatusInternalServerError, "Failed to create session")
		}
		payload["status"] = "ok"
		return response.OK(c, payload)
	default:
		return reaction(c, fiber.StatusOK, "expired")
	}
}

func reaction(c *fiber.Ctx, status int, code string) error {
	if status >= 400 {
		return c.Status(status).JSON(fiber.Map{"status": code})
	}
	return c.Status(status).JSON(response.SuccessResponse{Data: fiber.Map{"status": code}})
}

func (h *AuthHandler) ListDevices(c *fiber.Ctx) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}
	tokens, err := h.refreshTokenDB.ListByUserID(c.UserContext(), userID)
	if err != nil {
		return response.Error(c, fiber.StatusInternalServerError, "Failed to load devices")
	}
	currentID := strings.TrimSpace(c.Query("device_id"))
	// Веб-клиент определяем по refresh-куке: это надёжнее localStorage и
	// работает для сессий, созданных до появления device_id на клиенте.
	if cookie := c.Cookies(middleware.CookieRefreshToken); cookie != "" {
		if record, err := h.refreshTokenDB.FindByToken(c.UserContext(), cookie); err == nil {
			currentID = record.DeviceID
		}
	}
	type summary struct {
		DeviceID   string
		Name       string
		Platform   string
		CreatedAt  time.Time
		LastUsedAt *time.Time
		ExpiresAt  time.Time
	}
	devices := make(map[string]*summary)
	for _, token := range tokens {
		deviceID := token.DeviceID
		if deviceID == "" {
			// Старые сессии без device_id показываем отдельными записями.
			deviceID = fmt.Sprintf("legacy-%d", token.ID)
		}
		item, exists := devices[deviceID]
		if !exists {
			name := token.DeviceName
			if name == "" || strings.EqualFold(name, "Устройство") {
				name = "Браузер"
			}
			devices[deviceID] = &summary{
				DeviceID:   deviceID,
				Name:       name,
				Platform:   token.Platform,
				CreatedAt:  token.CreatedAt,
				LastUsedAt: token.LastUsedAt,
				ExpiresAt:  token.ExpiresAt,
			}
			continue
		}
		if token.DeviceName != "" {
			item.Name = token.DeviceName
		}
		if token.Platform != "" {
			item.Platform = token.Platform
		}
		if token.CreatedAt.Before(item.CreatedAt) {
			item.CreatedAt = token.CreatedAt
		}
		if token.LastUsedAt != nil && (item.LastUsedAt == nil || token.LastUsedAt.After(*item.LastUsedAt)) {
			item.LastUsedAt = token.LastUsedAt
		}
		if token.ExpiresAt.After(item.ExpiresAt) {
			item.ExpiresAt = token.ExpiresAt
		}
	}
	items := make([]fiber.Map, 0, len(devices))
	for _, item := range devices {
		items = append(items, fiber.Map{
			"device_id":    item.DeviceID,
			"device_name":  item.Name,
			"platform":     item.Platform,
			"created_at":   item.CreatedAt,
			"last_used_at": item.LastUsedAt,
			"expires_at":   item.ExpiresAt,
			"current":      currentID != "" && item.DeviceID == currentID,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		left, _ := items[i]["created_at"].(time.Time)
		right, _ := items[j]["created_at"].(time.Time)
		return left.After(right)
	})
	return response.OK(c, fiber.Map{"items": items})
}

func (h *AuthHandler) RevokeDevice(c *fiber.Ctx) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}
	deviceID := strings.TrimSpace(c.Params("device_id"))
	if deviceID == "" {
		return response.Error(c, fiber.StatusBadRequest, "Invalid device id")
	}
	if strings.HasPrefix(deviceID, "legacy-") {
		id, err := strconv.ParseUint(strings.TrimPrefix(deviceID, "legacy-"), 10, 32)
		if err != nil {
			return response.Error(c, fiber.StatusBadRequest, "Invalid device id")
		}
		if err := h.refreshTokenDB.DeleteByID(c.UserContext(), uint(id), userID); err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "Failed to revoke device")
		}
		return response.OK(c, fiber.Map{"message": "Device revoked"})
	}
	if err := h.refreshTokenDB.DeleteByDeviceID(c.UserContext(), deviceID, userID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.Error(c, fiber.StatusNotFound, "Device not found")
		}
		return response.Error(c, fiber.StatusInternalServerError, "Failed to revoke device")
	}
	return response.OK(c, fiber.Map{"message": "Device revoked"})
}

func (h *AuthHandler) RenameDevice(c *fiber.Ctx) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}
	deviceID := strings.TrimSpace(c.Params("device_id"))
	if deviceID == "" {
		return response.Error(c, fiber.StatusBadRequest, "Invalid device id")
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := c.BodyParser(&req); err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 80 {
		return response.Error(c, fiber.StatusBadRequest, "Device name must be 1..80 characters")
	}
	tokens, err := h.refreshTokenDB.ListByUserID(c.UserContext(), userID)
	if err != nil {
		return response.Error(c, fiber.StatusInternalServerError, "Failed to load devices")
	}
	for _, token := range tokens {
		if token.DeviceID != deviceID && strings.EqualFold(strings.TrimSpace(token.DeviceName), name) {
			return response.Error(c, fiber.StatusConflict, "Device name is already used")
		}
	}
	if err := h.refreshTokenDB.RenameDevice(c.UserContext(), userID, deviceID, name); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.Error(c, fiber.StatusNotFound, "Device not found")
		}
		return response.Error(c, fiber.StatusInternalServerError, "Failed to rename device")
	}
	return response.OK(c, fiber.Map{"message": "Device renamed", "device_name": name})
}

func (h *AuthHandler) RequestCode(c *fiber.Ctx) error {
	var req RequestCodeRequest
	if err := c.BodyParser(&req); err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body")
	}

	req.Email = strings.TrimSpace(req.Email)
	if req.Email == "" {
		return response.Error(c, fiber.StatusBadRequest, "Email is required")
	}

	email, err := normalizeEmail(req.Email)
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid email address")
	}
	req.Email = email

	allowed := false
	for _, e := range h.config.Auth.AllowedEmails {
		if strings.ToLower(e) == req.Email {
			allowed = true
			break
		}
	}

	if !allowed && !h.config.Auth.AllowUnknownEmail {
		// Не раскрываем существование email в allowlist (user enumeration):
		// отвечаем как при успешной отправке, не генерируя код и не
		// отправляя письмо.
		return response.OK(c, fiber.Map{"message": "Code sent successfully"})
	}

	code, err := h.otpStore.Generate(req.Email)
	if err != nil {
		if errors.Is(err, services.ErrOTPStoreFull) || errors.Is(err, services.ErrOTPTooManyAttempts) {
			return response.Error(c, fiber.StatusTooManyRequests, "Too many attempts, please try again later")
		}
		return response.Error(c, fiber.StatusInternalServerError, "Failed to generate code")
	}

	if h.config.Server.Debug {
		log.Printf("[DEBUG] email=%s, code=%s", req.Email, code)
	}

	resp := fiber.Map{"message": "Code sent successfully"}

	if h.config.Server.Debug {
		resp["code"] = code
	} else {
		expiryMinutes := h.config.Auth.CodeExpiry / 60
		if expiryMinutes < 1 {
			expiryMinutes = 1
		}
		// Отправка асинхронна: время ответа и код не должны раскрывать,
		// входит ли адрес в allowlist (оракул по времени/500 недоступен SMTP).
		go func(addr, otpCode string) {
			if err := h.smtpClient.SendCodeContext(context.Background(), addr, otpCode, expiryMinutes); err != nil {
				log.Printf("RequestCode: send to %s: %v", addr, err)
				h.otpStore.RemoveCode(addr, otpCode)
			}
		}(req.Email, code)
	}

	return response.OK(c, resp)
}

func (h *AuthHandler) VerifyCode(c *fiber.Ctx) error {
	// Первой — до разбора тела и проверки кода: кросс-сайтовый запрос
	// не должен ни тратить чужой OTP, ни получать сессионные куки.
	if !h.checkSameOrigin(c) {
		return response.Error(c, fiber.StatusForbidden, "Cross-origin request rejected")
	}

	var req VerifyCodeRequest
	if err := c.BodyParser(&req); err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body")
	}

	email, err := normalizeEmail(req.Email)
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid email address")
	}
	req.Email = email
	if req.Code == "" {
		return response.Error(c, fiber.StatusBadRequest, "Code is required")
	}
	// Валидируем device_id до расходования одноразового OTP: иначе
	// опечатка клиента сжигала код и заставляла запрашивать новый.
	deviceID, err := normalizeDeviceID(req.DeviceID)
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid device_id")
	}

	if !h.otpStore.Verify(req.Email, req.Code) {
		return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired code")
	}

	ctx := c.UserContext()
	user, err := h.userRepo.FindByEmail(ctx, req.Email)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("FindByEmail error: %v", err)
			return response.Error(c, fiber.StatusInternalServerError, "Internal server error")
		}
		user = &models.User{
			Email: req.Email,
		}
		// Create handles the TOCTOU-safe first-user-admin promotion internally.
		if err := h.userRepo.Create(ctx, user); err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "Failed to create user")
		}
	}

	name, platform := h.deviceLabelForRequest(c, req.DeviceName, req.Platform)
	payload, err := h.issueSession(c, user, deviceID, name, platform)
	if err != nil {
		log.Printf("Failed to create session: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to create session")
	}
	return response.OK(c, payload)
}

func (h *AuthHandler) Me(c *fiber.Ctx) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}

	ctx := c.UserContext()
	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Сессия ссылается на удалённого пользователя: для клиента
			// это мёртвая сессия, а не «сервер недоступен».
			return response.Error(c, fiber.StatusUnauthorized, "Session is no longer valid")
		}
		log.Printf("Me: find user %d: %v", userID, err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to load user")
	}

	return response.OK(c, fiber.Map{
		"id":       user.ID,
		"email":    user.Email,
		"is_admin": user.IsAdmin,
	})
}

// LogoutByRefresh завершает конкретную сессию по refresh-токену без
// требования живого access-токена. Нужен мобильному клиенту: access мог
// истечь, но refresh ещё позволяет корректно отозвать устройство.
// Токен передаётся в теле или в httpOnly-куке; чужой/неизвестный токен
// не раскрывается — ответ всегда одинаковый.
func (h *AuthHandler) LogoutByRefresh(c *fiber.Ctx) error {
	if !h.checkSameOrigin(c) {
		return response.Error(c, fiber.StatusForbidden, "Cross-origin request rejected")
	}
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := c.BodyParser(&req); err != nil && len(c.Body()) > 0 {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body")
	}
	refreshToken := strings.TrimSpace(req.RefreshToken)
	if refreshToken == "" {
		refreshToken = c.Cookies(middleware.CookieRefreshToken)
	}
	if refreshToken != "" {
		ctx := c.UserContext()
		record, err := h.refreshTokenDB.FindByToken(ctx, refreshToken)
		if err == nil {
			if record.DeviceID == "" {
				err = h.refreshTokenDB.DeleteByToken(ctx, refreshToken)
			} else {
				err = h.refreshTokenDB.DeleteByDeviceID(ctx, record.DeviceID, record.UserID)
			}
			if err != nil {
				log.Printf("logout-refresh: delete: %v", err)
				return response.Error(c, fiber.StatusInternalServerError, "Failed to logout")
			}
		}
	}
	h.clearSessionCookies(c)
	return response.OK(c, fiber.Map{"message": "Logged out successfully"})
}

// Logout revokes refresh tokens. If refresh_token_id is provided only that
// specific token is revoked; otherwise all tokens of the current user are
// deleted (full logout). Тело опционально: невалидный JSON приравнивается
// к отсутствующему телу — полный logout безопаснее, чем ошибка 400.
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	// Как и refresh, logout ставит/чистит куки: проверяем origin, чтобы
	// чужой сайт не мог разлогинить пользователя.
	if !h.checkSameOrigin(c) {
		return response.Error(c, fiber.StatusForbidden, "Cross-origin request rejected")
	}
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}

	var req struct {
		RefreshToken   string `json:"refresh_token"`
		RefreshTokenID *uint  `json:"refresh_token_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		log.Printf("Logout: invalid body, falling back to session logout: %v", err)
	}

	ctx := c.UserContext()
	refreshToken := strings.TrimSpace(req.RefreshToken)
	if refreshToken == "" {
		refreshToken = c.Cookies(middleware.CookieRefreshToken)
	}
	if req.RefreshTokenID != nil {
		if err := h.refreshTokenDB.DeleteByID(ctx, *req.RefreshTokenID, userID); err != nil {
			log.Printf("Logout: delete refresh token %d: %v", *req.RefreshTokenID, err)
			return response.Error(c, fiber.StatusInternalServerError, "Failed to logout")
		}
	} else if refreshToken != "" {
		// Выход с устройства удаляет только его сессии, а не все
		// устройства пользователя.
		record, err := h.refreshTokenDB.FindByToken(ctx, refreshToken)
		if err == nil && record.UserID == userID {
			if record.DeviceID == "" {
				if err := h.refreshTokenDB.DeleteByToken(ctx, refreshToken); err != nil {
					log.Printf("Logout: delete refresh token: %v", err)
					return response.Error(c, fiber.StatusInternalServerError, "Failed to logout")
				}
			} else if err := h.refreshTokenDB.DeleteByDeviceID(ctx, record.DeviceID, userID); err != nil {
				log.Printf("Logout: delete device: %v", err)
				return response.Error(c, fiber.StatusInternalServerError, "Failed to logout")
			}
		} else if err == nil {
			// Чужой токен: не удаляем (это уничтожило бы чужую сессию)
			// и не раскрываем факт существования. Ответ тот же, что при
			// успешном выходе.
			log.Printf("Logout: refresh token belongs to another user, ignoring")
		}
	} else {
		if err := h.refreshTokenDB.DeleteByUserID(ctx, userID); err != nil {
			log.Printf("Logout: delete refresh tokens: %v", err)
			return response.Error(c, fiber.StatusInternalServerError, "Failed to logout")
		}
	}

	h.clearSessionCookies(c)

	return response.OK(c, fiber.Map{"message": "Logged out successfully"})
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
	// Как и verify-code, выставляет сессионные куки на публичном роуте —
	// без проверки это второй вход для login CSRF.
	if !h.checkSameOrigin(c) {
		return response.Error(c, fiber.StatusForbidden, "Cross-origin request rejected")
	}

	// Веб-клиент присылает refresh-токен в httpOnly-куке и может вообще
	// не слать тело — куку читаем до разбора тела, иначе запрос без тела
	// упрётся в ошибку BodyParser и до куки дело не дойдёт.
	refreshToken := c.Cookies(middleware.CookieRefreshToken)
	if refreshToken == "" {
		var req RefreshRequest
		if err := c.BodyParser(&req); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "Invalid request body")
		}
		refreshToken = req.RefreshToken
	}
	if refreshToken == "" {
		return response.Error(c, fiber.StatusBadRequest, "Refresh token is required")
	}

	claims, err := h.jwtService.ValidateRefreshToken(refreshToken)
	if err != nil {
		return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired refresh token")
	}

	ctx := c.UserContext()

	user, err := h.userRepo.FindByID(ctx, claims.UserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired refresh token")
		}
		log.Printf("Refresh: find user %d: %v", claims.UserID, err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to load session")
	}

	// Запись refresh-токена нужна и для sid, и чтобы отличить неизвестный
	// токен (401) от временного сбоя БД (500, клиент не должен разлогиниться).
	record, err := h.refreshTokenDB.FindByToken(ctx, refreshToken)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("refresh token rejected: user=%d (unknown or expired)", user.ID)
			return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired refresh token")
		}
		log.Printf("Refresh: find token: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to load session")
	}
	if !record.ExpiresAt.After(time.Now()) {
		return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired refresh token")
	}

	// Новая пара сохраняет sid (device_id) сессии: signed stream URL
	// отзываются вместе с logout/revoke устройства.
	sessionID := claims.SessionID
	if record.DeviceID != "" {
		sessionID = record.DeviceID
	}
	accessToken, err := h.jwtService.GenerateAccessTokenForSession(user.ID, user.Email, sessionID)
	if err != nil {
		return response.Error(c, fiber.StatusInternalServerError, "Failed to generate tokens")
	}

	// Ротация идемпотентна: повторный refresh старым токеном в окне
	// перекрытия возвращает ту же пару замены, а не создаёт скрытую ветку.
	refreshExpiry := time.Duration(h.config.Auth.RefreshExpiry) * time.Hour
	issuedAt := time.Now().UTC().Truncate(time.Second)
	expiresAt := issuedAt.Add(refreshExpiry)
	candidateRefresh, err := h.jwtService.GenerateRotatedRefreshToken(
		user.ID, user.Email, sessionID, refreshToken, issuedAt, expiresAt,
	)
	if err != nil {
		return response.Error(c, fiber.StatusInternalServerError, "Failed to generate tokens")
	}
	replacement, alreadyRotated, err := h.refreshTokenDB.RotateTokenOnce(
		ctx, refreshToken, user.ID, candidateRefresh, issuedAt, expiresAt,
	)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Токен неизвестен: истекло окно перекрытия после ротации,
			// сессия отозвана или токен подделан. Семью сессий НЕ отзываем:
			// «неизвестный токен» слишком часто означает потерянный ответ
			// или старую копию приложения, и массовый разлогин всех устройств
			// бил бы по легитимным пользователям.
			log.Printf("refresh token rejected: user=%d (unknown or expired)", user.ID)
			return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired refresh token")
		}
		log.Printf("Failed to rotate refresh token: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to rotate session")
	}
	refreshOut := candidateRefresh
	if alreadyRotated {
		// Восстанавливаем ту же строку замены детерминированно из старого
		// токена и времени её создания — сырой токен в БД не хранится.
		refreshOut, err = h.jwtService.GenerateRotatedRefreshToken(
			user.ID, user.Email, sessionID, refreshToken,
			replacement.CreatedAt.UTC().Truncate(time.Second),
			replacement.ExpiresAt.UTC().Truncate(time.Second),
		)
		if err != nil || repository.HashRefreshToken(refreshOut) != replacement.Token {
			log.Printf("Refresh: reconstruct rotated token for user %d failed", user.ID)
			return response.Error(c, fiber.StatusInternalServerError, "Failed to rotate session")
		}
	}

	h.setSessionCookies(c, accessToken, refreshOut)

	return response.OK(c, fiber.Map{
		"token":         accessToken,
		"refresh_token": refreshOut,
	})
}
