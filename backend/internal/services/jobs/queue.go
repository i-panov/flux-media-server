package jobs

import (
	"context"
	"log"
	"sort"
	"sync"
	"time"
)

// Контракт очередей jobs.
//
// Все очереди (extract, transcode, upload) строятся по одной схеме:
//
//   Claim   — воркер получает задание: из канала (extract/upload) или
//             атомарным ClaimNextQueued в БД (transcode).
//   Execute — доменная обработка задания; паника перехватывается каркасом
//             и передаётся в onPanic, чтобы процесс жил, а задание не
//             зависало в processing.
//   Finish  — доменный код переводит задание в терминальный статус,
//             возвращает в queued (ретрай/остановка) или удаляет его.
//             При остановке очереди (Stop/ctx отменён) fail возвращает
//             задание в queued, а не пишет terminal error: следующий старт
//             подберёт его через RequeueStale.
//   RequeueStale — при старте processing-строки из БД возвращаются в queued
//             (extract/upload — в recoverInterrupted, transcode —
//             RequeueInterrupted).
//   Stop    — отменяет контекст и дожидается WaitGroup, прерывая текущие
//             операции; файлы и БД-строки не теряются.
//
// Здесь живёт только инфраструктура (жизненный цикл, каналы, воркеры,
// sweep, recover), без доменных ветвлений по статусам и моделям: статусы
// и обработка передаются хуками из конкретной очереди.

// queueRuntime — общий жизненный цикл фоновых воркеров: контекст
// отмены, WaitGroup и периодические проходы. Встраивается в очередь,
// чтобы Stop и Require остановки работали одинаково.
type queueRuntime struct {
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func newQueueRuntime(parent context.Context) *queueRuntime {
	ctx, cancel := context.WithCancel(parent)
	return &queueRuntime{ctx: ctx, cancel: cancel}
}

// start запускает фоновую функцию под WaitGroup: Stop дождётся её
// завершения. fn обязана сама реагировать на r.ctx.Done().
func (r *queueRuntime) start(fn func()) {
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		fn()
	}()
}

// startPeriodic запускает периодический проход (sweep) до остановки.
func (r *queueRuntime) startPeriodic(interval time.Duration, fn func()) {
	r.start(func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				func() {
					defer func() {
						if rec := recover(); rec != nil {
							log.Printf("periodic job panic: %v", rec)
						}
					}()
					fn()
				}()
			case <-r.ctx.Done():
				return
			}
		}
	})
}

// stop отменяет контекст и ждёт завершения всех фоновых функций.
func (r *queueRuntime) stop() {
	r.cancel()
	r.wg.Wait()
}

// stopping сообщает, что очередь остановлена/останавливается. fail-пути
// используют это, чтобы вернуть задание в queued вместо terminal error.
func (r *queueRuntime) stopping() bool {
	return r.ctx.Err() != nil
}

// channelQueue — общий каркас очередей с in-memory картой заданий и
// буферизованным каналом (extract, upload). Поля встроены без
// инкапсуляции намеренно: конкретные очереди и тесты работают с map под mu.
type channelQueue[T any, ID comparable] struct {
	*queueRuntime
	mu      sync.Mutex
	jobs    map[ID]*T
	queue   chan *T
	limit   int
	workers int
	name    string
}

func newChannelQueue[T any, ID comparable](
	parent context.Context,
	name string,
	workers, limit, defaultWorkers, defaultLimit int,
) *channelQueue[T, ID] {
	if workers < 0 {
		workers = defaultWorkers
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	return &channelQueue[T, ID]{
		queueRuntime: newQueueRuntime(parent),
		jobs:         make(map[ID]*T),
		queue:        make(chan *T, limit),
		limit:        limit,
		workers:      workers,
		name:         name,
	}
}

// startWorkers запускает workers воркеров, читающих задания из канала.
// workers = 0 — валидно (тесты и queued-состояние без обработки).
func (q *channelQueue[T, ID]) startWorkers(workers int, process func(*T), onPanic func(*T, any)) {
	for i := 0; i < workers; i++ {
		q.start(func() {
			runChannelWorker(q.ctx, q.queue, process, onPanic)
		})
	}
}

// startSweepLoop запускает периодическую чистку терминальных заданий.
func (q *channelQueue[T, ID]) startSweepLoop(interval time.Duration, sweep func()) {
	q.startPeriodic(interval, sweep)
}

// tryPush пытается положить задание в канал без блокировки. false —
// очередь переполнена; вызывающий обязан убрать задание из карты и БД.
func (q *channelQueue[T, ID]) tryPush(job *T) bool {
	select {
	case q.queue <- job:
		return true
	default:
		return false
	}
}

// requeueRecovered перевыставляет поднятые из БД задания в канал отдельной
// фоновой горутиной: unfinished может быть больше буфера, а конструктор
// блокироваться не должен. Stop дождётся этой горутины.
func (q *channelQueue[T, ID]) requeueRecovered(jobs []*T) {
	if len(jobs) == 0 {
		return
	}
	q.start(func() {
		for _, job := range jobs {
			select {
			case q.queue <- job:
			case <-q.ctx.Done():
				return
			}
		}
	})
}

// sweepTerminalJobs удаляет из карты терминальные задания старше ttl и
// лишние терминальные сверх maxKept (самые старые). Активные задания не
// трогает. Возвращает ID выметенных записей для удаления из БД.
func sweepTerminalJobs[T any, ID comparable](
	mu *sync.Mutex,
	jobs map[ID]*T,
	terminal func(*T) bool,
	createdAt func(*T) time.Time,
	ttl time.Duration,
	maxKept int,
	now time.Time,
) []ID {
	type agedJob struct {
		id        ID
		createdAt time.Time
	}
	var evicted []ID

	mu.Lock()
	defer mu.Unlock()

	for id, job := range jobs {
		if !terminal(job) {
			continue
		}
		if now.Sub(createdAt(job)) > ttl {
			delete(jobs, id)
			evicted = append(evicted, id)
		}
	}

	if len(jobs) <= maxKept {
		return evicted
	}
	var candidates []agedJob
	for id, job := range jobs {
		if terminal(job) {
			candidates = append(candidates, agedJob{id: id, createdAt: createdAt(job)})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].createdAt.Before(candidates[j].createdAt)
	})
	overflow := len(jobs) - maxKept
	for i := 0; i < overflow && i < len(candidates); i++ {
		delete(jobs, candidates[i].id)
		evicted = append(evicted, candidates[i].id)
	}
	return evicted
}

// runChannelWorker — цикл воркера канальной очереди: Claim (чтение
// канала) → Execute (executeSafely) до отмены контекста.
func runChannelWorker[T any](
	ctx context.Context,
	queue <-chan *T,
	process func(*T),
	onPanic func(*T, any),
) {
	for {
		select {
		case job := <-queue:
			executeSafely(job, process, onPanic)
		case <-ctx.Done():
			return
		}
	}
}

// runClaimWorker — цикл воркера очереди на БД: ждёт wake/таймер, затем
// drain-циклом забирает задания через claim (ClaimNextQueued) и выполняет
// их, пока claim не вернёт ok=false или очередь не остановится.
func runClaimWorker[T any](
	ctx context.Context,
	wake <-chan struct{},
	pollInterval time.Duration,
	claim func(context.Context) (*T, bool),
	process func(*T),
	onPanic func(*T, any),
) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-wake:
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
		for {
			if ctx.Err() != nil {
				return
			}
			job, ok := claim(ctx)
			if !ok {
				break
			}
			executeSafely(job, process, onPanic)
		}
	}
}

// executeSafely выполняет задание и перехватывает панику воркера: процесс
// живёт, а onPanic переводит задание в ошибку/ретрай.
func executeSafely[T any](job *T, process func(*T), onPanic func(*T, any)) {
	defer func() {
		if r := recover(); r != nil {
			onPanic(job, r)
		}
	}()
	process(job)
}
