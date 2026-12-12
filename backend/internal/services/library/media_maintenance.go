package library

import (
	"context"
	"fmt"
	"sync"
	"time"

	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/services/svcutils"
)

type MaintenanceState struct {
	Running    bool      `json:"running"`
	Kind       string    `json:"kind,omitempty"`
	Generated  int       `json:"generated"`
	Failed     int       `json:"failed"`
	LastError  string    `json:"last_error,omitempty"`
	StartedAt  time.Time `json:"started_at,omitempty"`
	FinishedAt time.Time `json:"finished_at,omitempty"`
}

// MediaMaintenanceService запускает тяжёлые фоновые проходы по медиа из
// админки: превью и встроенные обложки. Одновременно — только один проход.
type MediaMaintenanceService struct {
	mu     sync.Mutex
	state  MaintenanceState
	media  repository.MediaRepository
	thumbs *ThumbnailService
	queue  *ThumbnailQueueService
	// cancel останавливает идущий проход, wg дожидается его горутины:
	// Shutdown не должен закрывать БД под работающим проходом.
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewMediaMaintenanceService(media repository.MediaRepository, thumbs *ThumbnailService, queue *ThumbnailQueueService) *MediaMaintenanceService {
	ctx, cancel := context.WithCancel(context.Background())
	return &MediaMaintenanceService{media: media, thumbs: thumbs, queue: queue, ctx: ctx, cancel: cancel}
}

func (s *MediaMaintenanceService) Status() MaintenanceState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Stop останавливает идущий проход и ждёт его горутины.
func (s *MediaMaintenanceService) Stop() {
	s.cancel()
	s.wg.Wait()
}

func (s *MediaMaintenanceService) start(kind string, run func(context.Context) (int, int, error)) bool {
	// Счётчик wg растёт под mu вместе с проверкой отмены: после Stop новый
	// проход не запускается, иначе wg.Add шёл бы параллельно с wg.Wait.
	s.mu.Lock()
	if s.state.Running || s.ctx.Err() != nil {
		s.mu.Unlock()
		return false
	}
	s.state = MaintenanceState{Running: true, Kind: kind, StartedAt: time.Now().UTC()}
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		// Паника роняла сервер, а проход навсегда оставался «выполняющимся».
		defer svcutils.RecoverPanic("media maintenance", func(any) { s.finish(0, 0, svcutils.ErrBackgroundPanic) })()
		generated, failed, runErr := run(s.ctx)
		s.finish(generated, failed, runErr)
	}()
	return true
}

func (s *MediaMaintenanceService) finish(generated, failed int, runErr error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Running = false
	s.state.Generated = generated
	s.state.Failed = failed
	switch {
	case runErr != nil:
		s.state.LastError = runErr.Error()
	case failed > 0:
		s.state.LastError = fmt.Sprintf("failed files: %d", failed)
	}
	s.state.FinishedAt = time.Now().UTC()
}

func (s *MediaMaintenanceService) StartThumbnails() bool {
	return s.start("thumbnails", func(ctx context.Context) (int, int, error) {
		if err := s.queue.EnqueueMissing(ctx, models.ThumbnailKindThumb); err != nil {
			return 0, 0, err
		}
		generated, failed := s.queue.Run(ctx, models.ThumbnailKindThumb)
		return generated, failed, nil
	})
}

func (s *MediaMaintenanceService) StartCovers() bool {
	return s.start("covers", func(ctx context.Context) (int, int, error) {
		if err := s.queue.EnqueueMissing(ctx, models.ThumbnailKindCover); err != nil {
			return 0, 0, err
		}
		generated, failed := s.queue.Run(ctx, models.ThumbnailKindCover)
		return generated, failed, nil
	})
}
