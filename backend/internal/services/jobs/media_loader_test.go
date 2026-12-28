package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/services/library"
)

type fakeLoaderQueue struct {
	mu            sync.Mutex
	enqueued      []UploadJobInput
	reservedAtEnq []bool
	status        UploadJobStatus
	cancelCalls   int
}

func (f *fakeLoaderQueue) Enqueue(in UploadJobInput) (uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enqueued = append(f.enqueued, in)
	f.reservedAtEnq = append(f.reservedAtEnq, library.IsPublishingPath(in.FilePath))
	return 42, nil
}

func (f *fakeLoaderQueue) Cancel(uint64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancelCalls++
	return nil
}

func (f *fakeLoaderQueue) Status(uint64) (UploadJobStatus, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status, true
}

func TestMediaLoaderImportsFileAndEnqueues(t *testing.T) {
	var polls int
	mux := http.NewServeMux()
	mux.HandleFunc("/videos", func(w http.ResponseWriter, r *http.Request) {
		polls++
		if polls == 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"status":"downloading","stage":"downloading","retry_after":0,"progress":{"percent":12.5}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"download_url":"/downloads/token","filename":"Video.mp4","content_type":"video/mp4","title":"Video"}`))
	})
	mux.HandleFunc("/downloads/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("video-bytes"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	queue := &fakeLoaderQueue{status: UploadJobStatus{Status: UploadJobDone, MediaID: 7}}
	dir := t.TempDir()
	sources := &fakeSourceSetter{}
	loader := NewMediaLoader(srv.URL, "", dir, t.TempDir(), 1024, 5*time.Second, queue, nil, sources)
	job, err := loader.Submit(MediaLoaderRequest{URL: "https://example.com/video", Format: "mp4"})
	require.NoError(t, err)
	require.Equal(t, "queued", job.Status)

	require.Eventually(t, func() bool {
		got, ok := loader.Get(job.ID)
		return ok && got.Status == "done"
	}, 15*time.Second, 10*time.Millisecond)

	got, ok := loader.Get(job.ID)
	require.True(t, ok)
	require.Equal(t, uint(7), got.MediaID)
	require.Equal(t, uint64(42), got.UploadJobID)

	queue.mu.Lock()
	defer queue.mu.Unlock()
	require.Len(t, queue.enqueued, 1)
	require.Equal(t, models.MediaTypeVideo, queue.enqueued[0].MediaType)
	require.Equal(t, "Video.mp4", queue.enqueued[0].Filename)
	content, err := os.ReadFile(filepath.Join(dir, "Video.mp4"))
	require.NoError(t, err)
	require.Equal(t, "video-bytes", string(content))

	// Upload-ветка (audio-only и видео без transcode) сохраняет источник.
	savedID, savedURL := sources.saved()
	require.Equal(t, uint(7), savedID)
	require.Equal(t, "https://example.com/video", savedURL)
}

func TestMediaLoaderAudioImportLandsInAudioLibrary(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/videos", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"download_url":"/downloads/song","filename":"song.mp3","content_type":"audio/mpeg","title":"Song"}`))
	})
	mux.HandleFunc("/downloads/song", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("audio-bytes"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	queue := &fakeLoaderQueue{status: UploadJobStatus{Status: UploadJobDone, MediaID: 9}}
	originals := t.TempDir()
	audioDir := t.TempDir()
	loader := NewMediaLoader(srv.URL, "", originals, audioDir, 1024, 5*time.Second, queue, nil, nil)
	job, err := loader.Submit(MediaLoaderRequest{URL: "https://example.com/song", AudioOnly: true})
	require.NoError(t, err)
	require.Equal(t, "queued", job.Status)

	require.Eventually(t, func() bool {
		got, ok := loader.Get(job.ID)
		return ok && got.Status == "done"
	}, 15*time.Second, 10*time.Millisecond)

	queue.mu.Lock()
	require.Len(t, queue.enqueued, 1)
	in := queue.enqueued[0]
	reservedAtEnqueue := queue.reservedAtEnq[0]
	queue.mu.Unlock()
	require.True(t, reservedAtEnqueue, "путь должен быть зарезервирован до записи Media")
	require.Equal(t, models.MediaTypeAudio, in.MediaType)
	require.DirExists(t, audioDir)
	require.FileExists(t, filepath.Join(audioDir, "song.mp3"))
	require.Equal(t, filepath.Join(audioDir, "song.mp3"), in.FilePath)
	require.NoFileExists(t, filepath.Join(originals, "song.mp3"))
	content, err := os.ReadFile(filepath.Join(audioDir, "song.mp3"))
	require.NoError(t, err)
	require.Equal(t, "audio-bytes", string(content))
}

func TestMediaLoaderContentTypeOverrideUpdatesJobTypeAndCancelTarget(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/videos", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"download_url":"/downloads/song","filename":"song","content_type":"Audio/MPEG"}`))
	})
	mux.HandleFunc("/downloads/song", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("audio-bytes"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	queue := &fakeLoaderQueue{status: UploadJobStatus{Status: UploadJobProcessing}}
	transcode := &fakeTranscodeQueue{}
	audioDir := t.TempDir()
	loader := NewMediaLoader(srv.URL, "", t.TempDir(), audioDir, 1024, 5*time.Second, queue, transcode, nil)
	job, err := loader.Submit(MediaLoaderRequest{URL: "https://example.com/video"})
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		queue.mu.Lock()
		defer queue.mu.Unlock()
		return len(queue.enqueued) == 1
	}, 5*time.Second, 10*time.Millisecond)

	queue.mu.Lock()
	in := queue.enqueued[0]
	queue.mu.Unlock()
	require.Equal(t, models.MediaTypeAudio, in.MediaType)
	require.Equal(t, "song.mp3", in.Filename)
	require.FileExists(t, filepath.Join(audioDir, "song.mp3"))

	got, ok := loader.Get(job.ID)
	require.True(t, ok)
	require.Equal(t, models.MediaTypeAudio, got.mediaType)
	require.NoError(t, loader.Cancel(job.ID))
	queue.mu.Lock()
	queueCancels := queue.cancelCalls
	queue.mu.Unlock()
	require.Equal(t, 1, queueCancels, "Cancel должен отменять upload-очередь аудио")
	require.Equal(t, 0, transcode.cancelCalls)
}

func TestContentTypeHelpers(t *testing.T) {
	require.Equal(t, "audio/mpeg", normalizeContentType("Audio/MPEG; charset=binary"))
	require.Equal(t, "audio/ogg", normalizeContentType(" AUDIO/OGG "))
	require.Equal(t, ".mp3", extensionForContentType("audio/mpeg"))
	require.Equal(t, ".m4a", extensionForContentType("audio/mp4"))
	require.Equal(t, ".ogg", extensionForContentType("audio/ogg"))
	require.Equal(t, ".mp4", extensionForContentType("video/mp4"))
	require.Equal(t, ".bin", extensionForContentType("application/octet-stream"))
}

func TestPublishLoaderFileDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "same.mp3")
	require.NoError(t, os.WriteFile(existing, []byte("old"), 0o640))
	tmpA := filepath.Join(dir, ".tmp-a")
	tmpB := filepath.Join(dir, ".tmp-b")
	require.NoError(t, os.WriteFile(tmpA, []byte("aaa"), 0o640))
	require.NoError(t, os.WriteFile(tmpB, []byte("bbb"), 0o640))

	type publishResult struct {
		final string
		err   error
	}
	results := make(chan publishResult, 2)
	var wg sync.WaitGroup
	for _, tmp := range []string{tmpA, tmpB} {
		wg.Add(1)
		go func(path string) {
			defer wg.Done()
			final, release, err := publishLoaderFile(path, dir, "same.mp3")
			if err == nil {
				release()
			}
			results <- publishResult{final: final, err: err}
		}(tmp)
	}
	wg.Wait()
	close(results)
	names := make(map[string]bool)
	for result := range results {
		require.NoError(t, result.err)
		names[filepath.Base(result.final)] = true
	}
	require.Len(t, names, 2)
	require.True(t, names["same-1.mp3"])
	require.True(t, names["same-2.mp3"])
	oldContent, err := os.ReadFile(existing)
	require.NoError(t, err)
	require.Equal(t, "old", string(oldContent))
	contents := make(map[string]bool)
	for _, name := range []string{"same-1.mp3", "same-2.mp3"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		contents[string(data)] = true
	}
	require.True(t, contents["aaa"])
	require.True(t, contents["bbb"])
}

func TestMediaLoaderRejectsInvalidURL(t *testing.T) {
	loader := NewMediaLoader("http://127.0.0.1:1", "", t.TempDir(), t.TempDir(), 1024, time.Second, &fakeLoaderQueue{}, nil, nil)
	_, err := loader.Submit(MediaLoaderRequest{URL: "file:///etc/passwd"})
	require.Error(t, err)
}

func TestMediaLoaderDisabled(t *testing.T) {
	loader := NewMediaLoader("", "", t.TempDir(), t.TempDir(), 1024, time.Second, &fakeLoaderQueue{}, nil, nil)
	_, err := loader.Submit(MediaLoaderRequest{URL: "https://example.com"})
	require.ErrorIs(t, err, ErrMediaLoaderDisabled)
}

func TestSafeLoaderFilename(t *testing.T) {
	require.Equal(t, "", safeLoaderFilename("../../video.mp4"))
	require.Equal(t, "", safeLoaderFilename("a/b"))
	require.Equal(t, "", safeLoaderFilename(".."))
	require.Equal(t, "", safeLoaderFilename(" "))
	require.Equal(t, "video.mp4", safeLoaderFilename("video.mp4"))
	require.Equal(t, "", safeLoaderFilename("a\x00b.mp4"))
	require.Equal(t, "", safeLoaderFilename("\xff\xfe"))
}

// JSON-контракт статуса не должен случайно начать отдавать внутренние поля.
func TestMediaLoaderJobJSON(t *testing.T) {
	job := MediaLoaderJob{ID: "x", Status: "queued", mediaType: models.MediaTypeVideo}
	data, err := json.Marshal(job)
	require.NoError(t, err)
	require.NotContains(t, string(data), "mediaType")
}

func TestMediaLoaderRetriesConnectionReset(t *testing.T) {
	var calls int
	mux := http.NewServeMux()
	mux.HandleFunc("/videos", func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			if hj, ok := w.(http.Hijacker); ok {
				conn, _, err := hj.Hijack()
				if err == nil {
					_ = conn.Close()
					return
				}
			}
			http.Error(w, "reset", http.StatusInternalServerError)
			return
		}
		if calls == 2 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"status":"downloading","retry_after":1}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"download_url":"/downloads/token","filename":"retry.mp4","content_type":"video/mp4"}`))
	})
	mux.HandleFunc("/downloads/token", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	queue := &fakeLoaderQueue{status: UploadJobStatus{Status: UploadJobDone, MediaID: 3}}
	loader := NewMediaLoader(srv.URL, "", t.TempDir(), t.TempDir(), 1024, 5*time.Second, queue, nil, nil)
	job, err := loader.Submit(MediaLoaderRequest{URL: "https://example.com/retry", Format: "mp4"})
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		got, ok := loader.Get(job.ID)
		return ok && got.Status == "done"
	}, 15*time.Second, 10*time.Millisecond)
	require.GreaterOrEqual(t, calls, 3)
}

type fakeSourceSetter struct {
	mu  sync.Mutex
	id  uint
	url string
}

func (f *fakeSourceSetter) PatchMetadata(_ context.Context, id uint, p repository.MetadataPatch) (*models.Media, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.id = id
	if p.SourceURL != nil {
		f.url = *p.SourceURL
	}
	return &models.Media{ID: id}, nil
}

func (f *fakeSourceSetter) saved() (uint, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.id, f.url
}

type fakeTranscodeQueue struct {
	enqueued    []string
	status      TranscodeJobStatus
	cancelCalls int
}

func (f *fakeTranscodeQueue) Enqueue(sourcePath, filename string) (uint64, error) {
	f.enqueued = append(f.enqueued, sourcePath)
	return 77, nil
}

func (f *fakeTranscodeQueue) Get(uint64) (TranscodeJobStatus, bool) {
	return f.status, true
}

func (f *fakeTranscodeQueue) Cancel(uint64) error {
	f.cancelCalls++
	return nil
}

func TestMediaLoaderVideoUsesTranscodeQueue(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/videos", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"download_url":"/downloads/token","filename":"Video.mp4","content_type":"video/mp4"}`))
	})
	mux.HandleFunc("/downloads/token", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("video-bytes"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	transcode := &fakeTranscodeQueue{status: TranscodeJobStatus{Status: TranscodeTaskDone, MediaID: 11}}
	sources := &fakeSourceSetter{}
	loader := NewMediaLoader(srv.URL, "", t.TempDir(), t.TempDir(), 1024, 5*time.Second, &fakeLoaderQueue{}, transcode, sources)
	job, err := loader.Submit(MediaLoaderRequest{URL: "https://example.com/video", Format: "mp4"})
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		got, ok := loader.Get(job.ID)
		return ok && got.Status == "done"
	}, 5*time.Second, 10*time.Millisecond)

	got, _ := loader.Get(job.ID)
	require.Equal(t, uint(11), got.MediaID)
	require.Len(t, transcode.enqueued, 1)
	// Ссылка пользователя сохраняется как источник.
	savedID, savedURL := sources.saved()
	require.Equal(t, uint(11), savedID)
	require.Equal(t, "https://example.com/video", savedURL)
}

func TestCopyWithProgressReportsPercent(t *testing.T) {
	payload := bytes.Repeat([]byte("a"), 300*1024)
	var dst bytes.Buffer
	var percents []float64
	n, err := copyWithProgress(&dst, bytes.NewReader(payload), int64(len(payload)), func(p float64) {
		percents = append(percents, p)
	})
	require.NoError(t, err)
	require.Equal(t, int64(len(payload)), n)
	require.Equal(t, payload, dst.Bytes())
	require.NotEmpty(t, percents)
	require.GreaterOrEqual(t, percents[len(percents)-1], 99.9)
}

func TestMediaLoaderSnapshotRace(t *testing.T) {
	loader := NewMediaLoader("http://127.0.0.1:1", "", t.TempDir(), t.TempDir(), 1024, time.Second, &fakeLoaderQueue{}, nil, nil)
	job := &MediaLoaderJob{ID: "race", mediaType: models.MediaTypeAudio}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			loader.set(job, "downloading", "stage", float64(n))
			_ = loader.snapshot(job)
		}(i)
	}
	wg.Wait()
}
