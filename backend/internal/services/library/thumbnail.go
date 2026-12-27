package library

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/vansante/go-ffprobe.v2"
)

// ThumbnailService generates and serves thumbnails for media files.
type ThumbnailService struct {
	thumbnailsDir string
}

// NewThumbnailService creates a new ThumbnailService.
func NewThumbnailService(thumbnailsDir string) *ThumbnailService {
	return &ThumbnailService{thumbnailsDir: thumbnailsDir}
}

// ThumbnailsDir возвращает каталог превью/обложек (нужен хендлерам для
// дешёвого признака наличия файла).
func (s *ThumbnailService) ThumbnailsDir() string { return s.thumbnailsDir }

// Generate creates a thumbnail for the given media file.
// For video: extracts a frame using ffmpeg.
// For audio: does nothing — the frontend shows a programmatic placeholder.
// Returns the path to the generated thumbnail, or empty string on failure.
func (s *ThumbnailService) Generate(mediaID uint, filePath string) string {
	return s.GenerateWithContext(context.Background(), mediaID, filePath)
}

// GenerateWithContext — то же, что Generate, но с учётом отмены контекста
// (используется сканером; ffmpeg убивается через CommandContext).
func (s *ThumbnailService) GenerateWithContext(ctx context.Context, mediaID uint, filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch {
	case videoExtensions[ext]:
		return s.generateVideoThumbnail(ctx, mediaID, filePath)
	case imageExtensions[ext]:
		return s.generateImageThumbnail(ctx, mediaID, filePath)
	default:
		return ""
	}
}

// ExtractCover extracts embedded album art from audio or video files.
// Returns the path to the extracted cover, or empty string on failure.
func (s *ThumbnailService) ExtractCover(mediaID uint, filePath string) string {
	return s.ExtractCoverContext(context.Background(), mediaID, filePath)
}

// ExtractCoverContext — то же, что ExtractCover, но с учётом отмены контекста.
func (s *ThumbnailService) ExtractCoverContext(ctx context.Context, mediaID uint, filePath string) string {
	return s.extractEmbeddedArt(ctx, mediaID, filePath)
}

// GetCoverPath returns the cover path for a media ID.
func (s *ThumbnailService) GetCoverPath(mediaID uint) string {
	return filepath.Join(s.thumbnailsDir, fmt.Sprintf("%d_cover.jpg", mediaID))
}

// CoverPathForExt возвращает путь к обложке с заданным расширением.
// Используется UploadCover для сохранения файла с фактическим форматом.
func (s *ThumbnailService) CoverPathForExt(mediaID uint, ext string) string {
	return filepath.Join(s.thumbnailsDir, fmt.Sprintf("%d_cover%s", mediaID, ext))
}

// FindCoverPath возвращает путь к существующей обложке (jpg/png/webp/gif)
// или пустую строку, если обложки нет.
func (s *ThumbnailService) FindCoverPath(mediaID uint) string {
	for _, ext := range []string{".jpg", ".png", ".webp", ".gif"} {
		p := s.CoverPathForExt(mediaID, ext)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// RemoveCovers удаляет все файлы обложек для mediaID (все известные форматы).
func (s *ThumbnailService) RemoveCovers(mediaID uint) {
	for _, ext := range []string{".jpg", ".png", ".webp", ".gif"} {
		p := s.CoverPathForExt(mediaID, ext)
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			log.Printf("thumb: remove cover %s: %v", p, err)
		}
	}
}

// RemoveThumbnail удаляет превью mediaID. Нужно, когда запись отбракована
// как похожий мем и файл превью больше не нужен.
func (s *ThumbnailService) RemoveThumbnail(mediaID uint) {
	if err := os.Remove(s.GetPath(mediaID)); err != nil && !os.IsNotExist(err) {
		log.Printf("thumb: remove thumb %s: %v", s.GetPath(mediaID), err)
	}
}

// GetPath returns the thumbnail path for a media ID.
func (s *ThumbnailService) GetPath(mediaID uint) string {
	return filepath.Join(s.thumbnailsDir, fmt.Sprintf("%d.jpg", mediaID))
}

// Exists checks if a thumbnail exists for the given media ID.
func (s *ThumbnailService) Exists(mediaID uint) bool {
	_, err := os.Stat(s.GetPath(mediaID))
	return err == nil
}

// tempThumbPath создаёт временный файл в каталоге превью. ffmpeg пишет
// туда, а финальный файл заменяется atomic rename — сбой не портит старое
// превью и не оставляет частичный файл под боевым именем.
func (s *ThumbnailService) tempThumbPath(mediaID uint, kind string) (string, error) {
	// Суффикс .jpg обязателен: ffmpeg выбирает муксер по расширению,
	// и на .tmp падает с «Unable to find a suitable output format».
	f, err := os.CreateTemp(s.thumbnailsDir, fmt.Sprintf("%d-%s-*.jpg", mediaID, kind))
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := f.Chmod(0o644); err != nil {
		os.Remove(name)
		return "", err
	}
	if closeErr := f.Close(); closeErr != nil {
		os.Remove(name)
		return "", closeErr
	}
	return name, nil
}

// generateVideoThumbnail extracts a frame from a video using ffmpeg.
// Кадр берётся на отметке min(10 секунд, 10% длительности): для коротких
// роликов фиксированная -ss 10 уезжала бы в конец или за границы.
func (s *ThumbnailService) generateVideoThumbnail(ctx context.Context, mediaID uint, filePath string) string {
	outPath := s.GetPath(mediaID)

	// Ensure thumbnails directory exists.
	if err := os.MkdirAll(s.thumbnailsDir, 0750); err != nil {
		log.Printf("thumb: mkdir %s: %v", s.thumbnailsDir, err)
		return ""
	}
	tmpPath, err := s.tempThumbPath(mediaID, "video")
	if err != nil {
		log.Printf("thumb: temp for %d: %v", mediaID, err)
		return ""
	}
	defer os.Remove(tmpPath)

	ss := "10"
	if dur := probeDuration(ctx, filePath); dur > 0 {
		if tenth := dur * 0.1; tenth < 10 {
			ss = fmt.Sprintf("%.2f", tenth)
		}
	}

	// Use a timeout so one broken/corrupt file cannot hang the whole scan.
	cmdCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, "ffmpeg",
		"-protocol_whitelist", "file",
		"-ss", ss,
		"-i", filePath,
		"-vframes", "1",
		"-q:v", "2",
		"-y",
		tmpPath,
	)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		log.Printf("thumb: ffmpeg for %s: %v: %s", filePath, err, stderr.String())
		return ""
	}

	if err := os.Rename(tmpPath, outPath); err != nil {
		log.Printf("thumb: commit %s: %v", outPath, err)
		return ""
	}
	return outPath
}

// imageThumbMaxSide — длинная сторона превью мема. 512 px хватает
// квадратной плитке на retina-экране и не тянет из сети оригинал.
const imageThumbMaxSide = 512

// generateImageThumbnail делает JPEG-превью картинки: вписывает её в
// квадрат 512×512 без апскейла, сохраняя пропорции. Для GIF берётся
// первый кадр.
func (s *ThumbnailService) generateImageThumbnail(ctx context.Context, mediaID uint, filePath string) string {
	outPath := s.GetPath(mediaID)

	if err := os.MkdirAll(s.thumbnailsDir, 0750); err != nil {
		log.Printf("thumb: mkdir %s: %v", s.thumbnailsDir, err)
		return ""
	}
	tmpPath, err := s.tempThumbPath(mediaID, "image")
	if err != nil {
		log.Printf("thumb: temp for %d: %v", mediaID, err)
		return ""
	}
	defer os.Remove(tmpPath)

	// Один битый файл не должен подвешивать скан.
	cmdCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	scale := fmt.Sprintf(
		"scale=w='min(%d,iw)':h='min(%d,ih)':force_original_aspect_ratio=decrease",
		imageThumbMaxSide, imageThumbMaxSide,
	)
	cmd := exec.CommandContext(cmdCtx, "ffmpeg",
		"-protocol_whitelist", "file",
		"-i", filePath,
		"-vf", scale,
		"-frames:v", "1",
		"-q:v", "3",
		"-y",
		tmpPath,
	)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		log.Printf("thumb: ffmpeg image for %s: %v: %s", filePath, err, stderr.String())
		return ""
	}

	if err := os.Rename(tmpPath, outPath); err != nil {
		log.Printf("thumb: commit image %s: %v", outPath, err)
		return ""
	}
	return outPath
}

// probeDuration возвращает длительность видео в секундах (0 при ошибке).
func probeDuration(ctx context.Context, filePath string) float64 {
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	data, err := ffprobe.ProbeURL(probeCtx, filePath)
	if err != nil {
		log.Printf("thumb: ffprobe duration for %s: %v", filePath, err)
		return 0
	}
	return data.Format.Duration().Seconds()
}

// extractEmbeddedArt extracts embedded album art using ffmpeg.
func (s *ThumbnailService) extractEmbeddedArt(ctx context.Context, mediaID uint, filePath string) string {
	// Формат обложки заранее неизвестен (jpg/png/webp/gif), поэтому
	// извлекаем во временный файл и переименовываем по фактическому
	// формату — FindCoverPath поддерживает все варианты.
	// Ensure thumbnails directory exists.
	if err := os.MkdirAll(s.thumbnailsDir, 0750); err != nil {
		log.Printf("thumb: mkdir %s: %v", s.thumbnailsDir, err)
		return ""
	}
	tmpPath, err := s.tempThumbPath(mediaID, "cover")
	if err != nil {
		log.Printf("thumb: temp cover for %d: %v", mediaID, err)
		return ""
	}
	defer os.Remove(tmpPath)

	// Use a timeout so a hung ffmpeg cannot block the worker indefinitely.
	cmdCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, "ffmpeg",
		"-protocol_whitelist", "file",
		"-i", filePath,
		"-an", "-vcodec", "copy",
		"-y", tmpPath,
	)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		log.Printf("thumb: extract art from %s: %v: %s", filePath, err, stderr.String())
		return ""
	}

	final := s.CoverPathForExt(mediaID, detectImageFormat(tmpPath))
	if err := os.Rename(tmpPath, final); err != nil {
		log.Printf("thumb: commit cover %s: %v", final, err)
		return ""
	}
	// Старые копии с другим расширением — только после успешного commit.
	for _, ext := range []string{".jpg", ".png", ".webp", ".gif"} {
		old := s.CoverPathForExt(mediaID, ext)
		if old != final {
			_ = os.Remove(old)
		}
	}
	return final
}

// ImageExtBySignature определяет формат изображения по началу файла:
// ".jpg", ".png", ".webp", ".gif" или "" для неизвестного/обрезанного
// заголовка. Единственный определитель формата: им пользуются и загрузка
// обложек в хендлере, и выбор расширения для файла превью.
func ImageExtBySignature(head []byte) string {
	switch {
	case len(head) >= 3 && head[0] == 0xFF && head[1] == 0xD8 && head[2] == 0xFF:
		return ".jpg"
	case len(head) >= 8 && string(head[:8]) == "\x89PNG\r\n\x1a\n":
		return ".png"
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return ".webp"
	case len(head) >= 6 && string(head[:3]) == "GIF" && head[3] == '8':
		return ".gif"
	default:
		return ""
	}
}

// detectImageFormat определяет формат файла превью по сигнатуре.
// Неизвестное считается JPEG: это формат, в котором их генерирует ffmpeg.
func detectImageFormat(path string) string {
	// #nosec G304 -- путь превью строится из mediaID, не из запроса.
	f, err := os.Open(path)
	if err != nil {
		return ".jpg"
	}
	defer f.Close()

	head := make([]byte, 12)
	n, _ := io.ReadFull(f, head)
	if ext := ImageExtBySignature(head[:n]); ext != "" {
		return ext
	}
	return ".jpg"
}

// GenerateCoverFromFrame делает обложку из кадра видео: генерирует
// обычное превью и копирует его в cover-файл. Используется только по
// явному действию админа, поэтому существующую обложку может заменить.
func (s *ThumbnailService) GenerateCoverFromFrame(ctx context.Context, mediaID uint, filePath string) string {
	if s.GenerateWithContext(ctx, mediaID, filePath) == "" {
		return ""
	}
	data, err := os.ReadFile(s.GetPath(mediaID))
	if err != nil {
		log.Printf("thumb: read frame for cover %d: %v", mediaID, err)
		return ""
	}
	final := s.CoverPathForExt(mediaID, ".jpg")
	tmp, err := os.CreateTemp(s.thumbnailsDir, fmt.Sprintf("%d-coverframe-*.jpg", mediaID))
	if err != nil {
		log.Printf("thumb: temp cover from frame %d: %v", mediaID, err)
		return ""
	}
	tmpName := tmp.Name()
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return ""
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return ""
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return ""
	}
	if err := os.Rename(tmpName, final); err != nil {
		_ = os.Remove(tmpName)
		log.Printf("thumb: commit cover from frame %d: %v", mediaID, err)
		return ""
	}
	for _, ext := range []string{".png", ".webp", ".gif"} {
		_ = os.Remove(s.CoverPathForExt(mediaID, ext))
	}
	return final
}
