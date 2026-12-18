package handlers

import (
	"errors"
	"log"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"flux/internal/middleware"
	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/response"
	"flux/internal/services"
)

// defaultMediaPageSize — размер страницы по умолчанию в списке медиа.
const defaultMediaPageSize = 20

type MediaHandler struct {
	mediaRepo    repository.MediaRepository
	streamer     services.StreamerInterface
	thumbSvc     *services.ThumbnailService
	streamSigner *services.StreamSigner
	userRepo     repository.UserRepository
	sessions     repository.RefreshTokenRepository
}

func NewMediaHandler(mediaRepo repository.MediaRepository, streamer services.StreamerInterface, thumbSvc *services.ThumbnailService, signer *services.StreamSigner, userRepo repository.UserRepository, sessions repository.RefreshTokenRepository) *MediaHandler {
	return &MediaHandler{
		mediaRepo:    mediaRepo,
		streamer:     streamer,
		thumbSvc:     thumbSvc,
		streamSigner: signer,
		userRepo:     userRepo,
		sessions:     sessions,
	}
}

// isValidMediaType возвращает true для пустой строки или валидного типа.
// Используется фильтром избранного: пустой тип означает «все типы».
func isValidMediaType(t string) bool {
	return t == "" || models.ParseMediaType(t).Valid()
}

func (h *MediaHandler) List(c *fiber.Ctx) error {
	var filters repository.MediaFilters

	if mediaType := c.Query("type"); mediaType != "" {
		mt := models.ParseMediaType(mediaType)
		if !mt.Valid() {
			return response.Error(c, fiber.StatusBadRequest, "invalid type")
		}
		filters.Type = mt
	}
	if year := c.Query("year"); year != "" {
		y, err := strconv.Atoi(year)
		if err != nil {
			return response.Error(c, fiber.StatusBadRequest, "invalid year")
		}
		filters.Year = y
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		filters.Q = q
	}
	if rawArtist := c.Query("artist_id"); rawArtist != "" {
		// 32 бита: ID — uint, а на 32-битной сборке uint64-значение
		// молча обрезалось бы и могло отдать чужого артиста.
		artistID, err := strconv.ParseUint(rawArtist, 10, 32)
		if err != nil || artistID == 0 {
			return response.Error(c, fiber.StatusBadRequest, "invalid artist_id")
		}
		filters.ArtistID = uint(artistID)
	}
	filters.IncludeEpisodes = c.QueryBool("include_episodes", false)
	filters.Format = strings.TrimSpace(c.Query("format"))
	filters.ExcludeFormat = strings.TrimSpace(c.Query("exclude_format"))
	if rawFormatTag := strings.TrimSpace(c.Query("format_tag_id")); rawFormatTag != "" {
		id, err := strconv.ParseUint(rawFormatTag, 10, 32)
		if err != nil || id == 0 {
			return response.Error(c, fiber.StatusBadRequest, "invalid format_tag_id")
		}
		filters.FormatTagID = uint(id)
	}
	if rawTags := strings.TrimSpace(c.Query("tag_ids")); rawTags != "" {
		for _, part := range strings.Split(rawTags, ",") {
			id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32)
			if err != nil || id == 0 {
				return response.Error(c, fiber.StatusBadRequest, "invalid tag_ids")
			}
			filters.TagIDs = append(filters.TagIDs, uint(id))
		}
	}
	// Порядок по id: по умолчанию старый (совместимо с прежним
	// поведением), sort=desc — новые сверху для мем-галереи.
	if sortOrder := c.Query("sort"); sortOrder != "" {
		switch sortOrder {
		case "asc":
			filters.SortDesc = false
		case "desc":
			filters.SortDesc = true
		default:
			return response.Error(c, fiber.StatusBadRequest, "invalid sort")
		}
	}

	limit, offset := response.ClampPage(c.QueryInt("limit", defaultMediaPageSize), c.QueryInt("offset", 0), defaultMediaPageSize)

	ctx := c.UserContext()
	media, total, err := h.mediaRepo.FindAll(ctx, filters, limit, offset)
	if err != nil {
		log.Printf("FindAll: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to fetch media")
	}
	if media == nil {
		media = []models.Media{}
	}

	// Признаки наличия превью/обложки — дешёвый stat по папкам, один раз
	// на весь запрос, как artistCoverIndex. Клиенты проверяют их вместо
	// thumbnail_url/cover_url (те хранят путь ФС или пустую строку).
	thumbIndex, coverIndex := h.mediaPreviewIndex(media)
	for i := range media {
		media[i].HasThumbnail = thumbIndex[media[i].ID]
		media[i].HasCover = coverIndex[media[i].ID]
	}

	return response.Paginated(c, media, total, limit, offset)
}

func (h *MediaHandler) Get(c *fiber.Ctx) error {
	id, err := parseIDParam(c, "id")
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid media ID")
	}

	ctx := c.UserContext()
	media, err := h.mediaRepo.FindByID(ctx, id)
	if err != nil {
		return repoError(c, err, "Media not found", "Failed to fetch media")
	}

	thumbIndex, coverIndex := h.mediaPreviewIndex([]models.Media{*media})
	media.HasThumbnail = thumbIndex[media.ID]
	media.HasCover = coverIndex[media.ID]

	return response.OK(c, media)
}

func (h *MediaHandler) CoverFromFrame(c *fiber.Ctx) error {
	id, err := parseIDParam(c, "id")
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid media ID")
	}
	media, err := h.mediaRepo.FindByID(c.UserContext(), id)
	if err != nil {
		return repoError(c, err, "Media not found", "Failed to fetch media")
	}
	if media.Type != models.MediaTypeVideo {
		return response.Error(c, fiber.StatusBadRequest, "Cover from frame is available only for video")
	}
	if h.thumbSvc.GenerateCoverFromFrame(c.UserContext(), media.ID, media.FilePath) == "" {
		return response.Error(c, fiber.StatusUnprocessableEntity, "Failed to generate cover from frame")
	}
	coverURL := models.CoverURL(media.ID)
	// Колонки cover_url больше нет: URL вычисляется из id, файл лежит на
	// диске в thumbnails/<id>_cover.<ext>.
	return response.OK(c, fiber.Map{"cover_url": coverURL})
}

func (h *MediaHandler) Delete(c *fiber.Ctx) error {
	id, err := parseIDParam(c, "id")
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid media ID")
	}

	ctx := c.UserContext()

	// Корзина: только флаг. Связи (избранное, прогресс, коллекции)
	// и файл целы — восстановление мгновенное. Навсегда — purge
	// в trash-хендлере (там же стирание файлов с диска).
	// Сам Delete отличает «записи нет или уже в корзине» — отдельный
	// запрос перед ним не нужен.
	if err := h.mediaRepo.Delete(ctx, id); err != nil {
		return repoError(c, err, "Media not found", "Failed to delete media")
	}

	return response.OK(c, fiber.Map{"message": "Media moved to trash"})
}

func (h *MediaHandler) CheckHash(c *fiber.Ctx) error {
	var req struct {
		Hash string `json:"hash"`
	}
	if err := c.BodyParser(&req); err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body")
	}
	if req.Hash == "" {
		return response.Error(c, fiber.StatusBadRequest, "Hash is required")
	}

	ctx := c.UserContext()
	existing, err := h.mediaRepo.FindByHash(ctx, req.Hash)
	if err != nil {
		// FindByHash возвращает не-nil пустую структуру вместе с
		// ErrRecordNotFound — проверять только existing != nil нельзя:
		// так любой новый файл отвечал «уже есть» (регрессия 759cf42).
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.OK(c, fiber.Map{"exists": false})
		}
		// Ошибка БД — это не "hash не найден": логируем и возвращаем 500,
		// чтобы клиент не принял сбой за отсутствие дубликата.
		log.Printf("CheckHash: FindByHash: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to check hash")
	}
	return response.OK(c, fiber.Map{
		"exists": true,
		// Корзина видна дедупу: клиент различит «уже в библиотеке»
		// и «лежит в корзине — предложи восстановить».
		"trashed": existing.DeletedAt.Valid,
		"media": fiber.Map{
			"id":    existing.ID,
			"title": existing.Title,
		},
	})
}

const maxStreamSignBatch = 8

type streamSignRequest struct {
	MediaIDs []uint `json:"media_ids"`
}

type signedStreamItem struct {
	MediaID   uint   `json:"media_id"`
	URL       string `json:"url"`
	ExpiresAt int64  `json:"expires_at"`
}

// SignStreams выдаёт краткоживущие signed URL для /api/stream/:id. URL не
// требует Authorization на запросах Range/префетча нативного плеера.
func (h *MediaHandler) SignStreams(c *fiber.Ctx) error {
	if h.streamSigner == nil {
		return response.Error(c, fiber.StatusServiceUnavailable, "Stream signing is not configured")
	}
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}
	sessionID, _ := middleware.GetSessionID(c)
	var req streamSignRequest
	if err := c.BodyParser(&req); err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body")
	}
	if len(req.MediaIDs) == 0 {
		return response.Error(c, fiber.StatusBadRequest, "media_ids is required")
	}
	if len(req.MediaIDs) > maxStreamSignBatch {
		return response.Error(c, fiber.StatusBadRequest, "too many media_ids")
	}
	seen := make(map[uint]bool, len(req.MediaIDs))
	ids := make([]uint, 0, len(req.MediaIDs))
	for _, id := range req.MediaIDs {
		if id == 0 {
			return response.Error(c, fiber.StatusBadRequest, "invalid media id")
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	found, err := h.mediaRepo.FindByIDs(c.UserContext(), ids)
	if err != nil {
		log.Printf("SignStreams: FindByIDs: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to fetch media")
	}
	byID := make(map[uint]models.Media, len(found))
	for _, media := range found {
		byID[media.ID] = media
	}
	items := make([]signedStreamItem, 0, len(ids))
	for _, id := range ids {
		media, ok := byID[id]
		if !ok {
			continue
		}
		exp, sig := h.streamSigner.Sign(userID, sessionID, media.ID, media.Duration)
		q := url.Values{}
		q.Set("uid", strconv.FormatUint(uint64(userID), 10))
		if sessionID != "" {
			q.Set("sid", sessionID)
		}
		q.Set("exp", strconv.FormatInt(exp, 10))
		q.Set("sig", sig)
		items = append(items, signedStreamItem{
			MediaID:   media.ID,
			URL:       "/api/stream/" + strconv.FormatUint(uint64(media.ID), 10) + "?" + q.Encode(),
			ExpiresAt: exp,
		})
	}
	return response.OK(c, fiber.Map{"items": items})
}

// SignedStream отдаёт файл по stateless-подписи (без Bearer-заголовка).
func (h *MediaHandler) SignedStream(c *fiber.Ctx) error {
	id, err := parseIDParam(c, "id")
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid media ID")
	}
	if h.streamSigner == nil {
		return response.Error(c, fiber.StatusServiceUnavailable, "Stream signing is not configured")
	}
	rawUID := strings.TrimSpace(c.Query("uid"))
	rawExp := strings.TrimSpace(c.Query("exp"))
	sig := strings.TrimSpace(c.Query("sig"))
	sessionID := strings.TrimSpace(c.Query("sid"))
	if rawUID == "" || rawExp == "" || sig == "" {
		return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired stream token")
	}
	uid, err := strconv.ParseUint(rawUID, 10, 32)
	if err != nil || uid == 0 {
		return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired stream token")
	}
	exp, err := strconv.ParseInt(rawExp, 10, 64)
	if err != nil || !h.streamSigner.Verify(uint(uid), sessionID, id, exp, sig) {
		return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired stream token")
	}
	// Удалённый пользователь не должен сохранять доступ по ранее выданной
	// ссылке до exp: проверяем, что uid ещё существует.
	if h.userRepo != nil {
		if _, err := h.userRepo.FindByID(c.UserContext(), uint(uid)); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired stream token")
			}
			log.Printf("SignedStream: FindByID user %d: %v", uid, err)
			return response.Error(c, fiber.StatusInternalServerError, "Failed to verify stream token")
		}
	}
	// Logout/revoke устройства удаляет refresh-сессии; ссылка с sid
	// перестаёт работать сразу, не дожидаясь exp. Токены старого формата
	// без sid остаются привязаны только к существованию пользователя.
	if sessionID != "" {
		if h.sessions == nil {
			return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired stream token")
		}
		active, err := h.sessions.HasActiveDeviceSession(c.UserContext(), uint(uid), sessionID)
		if err != nil {
			log.Printf("SignedStream: HasActiveDeviceSession user %d: %v", uid, err)
			return response.Error(c, fiber.StatusInternalServerError, "Failed to verify stream token")
		}
		if !active {
			return response.Error(c, fiber.StatusUnauthorized, "Invalid or expired stream token")
		}
	}
	return h.serveStream(c, id)
}

func (h *MediaHandler) Stream(c *fiber.Ctx) error {
	id, err := parseIDParam(c, "id")
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid media ID")
	}
	return h.serveStream(c, id)
}

func (h *MediaHandler) serveStream(c *fiber.Ctx, id uint) error {
	ctx := c.UserContext()
	media, err := h.mediaRepo.FindByID(ctx, id)
	if err != nil {
		return repoError(c, err, "Media not found", "Failed to fetch media")
	}

	// Разрешаем путь один раз и стримим ИМЕННО проверенный (резолвнутый)
	// путь: это закрывает TOCTOU-окно, где файл мог быть подменён между
	// проверкой и SendFile (например, через симлинк).
	allowed, resolvedPath, err := h.streamer.ResolveStreamPath(ctx, media.FilePath)
	if err != nil {
		log.Printf("Stream: ResolveStreamPath %s: %v", media.FilePath, err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to validate file path")
	}
	if !allowed {
		return response.Error(c, fiber.StatusForbidden, "Access denied")
	}

	c.Set("Content-Type", services.MimeTypeByExt(strings.ToLower(filepath.Ext(resolvedPath))))

	// SendFile передаёт путь в fasthttp как request URI, а тот декодирует
	// percent-escapes: сырой путь с `%20`/`#`/`?` превратился бы в другое
	// имя файла. Экранируем файловый путь в корректный URI-путь.
	// SendFile сам возвращает 404 (fiber.Error) для отсутствующего файла.
	// Отдельный os.Stat не нужен — он давал бы лишний системный вызов,
	// а fasthttp всё равно проверяет файл при отправке.
	if err := c.SendFile((&url.URL{Path: resolvedPath}).EscapedPath()); err != nil {
		var fiberErr *fiber.Error
		if errors.As(err, &fiberErr) && fiberErr.Code == fiber.StatusNotFound {
			// Не возвращаем текст ошибки SendFile — он содержит путь ФС.
			return response.Error(c, fiber.StatusNotFound, "File not found")
		}
		log.Printf("Stream: SendFile %s: %v", resolvedPath, err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to stream file")
	}

	// Счётчик стартов для админской чистки оригиналов: только успешная
	// отдача с начала (Range — сики/ретраи плеера). Ошибка записи стрим
	// не роняет — только лог.
	if c.Get("Range") == "" {
		if err := h.mediaRepo.IncrementViews(ctx, id); err != nil {
			log.Printf("Stream: increment views %d: %v", id, err)
		}
	}
	return nil
}

// maxBulkIDs — потолок числа ID в /api/media/bulk (DoS-защита).
const maxBulkIDs = 100

// Bulk возвращает медиа по списку ID из query-параметра ids=1,2,3.
func (h *MediaHandler) Bulk(c *fiber.Ctx) error {
	raw := c.Query("ids")
	if strings.TrimSpace(raw) == "" {
		return response.Error(c, fiber.StatusBadRequest, "ids parameter is required")
	}

	parts := strings.Split(raw, ",")
	if len(parts) > maxBulkIDs {
		return response.Error(c, fiber.StatusBadRequest, "too many ids (max "+strconv.Itoa(maxBulkIDs)+")")
	}

	seen := make(map[uint]struct{}, len(parts))
	ids := make([]uint, 0, len(parts))
	for _, p := range parts {
		id, err := strconv.ParseUint(strings.TrimSpace(p), 10, 32)
		if err != nil || id == 0 || id > uint64(^uint32(0)) {
			return response.Error(c, fiber.StatusBadRequest, "invalid id in ids parameter")
		}
		u := uint(id)
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		ids = append(ids, u)
	}

	media, err := h.mediaRepo.FindByIDs(c.UserContext(), ids)
	if err != nil {
		log.Printf("FindByIDs: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to fetch media")
	}
	if media == nil {
		media = []models.Media{}
	}
	return response.OK(c, fiber.Map{"items": media})
}

// mediaPreviewIndex за один проход по папкам превью и обложек строит
// множества ID, у которых есть файл. Аналог artistCoverIndex — один readdir
// на запрос вместо stat на каждый элемент.
func (h *MediaHandler) mediaPreviewIndex(media []models.Media) (map[uint]bool, map[uint]bool) {
	thumbIndex := make(map[uint]bool, len(media))
	coverIndex := make(map[uint]bool, len(media))
	if h.thumbSvc == nil {
		return thumbIndex, coverIndex
	}
	// Превью: <id>.jpg
	if matches, err := filepath.Glob(filepath.Join(h.thumbSvc.ThumbnailsDir(), "*.jpg")); err == nil {
		for _, m := range matches {
			if id, ok := parseMediaIDFromFilename(filepath.Base(m), ".jpg"); ok {
				thumbIndex[id] = true
			}
		}
	}
	// Обложки: <id>_cover.{jpg,png,webp,gif}
	for _, ext := range []string{".jpg", ".png", ".webp", ".gif"} {
		if matches, err := filepath.Glob(filepath.Join(h.thumbSvc.ThumbnailsDir(), "*_cover"+ext)); err == nil {
			for _, m := range matches {
				base := strings.TrimSuffix(filepath.Base(m), ext)
				idStr := strings.TrimSuffix(base, "_cover")
				if id, err := strconv.ParseUint(idStr, 10, 32); err == nil && id > 0 {
					coverIndex[uint(id)] = true
				}
			}
		}
	}
	return thumbIndex, coverIndex
}

func parseMediaIDFromFilename(name, ext string) (uint, bool) {
	idStr := strings.TrimSuffix(name, ext)
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil || id == 0 {
		return 0, false
	}
	return uint(id), true
}
