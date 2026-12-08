package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	fiberrecover "github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/valyala/fasthttp"
	"gorm.io/gorm"

	"flux/internal/config"
	"flux/internal/email"
	"flux/internal/handlers"
	"flux/internal/middleware"
	"flux/internal/models"
	"flux/internal/repository"
	"flux/internal/response"
	"flux/internal/services"
)

// maxAPIBodySize caps request bodies for all non-upload endpoints (JSON API).
// JSON-запросы на два порядка меньше: 512 КБ хватает самым большим bulk-
// операциям и тексту lyrics, а 256 соединений дают максимум ~128 МБ RAM
// вместо ~1 ГБ при прежних 4 МБ.
const maxAPIBodySize = 512 << 10 // 512 KB

// maxAuthBodySize — отдельный узкий лимит для публичных /api/auth/*:
// неаутентифицированный клиент не должен занимать мегабайты до того,
// как сработает rate limiter (он выполняется уже после чтения тела).
const maxAuthBodySize = 64 << 10 // 64 KB

// maxCoverBodySize — предел тела загрузки обложки: реальный лимит
// изображения 10 МБ (см. thumb.UploadCover) плюс запас на multipart.
const maxCoverBodySize = 12 << 20 // 12 MB

// minUploadSpeedFloor — минимальная скорость заливки, из которой считаем
// ReadTimeout для upload-роутов: MaxUploadSize должен успеть залиться
// даже по медленной связи. Глобальные 10 секунд рвали соединение
// посреди больших файлов (клиент видел Connection reset by peer /
// Write failed). Slowloris через это окно не пролезет: upload-роуты
// требуют auth (requireAdmin), плюс Concurrency и rate limiter.
const minUploadSpeedFloor = 50 << 10 // 50 KB/s

// uploadReadTimeout — сколько даём на чтение тела загрузки: время
// прокачки MaxUploadSize на полу minUploadSpeedFloor плюс минута запаса
// на медленный старт. Нулевой/крошечный лимит — минимум 10 минут.
func uploadReadTimeout(maxUploadSize int64) time.Duration {
	const minTimeout = 10 * time.Minute
	if maxUploadSize <= 0 {
		return minTimeout
	}
	seconds := maxUploadSize/minUploadSpeedFloor + 60
	timeout := time.Duration(seconds) * time.Second
	if timeout < minTimeout {
		return minTimeout
	}
	return timeout
}

// globalBodyLimit — запасной глобальный потолок размера тела запроса для
// fasthttp. Реальный per-route лимит задаёт HeaderReceived (см. ниже):
// не-upload роуты ограничены maxAPIBodySize, upload/cover — MaxUploadSize.
// Этот запасной лимит применяется только если HeaderReceived по какой-то
// причине не сработал, поэтому он не должен быть ниже maxAPIBodySize.
const globalBodyLimit = 25 << 20 // 25 MB

// maxConcurrentConnections — потолок одновременных соединений (fasthttp
// Concurrency). Ограничивает число параллельно буферизуемых тел.
const maxConcurrentConnections = 256

// refreshTokensPurgeInterval — периодичность очистки истёкших refresh-токенов.
const refreshTokensPurgeInterval = 24 * time.Hour

// Пути upload/cover: используются и в body-size middleware, и при
// регистрации роутов ниже — держать синхронными.
const (
	apiMediaRoute     = "/api/media"
	uploadRouteSuffix = "/upload" // POST /api/media/upload
	coverRouteSuffix  = "/cover"  // PUT /api/media/:id/cover
)

// isUploadPath определяет запросы, которым разрешены большие тела
// (multipart upload и смена обложки). Единая точка для HeaderReceived
// (лимит применяется до чтения тела) и body-size middleware.
//
// Путь нормализуется: Fiber по умолчанию роутит без учёта регистра и
// хвостового слэша, поэтому предикат обязан видеть те же пути, что роутер.
func isUploadPath(method, path string) bool {
	return isUploadOnlyPath(method, path) || isCoverPath(method, path)
}

// isUploadOnlyPath — именно multipart-загрузка (не обложки).
func isUploadOnlyPath(method, path string) bool {
	method, path = normalizeRoutePath(method, path)
	return method == fiber.MethodPost && path == apiMediaRoute+uploadRouteSuffix
}

// isCoverPath — загрузка обложки медиа или артиста.
func isCoverPath(method, path string) bool {
	method, path = normalizeRoutePath(method, path)
	if method == fiber.MethodPost &&
		strings.HasPrefix(path, "/api/artists/") &&
		strings.HasSuffix(path, coverRouteSuffix) {
		return true
	}
	return method == fiber.MethodPut &&
		strings.HasPrefix(path, apiMediaRoute+"/") && strings.HasSuffix(path, coverRouteSuffix)
}

func normalizeRoutePath(method, path string) (string, string) {
	return strings.ToUpper(method), strings.ToLower(strings.TrimSuffix(path, "/"))
}

// isWriteExemptPath — тяжёлые операции со своим бюджетом: multipart-загрузка,
// извлечение и нарезка (ffmpeg). Cover сюда не входит: отдельного лимитера
// у него не было, теперь он считается обычной мутацией + cover-лимитером.
func isWriteExemptPath(method, path string) bool {
	method, path = normalizeRoutePath(method, path)
	if isUploadOnlyPath(method, path) {
		return true
	}
	if !strings.HasPrefix(path, apiMediaRoute+"/") {
		return false
	}
	if strings.HasPrefix(path, apiMediaRoute+"/extract/") ||
		strings.HasSuffix(path, "/extract") {
		return true
	}
	return method == fiber.MethodPost && strings.HasSuffix(path, "/clip")
}

// isAuthPath — публичные auth-роуты: им хватает узкого лимита тела.
func isAuthPath(path string) bool {
	_, path = normalizeRoutePath("", path)
	return path == "/api/auth" || strings.HasPrefix(path, "/api/auth/")
}

// resolveContentPaths приводит каталоги контента к абсолютным путям.
// Дедуп по file_path, sweep по префиксу и сравнение каталогов работают со
// строками, поэтому конфиг и записи в БД обязаны совпадать независимо от
// cwd процесса.
func resolveContentPaths(cfg *config.Config) error {
	targets := []struct {
		name string
		path *string
	}{
		{"media.video_path", &cfg.Media.VideoPath},
		{"media.audio_path", &cfg.Media.AudioPath},
		{"media.image_path", &cfg.Media.ImagePath},
		{"media.thumbnail_path", &cfg.Media.ThumbnailPath},
		{"storage.originals_dir", &cfg.Storage.OriginalsDir},
		{"storage.temp_dir", &cfg.Storage.TempDir},
	}
	for _, target := range targets {
		if *target.path == "" {
			continue
		}
		abs, err := filepath.Abs(*target.path)
		if err != nil {
			return fmt.Errorf("resolve %s: %w", target.name, err)
		}
		*target.path = filepath.Clean(abs)
	}
	return nil
}

// App holds all application dependencies and the Fiber instance.
type App struct {
	Fiber        *fiber.App
	Config       *config.Config
	OTPStore     *services.OTPStore
	Watcher      *services.WatcherService
	UploadQueue  *services.UploadQueue
	ExtractQueue *services.ExtractService
	// TranscodeQueue — очередь нормализации видео из карантина.
	TranscodeQueue *services.TranscodeQueue
	ClipService    *services.ClipService
	Version        string
	sqlDB          *sql.DB
	cleanupStop    chan struct{}
	cleanupOnce    sync.Once
	scanner        *services.ScannerService
	// scanCancelFn отменяет фоновый первичный скан при Shutdown.
	// nil, если фоновый скан не был запущен.
	scanCancelFn context.CancelFunc
	// scanWG дожидается завершения фонового скана до закрытия БД.
	scanWG *sync.WaitGroup
	// backfillWG дожидается разовой заливки dimensions.
	backfillWG       *sync.WaitGroup
	thumbBackfillWG  *sync.WaitGroup
	dimensionsCancel context.CancelFunc
}

// ScanAll запускает полный скан библиотек для консольного режима (-scan).
func (a *App) ScanAll(ctx context.Context) error {
	return a.scanner.ScanAll(ctx)
}

// Option модифицирует поведение New.
type Option func(*options)

type options struct {
	// backgroundWorkers — запускать ли фоновых работников при старте:
	// первичный скан и файловый watcher.
	backgroundWorkers bool
}

// ConsoleMode отключает фоновых работников при старте (первичный скан,
// периодический скан и файловый watcher). Очереди upload/transcode/extract
// создаются как обычно: консольный скан не ставит в них задания, а их
// воркеры простаивают. Используется консольным режимом (-scan): фоновый скан
// гонялся бы с консольным за одну БД, а watcher дублировал бы события.
func ConsoleMode() Option {
	return func(o *options) {
		o.backgroundWorkers = false
	}
}

// shouldWarnOpenRegistration — true, когда открытая регистрация грозит отдать
// админа первому встречному: в БД ещё нет ни одного пользователя.
func shouldWarnOpenRegistration(allowUnknownEmail bool, userCount int64) bool {
	return allowUnknownEmail && userCount == 0
}

// New creates a new App with all dependencies wired up.
func New(cfg *config.Config, version string, opts ...Option) (*App, error) {
	// Дефолты новых секций: тесты обходят config.Load, где живут
	// основные дефолты, поэтому здесь те же значения (дублирование
	// осознанное — в одном месте их не собрать без рефакторинга Load).
	if cfg.Storage.OriginalsDir == "" {
		cfg.Storage.OriginalsDir = "./data/originals"
	}
	if cfg.Storage.TempDir == "" {
		cfg.Storage.TempDir = "./data/tmp"
	}
	// Абсолютные пути: относительные зависят от cwd, и смена способа запуска
	// выглядит как «вся библиотека пропала» — скан пишет file_path от одного
	// корня, а sweep ищет записи по другому. Канонизируем ДО миграций:
	// v14 разрешает старые относительные пути по этим корням, а не по cwd.
	if err := resolveContentPaths(cfg); err != nil {
		return nil, err
	}
	db, err := repository.InitDB(cfg.Database.Path, cfg.Server.Debug)
	if err != nil {
		return nil, fmt.Errorf("init database: %w", err)
	}

	if err := repository.RunMigrationsWithRoots(db, []string{
		cfg.Media.VideoPath,
		cfg.Media.AudioPath,
		cfg.Media.ImagePath,
		cfg.Storage.OriginalsDir,
		cfg.Storage.TempDir,
	}); err != nil {
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	if err := repository.AutoMigrate(db); err != nil {
		return nil, fmt.Errorf("migrate database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql db: %w", err)
	}

	// Repositories — конструкторы без побочных эффектов, порядок как был.
	repos := initRepositories(db, cfg)
	userRepo := repos.users
	mediaRepo := repos.media
	progressRepo := repos.progress
	favRepo := repos.favs
	colRepo := repos.collections
	colItemRepo := repos.collectionItems
	workRepo := repos.works
	franchiseRepo := repos.franchises
	lyricsRepo := repos.lyrics
	refreshTokenRepo := repos.refreshTokens
	deviceAuthRepo := repos.deviceAuths
	artistRepo := repos.artists
	taskRepo := repos.transcodeTasks
	subRepo := repos.subs
	settingRepo := repos.settings

	// Services
	otpStore := services.NewOTPStore(
		time.Duration(cfg.Auth.CodeExpiry)*time.Second,
		cfg.Auth.CodeLength,
		cfg.Auth.MaxOTPEntries,
	)

	// На error-путях освобождаем созданные ресурсы: горутину OTPStore и
	// подключение к БД. ok=true ставится перед успешным возвратом.
	ok := false
	defer func() {
		if !ok {
			otpStore.Stop()
			_ = sqlDB.Close()
		}
	}()

	jwtService := services.NewJWTService(
		cfg.Auth.JWTSecret,
		time.Duration(cfg.Auth.JWTExpiry)*time.Hour,
		time.Duration(cfg.Auth.RefreshExpiry)*time.Hour,
	)

	smtpClient := email.NewSMTPClient(email.SMTPConfig{
		Host:        cfg.Auth.SMTP.Host,
		Port:        cfg.Auth.SMTP.Port,
		Username:    cfg.Auth.SMTP.Username,
		Password:    cfg.Auth.SMTP.Password,
		From:        cfg.Auth.SMTP.From,
		RequireTLS:  cfg.Auth.SMTP.RequireTLS != nil && *cfg.Auth.SMTP.RequireTLS,
		ImplicitTLS: cfg.Auth.SMTP.ImplicitTLS,
	})

	// Сервисы создаются ПОСЛЕ канонизации: scanner кладёт thumbnail_path в
	// свой ThumbnailService, а streamer копирует MediaPaths по значению —
	// иначе они держали бы относительные пути и зависели от cwd.
	scanner := services.NewScannerService(mediaRepo, cfg)
	streamer := services.NewStreamerService(cfg)
	thumbSvc := services.NewThumbnailService(cfg.Media.ThumbnailPath)
	crf := 20
	if cfg.Transcode.CRF != nil {
		crf = *cfg.Transcode.CRF
	}
	// Дефолты read-бюджета: тесты обходят config.Load, где живут основные
	// дефолты, поэтому здесь те же значения через общие константы.
	if cfg.RateLimiter.ReadMax == 0 {
		cfg.RateLimiter.ReadMax = config.DefaultReadMax
	}
	if cfg.RateLimiter.ReadExpiration == 0 {
		cfg.RateLimiter.ReadExpiration = config.DefaultReadExpiration
	}

	// Ensure media directories exist.
	if err := os.MkdirAll(cfg.Media.VideoPath, 0750); err != nil {
		return nil, fmt.Errorf("create video dir: %w", err)
	}
	if err := os.MkdirAll(cfg.Media.AudioPath, 0750); err != nil {
		return nil, fmt.Errorf("create audio dir: %w", err)
	}
	if err := os.MkdirAll(cfg.Storage.OriginalsDir, 0750); err != nil {
		return nil, fmt.Errorf("create originals dir: %w", err)
	}
	if err := os.MkdirAll(cfg.Storage.TempDir, 0750); err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	// Каталоги контента не должны пересекаться: иначе сканер
	// проиндексирует карантин как библиотеку, а чистка удалит не то.
	// Fail fast с понятной ошибкой вместо тихих дублей.
	contentDirs := map[string]string{
		"media.video_path":      cfg.Media.VideoPath,
		"media.audio_path":      cfg.Media.AudioPath,
		"storage.originals_dir": cfg.Storage.OriginalsDir,
		"storage.temp_dir":      cfg.Storage.TempDir,
	}
	// image_path необязателен в конфиге (config.Load подставляет дефолт),
	// но тесты и встраиваемые конфиги могут его не задавать.
	if cfg.Media.ImagePath != "" {
		contentDirs["media.image_path"] = cfg.Media.ImagePath
	}
	if err := services.ValidateContentDirs(contentDirs); err != nil {
		return nil, fmt.Errorf("validate content dirs: %w", err)
	}
	if cfg.Media.ImagePath != "" {
		if err := os.MkdirAll(cfg.Media.ImagePath, 0750); err != nil {
			return nil, fmt.Errorf("create image dir: %w", err)
		}
	}

	// Очередь нормализации видео: один воркер (ffmpeg тяжёлый),
	// задания в БД (переживают рестарт).
	transcodeQueue := services.NewTranscodeQueue(
		context.Background(),
		services.TranscodeWorkerConfig{
			CRF:             crf,
			Preset:          cfg.Transcode.Preset,
			MaxHeight:       cfg.Transcode.MaxHeight,
			EstimateFactor:  cfg.Transcode.EstimateFactor,
			MaxAttempts:     cfg.Transcode.MaxAttempts,
			LibraryVideoDir: cfg.Media.VideoPath,
			OriginalsDir:    cfg.Storage.OriginalsDir,
			TempDir:         cfg.Storage.TempDir,
			AutoCleanup:     cfg.Storage.AutoCleanupOriginals,
		},
		taskRepo,
		mediaRepo,
		subRepo,
		thumbSvc,
		services.NewSystemFFmpegRunner(),
	)
	if n, err := transcodeQueue.RequeueInterrupted(context.Background()); err != nil {
		log.Printf("transcode: requeue interrupted: %v", err)
	} else if n > 0 {
		log.Printf("transcode: requeued %d interrupted tasks", n)
	}

	// Персистентная настройка авточистки перекрывает конфиг: админка
	// меняет её без рестарта. Ошибка чтения не фатальна — работаем на
	// значении из YAML (config остаётся fallback'ом).
	if enabled, ok, err := settingRepo.GetBool(context.Background(), repository.SettingAutoCleanupOriginals); err != nil {
		log.Printf("settings: read %s, using config fallback: %v", repository.SettingAutoCleanupOriginals, err)
	} else if ok {
		transcodeQueue.SetAutoCleanup(enabled)
	}

	// Открытая регистрация на пустом инстансе отдаёт админа первому
	// зарегистрировавшемуся. Предупреждение, не фатал: старт продолжается.
	if count, err := userRepo.Count(context.Background()); err == nil {
		if shouldWarnOpenRegistration(cfg.Auth.AllowUnknownEmail, count) {
			log.Printf("auth: WARNING: allow_unknown_email is enabled but no users exist yet — the first registered user will become admin; set allowed_emails first")
		}
	}

	// Фоновая очередь обработки загрузок: POST /upload сохраняет файл и
	// отвечает 202, хэш/ffprobe/ffmpeg выполняют воркеры очереди.
	// Строки заданий персистентны: рестарт поднимает незавершённые
	// обратно в очередь.
	uploadQueue := services.NewUploadQueue(context.Background(), mediaRepo, repository.NewUploadTaskRepository(db), thumbSvc,
		services.DefaultUploadQueueWorkers, services.DefaultUploadQueueLimit)

	mediaLoader := services.NewMediaLoader(
		cfg.MediaLoader.URL,
		cfg.MediaLoader.Token,
		cfg.Storage.OriginalsDir,
		cfg.Server.MaxUploadSize,
		time.Duration(cfg.MediaLoader.Timeout)*time.Second,
		uploadQueue,
		transcodeQueue,
		mediaRepo,
	)
	downloadHandler := handlers.NewDownloadHandler(mediaLoader)

	// File watcher for automatic library monitoring.
	var watcherService *services.WatcherService
	if cfg.Scanner.WatchEnabled {
		watcherService = services.NewWatcherService(scanner)
	}

	// Доверенные прокси парсим один раз: X-Forwarded-For принимаем
	// только от них, иначе клиент подделает IP и обойдёт лимитер.
	// Нужно auth-хендлеру, лимитерам, access-логгеру и HSTS.
	trustedProxies := parseTrustedProxies(cfg.Server.TrustedProxies)

	// Handlers
	authHandler := handlers.NewAuthHandler(userRepo, refreshTokenRepo, deviceAuthRepo, otpStore, jwtService, smtpClient, trustedProxies, cfg)
	mediaHandler := handlers.NewMediaHandler(mediaRepo, streamer, thumbSvc)
	thumbHandler := handlers.NewThumbHandler(mediaRepo, thumbSvc)
	uploadHandler := handlers.NewUploadHandler(mediaRepo, uploadQueue, transcodeQueue, cfg.Media, cfg.Storage, handlers.UploadConfig{
		MaxFileSize: cfg.Server.MaxUploadSize,
	})
	transcodeHandler := handlers.NewTranscodeHandler(mediaRepo, transcodeQueue)
	subsHandler := handlers.NewSubsHandler(mediaRepo, subRepo, cfg.Media)
	adminHandler := handlers.NewAdminHandler(mediaRepo, taskRepo, transcodeQueue, cfg.Storage, cfg.Media, userRepo, settingRepo)
	// Очередь извлечения аудио из видео: отдельный воркер (ffmpeg тяжёлый),
	// механика статусов — как у загрузок. Строки заданий персистентны:
	// рестарт поднимает незавершённые обратно в очередь.
	extractQueue := services.NewExtractService(
		context.Background(),
		mediaRepo,
		repository.NewExtractTaskRepository(db),
		thumbSvc,
		cfg.Media.AudioPath,
		services.DefaultExtractQueueWorkers,
		services.DefaultExtractQueueLimit,
	)
	extractHandler := handlers.NewExtractHandler(mediaRepo, extractQueue)

	progressHandler := handlers.NewProgressHandler(progressRepo, mediaRepo)
	metadataHandler := handlers.NewMetadataHandler(mediaRepo)
	favoriteHandler := handlers.NewFavoriteHandler(favRepo, mediaRepo, artistRepo)
	collectionHandler := handlers.NewCollectionHandler(colRepo, colItemRepo, mediaRepo)
	catalogHandler := handlers.NewCatalogHandler(workRepo, franchiseRepo)
	tagRepo := repository.NewTagRepository(db)
	tagHandler := handlers.NewTagHandler(tagRepo)
	clipRepo := repository.NewClipRepository(db)
	clipSvc := services.NewClipService(clipRepo, mediaRepo, cfg.Storage.OriginalsDir, transcodeQueue, uploadQueue)
	if err := clipSvc.RecoverStale(context.Background()); err != nil {
		log.Printf("clips: recover stale tasks: %v", err)
	}
	clipHandler := handlers.NewClipHandler(clipRepo, clipSvc)
	importRepo := repository.NewImportRepository(db)
	importSvc := services.NewImportService(mediaLoader, workRepo, importRepo)
	if err := importSvc.RecoverStale(context.Background()); err != nil {
		log.Printf("import: recover stale jobs: %v", err)
	}
	importHandler := handlers.NewImportHandler(mediaLoader, importRepo, importSvc)
	thumbnailStore := repository.NewThumbnailRepository(db)
	thumbnailQueue := services.NewThumbnailQueueService(thumbnailStore, mediaRepo, thumbSvc)
	maintenanceSvc := services.NewMediaMaintenanceService(mediaRepo, thumbSvc, thumbnailQueue)
	maintenanceHandler := handlers.NewMaintenanceHandler(mediaRepo, maintenanceSvc)
	trashHandler := handlers.NewTrashHandler(mediaRepo, colRepo, streamer, thumbSvc, subRepo)
	lyricsHandler := handlers.NewLyricsHandler(lyricsRepo, mediaRepo)
	artistHandler := handlers.NewArtistHandler(artistRepo, cfg.Media.ThumbnailPath)

	// Fiber app
	fiberApp := fiber.New(fiber.Config{
		ReadTimeout: 10 * time.Second,
		// WriteTimeout: 0 — fasthttp ставит write-deadline на весь ответ
		// один раз, поэтому лимит 10 мин обрывал бы стримы/скачивания
		// больших файлов. Защита от slowloris остаётся на ReadTimeout и
		// IdleTimeout.
		WriteTimeout: 0,
		IdleTimeout:  60 * time.Second,
		// Запасной глобальный лимит тела: реальные per-route лимиты задаёт
		// HeaderReceived (см. выше), это значение — только fallback.
		BodyLimit: int(min(cfg.Server.MaxUploadSize, globalBodyLimit)),
		// Ограничение одновременных соединений против исчерпания памяти.
		Concurrency: maxConcurrentConnections,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			var fiberErr *fiber.Error
			if errors.As(err, &fiberErr) {
				code = fiberErr.Code
			}
			if code == fiber.StatusRequestEntityTooLarge {
				return c.Status(code).JSON(fiber.Map{
					"error": "Request body too large",
				})
			}
			if code >= fiber.StatusInternalServerError {
				// Do not leak internal error details (paths, DB errors) to clients.
				log.Printf("internal error: %v", err)
				return c.Status(code).JSON(fiber.Map{
					"error": "Internal server error",
				})
			}
			return c.Status(code).JSON(fiber.Map{
				"error": err.Error(),
			})
		},
	})
	clientKey := makeClientKey(trustedProxies)
	initMiddleware(fiberApp, cfg, jwtService, userRepo, trustedProxies, clientKey)

	// Health check — единственный канонический эндпоинт /api/health
	// (его используют фронтенд и Dockerfile HEALTHCHECK). Версия внутри —
	// для сверки свежести бэкенда из приложения (Настройки → О приложении).
	fiberApp.Get("/api/health", func(c *fiber.Ctx) error {
		return response.OK(c, fiber.Map{
			"status":  "ok",
			"version": version,
		})
	})

	uploadKey := makeUploadKey(clientKey)
	limiters := initLimiters(cfg, clientKey, uploadKey)

	h := &routeHandlers{
		auth: authHandler, media: mediaHandler, thumb: thumbHandler,
		upload: uploadHandler, transcode: transcodeHandler, subs: subsHandler,
		admin: adminHandler, extract: extractHandler, progress: progressHandler,
		metadata: metadataHandler, favorite: favoriteHandler, collection: collectionHandler,
		catalog: catalogHandler, tag: tagHandler, clip: clipHandler,
		importH: importHandler, maintenance: maintenanceHandler, trash: trashHandler,
		lyrics: lyricsHandler, artist: artistHandler, download: downloadHandler,
	}
	if err := registerRoutes(fiberApp, cfg, h, limiters, jwtService, userRepo); err != nil {
		return nil, err
	}

	// Start file watcher if enabled.
	opt := options{backgroundWorkers: true}
	for _, apply := range opts {
		apply(&opt)
	}
	bg := startBackground(backgroundDeps{
		cfg:               cfg,
		watcher:           watcherService,
		scanner:           scanner,
		refreshTokens:     refreshTokenRepo,
		media:             mediaRepo,
		thumbnailQueue:    thumbnailQueue,
		backgroundWorkers: opt.backgroundWorkers,
	})
	ok = true
	return &App{
		Fiber:            fiberApp,
		Config:           cfg,
		OTPStore:         otpStore,
		Watcher:          watcherService,
		UploadQueue:      uploadQueue,
		ExtractQueue:     extractQueue,
		TranscodeQueue:   transcodeQueue,
		ClipService:      clipSvc,
		Version:          version,
		sqlDB:            sqlDB,
		cleanupStop:      bg.cleanupStop,
		scanner:          scanner,
		scanCancelFn:     bg.scanCancelFn,
		scanWG:           bg.scanWG,
		backfillWG:       bg.backfillWG,
		thumbBackfillWG:  bg.thumbBackfillWG,
		dimensionsCancel: bg.dimensionsCancel,
	}, nil
}

// makeUploadKey — ключ upload/write/cover-лимитеров: по пользователю,
// а не по IP (несколько админов за одним NAT не делят бюджет).
// Замыкание из New: вынесено без изменений.
func makeUploadKey(clientKey func(*fiber.Ctx) string) func(*fiber.Ctx) string {
	return func(c *fiber.Ctx) string {
		if id, ok := middleware.GetUserID(c); ok {
			return fmt.Sprintf("user:%d", id)
		}
		return clientKey(c)
	}
}

// rateLimiters — все лимитеры приложения. Собираются в initLimiters,
// порядок создания и бюджеты — как были в New.
type rateLimiters struct {
	auth              fiber.Handler
	device            fiber.Handler
	deviceApprove     fiber.Handler
	upload            fiber.Handler
	write             fiber.Handler
	extract           fiber.Handler
	cover             fiber.Handler
	uploadConcurrency fiber.Handler
	read              fiber.Handler
	refresh           fiber.Handler
}

// initLimiters — секция лимитеров New: дефолты бюджетов и 10 инстансов.
// Лимитеры Фазы 3 (uploadConcurrencyCap, getClientIP) уже вынесены ранее
// и здесь переиспользуются, а не дублируются.
func initLimiters(cfg *config.Config, clientKey, uploadKey func(*fiber.Ctx) string) *rateLimiters {
	// Auth rate limiter — parameters from config.
	authRateLimiter := limiter.New(limiter.Config{
		Max:          cfg.RateLimiter.Max,
		Expiration:   time.Duration(cfg.RateLimiter.Expiration) * time.Second,
		KeyGenerator: clientKey,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Rate limit exceeded, please try again later",
			})
		},
	})

	// Device-code poll идёт каждые 3 секунды, поэтому общий auth-лимит
	// (10/мин) его бы душил. 120/мин хватает нескольким ТВ за одним IP.
	deviceRateLimiter := limiter.New(limiter.Config{
		Max:          120,
		Expiration:   time.Minute,
		KeyGenerator: clientKey,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Rate limit exceeded, please try again later",
			})
		},
	})

	// Отдельный лимит на ручной ввод кода: 20/мин на IP. Polling
	// /device/token его не использует и остаётся на 120/мин.
	deviceApproveLimiter := limiter.New(limiter.Config{
		Max:          20,
		Expiration:   time.Minute,
		KeyGenerator: clientKey,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Rate limit exceeded, please try again later",
			})
		},
	})

	// Upload limiter — upload-запросы тяжёлые (multipart-тело), их
	// нужно лимитировать отдельно от auth-роутов.
	uploadMax := cfg.RateLimiter.UploadMax
	if uploadMax <= 0 {
		uploadMax = cfg.RateLimiter.Max * 30
	}
	uploadExpiration := cfg.RateLimiter.UploadExpiration
	if uploadExpiration <= 0 {
		uploadExpiration = cfg.RateLimiter.Expiration
	}

	uploadRateLimiter := limiter.New(limiter.Config{
		Max:          uploadMax,
		Expiration:   time.Duration(uploadExpiration) * time.Second,
		KeyGenerator: uploadKey,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Rate limit exceeded, please try again later",
			})
		},
	})

	// Write limiter — отдельный бюджет мутаций по пользователю: SQLite
	// пускает одного писателя (_txlock=immediate), поэтому поток мелких
	// POST/PUT от одного клиента тормозит всех. Чтения/стримы не страдают.
	writeMax := cfg.RateLimiter.WriteMax
	if writeMax <= 0 {
		writeMax = cfg.RateLimiter.ReadMax / 4
		if writeMax < 30 {
			writeMax = 30
		}
	}
	writeExpiration := cfg.RateLimiter.WriteExpiration
	if writeExpiration <= 0 {
		writeExpiration = cfg.RateLimiter.ReadExpiration
	}
	writeRateLimiter := limiter.New(limiter.Config{
		Max:          writeMax,
		Expiration:   time.Duration(writeExpiration) * time.Second,
		KeyGenerator: uploadKey,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Rate limit exceeded, please try again later",
			})
		},
	})

	// Extract limiter — отдельный инстанс с тем же бюджетом: им закрыты
	// запуск ffmpeg (POST) и ручная отмена (DELETE). Статус опроса и
	// готовый трек (GET) идут через read-лимитер: поллинг раз в ~1.5с
	// съедал бы строгий бюджет запуска.
	extractRateLimiter := limiter.New(limiter.Config{
		Max:          cfg.RateLimiter.Max,
		Expiration:   time.Duration(cfg.RateLimiter.Expiration) * time.Second,
		KeyGenerator: clientKey,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Rate limit exceeded, please try again later",
			})
		},
	})

	// Cover limiter: загрузка обложки и кадр из видео (синхронный ffmpeg)
	// не должны запускаться веером даже с админским токеном.
	coverRateLimiter := limiter.New(limiter.Config{
		Max:          uploadMax,
		Expiration:   time.Duration(uploadExpiration) * time.Second,
		KeyGenerator: uploadKey,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Rate limit exceeded, please try again later",
			})
		},
	})

	// Cap параллельных upload-обработок с одного ключа: N+1-й параллельный
	// запрос получает 429, слот освобождается по завершении хендлера.
	// Дефолт продублирован из config.Load: тесты собирают Config напрямую.
	uploadConcurrencyMax := cfg.RateLimiter.UploadConcurrency
	if uploadConcurrencyMax <= 0 {
		uploadConcurrencyMax = config.DefaultUploadConcurrency
	}
	uploadConcurrency := uploadConcurrencyCap(uploadConcurrencyMax, uploadKey)

	// Read limiter — отдельный щедрый инстанс для чтений/стримов: плеер
	// при сиках шлёт десятки range-запросов подряд, а списки/обложки/
	// сабы/прогресс опрашиваются постоянно — строгий бюджет 10/мин
	// (auth/upload/extract) их бы душил. Один токен без лимита даёт
	// неограниченный обход всей библиотеки, поэтому чтения лимитируем
	// отдельно, а не оставляем открытыми.
	readRateLimiter := limiter.New(limiter.Config{
		Max:          cfg.RateLimiter.ReadMax,
		Expiration:   time.Duration(cfg.RateLimiter.ReadExpiration) * time.Second,
		KeyGenerator: clientKey,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Rate limit exceeded, please try again later",
			})
		},
	})

	// Refresh/logout — отдельный bucket: автоматический refresh не должен
	// выжигать лимит OTP-входа при нескольких вкладках/NAT.
	refreshRateLimiter := limiter.New(limiter.Config{
		Max:          cfg.RateLimiter.Max,
		Expiration:   time.Duration(cfg.RateLimiter.Expiration) * time.Second,
		KeyGenerator: clientKey,
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Rate limit exceeded, please try again later",
			})
		},
	})
	return &rateLimiters{
		auth:              authRateLimiter,
		device:            deviceRateLimiter,
		deviceApprove:     deviceApproveLimiter,
		upload:            uploadRateLimiter,
		write:             writeRateLimiter,
		extract:           extractRateLimiter,
		cover:             coverRateLimiter,
		uploadConcurrency: uploadConcurrency,
		read:              readRateLimiter,
		refresh:           refreshRateLimiter,
	}
}

// routeHandlers — все хендлеры, регистрируемые в registerRoutes.
// Собираются в New из локальных переменных без переименований.
type routeHandlers struct {
	auth        *handlers.AuthHandler
	media       *handlers.MediaHandler
	thumb       *handlers.ThumbHandler
	upload      *handlers.UploadHandler
	transcode   *handlers.TranscodeHandler
	subs        *handlers.SubsHandler
	admin       *handlers.AdminHandler
	extract     *handlers.ExtractHandler
	progress    *handlers.ProgressHandler
	metadata    *handlers.MetadataHandler
	favorite    *handlers.FavoriteHandler
	collection  *handlers.CollectionHandler
	catalog     *handlers.CatalogHandler
	tag         *handlers.TagHandler
	clip        *handlers.ClipHandler
	importH     *handlers.ImportHandler
	maintenance *handlers.MaintenanceHandler
	trash       *handlers.TrashHandler
	lyrics      *handlers.LyricsHandler
	artist      *handlers.ArtistHandler
	download    *handlers.DownloadHandler
}

// registerRoutes — секция маршрутов New: auth/api-группы, write-лимитер,
// requireAdmin, все доменные группы, web-клиент. Health-эндпоинт
// регистрируется в New раньше (до лимитеров) — как был в исходном коде.
// Порядок регистрации — как был в New, поведение не меняется.
func registerRoutes(fiberApp *fiber.App, cfg *config.Config, h *routeHandlers, lim *rateLimiters, jwtService *services.JWTManager, userRepo *repository.UserStore) error {
	// Public auth routes. All of them are rate-limited: verify-code without a
	// limiter would allow brute-forcing the 6-digit OTP within its TTL.
	auth := fiberApp.Group("/api/auth")
	auth.Post("/request-code", lim.auth, h.auth.RequestCode)
	auth.Post("/verify-code", lim.auth, h.auth.VerifyCode)
	auth.Post("/refresh", lim.refresh, h.auth.Refresh)
	auth.Post("/logout-refresh", lim.refresh, h.auth.LogoutByRefresh)
	auth.Post("/device/code", lim.auth, h.auth.DeviceCode)
	auth.Post("/device/token", lim.device, h.auth.DeviceToken)

	// Protected routes
	api := fiberApp.Group("/api", middleware.AuthMiddleware(jwtService))

	// Все мутации в защищённой группе проходят write-лимитер. Тяжёлые
	// операции (upload/extract/cover/clip) уже под своими бюджетами и сюда
	// не попадают, чтобы не списывать два токена за один запрос.
	api.Use(func(c *fiber.Ctx) error {
		switch c.Method() {
		case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
			return c.Next()
		}
		if isWriteExemptPath(c.Method(), c.Path()) {
			return c.Next()
		}
		return lim.write(c)
	})

	api.Get("/auth/me", h.auth.Me)
	api.Post("/auth/logout", h.auth.Logout)
	api.Get("/auth/devices", h.auth.ListDevices)
	api.Delete("/auth/devices/:device_id", h.auth.RevokeDevice)
	api.Patch("/auth/devices/:device_id", h.auth.RenameDevice)
	api.Post("/auth/device/inspect", lim.deviceApprove, h.auth.InspectDevice)
	api.Post("/auth/device/approve", lim.deviceApprove, h.auth.ApproveDevice)

	// Admin-only middleware for destructive/administrative operations.
	requireAdmin := middleware.RequireAdmin(userRepo)

	// Админка хранилища: диск, карантин оригиналов, список и ретрай заданий.
	admin := api.Group("/admin", requireAdmin)
	admin.Get("/maintenance", lim.read, h.maintenance.Get)
	admin.Post("/maintenance/thumbnails", h.maintenance.BackfillThumbnails)
	admin.Post("/maintenance/covers", h.maintenance.BackfillCovers)
	admin.Get("/storage", lim.read, h.admin.StorageInfo)
	admin.Put("/storage/settings", h.admin.UpdateStorageSettings)
	admin.Get("/originals", lim.read, h.admin.OriginalsList)
	admin.Get("/originals/:name/download", lim.upload, h.admin.OriginalDownload)
	admin.Delete("/originals/:name", h.admin.OriginalDelete)
	admin.Get("/transcodes", lim.read, h.admin.TranscodesList)
	admin.Post("/transcodes/:id/retry", h.admin.TranscodeRetry)
	admin.Post("/downloads", lim.upload, lim.uploadConcurrency, h.download.Create)
	admin.Get("/downloads", lim.read, h.download.List)
	admin.Get("/downloads/:id", lim.read, h.download.Status)
	admin.Delete("/downloads/:id", h.download.Cancel)
	admin.Get("/users", lim.read, h.admin.UsersList)
	admin.Put("/users/:id", h.admin.UserUpdateRole)
	admin.Delete("/users/:id", h.admin.UserDelete)

	media := api.Group("/media")
	// /bulk регистрируем ДО /:id — статический путь имеет приоритет
	// в fiber, но явный порядок исключает сюрпризы при рефакторинге.
	media.Get("/bulk", lim.read, h.media.Bulk)
	media.Get("", lim.read, h.media.List)
	media.Get("/:id", lim.read, h.media.Get)
	media.Post(uploadRouteSuffix, requireAdmin, lim.upload, lim.uploadConcurrency, h.upload.Upload)
	media.Get("/uploads/:id", requireAdmin, h.upload.UploadStatus)
	media.Delete("/uploads/:id", requireAdmin, h.upload.CancelUpload)
	// Нормализации: статусы заданий карантина (та же форма, что у
	// загрузок, плюс прогресс). UploadStatus/CancelUpload тоже умеют
	// отдавать их как fallback по job_id.
	media.Get("/transcodes/:id", requireAdmin, h.transcode.TranscodeStatus)
	media.Delete("/transcodes/:id", requireAdmin, h.transcode.TranscodeCancel)
	// Субтитры: список дорожек и WebVTT-файлы (как превью — всем).
	media.Get("/:id/subs", lim.read, h.subs.ListSubs)
	media.Get("/:id/subs/:lang", lim.read, h.subs.ServeSub)
	// Извлечение аудио: POST ставит джоб (202) или сразу отдаёт готовый
	// трек (200); статусы — той же формы, что у загрузок. Тяжёлый лимитер
	// тот же, что у загрузок: ffmpeg жрёт CPU не меньше multipart-парсинга.
	media.Post("/:id/extract", requireAdmin, lim.extract, h.extract.Extract)
	// Статус и готовый трек — частые чтения (поллинг раз в 1.5с), им
	// нужен read-бюджет, а не строгий лимит запуска ffmpeg.
	media.Get("/extract/:id", requireAdmin, lim.read, h.extract.ExtractStatus)
	media.Delete("/extract/:id", requireAdmin, lim.extract, h.extract.CancelExtract)
	media.Get("/:id/extracted", requireAdmin, lim.read, h.extract.Extracted)
	media.Post("/check-hash", h.media.CheckHash)
	media.Delete("/:id", requireAdmin, h.media.Delete)
	media.Get("/:id/stream", lim.read, h.media.Stream)
	media.Get("/:id/thumb", lim.read, h.thumb.Get)
	media.Get("/:id/cover", lim.read, h.thumb.GetCover)
	media.Put("/:id"+coverRouteSuffix, requireAdmin, lim.cover, h.thumb.UploadCover)
	media.Post("/:id/cover/from-frame", requireAdmin, lim.cover, h.media.CoverFromFrame)

	progress := api.Group("/progress")
	progress.Get("", lim.read, h.progress.List)
	progress.Get("/:mediaId", lim.read, h.progress.GetOne)
	progress.Put("/:mediaId", h.progress.Update)
	progress.Delete("/:mediaId", h.progress.Delete)

	metadataGroup := api.Group("/metadata")
	metadataGroup.Get("/search", lim.read, h.metadata.Search)
	metadataGroup.Post("/:mediaId/refresh", requireAdmin, h.metadata.Refresh)
	metadataGroup.Put("/:mediaId", requireAdmin, h.metadata.Update)

	// Favorites
	api.Post("/media/:id/favorite", h.favorite.AddFavorite)
	api.Delete("/media/:id/favorite", h.favorite.RemoveFavorite)
	api.Get("/favorites", lim.read, h.favorite.ListFavorites)
	api.Get("/favorites/artists", lim.read, h.favorite.ListFavoriteArtistIDs)
	api.Post("/favorites/artist", h.favorite.AddArtistFavorite)
	api.Delete("/favorites/artist", h.favorite.RemoveArtistFavorite)

	// Artists
	artist := api.Group("/artists")
	artist.Get("", lim.read, h.artist.List)
	artist.Put("/:id", requireAdmin, h.artist.Update)
	artist.Post("/:id/cover", requireAdmin, lim.cover, h.artist.UploadCover)
	artist.Get("/:id/cover", lim.read, h.artist.GetCover)

	// Collections
	api.Post("/collections", h.collection.Create)
	api.Get("/collections", lim.read, h.collection.List)
	api.Put("/collections/:id", h.collection.Update)
	api.Delete("/collections/:id", h.collection.Delete)
	api.Post("/collections/:id/items", h.collection.AddItem)
	api.Post("/collections/:id/items/move", h.collection.MoveItem)
	// Групповые операции: сезон раскладывается по коллекции одним
	// запросом, а не по файлу.
	api.Post("/collections/:id/items/bulk", h.collection.AddItemsBulk)
	api.Post("/collections/:id/items/move/bulk", h.collection.MoveItemsBulk)
	api.Delete("/collections/:id/items", h.collection.RemoveItemsBulk)
	api.Delete("/collections/:id/items/:mediaId", h.collection.RemoveItem)
	api.Get("/collections/:id/items", lim.read, h.collection.ListItems)
	api.Get("/collections/:id/stats", lim.read, h.trash.Stats)

	// Контекст медиа в глобальном каталоге (сериал/сезон/франшиза).
	api.Get("/media/:id/catalog-context", lim.read, h.catalog.GetMediaContext)
	api.Get("/media/:id/tags", lim.read, h.tag.MediaTags)
	api.Put("/media/:id/tags", requireAdmin, h.tag.SetMediaTags)
	api.Post("/tags/bulk", requireAdmin, h.tag.BulkMediaTags)

	api.Post("/import/probe", requireAdmin, h.importH.Probe)
	api.Post("/import", requireAdmin, h.importH.Start)
	api.Get("/import", requireAdmin, h.importH.List)
	api.Get("/import/:id", requireAdmin, h.importH.Get)
	api.Delete("/import/:id", requireAdmin, h.importH.Cancel)

	api.Post("/media/:id/clip", requireAdmin, h.clip.Create)
	api.Get("/clips", requireAdmin, h.clip.List)
	api.Get("/clips/:id", requireAdmin, h.clip.Get)
	api.Delete("/clips/:id", requireAdmin, h.clip.Cancel)

	api.Get("/tags", lim.read, h.tag.List)
	api.Post("/tags", requireAdmin, h.tag.Create)
	api.Put("/tags/:id", requireAdmin, h.tag.Update)
	api.Delete("/tags/:id", requireAdmin, h.tag.Delete)

	// Глобальный каталог: чтение — всем авторизованным, запись — админу.
	works := api.Group("/works")
	works.Get("", lim.read, h.catalog.ListWorks)
	works.Post("", requireAdmin, h.catalog.CreateWork)
	works.Get("/:id/tags", lim.read, h.tag.WorkTags)
	works.Put("/:id/tags", requireAdmin, h.tag.SetWorkTags)
	works.Get("/:id", lim.read, h.catalog.GetWork)
	works.Put("/:id", requireAdmin, h.catalog.UpdateWork)
	works.Delete("/:id", requireAdmin, h.catalog.DeleteWork)
	works.Post("/:id/seasons", requireAdmin, h.catalog.CreateSeason)
	works.Put("/:id/seasons/order", requireAdmin, h.catalog.ReorderSeasons)
	works.Post("/:id/items", requireAdmin, h.catalog.AddFilm)
	works.Delete("/:id/items/:mediaId", requireAdmin, h.catalog.RemoveFilm)
	works.Put("/:id/items/order", requireAdmin, h.catalog.ReorderFilmItems)

	api.Put("/seasons/:id", requireAdmin, h.catalog.UpdateSeason)
	api.Delete("/seasons/:id", requireAdmin, h.catalog.DeleteSeason)
	api.Post("/seasons/:id/items", requireAdmin, h.catalog.AddEpisode)
	api.Delete("/seasons/:id/items/:mediaId", requireAdmin, h.catalog.RemoveEpisode)
	api.Put("/seasons/:id/items/order", requireAdmin, h.catalog.ReorderEpisodes)

	franchises := api.Group("/franchises")
	franchises.Get("", lim.read, h.catalog.ListFranchises)
	franchises.Post("", requireAdmin, h.catalog.CreateFranchise)
	franchises.Get("/:id/tags", lim.read, h.tag.FranchiseTags)
	franchises.Put("/:id/tags", requireAdmin, h.tag.SetFranchiseTags)
	franchises.Get("/:id", lim.read, h.catalog.GetFranchise)
	franchises.Put("/:id", requireAdmin, h.catalog.UpdateFranchise)
	franchises.Delete("/:id", requireAdmin, h.catalog.DeleteFranchise)
	franchises.Post("/:id/entries", requireAdmin, h.catalog.AddFranchiseEntry)
	franchises.Delete("/:id/entries/:entryId", requireAdmin, h.catalog.RemoveFranchiseEntry)
	franchises.Put("/:id/entries/order", requireAdmin, h.catalog.ReorderFranchiseEntries)

	// Trash — корзина: плоский список, восстановление, снос навсегда.
	// Медиа-ветки и Empty — под requireAdmin, как media.Delete/:id:
	// медиа глобальные, чужое сносить/возвращать нельзя.
	api.Get("/trash", lim.read, h.trash.List)
	api.Delete("/trash", requireAdmin, h.trash.Empty)
	api.Post("/trash/media/:id/restore", requireAdmin, h.trash.RestoreMedia)
	api.Delete("/trash/media/:id", requireAdmin, h.trash.PurgeMedia)
	api.Post("/trash/collections/:id/restore", h.trash.RestoreCollection)
	api.Delete("/trash/collections/:id", h.trash.PurgeCollection)

	// Lyrics
	api.Get("/media/:id/lyrics", lim.read, h.lyrics.GetLyrics)
	api.Put("/media/:id/lyrics", requireAdmin, h.lyrics.UpsertLyrics)

	// Веб-клиент: same-origin раздача web/dist (SPA) — последним
	// маршрутом, после всех /api. Пустой web_dist — API-only режим
	// (мобильные клиенты, разработка через Vite).
	// Docker-образ кладёт web в /app/web, а YAML может не задавать
	// web_dist: не оставляем контейнер API-only по умолчанию.
	if cfg.Server.WebDist == "" {
		if info, err := os.Stat("/app/web"); err == nil && info.IsDir() {
			cfg.Server.WebDist = "/app/web"
		}
	}
	if cfg.Server.WebDist != "" {
		webHandler, err := handlers.NewWebHandler(cfg.Server.WebDist)
		if err != nil {
			return err
		}
		webHandler.RegisterRoutes(fiberApp)
		log.Printf("web client: serving %s", cfg.Server.WebDist)
	}

	return nil
}

// backgroundDeps — входы фоновой секции New: всё, что нужно watcher'у,
// сканам и backfill-проходам. backgroundWorkers приходит из opts New.
type backgroundDeps struct {
	cfg               *config.Config
	watcher           *services.WatcherService
	scanner           *services.ScannerService
	refreshTokens     *repository.RefreshTokenStore
	media             *repository.MediaStore
	thumbnailQueue    *services.ThumbnailQueueService
	backgroundWorkers bool
}

// backgroundHandles — дескрипторы фоновых работников для App/Shutdown.
type backgroundHandles struct {
	scanCancelFn     context.CancelFunc
	scanWG           *sync.WaitGroup
	backfillWG       *sync.WaitGroup
	thumbBackfillWG  *sync.WaitGroup
	dimensionsCancel context.CancelFunc
	cleanupStop      chan struct{}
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

	// Periodically purge expired refresh tokens so the table does not grow
	// unboundedly.
	cleanupStop := make(chan struct{})
	goSafe(func() {
		ticker := time.NewTicker(refreshTokensPurgeInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := d.refreshTokens.DeleteExpired(context.Background()); err != nil {
					log.Printf("purge expired refresh tokens: %v", err)
				}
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
		backfillWG:       backfillWG,
		thumbBackfillWG:  thumbBackfillWG,
		dimensionsCancel: cancelDimensions,
		cleanupStop:      cleanupStop,
	}
}

// repositories — все gorm-сторы, создаваемые секцией репозиториев New.
// Порядок создания внутри initRepositories повторяет исходный порядок в New.
type repositories struct {
	users           *repository.UserStore
	media           *repository.MediaStore
	progress        *repository.ProgressStore
	favs            *repository.FavoriteStore
	collections     *repository.CollectionStore
	collectionItems *repository.CollectionItemStore
	works           *repository.WorkStore
	franchises      *repository.FranchiseStore
	lyrics          *repository.LyricsStore
	refreshTokens   *repository.RefreshTokenStore
	deviceAuths     *repository.DeviceAuthStore
	artists         *repository.ArtistStore
	transcodeTasks  *repository.TranscodeTaskStore
	subs            *repository.SubtitleStore
	settings        *repository.SettingStore
}

// initRepositories — секция репозиториев New: конструкторы без побочных
// эффектов. Pepper-дефолт перенесён дословно.
func initRepositories(db *gorm.DB, cfg *config.Config) *repositories {
	// Пустой pepper запрещён конструктором репозитория: повторяем дефолт
	// config.Load (pepper = JWTSecret) для программно собранных конфигов, которые
	// Load не проходили — например, в тестах.
	devicePepper := cfg.Auth.DevicePepper
	if devicePepper == "" {
		devicePepper = cfg.Auth.JWTSecret
	}
	return &repositories{
		users:           repository.NewUserRepository(db),
		media:           repository.NewMediaRepository(db),
		progress:        repository.NewProgressRepository(db),
		favs:            repository.NewFavoriteRepository(db),
		collections:     repository.NewCollectionRepository(db),
		collectionItems: repository.NewCollectionItemRepository(db),
		works:           repository.NewWorkRepository(db),
		franchises:      repository.NewFranchiseRepository(db),
		lyrics:          repository.NewLyricsRepository(db),
		refreshTokens:   repository.NewRefreshTokenRepository(db),
		deviceAuths:     repository.NewDeviceAuthRepository(db, devicePepper),
		artists:         repository.NewArtistRepository(db),
		transcodeTasks:  repository.NewTranscodeTaskRepository(db),
		subs:            repository.NewSubtitleRepository(db),
		settings:        repository.NewSettingRepository(db),
	}
}

// makeClientKey — ключ лимитера/логгера по IP клиента с учётом доверенных
// прокси. Замыкание из New: вынесено без изменений, используется
// initMiddleware (access-лог) и initLimiters.
func makeClientKey(trustedProxies []*net.IPNet) func(*fiber.Ctx) string {
	return func(c *fiber.Ctx) string {
		return getClientIP(c, trustedProxies)
	}
}

// initMiddleware — секция middleware New: recover, RequestID,
// SecurityHeaders, access-логгер, per-route лимиты тела (HeaderReceived),
// страховка chunked-запросов, CORS. Порядок регистрации — как был в New.
func initMiddleware(fiberApp *fiber.App, cfg *config.Config, jwtService *services.JWTManager, userRepo *repository.UserStore, trustedProxies []*net.IPNet, clientKey func(*fiber.Ctx) string) {
	fiberApp.Use(fiberrecover.New())
	// Request ID — до access-логгера: лог пишет его первой колонкой.
	fiberApp.Use(middleware.RequestID())
	fiberApp.Use(middleware.SecurityHeaders(trustedProxies))

	// Свой access-логгер вместо middleware/logger: тот пишет c.IP(), то есть
	// IP прокси (шлюз docker-бриджа), потому что EnableTrustedProxyCheck не
	// включён — доверять X-Forwarded-For целиком нельзя (Fiber берёт самый
	// левый адрес, который клиент подставляет сам). Здесь IP берётся через
	// getClientIP, а формат основан на Fiber, но первой колонкой добавлен
	// request_id.
	fiberApp.Use(requestLogger(os.Stdout, clientKey))

	// Per-route лимиты тела: fasthttp буферизует тело запроса целиком ДО
	// вызова хендлеров (в памяти, O(size) на соединение — см. комментарий
	// к max_upload_size в config.example.yaml), но HeaderReceived позволяет
	// выбрать лимит по одним лишь заголовкам — до начала чтения тела.
	// Обычные роуты ограничены maxAPIBodySize (защита от DoS), upload/cover
	// получают настоящий MaxUploadSize. Остаточный риск (атакующий шлёт
	// большие тела на upload-роут до проверки auth) ограничен Concurrency
	// и upload rate limiter'ом — это плата за поддержку больших загрузок.
	//
	// ReadTimeout тоже per-route: глобальные 10 с режут ЧТЕНИЕ ТЕЛА
	// целиком, и заливка большого файла обрывалась на середине —
	// клиент видел Connection reset by peer / Write failed.
	// До чтения тела проверяем access-токен для upload/cover: иначе
	// неаутентифицированный клиент может держать соединение с телом до
	// MaxUploadSize часами. Валидному клиенту оставляем большой лимит,
	// но с разумным потолком времени.
	uploadAuthorized := func(h *fasthttp.RequestHeader) bool {
		token := ""
		if auth := string(h.Peek("Authorization")); auth != "" {
			parts := strings.SplitN(auth, " ", 2)
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				token = parts[1]
			}
		}
		if token == "" {
			for _, part := range strings.Split(string(h.Peek("Cookie")), ";") {
				key, value, found := strings.Cut(strings.TrimSpace(part), "=")
				if found && key == middleware.CookieAccessToken {
					token = value
					break
				}
			}
		}
		if token == "" {
			return false
		}
		claims, err := jwtService.ValidateToken(token)
		if err != nil {
			return false
		}
		// Большой upload-лимит — только админам: requireAdmin выполняется
		// после чтения тела, поэтому роль проверяем здесь.
		user, err := userRepo.FindByID(context.Background(), claims.UserID)
		return err == nil && user.IsAdmin
	}
	fiberApp.Server().HeaderReceived = func(h *fasthttp.RequestHeader) fasthttp.RequestConfig {
		var u fasthttp.URI
		_ = u.Parse(nil, h.RequestURI()) // при ошибке path пуст → обычный лимит API (безопасный дефолт)
		method, path := normalizeRoutePath(string(h.Method()), string(u.Path()))
		if !isUploadPath(method, path) && isAuthPath(path) {
			return fasthttp.RequestConfig{
				MaxRequestBodySize: maxAuthBodySize,
				ReadTimeout:        30 * time.Second,
			}
		}
		if isUploadPath(method, path) {
			if !uploadAuthorized(h) {
				return fasthttp.RequestConfig{
					MaxRequestBodySize: maxAPIBodySize,
					ReadTimeout:        30 * time.Second,
				}
			}
			if isCoverPath(method, path) {
				return fasthttp.RequestConfig{
					MaxRequestBodySize: maxCoverBodySize,
					ReadTimeout:        uploadReadTimeout(maxCoverBodySize),
				}
			}
			return fasthttp.RequestConfig{
				MaxRequestBodySize: int(cfg.Server.MaxUploadSize),
				ReadTimeout:        uploadReadTimeout(cfg.Server.MaxUploadSize),
			}
		}
		return fasthttp.RequestConfig{MaxRequestBodySize: maxAPIBodySize}
	}

	// fasthttp буферизует тело запроса в памяти; реальные лимиты задаёт
	// HeaderReceived (см. выше) — этот middleware остаётся страховкой для
	// chunked/streamed запросов (ContentLength == -1), которые fasthttp
	// буферизует без Content-Length.
	// Исключения — по зарегистрированным путям (см. константы):
	// POST /api/media/upload и PUT /api/media/:id/cover (multipart).
	fiberApp.Use(func(c *fiber.Ctx) error {
		if isUploadPath(c.Method(), c.Path()) {
			return c.Next()
		}
		if c.Request().Header.ContentLength() == -1 {
			return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{
				"error": "Chunked/streamed request body not allowed",
			})
		}
		if int64(c.Request().Header.ContentLength()) > maxAPIBodySize {
			return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{
				"error": "Request body too large",
			})
		}
		return c.Next()
	})

	// Пустой CORSOrigins = same-origin only: middleware не регистрируем
	// вообще (fiber подменил бы пустое значение на "*"). Same-origin
	// запросам CORS-заголовки не нужны.
	if cfg.Server.CORSOrigins != "" {
		allowOrigins := cfg.Server.CORSOrigins
		fiberApp.Use(cors.New(cors.Config{
			AllowOrigins:     allowOrigins,
			AllowMethods:     "GET, POST, PUT, DELETE, OPTIONS",
			AllowHeaders:     "Origin, Content-Type, Accept, Authorization",
			AllowCredentials: allowOrigins != "*",
		}))
	}
}

// Listen starts the HTTP server on the configured host and port.
func (a *App) Listen() error {
	host := a.Config.Server.Host
	port := a.Config.Server.Port
	log.Printf("Flux Media Server %s starting on %s:%d", a.Version, host, port)
	return a.Fiber.Listen(fmt.Sprintf("%s:%d", host, port))
}

// requestLogger — access-лог, формат основан на middleware/logger Fiber, но
// первой колонкой добавлен request_id, а IP берётся через getClientIP, то есть
// с учётом trusted_proxies. Пишем напрямую в stdout: log.Printf добавил бы
// свой префикс даты к уже готовой строке.
func requestLogger(out io.Writer, clientIP func(*fiber.Ctx) string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		stop := time.Now()

		msg := "-"
		if err != nil {
			msg = err.Error()
		}
		requestID, _ := c.Locals("request_id").(string)
		if requestID == "" {
			requestID = "-"
		}
		fmt.Fprintf(out, "%s | %s | %d | %13v | %s | %s | %s | %s\n",
			requestID,
			stop.Format("15:04:05"),
			c.Response().StatusCode(),
			stop.Sub(start),
			clientIP(c),
			c.Method(),
			c.Path(),
			msg,
		)
		return err
	}
}

// uploadConcurrencyCap ограничивает параллельные upload-ОБРАБОТКИ с одного
// ключа (авторизованный user → userID, иначе IP). Это НЕ лимит RAM: тело уже
// отбуферизовано HeaderReceived до middleware — см. комментарий выше.
// Слоты в map живут до рестарта (по одному маленькому каналу на ключ).
//
// keyFn вынесен параметром, потому что ключ uploadKey — замыкание внутри New
// (захватывает trustedProxies), а не пакетная функция; на регистрации
// передаётся uploadKey как есть.
func uploadConcurrencyCap(max int, keyFn func(*fiber.Ctx) string) fiber.Handler {
	var mu sync.Mutex
	slots := map[string]chan struct{}{}
	slotFor := func(key string) chan struct{} {
		mu.Lock()
		defer mu.Unlock()
		ch, ok := slots[key]
		if !ok {
			ch = make(chan struct{}, max)
			slots[key] = ch
		}
		return ch
	}
	return func(c *fiber.Ctx) error {
		slot := slotFor(keyFn(c))
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
			return c.Next()
		default:
			return response.Error(c, fiber.StatusTooManyRequests, "Too many concurrent uploads")
		}
	}
}

// getClientIP возвращает IP клиента для rate limiter и access-лога.
// X-Forwarded-For /
// X-Real-IP принимаются только если непосредственный peer входит в
// trusted_proxies: иначе клиент подделает IP и получит уникальный ключ
// на каждый запрос. Пустой список — заголовки игнорируются.
func getClientIP(c *fiber.Ctx, trusted []*net.IPNet) string {
	peer := net.ParseIP(c.IP())
	if len(trusted) == 0 || peer == nil || !ipTrusted(peer, trusted) {
		return c.IP()
	}
	// Идём по X-Forwarded-For справа налево: правый адрес добавил
	// ближайший доверенный прокси, левые мог подставить клиент.
	parts := strings.Split(c.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		ip := net.ParseIP(strings.TrimSpace(parts[i]))
		if ip == nil {
			continue
		}
		if !ipTrusted(ip, trusted) {
			return ip.String()
		}
	}
	// X-Real-IP не используем: прокси не обязан его санитизировать,
	// а клиент получает произвольный ключ лимитера.
	return c.IP()
}

func parseTrustedProxies(raw string) []*net.IPNet {
	var result []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		if !strings.Contains(value, "/") {
			if ip := net.ParseIP(value); ip != nil {
				bits := 32
				if ip.To4() == nil {
					bits = 128
				}
				value = fmt.Sprintf("%s/%d", ip.String(), bits)
			}
		}
		if _, network, err := net.ParseCIDR(value); err == nil {
			// Слишком широкий префикс делает X-Forwarded-For клиентским:
			// любой сможет подставить IP и обойти все лимитеры.
			ones, bits := network.Mask.Size()
			if (bits == 32 && ones < 8) || (bits == 128 && ones < 16) {
				log.Printf("trusted_proxies: ignoring too broad network %q (%d/%d): X-Forwarded-For would be client-controlled", value, ones, bits)
				continue
			}
			result = append(result, network)
			continue
		}
		log.Printf("trusted_proxies: ignoring invalid entry %q", value)
	}
	return result
}

func ipTrusted(ip net.IP, trusted []*net.IPNet) bool {
	for _, network := range trusted {
		if network.Contains(ip) {
			return true
		}
	}
	return false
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
	// Фоновый скан обязан завершиться до закрытия БД: его контекст уже
	// отменён выше (scanCancelFn), все операции сканера ctx-aware, так
	// что Wait завершается быстро. Патологический случай (застрявший
	// внешний процесс сверх его таймаута) не должен блокировать Shutdown
	// дольше бюджета shutdownCtx — ждём с дедлайном.
	if a.scanWG != nil {
		scanDone := make(chan struct{})
		go func() {
			a.scanWG.Wait()
			close(scanDone)
		}()
		select {
		case <-scanDone:
		case <-shutdownCtx.Done():
			log.Printf("shutdown: timed out waiting for background scan; closing database anyway")
		}
	}
	if a.backfillWG != nil {
		backfillDone := make(chan struct{})
		go func() {
			a.backfillWG.Wait()
			close(backfillDone)
		}()
		select {
		case <-backfillDone:
		case <-shutdownCtx.Done():
			log.Printf("shutdown: timed out waiting for dimensions backfill; closing database anyway")
		}
	}
	if a.thumbBackfillWG != nil {
		thumbDone := make(chan struct{})
		go func() {
			a.thumbBackfillWG.Wait()
			close(thumbDone)
		}()
		select {
		case <-thumbDone:
		case <-shutdownCtx.Done():
			log.Printf("shutdown: timed out waiting for media maintenance; closing database anyway")
		}
	}
	if a.sqlDB != nil {
		if dbErr := a.sqlDB.Close(); dbErr != nil && err == nil {
			err = dbErr
		}
	}
	return err
}
