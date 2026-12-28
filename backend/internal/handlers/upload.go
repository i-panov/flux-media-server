package handlers

import (
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"

	"gorm.io/gorm"

	"flux/internal/config"
	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/response"
	"flux/internal/services"
	"flux/internal/services/library"
)

// UploadHandler handles file uploads.
type UploadHandler struct {
	mediaRepo  repository.MediaRepository
	queue      *services.UploadQueue
	transQueue TranscodeQueue
	mediaCfg   config.MediaConfig
	storageCfg config.StorageConfig
	config     UploadConfig
}

// UploadConfig holds upload-specific configuration.
type UploadConfig struct {
	MaxFileSize int64
}

// NewUploadHandler creates a new UploadHandler. Файл валидируется и
// сохраняется синхронно, обработка (хэш/ffprobe/превью) — в фоне через
// queue; thumbSvc передаётся внутрь очереди, хендлеру он не нужен.
// Видео уходят в карантин и нормализуются transQueue, аудио и картинки —
// старым путём через queue.
func NewUploadHandler(
	mediaRepo repository.MediaRepository,
	queue *services.UploadQueue,
	transQueue TranscodeQueue,
	mediaCfg config.MediaConfig,
	storageCfg config.StorageConfig,
	config UploadConfig,
) *UploadHandler {
	return &UploadHandler{
		mediaRepo:  mediaRepo,
		queue:      queue,
		transQueue: transQueue,
		mediaCfg:   mediaCfg,
		storageCfg: storageCfg,
		config:     config,
	}
}

// uploadSource — результат потокового разбора multipart: файл уже лежит
// во временном файле на диске, а не в памяти процесса.
type uploadSource struct {
	mediaType string
	force     bool
	filename  string
	size      int64
	tmpPath   string
}

func (u *uploadSource) cleanup() {
	if u != nil && u.tmpPath != "" {
		_ = os.Remove(u.tmpPath)
	}
}

// Upload handles multipart file upload. Файл валидируется и сохраняется
// синхронно; хэш, ffprobe и превью выполняются воркером очереди в фоне.
// Тело разбирается потоково (multipart.NewReader) и сразу пишется во
// временный файл — большой фильм не буферизуется целиком в памяти.
func (h *UploadHandler) Upload(c *fiber.Ctx) error {
	src, status, message := h.parseUpload(c)
	if status != 0 {
		return response.Error(c, status, message)
	}
	defer src.cleanup()

	filename, err := services.SanitizeFilename(src.filename)
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid filename")
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if !h.isAllowedExtension(ext) {
		return response.Error(c, fiber.StatusBadRequest, "File type not allowed: "+ext)
	}

	mediaType := models.MediaTypeVideo
	detected := services.DetermineMediaType(filename)
	if strings.TrimSpace(src.mediaType) == "" {
		mediaType = detected
	} else {
		mediaType = models.ParseMediaType(src.mediaType)
		if !mediaType.Valid() {
			return response.Error(c, fiber.StatusBadRequest, "Invalid media_type")
		}
		// Тип из формы обязан совпадать с расширением: иначе .mp4
		// оказывался бы в каталоге картинок с записью Type=image.
		if mediaType != detected {
			return response.Error(c, fiber.StatusBadRequest, "media_type does not match file extension")
		}
	}

	if mediaType == models.MediaTypeVideo {
		return h.uploadVideoStaged(c, src, filename)
	}
	destPath := h.mediaCfg.VideoPath
	switch mediaType {
	case models.MediaTypeVideo:
		destPath = h.mediaCfg.VideoPath
	case models.MediaTypeAudio:
		destPath = h.mediaCfg.AudioPath
	case models.MediaTypeImage:
		destPath = h.mediaCfg.ImagePath
	}
	if destPath == "" {
		return response.Error(c, fiber.StatusInternalServerError, "No path configured for media type: "+string(mediaType))
	}
	if err := os.MkdirAll(destPath, 0750); err != nil {
		log.Printf("upload: mkdir %s: %v", destPath, err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to create directory")
	}

	dstPath := filepath.Join(destPath, filename)
	if !services.IsSubPath(destPath, dstPath) {
		return response.Error(c, fiber.StatusBadRequest, "Invalid filename")
	}
	if _, err := os.Stat(dstPath); err == nil {
		existing, err := h.mediaRepo.FindByPathBasic(c.UserContext(), dstPath)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("upload: FindByPath %q: %q", dstPath, err)
			return response.Error(c, fiber.StatusInternalServerError, "Failed to check file")
		}
		if err == nil && existing != nil && existing.ID != 0 {
			if existing.DeletedAt.Valid {
				return response.Error(c, fiber.StatusConflict, "File exists in trash — restore it from trash")
			}
			return response.Error(c, fiber.StatusConflict, "File already exists")
		}
	}

	// O_EXCL + уникальное имя: параллельные загрузки не перезаписывают
	// друг друга и не удаляют файл активного задания.
	savedPath, release, saveErr := publishTempExclusive(src.tmpPath, destPath, filename)
	if saveErr != nil {
		log.Printf("upload: save file: %q", saveErr)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to save file")
	}
	var releaseOnce sync.Once
	releasePath := func() { releaseOnce.Do(release) }
	dstPath = savedPath
	filename = filepath.Base(dstPath)

	jobID, err := h.queue.Enqueue(services.UploadJobInput{
		FilePath:  dstPath,
		Filename:  filename,
		MediaType: mediaType,
		Force:     src.force,
		// Резерв пути снимается только после появления записи Media в
		// воркере (или терминального завершения задания), иначе сканер
		// мог проиндексировать файл раньше upload-очереди.
		Release: releasePath,
	})
	if err != nil {
		releasePath()
		log.Printf("upload: enqueue: %v", err)
		if rmErr := os.Remove(dstPath); rmErr != nil {
			log.Printf("upload: remove orphaned file %q: %q", dstPath, rmErr)
		}
		if errors.Is(err, services.ErrUploadQueueFull) {
			return response.Error(c, fiber.StatusTooManyRequests, "Upload queue is full")
		}
		return response.Error(c, fiber.StatusInternalServerError, "Failed to queue file")
	}

	return c.Status(fiber.StatusAccepted).JSON(response.SuccessResponse{Data: fiber.Map{"job_id": jobID, "job_type": "upload"}})
}

// parseUpload разбирает форму потоково (multipart.NewReader по
// RequestBodyStream) и сохраняет файл во временный файл. Если поток
// недоступен (например, тестовое приложение без StreamRequestBody),
// используется обычный MultipartForm — результат тот же.
func (h *UploadHandler) parseUpload(c *fiber.Ctx) (*uploadSource, int, string) {
	if err := os.MkdirAll(h.storageCfg.TempDir, 0750); err != nil {
		log.Printf("upload: mkdir temp %s: %v", h.storageCfg.TempDir, err)
		return nil, fiber.StatusInternalServerError, "Failed to create temp directory"
	}
	contentType := c.Get(fiber.HeaderContentType)
	mediaTypeHeader, params, ctErr := mime.ParseMediaType(contentType)
	stream := c.Context().RequestBodyStream()
	if stream != nil && ctErr == nil && mediaTypeHeader == "multipart/form-data" && params["boundary"] != "" {
		return h.parseUploadStream(stream, params["boundary"])
	}
	return h.parseUploadBuffered(c)
}

func (h *UploadHandler) parseUploadStream(stream io.Reader, boundary string) (*uploadSource, int, string) {
	src := &uploadSource{}
	reader := multipart.NewReader(stream, boundary)
	maxSize := h.config.MaxFileSize
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			src.cleanup()
			return nil, fiber.StatusBadRequest, "Invalid multipart form"
		}
		name := part.FormName()
		switch name {
		case "media_type", "force":
			value, readErr := io.ReadAll(io.LimitReader(part, 1024))
			_ = part.Close()
			if readErr != nil {
				src.cleanup()
				return nil, fiber.StatusBadRequest, "Invalid multipart form"
			}
			if name == "media_type" && src.mediaType == "" {
				src.mediaType = strings.TrimSpace(string(value))
			}
			if name == "force" {
				src.force, _ = strconv.ParseBool(strings.TrimSpace(string(value)))
			}
			continue
		case "file":
			// Берём первый файл; последующие вычитываем и игнорируем.
			if src.tmpPath != "" {
				_, _ = io.Copy(io.Discard, part)
				_ = part.Close()
				continue
			}
			filename := part.FileName()
			tmp, createErr := os.CreateTemp(h.storageCfg.TempDir, ".upload-*")
			if createErr != nil {
				_ = part.Close()
				src.cleanup()
				log.Printf("upload: temp file: %v", createErr)
				return nil, fiber.StatusInternalServerError, "Failed to save file"
			}
			written, copyErr := copyWithLimit(tmp, part, maxSize)
			closeErr := tmp.Close()
			_ = part.Close()
			if copyErr != nil {
				_ = os.Remove(tmp.Name())
				if errors.Is(copyErr, errUploadTooLarge) {
					return nil, fiber.StatusRequestEntityTooLarge, "File too large"
				}
				log.Printf("upload: stream copy: %v", copyErr)
				return nil, fiber.StatusBadRequest, "Failed to read upload"
			}
			if closeErr != nil {
				_ = os.Remove(tmp.Name())
				return nil, fiber.StatusInternalServerError, "Failed to save file"
			}
			src.tmpPath = tmp.Name()
			src.filename = filename
			src.size = written
			continue
		default:
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			continue
		}
	}
	if src.tmpPath == "" || src.filename == "" {
		src.cleanup()
		return nil, fiber.StatusBadRequest, "File is required"
	}
	if src.size == 0 {
		src.cleanup()
		return nil, fiber.StatusBadRequest, "File is empty"
	}
	return src, 0, ""
}

func (h *UploadHandler) parseUploadBuffered(c *fiber.Ctx) (*uploadSource, int, string) {
	form, err := c.MultipartForm()
	if err != nil {
		return nil, fiber.StatusBadRequest, "File is required"
	}
	files := form.File["file"]
	if len(files) == 0 {
		return nil, fiber.StatusBadRequest, "File is required"
	}
	fileHeader := files[0]
	if fileHeader.Size == 0 {
		return nil, fiber.StatusBadRequest, "File is empty"
	}
	if h.config.MaxFileSize > 0 && fileHeader.Size > h.config.MaxFileSize {
		return nil, fiber.StatusRequestEntityTooLarge, "File too large"
	}
	tmp, err := os.CreateTemp(h.storageCfg.TempDir, ".upload-*")
	if err != nil {
		return nil, fiber.StatusInternalServerError, "Failed to save file"
	}
	srcFile, err := fileHeader.Open()
	if err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return nil, fiber.StatusBadRequest, "File is required"
	}
	written, copyErr := copyWithLimit(tmp, srcFile, h.config.MaxFileSize)
	_ = srcFile.Close()
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp.Name())
		if errors.Is(copyErr, errUploadTooLarge) {
			return nil, fiber.StatusRequestEntityTooLarge, "File too large"
		}
		return nil, fiber.StatusInternalServerError, "Failed to save file"
	}
	force, _ := strconv.ParseBool(firstFormValue(form.Value, "force"))
	return &uploadSource{
		mediaType: firstFormValue(form.Value, "media_type"),
		force:     force,
		filename:  fileHeader.Filename,
		size:      written,
		tmpPath:   tmp.Name(),
	}, 0, ""
}

var errUploadTooLarge = errors.New("upload too large")

// copyWithLimit копирует поток в файл, не читая в память больше буфера.
func copyWithLimit(dst io.Writer, src io.Reader, maxSize int64) (int64, error) {
	var reader io.Reader = src
	if maxSize > 0 {
		reader = io.LimitReader(src, maxSize+1)
	}
	n, err := io.Copy(dst, reader)
	if err != nil {
		return n, err
	}
	if maxSize > 0 && n > maxSize {
		return n, errUploadTooLarge
	}
	return n, nil
}

// uploadVideoStaged принимает видео в карантин для нормализации. В отличие
// от аудио-пути, 409 за то же имя здесь нет: коллизии разруливаются
// уникальным именем, а настоящие дубли — асинхронным хэш-дедупом
// в воркере (файл уже на диске, синхронно хэшировать гигабайты нельзя).
func (h *UploadHandler) uploadVideoStaged(c *fiber.Ctx, src *uploadSource, filename string) error {
	if h.storageCfg.OriginalsDir == "" {
		return response.Error(c, fiber.StatusInternalServerError, "Originals directory is not configured")
	}
	if err := os.MkdirAll(h.storageCfg.OriginalsDir, 0750); err != nil {
		log.Printf("upload: mkdir %s: %v", h.storageCfg.OriginalsDir, err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to create directory")
	}
	if err := h.transQueue.EnsureSpaceForUpload(src.size); err != nil {
		if errors.Is(err, services.ErrInsufficientSpace) {
			return response.Error(c, fiber.StatusInsufficientStorage, "Not enough disk space for upload")
		}
		log.Printf("upload: space check: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to check disk space")
	}
	dstPath, release, err := publishTempExclusive(src.tmpPath, h.storageCfg.OriginalsDir, filename)
	if err != nil {
		if errors.Is(err, services.ErrDestinationExists) {
			return response.Error(c, fiber.StatusConflict, "Too many files with this name, rename and retry")
		}
		log.Printf("upload: save file: %q", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to save file")
	}
	defer release()
	filename = filepath.Base(dstPath)

	taskID, err := h.transQueue.Enqueue(dstPath, filename)
	if err != nil {
		log.Printf("upload: enqueue transcode: %v", err)
		if rmErr := os.Remove(dstPath); rmErr != nil {
			log.Printf("upload: remove orphaned file %q: %q", dstPath, rmErr)
		}
		return response.Error(c, fiber.StatusInternalServerError, "Failed to queue file")
	}
	return c.Status(fiber.StatusAccepted).JSON(response.SuccessResponse{Data: fiber.Map{"job_id": taskID, "job_type": "transcode"}})
}

// publishTempExclusive атомарно переносит временный файл в каталог под
// свободным именем без перезаписи: hardlink или O_EXCL-копия. Возвращает
// путь и функцию снятия резерва сканера (вызывающий держит её до конца
// обработки запроса).
func publishTempExclusive(tmpPath, dir, filename string) (string, func(), error) {
	ext := filepath.Ext(filename)
	base := strings.TrimSuffix(filename, ext)
	for i := 0; i < 1000; i++ {
		candidate := filename
		if i > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", base, i+1, ext)
		}
		full := filepath.Join(dir, candidate)
		release := library.ReservePublishingPath(full)
		if err := linkOrCopyExclusive(tmpPath, full); err != nil {
			release()
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", nil, err
		}
		return full, release, nil
	}
	return "", nil, fmt.Errorf("%w: %s", services.ErrDestinationExists, filename)
}

func linkOrCopyExclusive(tmpPath, dst string) error {
	if err := os.Link(tmpPath, dst); err == nil {
		return nil
	} else if errors.Is(err, os.ErrExist) {
		return err
	}
	src, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, src); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}

// saveUploadExclusive сохраняет загрузку под свободным именем:
// исходное, затем `base (2).ext`… Создание — O_EXCL, поэтому две
// параллельные загрузки не перезаписывают друг друга: вторая
// получает следующее имя. Исчерпание (1000 попыток) — ошибка,
// а не молчаливая перезапись существующего файла.
func saveUploadExclusive(c *fiber.Ctx, fileHeader *multipart.FileHeader, dir, filename string) (string, error) {
	ext := filepath.Ext(filename)
	base := strings.TrimSuffix(filename, ext)
	for i := 0; i < 1000; i++ {
		candidate := filename
		if i > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", base, i+1, ext)
		}
		full := filepath.Join(dir, candidate)
		if !services.IsSubPath(dir, full) {
			return "", fmt.Errorf("invalid filename: %s", filename)
		}
		out, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			if os.IsExist(err) {
				continue
			}
			return "", err
		}
		src, err := fileHeader.Open()
		if err != nil {
			out.Close()
			os.Remove(full)
			return "", err
		}
		_, copyErr := io.Copy(out, src)
		src.Close()
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil {
			os.Remove(full)
			if copyErr != nil {
				return "", copyErr
			}
			return "", closeErr
		}
		return full, nil
	}
	return "", fmt.Errorf("%w: %s", services.ErrDestinationExists, filename)
}

// UploadStatus returns the current status of an upload job.
// Задания нормализации (job_id из видео-загрузок) тоже резолвятся здесь:
// пространства ID могут пересекаться, поэтому сначала очередь загрузок
// (старое поведение — без изменений), затем транскод.
func (h *UploadHandler) UploadStatus(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil || id <= 0 {
		return response.Error(c, fiber.StatusBadRequest, "Invalid job ID")
	}

	status, ok := h.queue.Status(uint64(id))
	if !ok {
		if getter, has := h.transQueue.(interface {
			GetResult(uint64) (services.TranscodeJobStatus, bool, error)
		}); has {
			st, found, err := getter.GetResult(uint64(id))
			if err != nil {
				log.Printf("UploadStatus: transcode get: %v", err)
				return response.Error(c, fiber.StatusInternalServerError, "Failed to fetch job")
			}
			if found {
				return response.OK(c, transcodeStatusResponse(c, h.mediaRepo, id, st))
			}
		} else if st, ok := h.transQueue.Get(uint64(id)); ok {
			return response.OK(c, transcodeStatusResponse(c, h.mediaRepo, id, st))
		}
		return response.Error(c, fiber.StatusNotFound, "Upload job not found")
	}

	resp := fiber.Map{
		"id":       id,
		"job_type": "upload",
		"status":   status.Status,
		"error":    nil,
		"media":    nil,
	}
	if status.Error != "" {
		resp["error"] = status.Error
	}
	if status.Status == services.UploadJobDuplicate && status.DuplicateMediaID != 0 {
		resp["duplicate"] = fiber.Map{
			"id":    status.DuplicateMediaID,
			"title": status.DuplicateTitle,
		}
	}
	if status.Status == services.UploadJobDone && status.MediaID != 0 {
		media, err := h.mediaRepo.FindByID(c.UserContext(), status.MediaID)
		if err != nil {
			// Запись удалена отдельно (например, через DELETE /media/:id) —
			// отдаём media:null, это не сбой API.
			log.Printf("UploadStatus: FindByID %d: %v", status.MediaID, err)
		} else {
			resp["media"] = media
		}
	}
	return response.OK(c, resp)
}

// CancelUpload cancels a pending or in-flight upload job (204) and removes
// the file and media record. Finished jobs cannot be cancelled (409).
// Задания транскода отменяются тем же путём (fallback, как в статусе).
func (h *UploadHandler) CancelUpload(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil || id <= 0 {
		return response.Error(c, fiber.StatusBadRequest, "Invalid job ID")
	}

	switch err := h.queue.Cancel(uint64(id)); {
	case errors.Is(err, services.ErrUploadJobNotFound):
		switch err := h.transQueue.Cancel(uint64(id)); {
		case errors.Is(err, services.ErrTranscodeJobNotFound):
			return response.Error(c, fiber.StatusNotFound, "Upload job not found")
		case errors.Is(err, services.ErrTranscodeJobDone):
			return response.Error(c, fiber.StatusConflict, "Upload job already completed")
		case errors.Is(err, services.ErrTranscodeConflict):
			return response.Error(c, fiber.StatusConflict, "Upload job state changed, retry")
		case err != nil:
			log.Printf("CancelUpload: %v", err)
			return response.Error(c, fiber.StatusInternalServerError, "Failed to cancel upload job")
		}
		return c.SendStatus(fiber.StatusNoContent)
	case errors.Is(err, services.ErrUploadJobDone):
		return response.Error(c, fiber.StatusConflict, "Upload job already completed")
	case err != nil:
		log.Printf("CancelUpload: %v", err)
		return response.Error(c, fiber.StatusInternalServerError, "Failed to cancel upload job")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *UploadHandler) isAllowedExtension(ext string) bool {
	return services.IsAllowedExtension(ext)
}

// firstFormValue — значение первого поля multipart (пустая строка, если нет).
func firstFormValue(values map[string][]string, name string) string {
	if list := values[name]; len(list) > 0 {
		return list[0]
	}
	return ""
}
