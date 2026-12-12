package app

import (
	"context"
	"log"
	"sync"
	"time"

	"flux/internal/config"
	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/services"
)

// Фоновые работники: watcher, сканы, чистка auth-токенов, заливка
// dimensions и очередь миниатюр.

// refreshTokensPurgeInterval — периодичность очистки истёкших refresh-токенов
// и запросов device-входа. var, а не const: тесты сокращают интервал.
var refreshTokensPurgeInterval = 24 * time.Hour

// backgroundDeps — входы фоновой секции New: всё, что нужно watcher'у,
// сканам и backfill-проходам. backgroundWorkers приходит из opts New.
type backgroundDeps struct {
	cfg               *config.Config
	watcher           *services.WatcherService
	scanner           *services.ScannerService
	refreshTokens     *repository.RefreshTokenStore
	deviceAuths       *repository.DeviceAuthStore
	media             *repository.MediaStore
	thumbnailQueue    *services.ThumbnailQueueService
	backgroundWorkers bool
}

// backgroundHandles — дескрипторы фоновых работников для App/Shutdown.
type backgroundHandles struct {
	scanCancelFn context.CancelFunc
	scanWG       *sync.WaitGroup
	// purgeWG дожидается горутины чистки: она пишет в БД.
	purgeWG          *sync.WaitGroup
	backfillWG       *sync.WaitGroup
	thumbBackfillWG  *sync.WaitGroup
	dimensionsCancel context.CancelFunc
	cleanupStop      chan struct{}
}

// purgeExpiredAuth удаляет истёкшие refresh-токены и запросы device-входа.
// Ошибка одного хранилища не мешает почистить другое.
func purgeExpiredAuth(ctx context.Context, refreshTokens *repository.RefreshTokenStore, deviceAuths *repository.DeviceAuthStore) {
	if err := refreshTokens.DeleteExpired(ctx); err != nil {
		log.Printf("purge expired refresh tokens: %v", err)
	}
	if err := deviceAuths.DeleteExpired(ctx); err != nil {
		log.Printf("purge expired device auths: %v", err)
	}
}

// startBackground — фоновая секция New: file watcher, первичный и
// периодический сканы, purge refresh-токенов, backfill dimensions и
// очереди миниатюр. Порядок запуска — как был в New.
func startBackground(d backgroundDeps) backgroundHandles {
	if d.watcher != nil && d.backgroundWorkers {
		var paths []string
		for _, mp := range d.cfg.Media.MediaPaths() {
			if mp.Path != "" {
				paths = append(paths, mp.Path)
			}
		}
		if len(paths) > 0 {
			if err := d.watcher.StartWithPaths(paths); err != nil {
				log.Printf("Warning: failed to start file watcher: %v", err)
			}
		}
	}

	// Initial library scan at startup: fsnotify не знает о файлах,
	// существовавших до запуска. ScanAll в фоне (не блокирует старт);
	// контекст отменяется в Shutdown, чтобы скан не пережил сервер.
	// Shutdown дожидается скана через scanWG до закрытия БД.
	var scanCancelFn context.CancelFunc
	scanWG := new(sync.WaitGroup)
	if d.cfg.Scanner.Enabled && d.backgroundWorkers {
		scanCtx, scanCancel := context.WithCancel(context.Background())
		scanCancelFn = scanCancel
		scanWG.Add(1)
		goSafe(func() {
			defer scanWG.Done()
			log.Printf("initial library scan started")
			scanSafely(scanCtx, d.scanner, "initial library scan")
			// scanner.interval больше не мёртвая настройка: периодический
			// скан ловит пропущенные fsnotify-события и отвалившиеся mount.
			if d.cfg.Scanner.Interval <= 0 {
				return
			}
			ticker := time.NewTicker(time.Duration(d.cfg.Scanner.Interval) * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-scanCtx.Done():
					return
				case <-ticker.C:
					scanSafely(scanCtx, d.scanner, "periodic library scan")
				}
			}
		})
	}

	// Периодически чистим истёкшие refresh-токены и запросы device-входа:
	// оба хранилища растут с каждым входом и сами не исчезают. Первый
	// проход — сразу при старте, не ждать тик.
	cleanupStop := make(chan struct{})
	purgeWG := new(sync.WaitGroup)
	purgeWG.Add(1)
	goSafe(func() {
		defer purgeWG.Done()
		purgeExpiredAuth(context.Background(), d.refreshTokens, d.deviceAuths)
		ticker := time.NewTicker(refreshTokensPurgeInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				purgeExpiredAuth(context.Background(), d.refreshTokens, d.deviceAuths)
			case <-cleanupStop:
				return
			}
		}
	})

	// Разовая заливка размеров кадра для видео, записанных до появления
	// колонок width/height. Фоном: ffprobe по каждому файлу — процесс
	// должен принимать запросы, пока идёт проход. Отменяется вместе с
	// cleanupStop, чтобы не мешать завершению.
	dimensionsCtx, cancelDimensions := context.WithCancel(context.Background())
	backfillWG := new(sync.WaitGroup)
	backfillWG.Add(1)
	goSafe(func() {
		defer backfillWG.Done()
		updated := services.BackfillVideoDimensions(dimensionsCtx, d.media)
		if updated > 0 {
			log.Printf("dimensions: залито размеров кадра для %d видео", updated)
		}
	})
	thumbBackfillWG := new(sync.WaitGroup)
	thumbBackfillWG.Add(1)
	goSafe(func() {
		defer thumbBackfillWG.Done()
		runBackfill := func() {
			for _, kind := range []string{
				models.ThumbnailKindThumb,
				models.ThumbnailKindCover,
			} {
				if err := d.thumbnailQueue.EnqueueMissing(dimensionsCtx, kind); err != nil {
					log.Printf("thumbnail queue %s: enqueue: %v", kind, err)
					continue
				}
				generated, failed := d.thumbnailQueue.Run(dimensionsCtx, kind)
				if generated > 0 || failed > 0 {
					log.Printf("%s: готово %d, ошибок %d", kind, generated, failed)
				}
			}
		}
		// Стартовый проход идёт через ту же очередь, что и админка:
		// незавершённые задачи продолжаются, дублирующего ffmpeg нет.
		d.thumbnailQueue.RecoverStale(dimensionsCtx)
		runBackfill()
		// Без фонового воркера строка, оставшаяся processing после сбоя,
		// ждала бы только рестарта. Периодический проход добирает такие
		// задачи и новые файлы.
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-dimensionsCtx.Done():
				return
			case <-ticker.C:
				d.thumbnailQueue.RecoverStale(dimensionsCtx)
				runBackfill()
			}
		}
	})
	goSafe(func() {
		<-cleanupStop
		cancelDimensions()
	})
	return backgroundHandles{
		scanCancelFn:     scanCancelFn,
		scanWG:           scanWG,
		purgeWG:          purgeWG,
		backfillWG:       backfillWG,
		thumbBackfillWG:  thumbBackfillWG,
		dimensionsCancel: cancelDimensions,
		cleanupStop:      cleanupStop,
	}
}

// goSafe runs fn in a goroutine, recovering from panics so a bug in a
// background task cannot crash the whole process.
func goSafe(fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("panic in background goroutine: %v", r)
			}
		}()
		fn()
	}()
}

// scanSafely запускает один проход сканера с локальным recover: паника в
// ScanAll не должна навсегда отключать периодический скан.
func scanSafely(ctx context.Context, scanner *services.ScannerService, label string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("%s panicked: %v", label, r)
		}
	}()
	if err := scanner.ScanAll(ctx); err != nil {
		log.Printf("%s: %v", label, err)
	} else {
		log.Printf("%s finished", label)
	}
}
