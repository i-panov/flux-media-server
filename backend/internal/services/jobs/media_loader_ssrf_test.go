package jobs

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"flux/internal/models"
)

// TestResolveLoaderDownloadURL — download_url обязан оставаться на хосте loader'а.
func TestResolveLoaderDownloadURL(t *testing.T) {
	loader := NewMediaLoader("http://loader.local:8080", "", t.TempDir(), t.TempDir(), 1024, time.Second, &fakeLoaderQueue{}, nil, nil)

	ok := map[string]string{
		"relative":          "/downloads/token",
		"relative no slash": "downloads/token",
		"same host":         "http://loader.local:8080/downloads/token?a=1",
	}
	for name, raw := range ok {
		got, err := loader.resolveLoaderDownloadURL(raw)
		require.NoError(t, err, name)
		require.Contains(t, got, "loader.local:8080/downloads/token", name)
	}

	bad := map[string]string{
		"foreign absolute":   "http://evil.invalid/x",
		"scheme relative":    "//evil.invalid/x",
		"file scheme":        "file:///etc/passwd",
		"ftp scheme":         "ftp://evil.invalid/x",
		"javascript":         "javascript:alert(1)",
		"userinfo":           "http://user:pass@loader.local:8080/downloads/token",
		"empty":              "",
		"different port":     "http://loader.local:9090/downloads/token",
		"scheme mismatch":    "https://loader.local:8080/downloads/token",
		"unparsable":         "http://[::1",
		"different hostname": "http://127.0.0.1:8080/downloads/token",
	}
	for name, raw := range bad {
		_, err := loader.resolveLoaderDownloadURL(raw)
		require.Error(t, err, name)
	}
}

// TestMediaLoaderRejectsForeignDownloadURL — чужой URL не дергается вообще.
func TestMediaLoaderRejectsForeignDownloadURL(t *testing.T) {
	var foreignHits atomic.Int64
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		foreignHits.Add(1)
		_, _ = w.Write([]byte("evil-bytes"))
	}))
	defer foreign.Close()

	loader := NewMediaLoader("http://127.0.0.1:1", "", t.TempDir(), t.TempDir(), 1024, time.Second, &fakeLoaderQueue{}, nil, nil)
	job := &MediaLoaderJob{ID: "ssrf-test", mediaType: models.MediaTypeAudio}
	err := loader.importFile(t.Context(), job, loaderResponse{DownloadURL: foreign.URL + "/payload.bin"})
	require.Error(t, err)
	require.Zero(t, foreignHits.Load(), "no request must reach the foreign host")
}

// TestMediaLoaderRejectsCrossHostRedirect — 302 на чужой хост не выполняется.
func TestMediaLoaderRejectsCrossHostRedirect(t *testing.T) {
	var foreignHits atomic.Int64
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		foreignHits.Add(1)
		_, _ = w.Write([]byte("evil-bytes"))
	}))
	defer foreign.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/downloads/token", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, foreign.URL+"/payload.bin", http.StatusFound)
	})
	own := httptest.NewServer(mux)
	defer own.Close()

	loader := NewMediaLoader(own.URL, "", t.TempDir(), t.TempDir(), 1024, time.Second, &fakeLoaderQueue{}, nil, nil)
	job := &MediaLoaderJob{ID: "redirect-test", mediaType: models.MediaTypeAudio}
	err := loader.importFile(t.Context(), job, loaderResponse{DownloadURL: "/downloads/token"})
	require.Error(t, err)
	require.Zero(t, foreignHits.Load(), "redirect target must not be fetched")
}

// TestMediaLoaderDownloadTimeout — висящая отдача не держит задание вечно.
func TestMediaLoaderDownloadTimeout(t *testing.T) {
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/downloads/hang", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-release // висим, пока тест не отпустит канал (см. порядок defer ниже)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	// Важно: этот defer регистрируется ПОСЛЕ defer srv.Close(), поэтому
	// выполняется РАНЬШЕ него (LIFO) — иначе Close ждёт хендлер вечно.
	defer close(release)

	loader := NewMediaLoader(srv.URL, "", t.TempDir(), t.TempDir(), 1024, time.Second, &fakeLoaderQueue{}, nil, nil)
	loader.downloadTimeout = 200 * time.Millisecond
	job := &MediaLoaderJob{ID: "timeout-test", mediaType: models.MediaTypeAudio}
	start := time.Now()
	err := loader.importFile(t.Context(), job, loaderResponse{DownloadURL: "/downloads/hang"})
	require.Error(t, err)
	require.Less(t, time.Since(start), 30*time.Second, "must fail by timeout, not hang")
}

// TestMediaLoaderSameHostRedirectStillWorks — легитимный same-host редирект жив.
func TestMediaLoaderSameHostRedirectStillWorks(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/downloads/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/downloads/new", http.StatusFound)
	})
	mux.HandleFunc("/downloads/new", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte("file-bytes"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	queue := &fakeLoaderQueue{status: UploadJobStatus{Status: UploadJobDone, MediaID: 9}}
	loader := NewMediaLoader(srv.URL, "", t.TempDir(), t.TempDir(), 1024, 5*time.Second, queue, nil, &fakeSourceSetter{})
	// Прямой вызов детерминированнее полного polling-цикла.
	direct := &MediaLoaderJob{ID: "same-host-redirect", mediaType: models.MediaTypeAudio}
	require.NoError(t, loader.importFile(t.Context(), direct, loaderResponse{DownloadURL: "/downloads/old"}))
}
