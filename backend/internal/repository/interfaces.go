package repository

import (
	"context"
	"time"

	"flux/internal/models"
)

// UserRepository defines data access methods for User entities.
type UserRepository interface {
	FindByEmail(ctx context.Context, email string) (*models.User, error)
	FindByID(ctx context.Context, id uint) (*models.User, error)
	Create(ctx context.Context, user *models.User) error
	Update(ctx context.Context, user *models.User) error
	// List возвращает всех пользователей по id (админка, без пагинации).
	List(ctx context.Context) ([]models.User, error)
	// SetAdmin меняет флаг администратора; нет строки — gorm.ErrRecordNotFound.
	SetAdmin(ctx context.Context, id uint, isAdmin bool) error
	Delete(ctx context.Context, id uint) error
	Count(ctx context.Context) (int64, error)
}

// MediaFilters — типизированный набор фильтров списка медиа. Нулевые
// значения полей (пустой Type, Year=0, пустой Q) означают «без фильтра».
type MediaFilters struct {
	Type models.MediaType
	Year int
	Q    string
	// ArtistID — медиа, связанные с артистом (media_artists). Тип
	// (video/audio) задаёт вызывающий через Type.
	ArtistID uint
	// SortDesc — новые сверху (по id). Нужен мем-галерее; остальные
	// разделы сохраняют исторический порядок id ASC.
	SortDesc bool
	// IncludeEpisodes — админ/отладка: вернуть эпизоды сериалов.
	// По умолчанию общий список видео их скрывает.
	IncludeEpisodes bool
	// Format — slug тега группы format (film, clip, podcast).
	Format string
	// ExcludeFormat — исключить media с этим format-тегом.
	ExcludeFormat string
	// FormatTagID — точный format-тег (AND к TagIDs): фильтр формата и
	// жанров должен пересекаться, а не складываться по OR.
	FormatTagID uint
	// TagIDs — хотя бы один из тегов (OR). Пустой — без фильтра.
	TagIDs []uint
}

// MediaRepository defines data access methods for Media entities.
type MediaRepository interface {
	FindAll(ctx context.Context, filters MediaFilters, limit, offset int) ([]models.Media, int64, error)
	// FindByIDs возвращает медиа по списку ID с Metadata и Artists.
	FindByIDs(ctx context.Context, ids []uint) ([]models.Media, error)
	FindByID(ctx context.Context, id uint) (*models.Media, error)
	// FindByPath ищет по пути, включая корзину. При нескольких строках
	// на один путь (замена файла) возвращает живую раньше trashed.
	FindByPath(ctx context.Context, path string) (*models.Media, error)
	// SetPHash записывает perceptual hash без «только непустые поля»:
	// ноль обязан затирать устаревший хэш изменённого файла.
	SetPHash(ctx context.Context, mediaID uint, phash int64) error
	// FindImagesWithPHash — кандидаты для поиска похожих мемов: только
	// живые картинки с посчитанным хэшем, кроме excludeID.
	FindImagesWithPHash(ctx context.Context, excludeID uint) ([]models.Media, error)
	// FindByPathBasic ищет по пути одним SELECT без Preload — для горячих
	// путей, где Metadata/Artists не нужны (сканирование больших библиотек).
	// Как FindByPath: живые строки раньше trashed.
	FindByPathBasic(ctx context.Context, path string) (*models.Media, error)
	FindByHash(ctx context.Context, hash string) (*models.Media, error)
	// FindBySourceHash ищет по хэшу исходника из карантина (дедуп
	// повторных заливок: у результата хэш уже другой).
	FindBySourceHash(ctx context.Context, hash string) (*models.Media, error)
	// IncrementViews добавляет один старт стриминга; ошибка не должна
	// ронять стрим, вызывающий только логирует.
	IncrementViews(ctx context.Context, id uint) error
	// FindBySourceMediaID возвращает аудиотрек, извлечённый из видео
	// mediaID (связка POST /extract). Отсутствие — gorm.ErrRecordNotFound
	// (как у FindByHash), а не nil-пара: вызывающий различает через errors.Is.
	FindBySourceMediaID(ctx context.Context, mediaID uint) (*models.Media, error)
	FindByPathPrefix(ctx context.Context, prefix string, limit, offset int) ([]models.Media, int64, error)
	// FindVideosMissingDimensions — живые видео без записанных размеров
	// кадра. Разовая заливка размеров при старте сервера: у записей,
	// созданных до появления колонок width/height, файлы не менялись,
	// поэтому обычный скан их больше не трогает.
	FindVideosMissingDimensions(ctx context.Context, limit int) ([]models.Media, error)
	FindVideosMissingDimensionsAfter(ctx context.Context, afterID uint, limit int) ([]models.Media, error)
	// FindMissingThumbnails — живые видео/картинки без URL превью.
	FindMissingThumbnails(ctx context.Context, limit int) ([]models.Media, error)
	// FindThumbnailCandidates — все видео/картинки после ID для проверки
	// не только URL, но и фактического файла превью.
	FindThumbnailCandidates(ctx context.Context, afterID uint, limit int) ([]models.Media, error)
	// FindAudioCoverCandidates — аудио без обложки с курсором по id.
	FindAudioCoverCandidates(ctx context.Context, lastID uint, limit int) ([]models.Media, error)
	// SetCoverAttempted фиксирует попытку извлечения встроенной обложки.
	SetCoverAttempted(ctx context.Context, id uint, attempted bool) error
	// SetClipSourceMediaID помечает медиа как фрагмент другого медиа.
	SetClipSourceMediaID(ctx context.Context, id, sourceID uint) error
	CountMissingThumbnails(ctx context.Context) (int64, error)
	CountMissingCovers(ctx context.Context) (int64, error)
	// UpdateDimensions записывает ТОЛЬКО размеры кадра, ничего не
	// трогая в остальных полях и связях.
	//
	// Отдельный метод, а не Update: Update работает с ассоциациями
	// (Artists), и вызов на записи, прочитанной без Preload, стирал
	// связи видео с артистами. Для технических полей, которые ставит
	// фоновая задача, рисковать ассоциациями незачем.
	UpdateDimensions(ctx context.Context, id uint, width, height int) error
	Create(ctx context.Context, media *models.Media) error
	// Update обновляет только непустые поля; ассоциации Artists заменяются
	// целиком, Metadata сохраняется upsert'ом при наличии.
	Update(ctx context.Context, media *models.Media) error
	// PatchMetadata — явный patch метаданных из админского редактора:
	// nil = поле не прислали (не трогать), указатель на пустое значение =
	// осознанная очистка. В отличие от Update, пишет и нулевые значения.
	// Вся запись (media + artists + metadata + source_url) — одна транзакция.
	PatchMetadata(ctx context.Context, id uint, patch MetadataPatch) (*models.Media, error)
	// Delete — пользовательская корзина: только флаг, связи/файлы целы,
	// восстановление мгновенное. Навсегда — PurgeMedia.
	Delete(ctx context.Context, id uint) error
	// TrashMissing — soft delete по причине пропажи файла (сканер/watcher).
	// Помечает AutoTrashed: purge такой строки не трогает файлы на диске.
	TrashMissing(ctx context.Context, id uint) error
	// RestoreMedia возвращает из корзины; путь занят живым — ErrPathConflict.
	RestoreMedia(ctx context.Context, id uint) error
	// RelinkTrashedMedia возвращает auto-trashed запись в библиотеку по
	// новому пути: файл переместили/переименовали, содержимое (хэш) то же.
	// Сохраняет избранное, прогресс и элементы коллекций. Живая строка на
	// новом пути — ErrPathConflict, не trashed — ErrNotInTrash.
	RelinkTrashedMedia(ctx context.Context, id uint, path, filename string, size int64, quickHash string) error
	// PurgeMedia сносит навсегда: связи каскадом, строка — hard.
	PurgeMedia(ctx context.Context, id uint) error
	// FindTrashedMedia грузит trashed-строку (живая — ErrNotInTrash).
	FindTrashedMedia(ctx context.Context, id uint) (*models.Media, error)
	// TrashedMedia — плоский список корзины (страница limit/offset).
	TrashedMedia(ctx context.Context, limit, offset int) ([]models.Media, error)
	// CountTrashed — размер корзины целиком.
	CountTrashed(ctx context.Context) (int64, error)
}

// ProgressRepository defines data access methods for WatchProgress entities.
type ProgressRepository interface {
	// mediaType — фильтр по типу медиа; пустая строка означает «все типы».
	FindByUser(ctx context.Context, userID uint, mediaType models.MediaType, limit, offset int) ([]models.WatchProgress, int64, error)
	FindByUserAndMedia(ctx context.Context, userID, mediaID uint) (*models.WatchProgress, error)
	Upsert(ctx context.Context, progress *models.WatchProgress) error
	Delete(ctx context.Context, userID, mediaID uint) error
}

// ArtistRepository defines data access methods for Artist entities.
type ArtistRepository interface {
	// FindAll — страница артистов (limit/offset) и их общее число.
	FindAll(ctx context.Context, limit, offset int) ([]models.Artist, int64, error)
	FindByID(ctx context.Context, id uint) (*models.Artist, error)
	FindOrCreateByName(ctx context.Context, name string) (*models.Artist, error)
	// Update переименовывает артиста. ErrArtistNameTaken — имя занято,
	// gorm.ErrRecordNotFound — артист не найден.
	Update(ctx context.Context, id uint, name string) (*models.Artist, error)
	// Touch обновляет updated_at (cache-buster обложки).
	Touch(ctx context.Context, id uint) error
}

// FavoriteRepository defines data access methods for Favorite entities.
type FavoriteRepository interface {
	FindByUser(ctx context.Context, userID uint, mediaType string, limit, offset int) ([]models.Favorite, int64, error)
	FindByUserAndMedia(ctx context.Context, userID, mediaID uint) (*models.Favorite, error)
	FindByUserAndArtist(ctx context.Context, userID, artistID uint) (*models.Favorite, error)
	FindArtistIDsByUser(ctx context.Context, userID uint) ([]uint, error)
	IsFavorited(ctx context.Context, userID, mediaID uint) (bool, error)
	IsArtistFavorited(ctx context.Context, userID, artistID uint) (bool, error)
	Create(ctx context.Context, favorite *models.Favorite) error
	Delete(ctx context.Context, userID, mediaID uint) error
	DeleteArtist(ctx context.Context, userID, artistID uint) error
}

// CollectionRepository defines data access methods for Collection entities.
type CollectionRepository interface {
	// FindByUser — страница коллекций пользователя (limit/offset) и их общее число.
	FindByUser(ctx context.Context, userID uint, limit, offset int) ([]models.Collection, int64, error)
	FindByID(ctx context.Context, id uint) (*models.Collection, error)
	// FindChildren возвращает непосредственных детей коллекции.
	FindChildren(ctx context.Context, id uint) ([]models.Collection, error)
	Create(ctx context.Context, collection *models.Collection) error
	// CreateWithParent создаёт коллекцию сразу под родителем в одной
	// транзакции (без сироты при отказе проверок).
	CreateWithParent(ctx context.Context, collection *models.Collection, parentID uint) error
	// Patch применяет переименование, смену типа и перенос в одной
	// транзакции и возвращает свежую строку для ответа. Единственная
	// точка обновления (legacy-Update удалён, обхода запретов нет).
	Patch(ctx context.Context, id uint, p CollectionPatch) (*models.Collection, error)
	// Delete — корзина: помечает поддерево, связи и элементы на месте.
	Delete(ctx context.Context, id uint) error
	// RestoreCollection возвращает поддерево из корзины; при недоступном
	// родителе коллекция встаёт в корень.
	RestoreCollection(ctx context.Context, id uint) error
	// PurgeCollection сносит поддерево навсегда (элементы + строки).
	PurgeCollection(ctx context.Context, id uint) error
	// TrashedCollections — плоский список корзины пользователя
	// (страница limit/offset).
	TrashedCollections(ctx context.Context, userID uint, limit, offset int) ([]models.Collection, error)
	// CountTrashed — размер корзины пользователя целиком.
	CountTrashed(ctx context.Context, userID uint) (int64, error)
	// FindTrashedCollection — trashed-строка своего пользователя.
	FindTrashedCollection(ctx context.Context, userID, id uint) (*models.Collection, error)
	// SubtreeStats — живые счётчики поддерева для confirm-диалога.
	SubtreeStats(ctx context.Context, id uint) (collections int64, items int64, err error)
	// SetParent переносит коллекцию под нового родителя (nil = в корень)
	// с проверкой циклов и владения внутри одной транзакции.
	SetParent(ctx context.Context, id uint, parentID *uint) error
	// IsDescendant проверяет, лежит ли descendantID в поддереве ancestorID
	// (защита от циклов при переносе).
	IsDescendant(ctx context.Context, ancestorID, descendantID uint) (bool, error)
}

// CollectionItemRepository defines data access methods for CollectionItem entities.
type CollectionItemRepository interface {
	FindByCollection(ctx context.Context, collectionID uint) ([]models.CollectionItem, error)
	FindByCollectionAndMedia(ctx context.Context, collectionID, mediaID uint) (*models.CollectionItem, error)
	// FindMediaByCollection — страница медиа коллекции (limit/offset) и их общее число.
	FindMediaByCollection(ctx context.Context, collectionID uint, limit, offset int) ([]models.Media, int64, error)
	Add(ctx context.Context, item *models.CollectionItem) error
	// AddItemAtomic добавляет элемент и присваивает позицию MAX(position)+1
	// в одной транзакции. Дубликат (collection_id, media_id) возвращается
	// как ErrDuplicateItem.
	AddItemAtomic(ctx context.Context, collectionID, mediaID uint) (models.CollectionItem, error)
	// MoveItemAtomic переносит элемент между коллекциями в одной
	// транзакции: удаляет из source и добавляет в target через ту же
	// логику позиций, что AddItemAtomic. Дубликат в target —
	// ErrDuplicateItem, сам элемент из source при этом уже удалён? Нет:
	// порядок обратный — сначала INSERT в target, затем DELETE из source,
	// чтобы дубль не приводил к потере элемента.
	MoveItemAtomic(ctx context.Context, sourceID, targetID, mediaID uint) (models.CollectionItem, error)
	// Remove удаляет элемент из коллекции и возвращает число затронутых
	// строк: 0 — элемента в коллекции не было.
	Remove(ctx context.Context, collectionID, mediaID uint) (int64, error)
	MaxPosition(ctx context.Context, collectionID uint) (int, error)
}

// LyricsRepository defines data access methods for Lyrics entities.
type LyricsRepository interface {
	FindByMediaID(ctx context.Context, mediaID uint) (*models.Lyrics, error)
	Upsert(ctx context.Context, lyrics *models.Lyrics) error
	Delete(ctx context.Context, mediaID uint) error
}

// ExtractTaskRepository defines data access methods for
// ExtractTask entities (извлечение аудио из видео, переживает рестарт).
type ExtractTaskRepository interface {
	Create(ctx context.Context, task *models.ExtractTask) error
	Get(ctx context.Context, id uint) (*models.ExtractTask, error)
	SetStatus(ctx context.Context, id uint, status, errMsg string, mediaID uint) error
	Delete(ctx context.Context, id uint) error
	FindUnfinished(ctx context.Context, active ...string) ([]models.ExtractTask, error)
	FindActiveBySource(ctx context.Context, sourceID uint, active ...string) (*models.ExtractTask, error)
}

// UploadTaskRepository defines data access methods for
// UploadTask entities (фоновая обработка загрузок, переживает рестарт).
type UploadTaskRepository interface {
	Create(ctx context.Context, task *models.UploadTask) error
	Get(ctx context.Context, id uint64) (*models.UploadTask, error)
	SetStatus(ctx context.Context, id uint64, status, errMsg string, mediaID uint) error
	SetFileHash(ctx context.Context, id uint64, fileHash string) error
	SetDuplicate(ctx context.Context, id uint64, duplicateMediaID uint, duplicateTitle string) error
	Delete(ctx context.Context, id uint64) error
	FindUnfinished(ctx context.Context, active ...string) ([]models.UploadTask, error)
	FindActiveByFilePath(ctx context.Context, filePath string, active ...string) (*models.UploadTask, error)
	FindActiveByHash(ctx context.Context, hash string, active ...string) (*models.UploadTask, error)
}

// TranscodeTaskRepository defines data access methods for
// TranscodeTask entities (нормализация видео из карантина).
type TranscodeTaskRepository interface {
	Create(ctx context.Context, task *models.TranscodeTask) error
	Get(ctx context.Context, id uint) (*models.TranscodeTask, error)
	Update(ctx context.Context, task *models.TranscodeTask) error
	// UpdateIfStatus — условная запись для воркера (см. реализацию):
	// не даёт прогрессу/финалу затоптать чужой terminal-статус.
	UpdateIfStatus(ctx context.Context, task *models.TranscodeTask, allowed ...string) (bool, error)
	FindLatestBySourcePath(ctx context.Context, sourcePath string) (*models.TranscodeTask, error)
	FindActiveBySourceHash(ctx context.Context, hash string, active ...string) (*models.TranscodeTask, error)
	// ClaimNextQueued атомарно забирает старейшее queued-задание.
	// Нет заданий — gorm.ErrRecordNotFound (как и проигрыш гонки).
	ClaimNextQueued(ctx context.Context, queued, processing string) (*models.TranscodeTask, error)
	ResetStuckProcessing(ctx context.Context, processing, queued string) (int64, error)
	DeleteTerminalBefore(ctx context.Context, before time.Time, terminal ...string) (int64, error)
	// ListTerminalBefore — терминальные задания старше порога для
	// выборочной чистки (sweep проверяет файлы перед удалением).
	ListTerminalBefore(ctx context.Context, before time.Time, afterID uint, limit int, terminal ...string) ([]models.TranscodeTask, error)
	DeleteByIDs(ctx context.Context, ids []uint) error
	ListRecent(ctx context.Context, limit int) ([]models.TranscodeTask, error)
	// ListActiveAndRecent — активные целиком + терминальные не старше
	// since. Для админки: очередь короткая, без пагинации. Порядок —
	// по id desc, сортировку «активные первыми» делает вызывающий.
	ListActiveAndRecent(ctx context.Context, since time.Time, active, terminal []string) ([]models.TranscodeTask, error)
}

// SubtitleRepository defines data access methods for Subtitle entities
// (WebVTT-сайдкары текстовых дорожек).
type SubtitleRepository interface {
	ListByMedia(ctx context.Context, mediaID uint) ([]models.Subtitle, error)
	ReplaceForMedia(ctx context.Context, mediaID uint, subs []models.Subtitle) error
	DeleteByMedia(ctx context.Context, mediaID uint) error
}

// SettingRepository — персистентные настройки инстанса (key/value).
type SettingRepository interface {
	// Get возвращает значение; ok=false, если ключа ещё нет.
	Get(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key, value string) error
	GetBool(ctx context.Context, key string) (bool, bool, error)
	SetBool(ctx context.Context, key string, value bool) error
}

// RefreshTokenRepository defines data access methods for RefreshToken entities.
type RefreshTokenRepository interface {
	Create(ctx context.Context, userID uint, rawToken string, expiresAt time.Time) error
	CreateSession(ctx context.Context, userID uint, rawToken string, expiresAt time.Time, meta SessionMeta) error
	ListByUserID(ctx context.Context, userID uint) ([]models.RefreshToken, error)
	RotateToken(ctx context.Context, oldRawToken string, userID uint, newRawToken string, expiresAt time.Time) (*models.RefreshToken, error)
	RotateTokenOnce(ctx context.Context, oldRawToken string, userID uint, newRawToken string, issuedAt, expiresAt time.Time) (*models.RefreshToken, bool, error)
	FindByToken(ctx context.Context, rawToken string) (*models.RefreshToken, error)
	DeleteByToken(ctx context.Context, rawToken string) error
	DeleteByID(ctx context.Context, id, userID uint) error
	DeleteByDeviceID(ctx context.Context, deviceID string, userID uint) error
	RenameDevice(ctx context.Context, userID uint, deviceID, name string) error
	DeleteByUserID(ctx context.Context, userID uint) error
	HasActiveDeviceSession(ctx context.Context, userID uint, deviceID string) (bool, error)
	DeleteExpired(ctx context.Context) error
}

// DeviceAuthRepository stores short-lived device-code login requests.
type DeviceAuthRepository interface {
	Create(ctx context.Context, deviceCodeHash, userCodeHash, deviceID, deviceName, platform string, expiresAt time.Time, intervalSeconds int) (*models.DeviceAuth, error)
	FindByDeviceCode(ctx context.Context, hash string) (*models.DeviceAuth, error)
	FindPendingByUserCode(ctx context.Context, hash string) (*models.DeviceAuth, error)
	Approve(ctx context.Context, userCodeHash string, userID uint) (*models.DeviceAuth, error)
	Consume(ctx context.Context, deviceCodeHash string) (*models.DeviceAuth, error)
	DeleteExpired(ctx context.Context) error
	HashCode(raw string) string
}
