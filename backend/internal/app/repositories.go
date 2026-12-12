package app

import (
	"gorm.io/gorm"

	"flux/internal/config"
	"flux/internal/repository"
)

// Создание gorm-сторов приложения.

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
