package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"

	"flux/internal/config"
	"flux/internal/email"
	"flux/internal/handlers"
	"flux/internal/repository"
	"flux/internal/response"
	"flux/internal/services"
)

// globalBodyLimit — запасной глобальный потолок размера тела запроса для
// fasthttp. Реальный per-route лимит задаёт HeaderReceived (см. ниже):
// не-upload роуты ограничены maxAPIBodySize, upload/cover — MaxUploadSize.
// Этот запасной лимит применяется только если HeaderReceived по какой-то
// причине не сработал, поэтому он не должен быть ниже maxAPIBodySize.
const globalBodyLimit = 25 << 20 // 25 MB

// maxConcurrentConnections — потолок одновременных соединений (fasthttp
// Concurrency). Ограничивает число параллельно буферизуемых тел.
const maxConcurrentConnections = 256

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
	// MediaLoader, ImportService и Maintenance держат фоновые горутины,
	// пишущие в БД: Shutdown останавливает их до закрытия БД.
	MediaLoader   *services.MediaLoader
	ImportService *services.ImportService
	Maintenance   *services.MediaMaintenanceService
	Version       string
	sqlDB         *sql.DB
	cleanupStop   chan struct{}
	cleanupOnce   sync.Once
	scanner       *services.ScannerService
	// scanCancelFn отменяет фоновый первичный скан при Shutdown.
	// nil, если фоновый скан не был запущен.
	scanCancelFn context.CancelFunc
	// scanWG дожидается завершения фонового скана до закрытия БД,
	// purgeWG — горутины чистки auth-токенов.
	scanWG  *sync.WaitGroup
	purgeWG *sync.WaitGroup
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
	if cfg.Auth.RefreshExpiry <= 0 {
		cfg.Auth.RefreshExpiry = 720
	}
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

	if err := repository.BackupBeforeMigrations(db, cfg.Database.Path); err != nil {
		return nil, fmt.Errorf("backup database: %w", err)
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

	// Схему ведут goose-миграции (плюс baseline v17). GORM AutoMigrate в
	// production не запускаем: при расхождении моделей он мог пересоздать
	// таблицу через DROP TABLE с каскадным удалением дочерних строк.
	if err := repository.FinalizeSchema(db); err != nil {
		return nil, fmt.Errorf("finalize schema: %w", err)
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

	// На error-путях освобождаем созданные ресурсы: горутину OTPStore,
	// очереди и подключение к БД. ok=true ставится перед успешным возвратом.
	ok := false
	var onErrorCleanups []func()
	defer func() {
		if !ok {
			for i := len(onErrorCleanups) - 1; i >= 0; i-- {
				onErrorCleanups[i]()
			}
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
	if cfg.Media.ThumbnailPath != "" {
		contentDirs["media.thumbnail_path"] = cfg.Media.ThumbnailPath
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
	onErrorCleanups = append(onErrorCleanups, transcodeQueue.Stop)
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
	onErrorCleanups = append(onErrorCleanups, uploadQueue.Stop)

	mediaLoader := services.NewMediaLoader(
		cfg.MediaLoader.URL,
		cfg.MediaLoader.Token,
		cfg.Storage.OriginalsDir,
		cfg.Media.AudioPath,
		cfg.Server.MaxUploadSize,
		time.Duration(cfg.MediaLoader.Timeout)*time.Second,
		uploadQueue,
		transcodeQueue,
		mediaRepo,
	)
	onErrorCleanups = append(onErrorCleanups, mediaLoader.Stop)
	downloadHandler := handlers.NewDownloadHandler(mediaLoader)

	// File watcher for automatic library monitoring.
	var watcherService *services.WatcherService
	if cfg.Scanner.WatchEnabled {
		watcherService = services.NewWatcherService(scanner)
		onErrorCleanups = append(onErrorCleanups, watcherService.Stop)
	}

	// Доверенные прокси парсим один раз: X-Forwarded-For принимаем
	// только от них, иначе клиент подделает IP и обойдёт лимитер.
	// Нужно auth-хендлеру, лимитерам, access-логгеру и HSTS.
	trustedProxies := parseTrustedProxies(cfg.Server.TrustedProxies)

	// Handlers
	authHandler := handlers.NewAuthHandler(userRepo, refreshTokenRepo, deviceAuthRepo, otpStore, jwtService, smtpClient, trustedProxies, cfg)
	streamSigner := services.NewStreamSigner(
		cfg.Auth.StreamSigningSecret,
		cfg.Auth.JWTSecret,
		time.Duration(cfg.Auth.StreamTokenTTL)*time.Second,
	)
	mediaHandler := handlers.NewMediaHandler(mediaRepo, streamer, thumbSvc, streamSigner, userRepo, refreshTokenRepo)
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
	onErrorCleanups = append(onErrorCleanups, extractQueue.Stop)
	extractHandler := handlers.NewExtractHandler(mediaRepo, extractQueue)

	progressHandler := handlers.NewProgressHandler(progressRepo, mediaRepo)
	metadataHandler := handlers.NewMetadataHandler(mediaRepo)
	favoriteHandler := handlers.NewFavoriteHandler(favRepo, mediaRepo, artistRepo)
	collectionHandler := handlers.NewCollectionHandler(colRepo, colItemRepo, mediaRepo)
	catalogHandler := handlers.NewCatalogHandler(workRepo, franchiseRepo)
	tagRepo := repository.NewTagRepository(db)
	tagHandler := handlers.NewTagHandler(tagRepo)
	clipRepo := repository.NewClipRepository(db)
	clipSvc := services.NewClipService(clipRepo, mediaRepo, cfg.Storage.OriginalsDir, cfg.Media.AudioPath, transcodeQueue, uploadQueue)
	onErrorCleanups = append(onErrorCleanups, clipSvc.Stop)
	if err := clipSvc.RecoverStale(context.Background()); err != nil {
		log.Printf("clips: recover stale tasks: %v", err)
	}
	clipHandler := handlers.NewClipHandler(clipRepo, clipSvc)
	importRepo := repository.NewImportRepository(db)
	importSvc := services.NewImportService(mediaLoader, workRepo, importRepo)
	onErrorCleanups = append(onErrorCleanups, importSvc.Stop)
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
		// Конечный WriteTimeout: 10 мин обрывали большие стримы, но
		// бесконечно висящий медленный читатель занимает соединение из
		// общего пула. 60 минут покрывает даже большие файлы.
		WriteTimeout: 60 * time.Minute,
		IdleTimeout:  60 * time.Second,
		// Потоковый разбор тела: upload не буферизует файл целиком в памяти
		// (multipart.NewReader пишет сразу во временный файл). Формы
		// обложек разбираются лениво самим fasthttp.
		StreamRequestBody:            true,
		DisablePreParseMultipartForm: true,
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
			"status":          "ok",
			"version":         version,
			"max_upload_size": cfg.Server.MaxUploadSize,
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
	if err := registerRoutes(fiberApp, cfg, h, limiters, jwtService, userRepo, refreshTokenRepo); err != nil {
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
		deviceAuths:       deviceAuthRepo,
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
		MediaLoader:      mediaLoader,
		ImportService:    importSvc,
		Maintenance:      maintenanceSvc,
		Version:          version,
		sqlDB:            sqlDB,
		cleanupStop:      bg.cleanupStop,
		scanner:          scanner,
		scanCancelFn:     bg.scanCancelFn,
		scanWG:           bg.scanWG,
		purgeWG:          bg.purgeWG,
		backfillWG:       bg.backfillWG,
		thumbBackfillWG:  bg.thumbBackfillWG,
		dimensionsCancel: bg.dimensionsCancel,
	}, nil
}
