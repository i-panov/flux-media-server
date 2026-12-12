package library

import (
	"context"
	"time"
)

type ScannerInterface interface {
	ScanPath(ctx context.Context, path string) error
	ScanAll(ctx context.Context) error
	// HandleFSEvents обрабатывает пачку событий файловой системы
	// (инкрементальная обработка: создание/изменение/удаление отдельных
	// файлов без полного прохода по библиотеке).
	HandleFSEvents(ctx context.Context, events []FSEvent)
	GetScanStatus(key string) *ScanStatus
}

type ScanStatus struct {
	Running   bool       `json:"running"`
	StartedAt *time.Time `json:"started_at,omitempty"`
	Error     string     `json:"last_error,omitempty"`
}

type StreamerInterface interface {
	IsPathAllowed(ctx context.Context, filePath string) (bool, error)
	ResolveStreamPath(ctx context.Context, filePath string) (allowed bool, resolvedPath string, err error)
}
