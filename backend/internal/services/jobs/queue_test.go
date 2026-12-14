package jobs

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testJob struct {
	id     uint
	status string
	at     time.Time
}

func TestChannelQueueWorkersAndPanicRecovery(t *testing.T) {
	q := newChannelQueue[testJob, uint](
		context.Background(), "test", 1, 4, 1, 4,
	)
	var done atomic.Int32
	var panics atomic.Int32
	processed := make(chan uint, 4)

	q.startWorkers(1, func(job *testJob) {
		if job.id == 2 {
			panic("boom")
		}
		processed <- job.id
		done.Add(1)
	}, func(job *testJob, r any) {
		assert.Equal(t, uint(2), job.id)
		assert.Equal(t, "boom", r)
		panics.Add(1)
	})
	t.Cleanup(q.stop)

	require.True(t, q.tryPush(&testJob{id: 1}))
	require.True(t, q.tryPush(&testJob{id: 2}))

	select {
	case id := <-processed:
		assert.Equal(t, uint(1), id)
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not process job")
	}
	require.Eventually(t, func() bool { return panics.Load() == 1 }, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, int32(1), done.Load())
}

func TestChannelQueueRequeueRecoveredDoesNotBlockOnFullBuffer(t *testing.T) {
	// limit=1, workers=0: первый джоб занимает канал, recover кладёт
	// остальные в фоне и не блокирует конструктор/вызывающего.
	q := newChannelQueue[testJob, uint](
		context.Background(), "test", 0, 1, 0, 1,
	)
	t.Cleanup(q.stop)

	require.True(t, q.tryPush(&testJob{id: 1}))

	done := make(chan struct{})
	go func() {
		q.requeueRecovered([]*testJob{{id: 2}, {id: 3}})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("requeueRecovered blocked on full channel")
	}
}

func TestSweepTerminalJobsTTLAndHardCap(t *testing.T) {
	const maxKept = 3
	now := time.Now()
	jobs := map[uint]*testJob{
		1: {id: 1, status: "queued", at: now.Add(-10 * time.Hour)},
		2: {id: 2, status: "done", at: now.Add(-2 * time.Hour)},
		3: {id: 3, status: "done", at: now.Add(-4 * time.Second)},
		4: {id: 4, status: "error", at: now.Add(-3 * time.Second)},
		5: {id: 5, status: "done", at: now.Add(-2 * time.Second)},
	}
	var mu sync.Mutex
	evicted := sweepTerminalJobs(
		&mu, jobs,
		func(j *testJob) bool { return j.status != "queued" },
		func(j *testJob) time.Time { return j.at },
		time.Hour, maxKept, now,
	)
	assert.ElementsMatch(t, []uint{2, 3}, evicted, "TTL и потолок выметают самые старые терминальные")
	assert.Contains(t, jobs, uint(1), "активное задание не трогается")
	assert.NotContains(t, jobs, uint(2))
	assert.NotContains(t, jobs, uint(3))
	assert.Len(t, jobs, maxKept)
}

func TestRunClaimWorkerDrainsAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	wake := make(chan struct{}, 1)
	var mu sync.Mutex
	queue := []uint{1, 2, 3}
	var got []uint

	claim := func(context.Context) (uint, bool) {
		mu.Lock()
		defer mu.Unlock()
		if len(queue) == 0 {
			return 0, false
		}
		id := queue[0]
		queue = queue[1:]
		return id, true
	}
	done := make(chan struct{})
	go func() {
		runClaimWorker(
			ctx, wake, time.Hour,
			func(ctx context.Context) (*uint, bool) {
				id, ok := claim(ctx)
				return &id, ok
			},
			func(id *uint) {
				mu.Lock()
				got = append(got, *id)
				mu.Unlock()
			},
			func(*uint, any) { t.Error("unexpected panic") },
		)
		close(done)
	}()

	wake <- struct{}{}
	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(got) == 3
	}, 5*time.Second, 10*time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("claim worker did not stop on context cancellation")
	}
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []uint{1, 2, 3}, got, "drain-цикл забирает все задания пачки")
}
