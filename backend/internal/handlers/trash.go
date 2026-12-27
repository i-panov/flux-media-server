package handlers

import (
	"context"
	"errors"
	"log"
	"os"

	"github.com/gofiber/fiber/v2"

	"flux/internal/middleware"
	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/response"
	"flux/internal/services"

	"gorm.io/gorm"
)

// TrashHandler — корзина: список, восстановление, снос навсегда.
// Медиа глобальные, коллекции — персональные (владение как везде).
type TrashHandler struct {
	mediaRepo repository.MediaRepository
	colRepo   repository.CollectionRepository
	streamer  services.StreamerInterface
	thumbSvc  *services.ThumbnailService
	subRepo   repository.SubtitleRepository
}

func NewTrashHandler(
	mediaRepo repository.MediaRepository,
	colRepo repository.CollectionRepository,
	streamer services.StreamerInterface,
	thumbSvc *services.ThumbnailService,
	subRepo repository.SubtitleRepository,
) *TrashHandler {
	return &TrashHandler{
		mediaRepo: mediaRepo,
		colRepo:   colRepo,
		streamer:  streamer,
		thumbSvc:  thumbSvc,
		subRepo:   subRepo,
	}
}

// trashListMaxLimit — потолок одной страницы корзины и размер страницы
// по умолчанию. Раньше список отдавался целиком: после массового удаления
// один запрос возвращал всю корзину.
const trashListMaxLimit = 1000

type TrashListResponse struct {
	Collections []models.Collection `json:"collections"`
	Media       []models.Media      `json:"media"`
	// Счётчики — по всей корзине, а не по странице: клиенту они нужны,
	// чтобы понять, что список обрезан.
	MediaTotal       int64 `json:"media_total"`
	CollectionsTotal int64 `json:"collections_total"`
}

// List отдаёт корзину плоским списком (вложенности внутри нет).
func (h *TrashHandler) List(c *fiber.Ctx) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}

	// limit/offset — как в остальных списках; некорректные значения дают
	// страницу по умолчанию (последние trashListMaxLimit удалений).
	limit, offset := response.ClampPageMax(
		c.QueryInt("limit", trashListMaxLimit), c.QueryInt("offset", 0),
		trashListMaxLimit, trashListMaxLimit)

	ctx := c.UserContext()
	cols, err := h.colRepo.TrashedCollections(ctx, userID, limit, offset)
	if err != nil {
		log.Printf("Trash list collections: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to fetch trash")
	}
	if cols == nil {
		cols = []models.Collection{}
	}
	media, err := h.mediaRepo.TrashedMedia(ctx, limit, offset)
	if err != nil {
		log.Printf("Trash list media: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to fetch trash")
	}
	if media == nil {
		media = []models.Media{}
	}
	// Счётчики — по всей корзине: по ним клиент видит, что страница
	// обрезана, и строит пагинацию.
	mediaTotal, err := h.mediaRepo.CountTrashed(ctx)
	if err != nil {
		log.Printf("Trash list media total: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to fetch trash")
	}
	collectionsTotal, err := h.colRepo.CountTrashed(ctx, userID)
	if err != nil {
		log.Printf("Trash list collections total: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to fetch trash")
	}

	return response.OK(c, TrashListResponse{
		Collections: cols, Media: media,
		MediaTotal: mediaTotal, CollectionsTotal: collectionsTotal,
	})
}

// RestoreMedia возвращает медиа из корзины. Файл всё время лежал
// на диске — пересканировать не нужно.
func (h *TrashHandler) RestoreMedia(c *fiber.Ctx) error {
	id, err := parseIDParam(c, "id")
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid media ID")
	}

	ctx := c.UserContext()
	media, err := h.mediaRepo.FindTrashedMedia(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, repository.ErrNotInTrash) {
			return response.Error(c, fiber.StatusNotFound, "Media not found in trash")
		}
		log.Printf("Trash restore media load: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to restore media")
	}
	// Restore без файла вернул бы в библиотеку заведомо битую запись.
	allowed, pathErr := h.streamer.IsPathAllowed(ctx, media.FilePath)
	if pathErr != nil {
		log.Printf("Trash restore: IsPathAllowed %s: %v", media.FilePath, pathErr)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to check media file")
	}
	if !allowed {
		return response.Error(c, fiber.StatusConflict, "Media file is unavailable")
	}
	info, statErr := os.Stat(media.FilePath)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			return response.Error(c, fiber.StatusConflict, "Media file is missing")
		}
		log.Printf("Trash restore: stat %s: %v", media.FilePath, statErr)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to check media file")
	}
	if info.IsDir() {
		return response.Error(c, fiber.StatusConflict, "Media file is not a file")
	}

	if err := h.mediaRepo.RestoreMedia(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, repository.ErrNotInTrash) {
			return response.Error(c, fiber.StatusNotFound, "Media not found in trash")
		}
		if errors.Is(err, repository.ErrPathConflict) {
			return response.Error(c, fiber.StatusConflict, "Live media already exists at this path")
		}
		log.Printf("Trash restore media: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to restore media")
	}

	return response.OK(c, fiber.Map{"message": "Media restored"})
}

// RestoreCollection возвращает поддерево из корзины; при недоступном
// родителе коллекция встаёт в корень.
func (h *TrashHandler) RestoreCollection(c *fiber.Ctx) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}

	id, err := parseIDParam(c, "id")
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid collection ID")
	}

	ctx := c.UserContext()
	if err := h.findTrashedCollection(c, userID, id); err != nil {
		return err
	}

	if err := h.colRepo.RestoreCollection(ctx, id); err != nil {
		log.Printf("Trash restore collection: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to restore collection")
	}

	return response.OK(c, fiber.Map{"message": "Collection restored"})
}

// PurgeMedia сносит медиа навсегда: строка (hard), связи каскадом,
// файл и обложки с диска — воскрешать нечего, место свободно.
func (h *TrashHandler) PurgeMedia(c *fiber.Ctx) error {
	id, err := parseIDParam(c, "id")
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid media ID")
	}

	ctx := c.UserContext()
	media, err := h.mediaRepo.FindTrashedMedia(ctx, id)
	if err != nil {
		return h.mapTrashError(c, err)
	}

	// Сначала файлы (включая сайдкары — их строки сносит каскад),
	// затем строка: в обратном порядке ListByMedia уже ничего не найдёт.
	h.removeMediaFiles(ctx, media)
	if err := h.mediaRepo.PurgeMedia(ctx, id); err != nil {
		log.Printf("Trash purge media: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to purge media")
	}

	return response.OK(c, fiber.Map{"message": "Media permanently deleted"})
}

// PurgeCollection сносит поддерево навсегда (элементы + строки).
// Файлов у коллекций нет — с диска стирать нечего.
func (h *TrashHandler) PurgeCollection(c *fiber.Ctx) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}

	id, err := parseIDParam(c, "id")
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid collection ID")
	}

	ctx := c.UserContext()
	if err := h.findTrashedCollection(c, userID, id); err != nil {
		return err
	}

	if err := h.colRepo.PurgeCollection(ctx, id); err != nil {
		log.Printf("Trash purge collection: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to purge collection")
	}

	return response.OK(c, fiber.Map{"message": "Collection permanently deleted"})
}

// Empty вычищает всю корзину: коллекции пользователя и все медиа.
// Батчами по 200: грузить всю корзину в память нельзя, а атомарность
// на файлы всё равно не распространяется (os.Remove вне транзакций).
// Ошибка батча прерывает очистку — уже снесённое не воскресает,
// остаток добирается повторным вызовом.
func (h *TrashHandler) Empty(c *fiber.Ctx) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}

	ctx := c.UserContext()
	for {
		cols, err := h.colRepo.TrashedCollections(ctx, userID, 200, 0)
		if err != nil {
			log.Printf("Trash empty collections: %v", err)
			return response.Error(c, fiber.StatusInternalServerError, "Failed to empty trash")
		}
		if len(cols) == 0 {
			break
		}
		for i := range cols {
			if err := h.colRepo.PurgeCollection(ctx, cols[i].ID); err != nil {
				log.Printf("Trash empty purge collection %d: %v", cols[i].ID, err)
				return response.Error(c, fiber.StatusInternalServerError, "Failed to empty trash")
			}
			if i >= 199 {
				break
			}
		}
	}

	for {
		media, err := h.mediaRepo.TrashedMedia(ctx, 200, 0)
		if err != nil {
			log.Printf("Trash empty media: %v", err)
			return response.Error(c, fiber.StatusInternalServerError, "Failed to empty trash")
		}
		if len(media) == 0 {
			break
		}
		for i := range media {
			// Файлы до строки (см. PurgeMedia): каскад сносит строки сабов.
			h.removeMediaFiles(ctx, &media[i])
			if err := h.mediaRepo.PurgeMedia(ctx, media[i].ID); err != nil {
				log.Printf("Trash empty purge media %d: %v", media[i].ID, err)
				return response.Error(c, fiber.StatusInternalServerError, "Failed to empty trash")
			}
		}
	}

	return response.OK(c, fiber.Map{"message": "Trash emptied"})
}

// Stats отдаёт живые счётчики поддерева коллекции для confirm-диалога
// («2 подколлекции и 24 файла» вместо слепого удаления).
func (h *TrashHandler) Stats(c *fiber.Ctx) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return response.Error(c, fiber.StatusUnauthorized, "Unauthorized")
	}

	id, err := parseIDParam(c, "id")
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid collection ID")
	}

	ctx := c.UserContext()
	col, err := h.colRepo.FindByID(ctx, id)
	if err != nil {
		return repoError(c, err, "Collection not found", "Failed to fetch collection")
	}
	if col.UserID != userID {
		// 404, как и остальные хендлеры коллекций: не раскрываем чужие ID.
		return response.Error(c, fiber.StatusNotFound, "Collection not found")
	}

	collections, items, err := h.colRepo.SubtreeStats(ctx, id)
	if err != nil {
		log.Printf("Trash stats: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to fetch stats")
	}

	return response.OK(c, fiber.Map{"subcollections": collections, "items": items})
}

// trashedMedia грузит trashed-строку медиа (живые сюда не попадают:
// purge и restore работают только с корзиной).
// findTrashedCollection проверяет, что коллекция в корзине пользователя.
func (h *TrashHandler) findTrashedCollection(c *fiber.Ctx, userID, id uint) error {
	_, err := h.colRepo.FindTrashedCollection(c.UserContext(), userID, id)
	if err != nil {
		return h.mapTrashError(c, err)
	}
	return nil
}

// mapTrashError переводит ошибки корзины в ответы: чужое и живое
// не различаем — везде 404, чтобы не раскрывать чужие данные.
func (h *TrashHandler) mapTrashError(c *fiber.Ctx, err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, repository.ErrNotInTrash) {
		return response.Error(c, fiber.StatusNotFound, "Not found in trash")
	}
	log.Printf("Trash: %v", err)
	return response.Error(c, fiber.StatusInternalServerError, "Trash operation failed")
}

// removeMediaFiles стирает файл, обложки и WebVTT-сайдкары — только
// внутри зарегистрированных библиотек (та же защита, что была в Delete).
// Строки сабов сносит FK-каскад, а файлы без этого вызова копились бы
// невидимыми для БД.
func (h *TrashHandler) removeMediaFiles(ctx context.Context, media *models.Media) {
	// AutoTrashed — запись убрал сканер из-за пропажи файла, а не
	// пользователь. К моменту purge файл мог вернуться (mount,
	// переименование), поэтому сам файл не удаляем. Сайдкары и превью
	// старой строки чистим: новая индексация создаст свои.
	if media.FilePath != "" && !media.AutoTrashed {
		if other, err := h.mediaRepo.FindByPathBasic(ctx, media.FilePath); err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				log.Printf("Trash purge: find path owner %s: %v", media.FilePath, err)
			}
		} else if other != nil && other.ID != 0 && other.ID != media.ID {
			// Путь уже принадлежит другой записи (замена файла): файл
			// удалять нельзя, иначе purge старой строки снесёт живые данные.
			log.Printf("Trash purge: keep %s — referenced by media %d", media.FilePath, other.ID)
		} else {
			allowed, err := h.streamer.IsPathAllowed(ctx, media.FilePath)
			if err != nil {
				log.Printf("Trash purge: IsPathAllowed %s: %v", media.FilePath, err)
			} else if !allowed {
				log.Printf("Trash purge: skip removing %s — outside registered libraries", media.FilePath)
			} else if err := os.Remove(media.FilePath); err != nil && !os.IsNotExist(err) {
				log.Printf("Trash purge: remove file %s: %v", media.FilePath, err)
			}
		}
	}
	if h.subRepo != nil {
		if subs, err := h.subRepo.ListByMedia(ctx, media.ID); err != nil {
			log.Printf("Trash purge: list subs %d: %v", media.ID, err)
		} else {
			for _, sub := range subs {
				// Та же проверка, что у медиа-файла: строка БД —
				// не доказательство безопасности пути.
				allowed, err := h.streamer.IsPathAllowed(ctx, sub.Path)
				if err != nil {
					log.Printf("Trash purge: IsPathAllowed %s: %v", sub.Path, err)
				} else if !allowed {
					log.Printf("Trash purge: skip removing %s — outside registered libraries", sub.Path)
				} else if err := os.Remove(sub.Path); err != nil && !os.IsNotExist(err) {
					log.Printf("Trash purge: remove subtitle %s: %v", sub.Path, err)
				}
			}
		}
	}
	if h.thumbSvc != nil {
		if thumbPath := h.thumbSvc.GetPath(media.ID); thumbPath != "" {
			if err := os.Remove(thumbPath); err != nil && !os.IsNotExist(err) {
				log.Printf("Trash purge: remove thumbnail %s: %v", thumbPath, err)
			}
		}
		h.thumbSvc.RemoveCovers(media.ID)
	}
}
