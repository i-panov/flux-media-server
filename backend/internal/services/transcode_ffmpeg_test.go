package services

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingFFmpegRunner — fake FFmpegRunner для тестов transcode_ffmpeg:
// Probe отдаёт фикс. длительность, TranscodeVideo пишет входные args/план
// в слайс + создаёт пустой dst + дёргает progress парой апдейтов,
// RemuxCopy/FixAudio/ExtractSubtitles — минимальные стабы.
// Отличие от fakeTranscodeRunner (transcode_queue_test.go): этот записывает
// полученные планы/опции, чтобы assert'ить их в тестах.
type recordingFFmpegRunner struct {
	mu            sync.Mutex
	probe         ProbeResult
	transcodeErr  error
	plans         []NormalizePlan
	opts          []TranscodeOptions
	progressCalls int
	// block — если не-nil, TranscodeVideo ждёт на нём (эмуляция долгого
	// счёта): закрытие канала или отмена контекста завершают вызов.
	block chan struct{}
}

func (f *recordingFFmpegRunner) Probe(_ context.Context, path string) (ProbeResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	probe := f.probe
	probe.Filename = path
	return probe, nil
}

func (f *recordingFFmpegRunner) TranscodeVideo(ctx context.Context, _, dst string, plan NormalizePlan, opts TranscodeOptions, progress func(ProgressUpdate)) error {
	f.mu.Lock()
	f.plans = append(f.plans, plan)
	f.opts = append(f.opts, opts)
	f.mu.Unlock()
	if f.transcodeErr != nil {
		return f.transcodeErr
	}
	// Ранний cancel: процесса нет — сразу отдаём ошибку контекста,
	// файл не создаём.
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.WriteFile(dst, []byte("fake-video-content"), 0644); err != nil {
		return err
	}
	// Пара прогресс-апдейтов, как живой ffmpeg: между ними замечаем cancel.
	if progress != nil {
		for _, step := range []ProgressUpdate{{Percent: 10, Speed: 2}, {Percent: 90, Speed: 2}} {
			if err := ctx.Err(); err != nil {
				return err
			}
			f.mu.Lock()
			f.progressCalls++
			f.mu.Unlock()
			progress(step)
		}
	}
	if f.block != nil {
		select {
		case <-f.block:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (f *recordingFFmpegRunner) RemuxCopy(_ context.Context, src, dst string, _ NormalizePlan) error {
	return os.WriteFile(dst, []byte("fake-remux-content"), 0644)
}

func (f *recordingFFmpegRunner) FixAudio(ctx context.Context, _, dst string, _ NormalizePlan, _ time.Duration, progress func(ProgressUpdate)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.WriteFile(dst, []byte("fake-audiofixed-content"), 0644); err != nil {
		return err
	}
	if progress != nil {
		progress(ProgressUpdate{Percent: 50, Speed: 3})
	}
	return nil
}

func (f *recordingFFmpegRunner) ExtractSubtitles(_ context.Context, _ string, _ SubTrack, output string) error {
	return os.WriteFile(output, []byte("WEBVTT\n\n"), 0644)
}

func (f *recordingFFmpegRunner) recorded() (plans []NormalizePlan, opts []TranscodeOptions, progressCalls int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]NormalizePlan(nil), f.plans...),
		append([]TranscodeOptions(nil), f.opts...),
		f.progressCalls
}

// Enqueue → worker вызывает TranscodeVideo с планом из логики
// ClassifyPlan (transcode_plan_test): hevc в mkv — полный транскод.
func TestTranscodeEnqueueCallsTranscodeVideoWithExpectedPlan(t *testing.T) {
	probe := ProbeResult{
		Container: "matroska,webm", HasVideo: true, VideoCodec: "hevc",
		VideoIndex: 0, Width: 1920, Height: 1080, DurationSec: 120,
		HasAudio: true, AudioCodecs: []string{"aac"},
	}
	wantPlan := ClassifyPlan(probe, 1080)
	require.Equal(t, NormalizeFull, wantPlan.Kind)

	runner := &recordingFFmpegRunner{probe: probe}
	env := setupTranscodeTest(t, runner, false)

	src := writeSource(t, env.quar, "film-hevc.mkv", "fake-hevc-content")
	id, err := env.queue.Enqueue(src, "film-hevc.mkv")
	require.NoError(t, err)

	st := waitForTask(t, env.queue, id, TranscodeTaskDone)
	require.NotZero(t, st.MediaID)

	plans, opts, progressCalls := runner.recorded()
	require.Len(t, plans, 1, "worker обязан вызвать TranscodeVideo ровно раз")
	require.Len(t, opts, 1)
	assert.Equal(t, wantPlan, plans[0])
	// Дефолты конструктора (setupTranscodeTest обходит config.Load):
	// CRF 20, Preset fast, MaxHeight 1080.
	assert.Equal(t, TranscodeOptions{
		CRF:        20,
		Preset:     "fast",
		MaxHeight:  1080,
		TimeoutCap: transcodeTimeoutCap,
	}, opts[0])
	assert.GreaterOrEqual(t, progressCalls, 2, "fake дёргает progress парой апдейтов")
}

// Граничные длительности transcodeTimeout: 0/отрицательная → минимум,
// огромная → cap, обычная — формула, cap ниже минимума — всё равно минимум.
func TestTranscodeTimeoutBounds(t *testing.T) {
	const minTimeout = 30 * time.Minute
	cap := transcodeTimeoutCap

	assert.Equal(t, minTimeout, transcodeTimeout(0, cap),
		"нулевая длительность — минимум")
	assert.Equal(t, minTimeout, transcodeTimeout(-60, cap),
		"отрицательная длительность — минимум, не отрицательный таймаут")
	assert.Equal(t, 60*4*time.Second+30*time.Minute, transcodeTimeout(60, cap),
		"обычная длительность — длительность*4 + 30 минут")
	assert.Equal(t, cap, transcodeTimeout(100000, cap),
		"огромная длительность упирается в cap")
	assert.Equal(t, minTimeout, transcodeTimeout(60, time.Minute),
		"cap ниже минимума: минимум доминирует")
}

// Отмена контекста убивает процесс: fake замечает cancel и возвращает ctx.Err.
func TestTranscodeFakeRespectsCancel(t *testing.T) {
	t.Run("already-cancelled", func(t *testing.T) {
		runner := &recordingFFmpegRunner{}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		dst := t.TempDir() + "/out.mp4"
		err := runner.TranscodeVideo(ctx, "in.mkv", dst, NormalizePlan{}, TranscodeOptions{}, nil)
		require.ErrorIs(t, err, context.Canceled)
		_, statErr := os.Stat(dst)
		assert.True(t, os.IsNotExist(statErr), "при отмене файл не создаётся")
	})

	t.Run("cancel-during-run", func(t *testing.T) {
		runner := &recordingFFmpegRunner{block: make(chan struct{})}
		ctx, cancel := context.WithCancel(context.Background())

		done := make(chan error, 1)
		go func() {
			done <- runner.TranscodeVideo(ctx, "in.mkv", t.TempDir()+"/out.mp4",
				NormalizePlan{}, TranscodeOptions{}, func(ProgressUpdate) {})
		}()
		cancel()

		select {
		case err := <-done:
			require.ErrorIs(t, err, context.Canceled)
		case <-time.After(10 * time.Second):
			t.Fatal("TranscodeVideo не заметил отмену контекста")
		}
	})
}
