// transcode_scheduler.go — жизненный цикл очереди: enqueue/cancel/retry, claim, место на диске, sweep истории.
package jobs

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/services/library"
)

// Статусы заданий нормализации (хранятся в БД — транскод идёт часами,
// рестарт сервера задание терять не должен).
const (
	TranscodeTaskQueued     = "queued"
	TranscodeTaskProcessing = "processing"
	TranscodeTaskDone       = "done"
	TranscodeTaskError      = "error"
	TranscodeTaskCancelled  = "cancelled"
)

const (
	// transcodePollInterval — страховка пропущенного wake: пропусков
	// быть не должно, но зависшая очередь хуже лишнего SELECT в минуту.
	transcodePollInterval = time.Minute
	// TranscodeTerminalTTL — сколько хранится история терминальных
	// заданий для админки. Экспортирована: cutoff нужен и списку
	// GET /api/admin/transcodes (handlers), и чистке sweepTerminal.
	TranscodeTerminalTTL = 7 * 24 * time.Hour
	// transcodeSweepInterval — периодичность чистки истории.
	transcodeSweepInterval = time.Hour
	// transcodeProgressDBInterval / Step — троттлинг записей прогресса:
	// тысячи апдейтов SQLite за фильм не нужны.
	transcodeProgressDBInterval = 2 * time.Second
	transcodeProgressDBStep     = 5
	// transcodeTimeoutCap — потолок одного файла (см. transcodeTimeout).
	transcodeTimeoutCap = 12 * time.Hour
	// transcodeSweepBatch — порция выборки истории за проход.
	transcodeSweepBatch = 1000
)

// Ошибки очереди транскода.
var (
	ErrTranscodeJobNotFound  = errors.New("transcode job not found")
	ErrTranscodeJobDone      = errors.New("transcode job already done")
	ErrTranscodeJobNotFailed = errors.New("transcode job is not failed")
	ErrInsufficientSpace     = errors.New("not enough disk space")
	// ErrTranscodeConflict — состояние задания изменилось между чтением
	// и записью (гонка Cancel/Retry/воркера): вызывающий повторяет запрос.
	ErrTranscodeConflict = errors.New("transcode job state changed, retry")
	// ErrDestinationExists — коммит упёрся в занятый путь (гонка имён):
	// вызывающий подбирает новое имя или ретраит.
	ErrDestinationExists = errors.New("destination already exists")
)

// TranscodeWorkerConfig — снимок нужных воркеру значений (plain-типы,
// не *config.Config: конструктор тестируется без конфига).
type TranscodeWorkerConfig struct {
	CRF             int
	Preset          string
	MaxHeight       int
	EstimateFactor  float64
	MaxAttempts     int
	LibraryVideoDir string
	OriginalsDir    string
	TempDir         string
	AutoCleanup     bool
}

// TranscodeJobStatus — плоский статус для API (та же форма, что у
// загрузок, плюс прогресс).
type TranscodeJobStatus struct {
	Status     string
	Error      string
	MediaID    uint
	Progress   int
	Speed      float64
	ETASeconds int64
}

// OriginalInfo — строка списка оригиналов для админки и авточистки.
type OriginalInfo struct {
	Name     string
	Size     int64
	Modified time.Time
	// Status — статус последнего задания: done/error/.../untracked
	// (файл положили вручную мимо загрузок)/orphaned (копии уже нет —
	// Media удалено или в корзине; такой оригинал не кандидат на чистку).
	Status  string
	MediaID uint
	Views   uint64
}

// TranscodeQueue — очередь нормализации видео: один воркер, задания
// в БД (переживают рестарт). Файл сохраняется синхронно в хендлере,
// probe/ffmpeg — в фоне.
type TranscodeQueue struct {
	*queueRuntime
	mu          sync.Mutex
	running     map[uint64]context.CancelFunc
	wake        chan struct{}
	cfg         TranscodeWorkerConfig
	autoCleanup atomic.Bool
	tasks       repository.TranscodeTaskRepository
	media       repository.MediaRepository
	subs        repository.SubtitleRepository
	thumbSvc    *library.ThumbnailService
	runner      FFmpegRunner
	// freeBytes — шов для тестов (дефолт library.DiskFreeBytes).
	freeBytes func(string) int64
	// cleanupMu сериализует авточистку оригиналов: её вызывают и воркер,
	// и синхронный путь загрузки.
	cleanupMu sync.Mutex
}

// NewTranscodeQueue создаёт очередь и запускает воркера. Нулевые значения
// конфига подменяются дефолтами (тесты обходят config.Load).
func NewTranscodeQueue(
	ctx context.Context,
	cfg TranscodeWorkerConfig,
	tasks repository.TranscodeTaskRepository,
	media repository.MediaRepository,
	subs repository.SubtitleRepository,
	thumbSvc *library.ThumbnailService,
	runner FFmpegRunner,
) *TranscodeQueue {
	if cfg.CRF == 0 {
		cfg.CRF = 20
	}
	if cfg.Preset == "" {
		cfg.Preset = "fast"
	}
	if cfg.MaxHeight == 0 {
		cfg.MaxHeight = 1080
	}
	if cfg.EstimateFactor <= 0 {
		cfg.EstimateFactor = 1.5
	}
	if cfg.MaxAttempts < 1 {
		cfg.MaxAttempts = 3
	}
	q := &TranscodeQueue{
		queueRuntime: newQueueRuntime(ctx),
		running:      make(map[uint64]context.CancelFunc),
		wake:         make(chan struct{}, 1),
		cfg:          cfg,
		tasks:        tasks,
		media:        media,
		subs:         subs,
		thumbSvc:     thumbSvc,
		runner:       runner,
		freeBytes:    library.DiskFreeBytes,
	}
	q.autoCleanup.Store(cfg.AutoCleanup)
	q.start(q.worker)
	q.startPeriodic(transcodeSweepInterval, q.sweepTerminal)
	return q
}

// AutoCleanup сообщает, включена ли авточистка оригиналов. Значение
// атомарное: админка переключает его на лету, без рестарта и без гонки
// с воркером, который читает флаг в ensureFreeSpace.
func (q *TranscodeQueue) AutoCleanup() bool {
	return q.autoCleanup.Load()
}

// SetAutoCleanup включает/выключает авточистку. При ошибке сохранения
// настройки вызывающий обязан вернуть прежнее значение.
func (q *TranscodeQueue) SetAutoCleanup(enabled bool) {
	q.autoCleanup.Store(enabled)
}

// Enqueue создаёт задание и будит воркера. Возвращает ID задания.
func (q *TranscodeQueue) Enqueue(sourcePath, filename string) (uint64, error) {
	task := &models.TranscodeTask{
		SourcePath: sourcePath,
		Filename:   filename,
		Status:     TranscodeTaskQueued,
	}
	if err := q.tasks.Create(context.Background(), task); err != nil {
		return 0, err
	}
	q.wakeWorker()
	return uint64(task.ID), nil
}

// GetResult различает «задания нет» (ok=false, err=nil) и сбой БД.
func (q *TranscodeQueue) GetResult(id uint64) (TranscodeJobStatus, bool, error) {
	task, err := q.tasks.Get(context.Background(), uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return TranscodeJobStatus{}, false, nil
		}
		return TranscodeJobStatus{}, false, err
	}
	return TranscodeJobStatus{
		Status:     task.Status,
		Error:      task.ErrorMsg,
		MediaID:    task.MediaID,
		Progress:   task.Progress,
		Speed:      task.Speed,
		ETASeconds: estimateSeconds(task),
	}, true, nil
}

// Get возвращает статус задания для API. ok=false — задания нет.
func (q *TranscodeQueue) Get(id uint64) (TranscodeJobStatus, bool) {
	st, ok, _ := q.GetResult(id)
	return st, ok
}

// EstimateTranscodeETA — ETA для списков API из той же формулы, что у
// одиночного статуса Get: ненадёжные входные — 0.
func EstimateTranscodeETA(task *models.TranscodeTask) int64 {
	return estimateSeconds(task)
}

// estimateSeconds считает ETA из прогресса/скорости/длительности.
// Ненадёжные входные (нет длительности, нулевая скорость) — 0.
func estimateSeconds(task *models.TranscodeTask) int64 {
	if task == nil || task.Progress >= 100 || task.Speed <= 0 || task.DurationSecs <= 0 {
		return 0
	}
	return int64((100 - float64(task.Progress)) / 100 * task.DurationSecs / task.Speed)
}

// Cancel отменяет задание: queued — сразу (файл-исходник удаляется),
// processing — через контекст (воркер дочищает). Done отменять нельзя.
// Переход условный (только из активных/ошибочных): проигранная гонка
// с завершением воркера не воскрешает и не затирает его результат.
func (q *TranscodeQueue) Cancel(id uint64) error {
	for attempt := 0; attempt < 3; attempt++ {
		task, err := q.tasks.Get(context.Background(), uint(id))
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTranscodeJobNotFound
			}
			return err
		}
		switch task.Status {
		case TranscodeTaskDone:
			return ErrTranscodeJobDone
		case TranscodeTaskCancelled:
			return nil
		}
		task.Status = TranscodeTaskCancelled
		ok, err := q.tasks.UpdateIfStatus(context.Background(), task,
			TranscodeTaskQueued, TranscodeTaskProcessing, TranscodeTaskError)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}

		q.mu.Lock()
		cancel, running := q.running[uint64(task.ID)]
		if running {
			delete(q.running, uint64(task.ID))
		}
		q.mu.Unlock()

		if running {
			// Воркер увидит отмену и дочистит temp, исходник и результат.
			cancel()
			return nil
		}
		// Нас никто не опередит (переход наш), а воркера нет —
		// чистим исходник сами. Для error-статуса поведение прежнее:
		// файл уходит вместе с отказом от задания.
		if task.SourcePath != "" {
			if err := os.Remove(task.SourcePath); err != nil && !os.IsNotExist(err) {
				log.Printf("transcode: cancel remove source %d: %v", task.ID, err)
			}
		}
		return nil
	}
	return ErrTranscodeConflict
}

// CancelBySource отменяет активное задание для исходника (удаление
// оригинала из админки). Нет активного — nil (идемпотентно).
func (q *TranscodeQueue) CancelBySource(sourcePath string) error {
	task, err := q.tasks.FindLatestBySourcePath(context.Background(), sourcePath)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if task.Status != TranscodeTaskQueued && task.Status != TranscodeTaskProcessing {
		return nil
	}
	return q.Cancel(uint64(task.ID))
}

// Retry возвращает failed-задание в очередь (счётчик попыток сбрасывается:
// ручной ретрай — осознанное решение админа, лимит не применяется).
// Переход условный: параллельный Cancel не затрется ретраем.
func (q *TranscodeQueue) Retry(id uint64) error {
	for attempt := 0; attempt < 3; attempt++ {
		task, err := q.tasks.Get(context.Background(), uint(id))
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTranscodeJobNotFound
			}
			return err
		}
		if task.Status == TranscodeTaskDone {
			return ErrTranscodeJobDone
		}
		if task.Status != TranscodeTaskError {
			return ErrTranscodeJobNotFailed
		}
		task.Status = TranscodeTaskQueued
		task.Attempts = 0
		task.Progress = 0
		task.Speed = 0
		task.ErrorMsg = ""
		ok, err := q.tasks.UpdateIfStatus(context.Background(), task, TranscodeTaskError)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		q.wakeWorker()
		return nil
	}
	return ErrTranscodeConflict
}

// RequeueInterrupted возвращает зависшие processing-задания в queued
// и будит воркера: без wake подобранные задания ждали бы
// transcodePollInterval. Вызывается один раз при старте: только этот
// процесс пишет строки, значит processing — след упавшего воркера.
// Возвращает число строк.
func (q *TranscodeQueue) RequeueInterrupted(ctx context.Context) (int64, error) {
	n, err := q.tasks.ResetStuckProcessing(ctx, TranscodeTaskProcessing, TranscodeTaskQueued)
	if err != nil {
		return n, err
	}
	if n > 0 {
		q.wakeWorker()
	}
	return n, nil
}

// Stop останавливает воркера: отменяет контекст (прерывая текущий
// ffmpeg) и ждёт завершения.
func (q *TranscodeQueue) Stop() {
	q.stop()
}

func (q *TranscodeQueue) wakeWorker() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// worker разбирает очередь до остановки общим каркасом: wake/таймер +
// drain-цикл через claimNext (Claim → Execute → Finish).
func (q *TranscodeQueue) worker() {
	runClaimWorker(
		q.ctx, q.wake, transcodePollInterval,
		func(ctx context.Context) (*models.TranscodeTask, bool) {
			return q.claimNext()
		},
		q.process,
		q.handlePanic,
	)
}

// claimNext атомарно забирает старейшее queued-задание. Нет заданий —
// ErrRecordNotFound из репозитория, это штатно, не ошибка.
func (q *TranscodeQueue) claimNext() (*models.TranscodeTask, bool) {
	task, err := q.tasks.ClaimNextQueued(context.Background(), TranscodeTaskQueued, TranscodeTaskProcessing)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("transcode: claim next: %v", err)
		}
		return nil, false
	}
	return task, true
}

// EnsureSpaceForUpload проверяет место в карантине под входящий файл.
// Вызывается синхронно в хендлере до сохранения.
func (q *TranscodeQueue) EnsureSpaceForUpload(fileSize int64) error {
	return q.ensureFreeSpace(q.cfg.OriginalsDir, fileSize, nil)
}

// ensureFreeSpace гарантирует need свободных байт в dir: при нехватке
// и включённой авточистке удаляет готовые оригиналы по порядку
// (меньше просмотров → больше размер), иначе — ErrInsufficientSpace.
// protect — пути, которые трогать нельзя. Неизвестный остаток (-1,
// не-unix) — пропуск проверки, как в library.CheckDiskSpace.
// Живёт в scheduler-файле: используется и воркером (process), и синхронным
// путём загрузки (EnsureSpaceForUpload), — не дублировать.
func (q *TranscodeQueue) ensureFreeSpace(dir string, need int64, protect map[string]bool) error {
	// Параллельные вызовы (воркер + хендлер загрузки) независимо выбирают
	// жертв и могут удалить больше, чем нужно: сериализуем чистку.
	q.cleanupMu.Lock()
	defer q.cleanupMu.Unlock()

	// Дешёвая проверка до ReadDir/БД: на большой библиотеке перечисление
	// кандидатов (OriginalsStatus) дороже самого Statfs.
	free := q.freeBytes(dir)
	if free < 0 || free >= need {
		return nil
	}
	if !q.AutoCleanup() {
		return ErrInsufficientSpace
	}
	// Оригиналы освобождают место только на своей ФС. Если каталог
	// назначения на другой, чистка уничтожит файлы без выигрыша.
	if !library.SameFilesystem(dir, q.cfg.OriginalsDir) {
		log.Printf("transcode: auto-cleanup skipped: %s and %s are on different filesystems", dir, q.cfg.OriginalsDir)
		return ErrInsufficientSpace
	}
	candidates, err := q.evictionCandidates(protect)
	if err != nil {
		return err
	}
	for _, victim := range candidates {
		if free >= need {
			return nil
		}
		path := filepath.Join(q.cfg.OriginalsDir, victim.Name)
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			log.Printf("transcode: auto-cleanup remove %s: %v", path, err)
			return err
		}
		log.Printf("transcode: auto-cleanup removed %s (%d bytes, %d views)", victim.Name, victim.Size, victim.Views)
		free = q.freeBytes(dir)
	}
	if free < 0 || free >= need {
		return nil
	}
	return ErrInsufficientSpace
}

func (q *TranscodeQueue) evictionCandidates(protect map[string]bool) ([]OriginalInfo, error) {
	originals, err := q.OriginalsStatus()
	if err != nil {
		log.Printf("transcode: auto-cleanup list originals: %v", err)
		return nil, err
	}
	candidates := make([]OriginalInfo, 0, len(originals))
	for _, info := range originals {
		if info.Status != TranscodeTaskDone {
			continue
		}
		if protect[filepath.Join(q.cfg.OriginalsDir, info.Name)] {
			continue
		}
		candidates = append(candidates, info)
	}
	return candidates, nil
}

// OriginalsStatus возвращает файлы карантина со статусами заданий
// и просмотрами, отсортированные порядком чистки: просмотры по
// возрастанию, размер по убыванию, имя — для детерминированности.
// Копия удалена или в корзине (Media не находится живой строкой) —
// статус orphaned: такой оригинал не кандидат на авточистку, иначе
// можно удалить последнюю копию.
func (q *TranscodeQueue) OriginalsStatus() ([]OriginalInfo, error) {
	entries, err := os.ReadDir(q.cfg.OriginalsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	ctx := context.Background()
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		paths = append(paths, filepath.Join(q.cfg.OriginalsDir, entry.Name()))
	}
	latest, taskErr := q.tasks.FindLatestBySourcePaths(ctx, paths)
	if taskErr != nil {
		log.Printf("transcode: batch task lookup: %v", taskErr)
	}
	mediaIDs := make([]uint, 0)
	for _, task := range latest {
		if task.Status == TranscodeTaskDone && task.MediaID != 0 {
			mediaIDs = append(mediaIDs, task.MediaID)
		}
	}
	mediaByID := make(map[uint]models.Media, len(mediaIDs))
	if len(mediaIDs) > 0 {
		if mediaList, err := q.media.FindByIDs(ctx, mediaIDs); err == nil {
			for i := range mediaList {
				mediaByID[mediaList[i].ID] = mediaList[i]
			}
		} else {
			log.Printf("transcode: batch media lookup: %v", err)
		}
	}
	infos := make([]OriginalInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		full := filepath.Join(q.cfg.OriginalsDir, entry.Name())
		item := OriginalInfo{
			Name:     entry.Name(),
			Size:     info.Size(),
			Modified: info.ModTime(),
			Status:   "untracked",
		}
		if task, ok := latest[full]; ok {
			item.Status = task.Status
			item.MediaID = task.MediaID
			if task.Status == TranscodeTaskDone && task.MediaID != 0 {
				if media, exists := mediaByID[task.MediaID]; exists {
					if st, statErr := os.Stat(media.FilePath); statErr == nil && !st.IsDir() {
						item.Views = media.ViewCount
					} else {
						item.Status = "orphaned"
					}
				} else {
					item.Status = "orphaned"
				}
			}
		}
		infos = append(infos, item)
	}
	sort.Slice(infos, func(i, j int) bool {
		if infos[i].Views != infos[j].Views {
			return infos[i].Views < infos[j].Views
		}
		if infos[i].Size != infos[j].Size {
			return infos[i].Size > infos[j].Size
		}
		return infos[i].Name < infos[j].Name
	})
	return infos, nil
}

// sweepTerminal удаляет терминальную историю старше TTL, но done-задания
// с существующим исходником не трогает: без строки теряется связь
// оригинала с Media, и файл выпадает из авточистки навсегда.
// Keyset-проход (afterID): пропущенные done не блокируют чистку остальных,
// сколько бы их ни было.
func (q *TranscodeQueue) sweepTerminal() {
	ctx := context.Background()
	cutoff := time.Now().Add(-TranscodeTerminalTTL)
	var afterID uint
	for {
		tasks, err := q.tasks.ListTerminalBefore(ctx, cutoff, afterID,
			transcodeSweepBatch, TranscodeTaskDone, TranscodeTaskError, TranscodeTaskCancelled)
		if err != nil {
			log.Printf("transcode: sweep list terminal: %v", err)
			return
		}
		if len(tasks) == 0 {
			return
		}
		var ids []uint
		for _, task := range tasks {
			if task.Status == TranscodeTaskDone {
				if _, err := os.Stat(task.SourcePath); err == nil {
					continue
				}
			}
			ids = append(ids, task.ID)
		}
		if len(ids) > 0 {
			if err := q.tasks.DeleteByIDs(ctx, ids); err != nil {
				log.Printf("transcode: sweep delete terminal: %v", err)
				return
			}
		}
		afterID = tasks[len(tasks)-1].ID
		if len(tasks) < transcodeSweepBatch {
			return
		}
	}
}
