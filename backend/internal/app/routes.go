package app

import (
	"log"
	"os"

	"github.com/gofiber/fiber/v2"

	"flux/internal/config"
	"flux/internal/handlers"
	"flux/internal/middleware"
	"flux/internal/repository"
	"flux/internal/services"
)

// Регистрация маршрутов: единый список хендлеров и порядок middleware
// для групп маршрутов.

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
func registerRoutes(fiberApp *fiber.App, cfg *config.Config, h *routeHandlers, lim *rateLimiters, jwtService *services.JWTManager, userRepo *repository.UserStore, refreshRepo repository.RefreshTokenRepository) error {
	// Public auth routes. All of them are rate-limited: verify-code without a
	// limiter would allow brute-forcing the 6-digit OTP within its TTL.
	auth := fiberApp.Group("/api/auth")
	auth.Post("/request-code", lim.auth, h.auth.RequestCode)
	auth.Post("/verify-code", lim.auth, h.auth.VerifyCode)
	auth.Post("/refresh", lim.refresh, h.auth.Refresh)
	auth.Post("/logout-refresh", lim.refresh, h.auth.LogoutByRefresh)
	auth.Post("/device/code", lim.auth, h.auth.DeviceCode)
	auth.Post("/device/token", lim.device, h.auth.DeviceToken)

	// Signed stream: авторизация stateless-подписью в query, чтобы нативный
	// AudioPlaylist мог получать Range/префетч без Bearer-заголовка.
	fiberApp.Get("/api/stream/:id", lim.read, h.media.SignedStream)

	// Protected routes
	api := fiberApp.Group("/api", middleware.AuthMiddleware(jwtService, userRepo, refreshRepo))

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

	api.Get("/auth/me", lim.read, h.auth.Me)
	api.Post("/auth/logout", h.auth.Logout)
	api.Get("/auth/devices", lim.read, h.auth.ListDevices)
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
	media.Post("/stream-sign", lim.read, h.media.SignStreams)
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
	api.Get("/collections/:id", lim.read, h.collection.Get)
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

	api.Post("/media/:id/clip", requireAdmin, lim.extract, h.clip.Create)
	api.Get("/clips", requireAdmin, lim.read, h.clip.List)
	api.Get("/clips/:id", requireAdmin, lim.read, h.clip.Get)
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
	works.Get("/:id/items", lim.read, h.catalog.ListWorkItems)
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
