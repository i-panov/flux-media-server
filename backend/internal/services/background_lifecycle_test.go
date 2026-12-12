package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"flux/internal/models"
	"flux/internal/repository"
)

// blockingLoader — media-loader, который принимает запрос и не отвечает,
// пока клиент не отменит запрос: имитация зависшего внешнего сервиса.
func blockingLoader(t *testing.T) (*httptest.Server, <-chan struct{}) {
	t.Helper()
	started := make(chan struct{}, 16)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		// release разрывает зависший запрос, даже если тест упал до Stop:
		// иначе server.Close ждёт вечно.
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})
	return server, started
}

// waitRequest дожидается, пока loader получит запрос.
func waitRequest(t *testing.T, started <-chan struct{}) {
	t.Helper()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("loader did not receive the request")
	}
}

// stopWithin вызывает stop и требует, чтобы он вернулся за timeout:
// Shutdown не должен висеть на фоновых задачах.
func stopWithin(t *testing.T, timeout time.Duration, what string, stop func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		t.Fatalf("%s did not return within %s while a job was in flight", what, timeout)
	}
}

// panickingQueue — upload-очередь, падающая паникой на Enqueue: так тест
// воспроизводит баг в фоне без реального сбоя.
type panickingQueue struct{ *fakeLoaderQueue }

func newPanickingQueue() *panickingQueue { return &panickingQueue{&fakeLoaderQueue{}} }

func (*panickingQueue) Enqueue(UploadJobInput) (uint64, error) {
	panic("queue exploded")
}

// fileLoader — media-loader, сразу отдающий готовый файл.
func fileLoader(t *testing.T, ready string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/videos", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(ready))
	})
	mux.HandleFunc("/files/1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("episode-bytes"))
	})
	mux.HandleFunc("/downloads/token", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("video-bytes"))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

const singleEpisodeReady = `{"status":"ready","episodes":[
	{"season":1,"episode":1,"title":"Пилот","status":"ready","filename":"s01e01.mp4","download_url":"/files/1"}]}`

func TestRecoverPanicReportsPanicAndSkipsCallbackWithoutPanic(t *testing.T) {
	var got any
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer recoverPanic("test", func(r any) { got = r })()
		panic("boom")
	}()
	wg.Wait()
	require.Equal(t, "boom", got)

	called := false
	func() {
		defer recoverPanic("test", func(any) { called = true })()
	}()
	require.False(t, called, "без паники обработчик не вызывается")
}

func TestMediaLoaderStopCancelsInFlightJobs(t *testing.T) {
	server, started := blockingLoader(t)
	loader := NewMediaLoader(server.URL, "", t.TempDir(), 1<<20, time.Hour, &fakeLoaderQueue{}, nil, nil)
	t.Cleanup(loader.Stop)

	job, err := loader.Submit(MediaLoaderRequest{URL: "https://example.com/watch?v=1"})
	require.NoError(t, err)
	waitRequest(t, started)

	stopWithin(t, 5*time.Second, "MediaLoader.Stop", loader.Stop)

	stopped, ok := loader.Get(job.ID)
	require.True(t, ok)
	require.Equal(t, "cancelled", stopped.Status)
}

func TestMediaLoaderSurvivesPanicInJob(t *testing.T) {
	server := fileLoader(t, `{"download_url":"/downloads/token","filename":"Video.mp4","content_type":"video/mp4"}`)
	loader := NewMediaLoader(server.URL, "", t.TempDir(), 1<<20, 5*time.Second, newPanickingQueue(), nil, nil)

	job, err := loader.Submit(MediaLoaderRequest{URL: "https://example.com/video"})
	require.NoError(t, err)

	// Дожидаемся терминального статуса до Stop: его отмена прервала бы
	// задание раньше, чем дело дошло бы до паники.
	require.Eventually(t, func() bool {
		got, ok := loader.Get(job.ID)
		return ok && got.Status == "error"
	}, 10*time.Second, 20*time.Millisecond)
	loader.Stop()

	got, ok := loader.Get(job.ID)
	require.True(t, ok)
	require.Equal(t, "error", got.Status)
	// Текст паники — в журнал, клиенту — общий текст без внутренних деталей.
	require.Equal(t, "internal error", got.Error)
}

func TestImportServiceStopCancelsRunningJobs(t *testing.T) {
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	server, started := blockingLoader(t)
	loader := NewMediaLoader(server.URL, "", t.TempDir(), 1<<20, time.Hour, fakeUploadEnqueuer{}, nil, nil)
	t.Cleanup(loader.Stop)
	service := NewImportService(loader, repository.NewWorkRepository(db), repository.NewImportRepository(db))
	t.Cleanup(service.Stop)

	job, err := service.Start(ImportRequest{
		URL: "https://example.com/series", Scope: "series", Title: "Сериал",
		Episodes: []ImportSelection{{Season: 1, Episode: 1}},
	})
	require.NoError(t, err)
	waitRequest(t, started)

	stopWithin(t, 5*time.Second, "ImportService.Stop", service.Stop)

	stored, episodes, err := service.imports.Get(context.Background(), job.ID)
	require.NoError(t, err)
	require.Equal(t, models.ImportError, stored.Status)
	require.Equal(t, models.ImportEpisodeError, episodes[0].Status,
		"серия не должна остаться в queued: её больше никто не обработает")
}

func TestImportServiceSurvivesPanicInJob(t *testing.T) {
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	server := fileLoader(t, singleEpisodeReady)
	loader := NewMediaLoader(server.URL, "", t.TempDir(), 1<<20, 5*time.Second, newPanickingQueue(), nil, nil)
	t.Cleanup(loader.Stop)
	service := NewImportService(loader, repository.NewWorkRepository(db), repository.NewImportRepository(db))
	t.Cleanup(service.Stop)

	job, err := service.Start(ImportRequest{
		URL: "https://example.com/series", Scope: "series", Title: "Сериал",
		Episodes: []ImportSelection{{Season: 1, Episode: 1}},
	})
	require.NoError(t, err)

	// Терминального статуса ждём до Stop: его отмена прервала бы импорт
	// раньше, чем дело дошло бы до паники.
	require.Eventually(t, func() bool {
		stored, _, err := service.imports.Get(context.Background(), job.ID)
		return err == nil && stored.Status == models.ImportError
	}, 10*time.Second, 20*time.Millisecond)
	stopWithin(t, 10*time.Second, "ImportService.Stop", service.Stop)

	stored, episodes, err := service.imports.Get(context.Background(), job.ID)
	require.NoError(t, err)
	// Без recover задание навсегда оставалось в downloading: UI опрашивал бы
	// его бесконечно.
	require.Equal(t, models.ImportError, stored.Status)
	require.Equal(t, "internal error", stored.Error)
	require.Equal(t, models.ImportEpisodeError, episodes[0].Status)
}

// makeTestAudio генерирует короткий аудиофайл для нарезки; без ffmpeg
// вызывающий тест пропускается.
func makeTestAudio(t *testing.T, dir string) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg не установлен")
	}
	path := filepath.Join(dir, "source.m4a")
	cmd := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi",
		"-i", "sine=frequency=440:duration=1", "-c:a", "aac", path)
	if err := cmd.Run(); err != nil {
		t.Skipf("ffmpeg не смог создать тестовый аудиофайл: %v", err)
	}
	return path
}

func TestClipServiceSurvivesPanicInTask(t *testing.T) {
	db, err := repository.InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, repository.AutoMigrate(db))
	source := models.Media{
		Title: "Источник", Type: models.MediaTypeAudio,
		FilePath: makeTestAudio(t, t.TempDir()), Duration: 1,
	}
	require.NoError(t, db.Create(&source).Error)

	// upload.Enqueue панирует: без recover падал весь процесс, а задача
	// оставалась в processing навсегда.
	service := NewClipService(repository.NewClipRepository(db), repository.NewMediaRepository(db),
		t.TempDir(), nil, newPanickingQueue())
	task, err := service.Start(context.Background(), source.ID, 0, 0.5, "фрагмент")
	require.NoError(t, err)

	// Дожидаемся терминального статуса до Stop: его отмена прервала бы
	// ffmpeg, и до паники в очереди дело бы не дошло.
	clips := repository.NewClipRepository(db)
	require.Eventually(t, func() bool {
		stored, err := clips.Get(context.Background(), task.ID)
		return err == nil && stored.Status != models.ClipQueued && stored.Status != models.ClipProcessing
	}, 10*time.Second, 20*time.Millisecond)
	stopWithin(t, 10*time.Second, "ClipService.Stop", service.Stop)

	stored, err := clips.Get(context.Background(), task.ID)
	require.NoError(t, err)
	require.Equal(t, models.ClipError, stored.Status)
	require.Equal(t, "internal error", stored.Error)
}

func TestMediaMaintenanceStopCancelsRunningPass(t *testing.T) {
	service := NewMediaMaintenanceService(nil, nil, nil)
	t.Cleanup(service.Stop)
	require.True(t, service.start("test", func(ctx context.Context) (int, int, error) {
		<-ctx.Done()
		return 0, 0, ctx.Err()
	}))
	require.True(t, service.Status().Running)

	stopWithin(t, 5*time.Second, "MediaMaintenanceService.Stop", service.Stop)

	state := service.Status()
	require.False(t, state.Running)
	require.False(t, state.FinishedAt.IsZero())
}

func TestMediaMaintenanceSurvivesPanicInPass(t *testing.T) {
	service := NewMediaMaintenanceService(nil, nil, nil)
	t.Cleanup(service.Stop)
	require.True(t, service.start("test", func(ctx context.Context) (int, int, error) {
		panic("maintenance exploded")
	}))

	stopWithin(t, 5*time.Second, "MediaMaintenanceService.Stop", service.Stop)

	// После паники проход нельзя оставлять «выполняющимся»: админ потерял бы
	// возможность запустить его повторно.
	state := service.Status()
	require.False(t, state.Running)
	require.Equal(t, "internal error", state.LastError)
	require.False(t, state.FinishedAt.IsZero())
}
