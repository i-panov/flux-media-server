package library

import (
	"context"

	"flux/internal/config"
)

type StreamerService struct {
	mediaPaths []config.MediaPath
}

func NewStreamerService(cfg *config.Config) *StreamerService {
	return &StreamerService{mediaPaths: cfg.Media.MediaPaths()}
}

func (s *StreamerService) IsPathAllowed(ctx context.Context, filePath string) (bool, error) {
	allowed, _, err := s.resolveAllowedPath(ctx, filePath)
	return allowed, err
}

// ResolveStreamPath проверяет filePath на принадлежность зарегистрированным
// медиа-путям и возвращает резолвнутый (без символьных ссылок) путь, который
// фактически был проверен. HTTP-слой отсутствует: вызовов c.ServeFile/SendFile
// здесь нет — этим занимается хендлер, который и маппит ошибки на статусы.
// Возвращает resolvedPath даже при allowed=false: он нужен только когда
// allowed=true (безопасность: разрешено отдавать исключительно проверенный
// путь, иначе клиент мог бы подменить файл в TOCTOU-окне).
func (s *StreamerService) ResolveStreamPath(ctx context.Context, filePath string) (bool, string, error) {
	return s.resolveAllowedPath(ctx, filePath)
}
func (s *StreamerService) resolveAllowedPath(ctx context.Context, filePath string) (bool, string, error) {
	_ = ctx
	roots := make([]string, 0, len(s.mediaPaths))
	for _, mp := range s.mediaPaths {
		if mp.Path != "" {
			roots = append(roots, mp.Path)
		}
	}
	// Файл может ещё не существовать (прогрев/проверка до создания) —
	// нестрогий вариант, как было: fallback на абсолютный путь.
	resolved, allowed, err := ResolveWithinRoots(filePath, roots, false)
	return allowed, resolved, err
}

// MimeTypeByExt returns the MIME type for known media file extensions.
func MimeTypeByExt(ext string) string {
	switch ext {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mkv":
		return "video/x-matroska"
	case ".avi":
		return "video/x-msvideo"
	case ".mov":
		return "video/quicktime"
	case ".wmv":
		return "video/x-ms-wmv"
	case ".webm":
		return "video/webm"
	case ".flv":
		return "video/x-flv"
	case ".ts":
		return "video/mp2t"
	case ".mp3":
		return "audio/mpeg"
	case ".flac":
		return "audio/flac"
	case ".ogg", ".oga":
		return "audio/ogg"
	case ".m4a":
		return "audio/mp4"
	case ".aac":
		return "audio/aac"
	case ".wav":
		return "audio/wav"
	case ".opus":
		return "audio/opus"
	case ".wma":
		return "audio/x-ms-wma"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	default:
		return "application/octet-stream"
	}
}
