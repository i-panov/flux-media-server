package app

import (
	"context"
	"fmt"
	"log"
)

// Запуск и graceful shutdown приложения.

// Listen starts the HTTP server on the configured host and port.
func (a *App) Listen() error {
	host := a.Config.Server.Host
	port := a.Config.Server.Port
	log.Printf("Flux Media Server %s starting on %s:%d", a.Version, host, port)
	return a.Fiber.Listen(fmt.Sprintf("%s:%d", host, port))
}

// Shutdown gracefully stops the application: background workers, the HTTP
// server and the database. ctx bounds the time spent waiting for in-flight
// requests; when omitted, context.Background() is used.
func (a *App) Shutdown(ctx ...context.Context) error {
	shutdownCtx := context.Background()
	if len(ctx) > 0 {
		shutdownCtx = ctx[0]
	}

	a.cleanupOnce.Do(func() {
		close(a.cleanupStop)
	})
	// Сначала дренаж HTTP: новые запросы прекращаются, уже принятые
	// доходят до хендлера. Если наоборот, остановить очереди, — принятая
	// загрузка получит 202, но задание останется необработанным.
	// Сначала отменяем фоновые проходы по ФС, затем дренируем HTTP: иначе
	// активный стрим съедает бюджет shutdownCtx, скан отменяется уже в
	// истёкшем контексте, `scanWG.Wait` не успевает, и БД закрывается под
	// работающим сканом. Очереди останавливаем после дренажа: принятая
	// загрузка должна успеть дойти до хендлера.
	if a.scanCancelFn != nil {
		a.scanCancelFn()
	}
	if a.Watcher != nil {
		a.Watcher.Stop()
	}
	err := a.Fiber.ShutdownWithContext(shutdownCtx)
	// Импорт, media-loader и проходы обслуживания пишут в БД из фоновых
	// горутин: останавливаем их после дренажа HTTP (новых заданий уже нет)
	// и до очередей, в которые они кладут файлы.
	if a.ImportService != nil {
		waitWithin(shutdownCtx, a.ImportService.Stop, "import jobs")
	}
	if a.MediaLoader != nil {
		waitWithin(shutdownCtx, a.MediaLoader.Stop, "media loader jobs")
	}
	if a.Maintenance != nil {
		waitWithin(shutdownCtx, a.Maintenance.Stop, "maintenance pass")
	}
	if a.UploadQueue != nil {
		a.UploadQueue.Stop()
	}
	if a.ExtractQueue != nil {
		a.ExtractQueue.Stop()
	}
	if a.TranscodeQueue != nil {
		a.TranscodeQueue.Stop()
	}
	if a.ClipService != nil {
		a.ClipService.Stop()
	}
	a.OTPStore.Stop()
	// Фоновый скан и заливки обязаны завершиться до закрытия БД: их
	// контексты уже отменены выше (scanCancelFn), все операции ctx-aware,
	// так что Wait завершается быстро. Патологический случай (застрявший
	// внешний процесс сверх его таймаута) не должен блокировать Shutdown
	// дольше бюджета shutdownCtx — ждём с дедлайном.
	if a.purgeWG != nil {
		waitWithin(shutdownCtx, a.purgeWG.Wait, "auth token purge")
	}
	if a.scanWG != nil {
		waitWithin(shutdownCtx, a.scanWG.Wait, "background scan")
	}
	if a.backfillWG != nil {
		waitWithin(shutdownCtx, a.backfillWG.Wait, "dimensions backfill")
	}
	if a.thumbBackfillWG != nil {
		waitWithin(shutdownCtx, a.thumbBackfillWG.Wait, "media maintenance")
	}
	if a.sqlDB != nil {
		if dbErr := a.sqlDB.Close(); dbErr != nil && err == nil {
			err = dbErr
		}
	}
	return err
}

// waitWithin дожидается завершения wait в рамках бюджета shutdown:
// зависшая фоновая задача не должна мешать закрыть БД.
func waitWithin(ctx context.Context, wait func(), label string) {
	done := make(chan struct{})
	go func() {
		wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		log.Printf("shutdown: timed out waiting for %s; closing database anyway", label)
	}
}
