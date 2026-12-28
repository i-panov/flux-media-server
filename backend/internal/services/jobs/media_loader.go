package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/services/library"
	"flux/internal/services/svcutils"
)

// MediaLoader — клиент внешнего media-loader (yt-dlp/ffmpeg) и импортёр
// готового файла в карантин Flux. Задания живут в памяти: после рестарта
// незавершённый импорт нужно повторить, файл в media-loader при этом уже
// скачан и переиспользуется по кэшу.
type MediaLoader struct {
	baseURL   string
	token     string
	client    *http.Client
	download  *http.Client
	originals string
	audioPath string
	maxBytes  int64
	// downloadTimeout ограничивает скачивание файла с loader'а целиком:
	// клиент скачивания без общего таймаута висел бы вечно.
	downloadTimeout time.Duration
	queue           uploadEnqueuer
	transcode       transcodeEnqueuer
	sources         mediaSourceSetter
	mu              sync.Mutex
	jobs            map[string]*MediaLoaderJob
	nextID          atomic.Uint64
	cleanupOnce     sync.Once
	// stopped защищает от Submit после Stop: wg.Add параллельно с wg.Wait
	// недопустим. Читается и пишется под mu.
	stopped bool
	// stop гасит cleanupLoop, wg дожидается горутин заданий: Shutdown не
	// должен закрывать БД, пока задание пишет источник в медиа.
	stop     chan struct{}
	stopOnce sync.Once
	wg       sync.WaitGroup
}

// mediaLoaderDownloadTimeout — дефолтный потолок скачивания готового файла.
// Файлы большие (видео), поэтому порядок — минуты, не секунды.
const mediaLoaderDownloadTimeout = 30 * time.Minute

// uploadEnqueuer — часть UploadQueue, нужная импортёру (и подменяемая в тестах).
type uploadEnqueuer interface {
	Enqueue(UploadJobInput) (uint64, error)
	Status(uint64) (UploadJobStatus, bool)
	Cancel(uint64) error
}

// transcodeEnqueuer — видео идёт через нормализацию в библиотеку, а не
// напрямую в upload-очередь (та оставила бы файл в карантине).
type transcodeEnqueuer interface {
	Enqueue(sourcePath, filename string) (uint64, error)
	Get(uint64) (TranscodeJobStatus, bool)
	Cancel(uint64) error
}

// mediaSourceSetter сохраняет ссылку-источник у созданного медиа.
type mediaSourceSetter interface {
	PatchMetadata(ctx context.Context, id uint, p repository.MetadataPatch) (*models.Media, error)
}

type MediaLoaderJob struct {
	ID          string    `json:"id"`
	Status      string    `json:"status"`
	Stage       string    `json:"stage,omitempty"`
	Progress    float64   `json:"progress,omitempty"`
	Error       string    `json:"error,omitempty"`
	UploadJobID uint64    `json:"upload_job_id,omitempty"`
	MediaID     uint      `json:"media_id,omitempty"`
	Title       string    `json:"title,omitempty"`
	Filename    string    `json:"filename,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	mediaType   models.MediaType
	// loaderRequestKey — ключ job'а в media_loader для проброса отмены.
	loaderRequestKey string
	// sourceURL — исходная ссылка, которую пользователь вставил. Пишется
	// в media.source_url после создания записи.
	sourceURL  string
	onProgress func(stage string, percent float64)
	cancel     context.CancelFunc
}

type MediaLoaderRequest struct {
	URL       string `json:"url"`
	AudioOnly bool   `json:"audio_only"`
	Format    string `json:"format,omitempty"`
	Quality   string `json:"quality,omitempty"`
}

type loaderResponse struct {
	Status     string `json:"status"`
	Stage      string `json:"stage"`
	RetryAfter int    `json:"retry_after"`
	Progress   struct {
		Percent float64 `json:"percent"`
		Stage   string  `json:"stage"`
	} `json:"progress"`
	DownloadURL string `json:"download_url"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Title       string `json:"title"`
	Size        int64  `json:"size"`
	RequestKey  string `json:"request_key"`
	Error       string `json:"error"`
	Detail      string `json:"detail"`
}

var (
	ErrMediaLoaderDisabled = errors.New("media loader is not configured")
	ErrMediaLoaderJobGone  = errors.New("media loader job not found")
)

func NewMediaLoader(cfgURL, token, originals, audioPath string, maxBytes int64, timeout time.Duration, queue uploadEnqueuer, transcode transcodeEnqueuer, sources mediaSourceSetter) *MediaLoader {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	// Uvicorn закрывает idle keep-alive соединения; Go не повторяет POST
	// после connection reset. Для поллинга открываем соединение на запрос.
	baseTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		baseTransport = &http.Transport{}
	}
	pollTransport := baseTransport.Clone()
	pollTransport.DisableKeepAlives = true
	downloadTransport := baseTransport.Clone()
	downloadTransport.ResponseHeaderTimeout = 30 * time.Second
	baseForRedirects := strings.TrimRight(cfgURL, "/")
	// nosemgrep: flux-inline-http-client
	download := &http.Client{Transport: downloadTransport}
	// Редиректы только внутри хоста loader'а: чужой 302 (в т.ч. с HTTPS
	// на HTTP-интранет) не должен уводить серверный GET наружу.
	// Ответ с 3xx importFile трактует как ошибку (проверка StatusCode ниже).
	withinLoaderHost := func(req *http.Request, _ []*http.Request) error {
		base, err := url.Parse(baseForRedirects + "/")
		if err != nil || base.Host == "" {
			return http.ErrUseLastResponse
		}
		if req.URL.Scheme != base.Scheme || req.URL.Host != base.Host {
			return http.ErrUseLastResponse
		}
		return nil
	}
	download.CheckRedirect = withinLoaderHost
	m := &MediaLoader{
		baseURL: strings.TrimRight(cfgURL, "/"),
		token:   token,
		// Uvicorn закрывает idle keep-alive соединения, поэтому для поллинга
		// нужен отдельный transport с DisableKeepAlives.
		// nosemgrep: flux-inline-http-client
		client: &http.Client{Timeout: timeout, Transport: pollTransport, CheckRedirect: withinLoaderHost},
		// Timeout не задаём: тело стримится; ResponseHeaderTimeout ограничивает
		// ожидание заголовков, общий потолок — downloadTimeout через контекст
		// в importFile, отмена — по context.
		download:        download,
		downloadTimeout: mediaLoaderDownloadTimeout,
		originals:       originals,
		audioPath:       audioPath,
		maxBytes:        maxBytes,
		queue:           queue,
		transcode:       transcode,
		sources:         sources,
		jobs:            make(map[string]*MediaLoaderJob),
		stop:            make(chan struct{}),
	}
	return m
}

func (m *MediaLoader) Enabled() bool {
	return m != nil && m.baseURL != "" && m.queue != nil
}

// Submit запускает импорт и возвращает локальный id для polling.
func (m *MediaLoader) Submit(req MediaLoaderRequest) (MediaLoaderJob, error) {
	if !m.Enabled() {
		return MediaLoaderJob{}, ErrMediaLoaderDisabled
	}
	req.URL = strings.TrimSpace(req.URL)
	parsed, err := url.Parse(req.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return MediaLoaderJob{}, fmt.Errorf("invalid video URL")
	}
	if req.AudioOnly && req.Quality != "" {
		return MediaLoaderJob{}, fmt.Errorf("quality is not supported for audio")
	}
	id := m.newID()
	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	mediaType := models.MediaTypeVideo
	if req.AudioOnly {
		mediaType = models.MediaTypeAudio
	}
	job := &MediaLoaderJob{
		ID: id, Status: "queued", Stage: "queued", mediaType: mediaType,
		sourceURL: req.URL, CreatedAt: now, UpdatedAt: now, cancel: cancel,
	}
	// Счётчик wg растёт под mu вместе с проверкой stopped: иначе Submit
	// мог бы вызвать wg.Add параллельно с wg.Wait в Stop.
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		cancel()
		return MediaLoaderJob{}, svcutils.ErrBackgroundStopped
	}
	m.jobs[id] = job
	m.wg.Add(1)
	m.cleanupOnce.Do(func() {
		m.wg.Add(1)
		go m.cleanupLoop()
	})
	m.mu.Unlock()
	go func() {
		defer m.wg.Done()
		m.run(ctx, job, req)
	}()
	return m.snapshot(job), nil
}

// Stop отменяет все задания и ждёт их горутины и cleanupLoop: Shutdown
// не должен закрывать БД под заданием, которое пишет источник в медиа.
// Задания живут в памяти, после рестарта их нет. Дочерние задачи
// upload/transcode-очередей не отменяем: они персистентны и доходят после
// рестарта, а скачанный файл не пропадает.
func (m *MediaLoader) Stop() {
	m.mu.Lock()
	m.stopped = true
	cancels := make([]context.CancelFunc, 0, len(m.jobs))
	for _, job := range m.jobs {
		if job.cancel != nil {
			cancels = append(cancels, job.cancel)
		}
		if job.Status != "done" && job.Status != "error" && job.Status != "cancelled" {
			job.Status = "cancelled"
			job.Error = "cancelled"
			job.UpdatedAt = time.Now()
		}
	}
	m.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	m.stopOnce.Do(func() { close(m.stop) })
	m.wg.Wait()
}

// List возвращает последние задания, сначала новые. Нужен UI, чтобы
// восстановить очередь после перезагрузки страницы (задания живут в памяти).
func (m *MediaLoader) List() []MediaLoaderJob {
	m.mu.Lock()
	jobs := make([]MediaLoaderJob, 0, len(m.jobs))
	for _, job := range m.jobs {
		// Успешные и отменённые задания не засоряют очередь: медиа уже
		// в библиотеке (или импорт отменён). Ошибки оставляем для retry.
		if job.Status == "done" || job.Status == "cancelled" {
			continue
		}
		jobs = append(jobs, *job)
	}
	m.mu.Unlock()
	for i := range jobs {
		jobs[i].cancel = nil
	}
	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].CreatedAt.After(jobs[j].CreatedAt)
	})
	if len(jobs) > 50 {
		jobs = jobs[:50]
	}
	return jobs
}

func (m *MediaLoader) Get(id string) (MediaLoaderJob, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return MediaLoaderJob{}, false
	}
	return *job, true
}

func (m *MediaLoader) Cancel(id string) error {
	m.mu.Lock()
	job, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return ErrMediaLoaderJobGone
	}
	cancel := job.cancel
	// Снимок под мьютексом: importFile пишет UploadJobID под ним же,
	// читать после Unlock — гонка (detectable -race).
	uploadJobID := job.UploadJobID
	mediaType := job.mediaType
	loaderRequestKey := job.loaderRequestKey
	job.Status = "cancelled"
	job.Error = "cancelled"
	job.UpdatedAt = time.Now()
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if loaderRequestKey != "" {
		m.cancelLoaderJob(loaderRequestKey)
	}
	if uploadJobID != 0 {
		if mediaType.IsVideo() && m.transcode != nil {
			_ = m.transcode.Cancel(uploadJobID)
		} else {
			_ = m.queue.Cancel(uploadJobID)
		}
	}
	return nil
}

// cancelLoaderJob просит media_loader остановить worker и ffmpeg для job'а.
func (m *MediaLoader) cancelLoaderJob(requestKey string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := m.postCancel(ctx, "/videos/"+url.PathEscape(requestKey)+"/cancel"); err != nil {
		log.Printf("media loader cancel %s: %v", requestKey, err)
	}
}

func (m *MediaLoader) cancelLoaderCollection(collectionKey string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := m.postCancel(ctx, "/collections/"+url.PathEscape(collectionKey)+"/cancel"); err != nil {
		log.Printf("media loader cancel collection %s: %v", collectionKey, err)
	}
}

func (m *MediaLoader) postCancel(ctx context.Context, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+path, nil)
	if err != nil {
		return err
	}
	if m.token != "" {
		req.Header.Set("Authorization", "Bearer "+m.token)
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", resp.Status)
	}
	return nil
}

func (m *MediaLoader) snapshot(job *MediaLoaderJob) MediaLoaderJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *job
	cp.cancel = nil
	return cp
}

func (m *MediaLoader) set(job *MediaLoaderJob, status, stage string, progress float64) {
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	m.mu.Lock()
	if job.Status == "cancelled" {
		m.mu.Unlock()
		return
	}
	job.Status = status
	if stage != "" {
		job.Stage = stage
	}
	currentStage := job.Stage
	callback := job.onProgress
	job.Progress = progress
	job.UpdatedAt = time.Now()
	m.mu.Unlock()
	if callback != nil {
		callback(currentStage, progress)
	}
}

func (m *MediaLoader) fail(job *MediaLoaderJob, err error) {
	if err == nil {
		err = errors.New("media loader failed")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if job.Status == "cancelled" {
		return
	}
	job.Status = "error"
	job.Error = err.Error()
	job.UpdatedAt = time.Now()
}

func (m *MediaLoader) run(ctx context.Context, job *MediaLoaderJob, req MediaLoaderRequest) {
	defer svcutils.RecoverPanic("media loader", func(any) { m.fail(job, svcutils.ErrBackgroundPanic) })()

	networkRetries := 0
	for {
		if ctx.Err() != nil {
			return
		}
		body, err := json.Marshal(map[string]any{
			"url": req.URL, "audio_only": req.AudioOnly,
			"format": req.Format, "quality": req.Quality,
			"respond_json": true,
		})
		if err != nil {
			m.fail(job, err)
			return
		}
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+"/videos", strings.NewReader(string(body)))
		if err != nil {
			m.fail(job, err)
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")
		if m.token != "" {
			httpReq.Header.Set("Authorization", "Bearer "+m.token)
		}
		resp, err := m.client.Do(httpReq)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if networkRetries < 3 {
				networkRetries++
				m.set(job, "queued", "retry", 0)
				if !sleepContext(ctx, time.Duration(networkRetries)*time.Second) {
					return
				}
				continue
			}
			m.fail(job, err)
			return
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if readErr != nil {
			if ctx.Err() != nil {
				return
			}
			if networkRetries < 3 {
				networkRetries++
				m.set(job, "queued", "retry", 0)
				if !sleepContext(ctx, time.Duration(networkRetries)*time.Second) {
					return
				}
				continue
			}
			m.fail(job, readErr)
			return
		}
		networkRetries = 0
		var out loaderResponse
		_ = json.Unmarshal(data, &out)
		if out.RequestKey != "" {
			m.mu.Lock()
			job.loaderRequestKey = out.RequestKey
			m.mu.Unlock()
		}
		switch resp.StatusCode {
		case http.StatusAccepted:
			stage := out.Stage
			if out.Progress.Stage != "" {
				stage = out.Progress.Stage
			}
			m.set(job, "downloading", stage, out.Progress.Percent)
			delay := time.Duration(out.RetryAfter) * time.Second
			if delay <= 0 {
				delay = 5 * time.Second
			}
			if !sleepContext(ctx, delay) {
				return
			}
		case http.StatusOK:
			if out.DownloadURL == "" {
				m.fail(job, fmt.Errorf("media loader returned no download_url"))
				return
			}
			// media-loader уже отдал файл; перенос в карантин локальный,
			// байтового прогресса у него нет — сбрасываем шкалу.
			m.set(job, "importing", "importing", 0)
			if err := m.importFile(ctx, job, out); err != nil {
				m.fail(job, err)
				return
			}
			return
		default:
			msg := out.Detail
			if msg == "" {
				msg = out.Error
			}
			if msg == "" {
				msg = strings.TrimSpace(string(data))
			}
			if msg == "" {
				msg = http.StatusText(resp.StatusCode)
			}
			m.fail(job, fmt.Errorf("media loader: %s", msg))
			return
		}
	}
}

// copyWithProgress копирует поток, периодически отдавая процент по
// Content-Length. При total <= 0 прогресс не вычисляется.
func copyWithProgress(
	dst io.Writer,
	src io.Reader,
	total int64,
	onProgress func(float64),
) (int64, error) {
	buf := make([]byte, 256*1024)
	var copied int64
	last := time.Time{}
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			written, writeErr := dst.Write(buf[:n])
			copied += int64(written)
			if writeErr != nil {
				return copied, writeErr
			}
			if written != n {
				return copied, io.ErrShortWrite
			}
			if total > 0 && (time.Since(last) >= 500*time.Millisecond || copied >= total) {
				percent := min(100, float64(copied)*100/float64(total))
				onProgress(percent)
				last = time.Now()
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return copied, readErr
		}
	}
	return copied, nil
}

// resolveLoaderDownloadURL проверяет download_url из ответа loader'а:
// итог после резолва обязан остаться на том же хосте и схеме, что baseURL.
// Иначе ответ loader'а (скомпрометированного или подменённого) превратил бы
// серверный GET в SSRF — в т.ч. на интранет и метаданные облаков.
func (m *MediaLoader) resolveLoaderDownloadURL(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("media loader returned no download_url")
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("media loader returned invalid download_url: %w", err)
	}
	base, err := url.Parse(m.baseURL + "/")
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		return "", fmt.Errorf("media loader base URL is not configured")
	}
	resolved := base.ResolveReference(ref)
	if resolved.Scheme != base.Scheme || resolved.Host != base.Host {
		return "", fmt.Errorf("media loader download_url points outside loader host")
	}
	if resolved.User != nil {
		return "", fmt.Errorf("media loader download_url must not contain credentials")
	}
	return resolved.String(), nil
}

func (m *MediaLoader) importFile(ctx context.Context, job *MediaLoaderJob, out loaderResponse) error {
	if out.Title != "" {
		m.mu.Lock()
		job.Title = out.Title
		m.mu.Unlock()
	}
	downloadURL, err := m.resolveLoaderDownloadURL(out.DownloadURL)
	if err != nil {
		return err
	}
	// Общий потолок скачивания: зависшая отдача не должна держать
	// задание (и слот очереди) вечно.
	var cancel context.CancelFunc
	timeout := m.downloadTimeout
	if timeout <= 0 {
		timeout = mediaLoaderDownloadTimeout
	}
	ctx, cancel = context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return err
	}
	resp, err := m.download.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("media loader download: %s", resp.Status)
	}
	contentType := normalizeContentType(out.ContentType)
	mediaType := job.mediaType
	if strings.HasPrefix(contentType, "audio/") {
		mediaType = models.MediaTypeAudio
		// Cancel читает job.mediaType, чтобы отменить нужную очередь
		// (upload vs transcode): фиксируем фактический тип под мьютексом.
		m.mu.Lock()
		job.mediaType = mediaType
		m.mu.Unlock()
	}
	// Аудио сразу кладём в библиотеку: upload-очередь не переносит файл и
	// создаёт запись с тем же путём. Оставленный в originals файл потом
	// недоступен стримеру (разрешены только media-корни).
	destDir := m.originals
	if mediaType == models.MediaTypeAudio {
		if strings.TrimSpace(m.audioPath) == "" {
			return fmt.Errorf("media loader: audio path is not configured")
		}
		destDir = m.audioPath
	}
	if err := os.MkdirAll(destDir, 0750); err != nil {
		return err
	}
	filename := safeLoaderFilename(out.Filename)
	if filename == "" {
		filename = "download-" + job.ID
	}
	if filepath.Ext(filename) == "" {
		filename += extensionForContentType(contentType)
	}
	tmp, err := os.CreateTemp(destDir, ".loader-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	m.set(job, "importing", "copying", 0)
	reader := io.Reader(resp.Body)
	if m.maxBytes > 0 {
		reader = io.LimitReader(resp.Body, m.maxBytes+1)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = out.Size
	}
	written, copyErr := copyWithProgress(
		tmp,
		reader,
		total,
		func(percent float64) {
			m.set(job, "importing", "copying", percent)
		},
	)
	closeErr := tmp.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if m.maxBytes > 0 && written > m.maxBytes {
		return fmt.Errorf("downloaded file exceeds max size")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	final, releasePath, err := publishLoaderFile(tmpPath, destDir, filename)
	if err != nil {
		return err
	}
	defer releasePath()
	m.mu.Lock()
	job.Filename = filepath.Base(final)
	m.mu.Unlock()
	if ctx.Err() != nil {
		_ = os.Remove(final)
		return ctx.Err()
	}
	if mediaType.IsVideo() && m.transcode != nil {
		taskID, err := m.transcode.Enqueue(final, filepath.Base(final))
		if err != nil {
			_ = os.Remove(final)
			return err
		}
		m.mu.Lock()
		job.UploadJobID = taskID
		job.Status = "processing"
		job.Stage = "transcoding"
		job.UpdatedAt = time.Now()
		m.mu.Unlock()
		return m.monitorTranscode(ctx, job, taskID)
	}
	uploadID, err := m.queue.Enqueue(UploadJobInput{
		FilePath: final, Filename: filepath.Base(final), MediaType: mediaType,
	})
	if err != nil {
		_ = os.Remove(final)
		return err
	}
	m.mu.Lock()
	job.UploadJobID = uploadID
	job.Status = "processing"
	job.Stage = "upload"
	job.UpdatedAt = time.Now()
	m.mu.Unlock()
	return m.monitorUpload(ctx, job, uploadID)
}

// saveSource пишет ссылку-источник в медиа. Ошибка не должна ломать
// импорт: файл уже в библиотеке, ссылка — метаданные.
func (m *MediaLoader) saveSource(mediaID uint, rawURL string) {
	if m == nil || m.sources == nil || mediaID == 0 || strings.TrimSpace(rawURL) == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := m.sources.PatchMetadata(ctx, mediaID,
		repository.MetadataPatch{SourceURL: &rawURL})
	if err != nil {
		log.Printf("media loader: save source for %d: %v", mediaID, err)
	}
}

func (m *MediaLoader) monitorTranscode(ctx context.Context, job *MediaLoaderJob, taskID uint64) error {
	deadline := time.Now().Add(12 * time.Hour)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			if m.transcode != nil {
				_ = m.transcode.Cancel(taskID)
			}
			return err
		}
		snap, ok := m.transcode.Get(taskID)
		if ok {
			stage := "normalizing"
			if snap.Progress > 0 {
				stage = "transcoding"
			}
			m.set(job, "importing", stage, float64(snap.Progress))
			switch snap.Status {
			case TranscodeTaskDone:
				// Ссылку пишем до публикации done: клиент не должен
				// увидеть готовое задание без источника.
				m.saveSource(snap.MediaID, job.sourceURL)
				m.mu.Lock()
				job.Status = "done"
				job.Stage = "done"
				job.Progress = 100
				job.MediaID = snap.MediaID
				job.UpdatedAt = time.Now()
				m.mu.Unlock()
				return nil
			case TranscodeTaskError, TranscodeTaskCancelled:
				msg := snap.Error
				if msg == "" {
					msg = snap.Status
				}
				err := errors.New(msg)
				m.fail(job, err)
				return err
			}
		}
		if !sleepContext(ctx, 2*time.Second) {
			if m.transcode != nil {
				_ = m.transcode.Cancel(taskID)
			}
			return ctx.Err()
		}
	}
	err := errors.New("transcode processing timeout")
	m.fail(job, err)
	return err
}

func (m *MediaLoader) monitorUpload(ctx context.Context, job *MediaLoaderJob, uploadID uint64) error {
	deadline := time.Now().Add(6 * time.Hour)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			if m.queue != nil {
				_ = m.queue.Cancel(uploadID)
			}
			return err
		}
		snap, ok := m.queue.Status(uploadID)
		if ok {
			switch snap.Status {
			case UploadJobDone:
				// Ссылку пишем до публикации done: клиент не должен
				// увидеть готовое задание без источника.
				m.saveSource(snap.MediaID, job.sourceURL)
				m.mu.Lock()
				job.Status = "done"
				job.Stage = "done"
				job.MediaID = snap.MediaID
				job.Progress = 100
				job.UpdatedAt = time.Now()
				m.mu.Unlock()
				return nil
			case UploadJobError, UploadJobDuplicate:
				msg := snap.Error
				if msg == "" {
					msg = snap.Status
				}
				err := errors.New(msg)
				m.fail(job, err)
				return err
			}
		}
		if !sleepContext(ctx, 2*time.Second) {
			if m.queue != nil {
				_ = m.queue.Cancel(uploadID)
			}
			return ctx.Err()
		}
	}
	err := errors.New("upload processing timeout")
	m.fail(job, err)
	return err
}

func (m *MediaLoader) cleanupLoop() {
	defer m.wg.Done()
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
		case <-m.stop:
			return
		}
		cutoff := time.Now().Add(-24 * time.Hour)
		m.mu.Lock()
		for id, job := range m.jobs {
			if job.UpdatedAt.Before(cutoff) && (job.Status == "done" || job.Status == "error" || job.Status == "cancelled") {
				delete(m.jobs, id)
			}
		}
		m.mu.Unlock()
	}
}

func (m *MediaLoader) newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return strconv.FormatUint(m.nextID.Add(1), 10)
}

func safeLoaderFilename(name string) string {
	// Имена из ответа loader'а недоверенные: сначала грубая чистка,
	// затем строгая валидация канона. Невалидное → "" → вызывающий
	// подставит "download-<jobID>".
	cleaned := strings.Trim(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"), ". ")
	if cleaned == "" {
		return ""
	}
	base, err := library.SanitizeFilename(cleaned)
	if err != nil {
		return ""
	}
	return base
}

// normalizeContentType приводит Content-Type к нижнему регистру без
// параметров: регистрозависимый HasPrefix("audio/") пропускал Audio/MPEG.
func normalizeContentType(raw string) string {
	if parsed, _, err := mime.ParseMediaType(strings.TrimSpace(raw)); err == nil {
		return strings.ToLower(parsed)
	}
	if idx := strings.IndexByte(raw, ';'); idx >= 0 {
		raw = raw[:idx]
	}
	return strings.ToLower(strings.TrimSpace(raw))
}

// extensionForContentType подбирает расширение для файла без расширения в
// имени; неизвестный тип остаётся .bin, чтобы не придумывать формат.
func extensionForContentType(contentType string) string {
	switch contentType {
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "video/x-matroska":
		return ".mkv"
	case "video/quicktime":
		return ".mov"
	case "audio/mpeg", "audio/mp3":
		return ".mp3"
	case "audio/mp4", "audio/x-m4a":
		return ".m4a"
	case "audio/ogg", "audio/opus":
		return ".ogg"
	case "audio/flac", "audio/x-flac":
		return ".flac"
	case "audio/aac":
		return ".aac"
	case "audio/wav", "audio/x-wav":
		return ".wav"
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	default:
		return ".bin"
	}
}

// publishLoaderFile атомарно публикует файл без перезаписи существующего:
// hard link (или O_EXCL-копия как fallback) не заменит чужой файл, если
// между выбором имени и публикацией его создал watcher/другая загрузка.
// Резерв пути берётся до появления файла, чтобы сканер его пропустил.
func publishLoaderFile(tmpPath, dir, name string) (string, func(), error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 0; ; i++ {
		candidate := filepath.Join(dir, name)
		if i > 0 {
			candidate = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
		}
		release := library.ReservePublishingPath(candidate)
		err := linkOrCreateExclusive(tmpPath, candidate)
		if err == nil {
			return candidate, release, nil
		}
		release()
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return "", nil, err
	}
}

func linkOrCreateExclusive(tmpPath, dst string) error {
	if err := os.Link(tmpPath, dst); err == nil {
		return nil
	} else if errors.Is(err, fs.ErrExist) {
		return err
	}
	src, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	defer src.Close()
	// O_EXCL закрывает окно между проверкой и созданием: существующий
	// файл не будет перезаписан даже на ФС без hard link.
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0640)
	if err != nil {
		return err
	}
	if _, copyErr := io.Copy(out, src); copyErr != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr := out.Close(); closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	return nil
}

func uniqueLoaderPath(dir, name string) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	candidate := filepath.Join(dir, name)
	for i := 1; ; i++ {
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
		candidate = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
	}
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// CollectionEpisode — готовая серия коллекции media-loader.
type CollectionEpisode struct {
	Season      int
	Episode     int
	Title       string
	Filename    string
	DownloadURL string
	// Status — статус серии в манифесте (ready/failed/expired/queued).
	Status string
	Error  string
}

// RunCollection просит media-loader скачать сезон/сериал целиком и
// последовательно отдаёт готовые серии. media-loader не умеет отдавать
// URL отдельной серии до скачивания, поэтому выбор подмножества серий
// делается на стороне Flux уже после получения манифеста.
func (m *MediaLoader) RunCollection(
	ctx context.Context,
	req MediaLoaderRequest,
	scope string,
	progress func(stage string, percent float64),
	ready func(CollectionEpisode) error,
) error {
	if !m.Enabled() {
		return ErrMediaLoaderDisabled
	}
	body, err := json.Marshal(map[string]any{
		"url": req.URL, "audio_only": req.AudioOnly,
		"format": req.Format, "quality": req.Quality,
		"scope": scope, "respond_json": true,
	})
	if err != nil {
		return err
	}
	collectionKey := ""
	defer func() {
		if ctx.Err() != nil && collectionKey != "" {
			m.cancelLoaderCollection(collectionKey)
		}
	}()
	delivered := make(map[[2]int]bool)
	deliver := func(
		index int,
		seasonPtr, episodePtr *int,
		title, status, filename, downloadURL, errText string,
	) error {
		season := 1
		if seasonPtr != nil && *seasonPtr > 0 {
			season = *seasonPtr
		}
		number := index + 1
		if episodePtr != nil && *episodePtr > 0 {
			number = *episodePtr
		}
		key := [2]int{season, number}
		if delivered[key] {
			return nil
		}
		delivered[key] = true
		return ready(CollectionEpisode{
			Season:      season,
			Episode:     number,
			Title:       title,
			Filename:    filename,
			DownloadURL: downloadURL,
			Status:      status,
			Error:       errText,
		})
	}
	networkRetries := 0
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+"/videos", strings.NewReader(string(body)))
		if err != nil {
			return err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		if m.token != "" {
			httpReq.Header.Set("Authorization", "Bearer "+m.token)
		}
		resp, err := m.client.Do(httpReq)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if networkRetries < 3 {
				networkRetries++
				if !sleepContext(ctx, time.Duration(networkRetries)*time.Second) {
					return ctx.Err()
				}
				continue
			}
			return err
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if readErr != nil {
			return readErr
		}
		networkRetries = 0
		var out struct {
			Status        string `json:"status"`
			Stage         string `json:"stage"`
			CollectionKey string `json:"collection_key"`
			RetryAfter    int    `json:"retry_after"`
			Detail        string `json:"detail"`
			Error         string `json:"error"`
			Progress      struct {
				Percent float64 `json:"percent"`
				Stage   string  `json:"stage"`
			} `json:"progress"`
			Episodes []struct {
				Season      *int   `json:"season"`
				Episode     *int   `json:"episode"`
				Title       string `json:"title"`
				Status      string `json:"status"`
				Filename    string `json:"filename"`
				DownloadURL string `json:"download_url"`
				Error       string `json:"error"`
			} `json:"episodes"`
		}
		if err := json.Unmarshal(data, &out); err != nil {
			return fmt.Errorf("media loader collection: invalid response: %w", err)
		}
		if out.CollectionKey != "" {
			collectionKey = out.CollectionKey
		}
		switch resp.StatusCode {
		case http.StatusAccepted:
			// Готовые серии отдаём сразу, не дожидаясь всей коллекции.
			for index, episode := range out.Episodes {
				if episode.Status != "ready" || episode.DownloadURL == "" {
					continue
				}
				if err := deliver(
					index, episode.Season, episode.Episode,
					episode.Title, episode.Status, episode.Filename,
					episode.DownloadURL, episode.Error,
				); err != nil {
					return err
				}
			}
			stage := out.Stage
			if out.Progress.Stage != "" {
				stage = out.Progress.Stage
			}
			percent := out.Progress.Percent
			if progress != nil {
				progress(stage, percent)
			}
			delay := time.Duration(out.RetryAfter) * time.Second
			if delay <= 0 {
				delay = 5 * time.Second
			}
			if delay > time.Minute {
				delay = time.Minute
			}
			if !sleepContext(ctx, delay) {
				return ctx.Err()
			}
		case http.StatusOK:
			// Отдаём каждую серию, включая неудачные: иначе импорт
			// молча теряет частичный результат media-loader.
			for index, episode := range out.Episodes {
				if err := deliver(
					index, episode.Season, episode.Episode,
					episode.Title, episode.Status, episode.Filename,
					episode.DownloadURL, episode.Error,
				); err != nil {
					return err
				}
			}
			return nil
		default:
			msg := out.Detail
			if msg == "" {
				msg = out.Error
			}
			if msg == "" {
				msg = strings.TrimSpace(string(data))
			}
			return fmt.Errorf("media loader collection: %s", msg)
		}
	}
}

// ImportDownload скачивает готовый файл коллекции, кладёт его в обработку
// и ждёт создания media. Возвращает id созданной записи.
func (m *MediaLoader) ImportDownload(
	ctx context.Context,
	downloadURL, filename, contentType, sourceURL string,
	progress ...func(stage string, percent float64),
) (uint, error) {
	var onProgress func(string, float64)
	if len(progress) > 0 {
		onProgress = progress[0]
	}
	job := &MediaLoaderJob{
		ID:         "collection-" + strconv.FormatInt(time.Now().UnixNano(), 36),
		Status:     "importing",
		mediaType:  models.MediaTypeVideo,
		onProgress: onProgress,
	}
	out := loaderResponse{DownloadURL: downloadURL, Filename: filename, ContentType: contentType}
	if err := m.importFile(ctx, job, out); err != nil {
		return 0, err
	}
	m.mu.Lock()
	mediaID := job.MediaID
	m.mu.Unlock()
	m.saveSource(mediaID, sourceURL)
	return mediaID, nil
}

// ProbeSeries — быстрый metadata-only запрос без скачивания. Пытается
// получить структуру сериала; если сервис не знает сезонов, возвращает
// одиночное видео.
type ProbeEpisode struct {
	Season   int    `json:"season"`
	Episode  int    `json:"episode"`
	Title    string `json:"title"`
	Duration int    `json:"duration"`
}

type SeriesProbe struct {
	Kind      string         `json:"kind"`
	SeriesID  string         `json:"series_id,omitempty"`
	Title     string         `json:"title"`
	Scope     string         `json:"scope"`
	Seasons   []int          `json:"seasons,omitempty"`
	Episodes  []ProbeEpisode `json:"episodes,omitempty"`
	Duration  int            `json:"duration,omitempty"`
	Thumbnail string         `json:"thumbnail,omitempty"`
}

func (m *MediaLoader) ProbeSeries(ctx context.Context, rawURL string) (*SeriesProbe, error) {
	if !m.Enabled() {
		return nil, ErrMediaLoaderDisabled
	}
	var lastErr error
	for _, scope := range []string{"series", "season", "episode"} {
		result, err := m.probeScope(ctx, rawURL, scope)
		if err != nil {
			lastErr = err
			continue
		}
		return result, nil
	}
	if lastErr == nil {
		lastErr = errors.New("media loader probe failed")
	}
	return nil, lastErr
}

func (m *MediaLoader) probeScope(ctx context.Context, rawURL, scope string) (*SeriesProbe, error) {
	body, err := json.Marshal(map[string]any{
		"url": rawURL, "metadata_only": true, "scope": scope,
	})
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+"/videos", strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if m.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+m.token)
	}
	resp, err := m.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("media loader probe: %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	var out struct {
		Collection bool `json:"collection"`
		Series     struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"series"`
		Seasons  []int `json:"seasons"`
		Episodes []struct {
			Season   *int    `json:"season"`
			Episode  *int    `json:"episode"`
			Title    string  `json:"title"`
			Duration float64 `json:"duration"`
		} `json:"episodes"`
		Title     string  `json:"title"`
		Duration  float64 `json:"duration"`
		Thumbnail string  `json:"thumbnail"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("media loader probe: invalid response: %w", err)
	}
	if out.Collection && len(out.Episodes) > 0 {
		result := &SeriesProbe{
			Kind:     "series",
			SeriesID: out.Series.ID,
			Title:    out.Series.Title,
			Scope:    scope,
			Seasons:  out.Seasons,
		}
		for index, episode := range out.Episodes {
			season := 1
			if episode.Season != nil && *episode.Season > 0 {
				season = *episode.Season
			}
			number := index + 1
			if episode.Episode != nil && *episode.Episode > 0 {
				number = *episode.Episode
			}
			result.Episodes = append(result.Episodes, ProbeEpisode{
				Season: season, Episode: number,
				Title: episode.Title, Duration: int(episode.Duration),
			})
		}
		return result, nil
	}
	if scope != "episode" {
		return nil, errors.New("media loader probe: not a series")
	}
	return &SeriesProbe{
		Kind: "episode", Title: out.Title, Scope: scope,
		Duration: int(out.Duration), Thumbnail: out.Thumbnail,
		Episodes: []ProbeEpisode{{
			Season: 1, Episode: 1, Title: out.Title, Duration: int(out.Duration),
		}},
	}, nil
}
