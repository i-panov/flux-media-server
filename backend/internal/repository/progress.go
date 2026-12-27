package repository

import (
	"context"

	"flux/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ProgressStore struct {
	db *gorm.DB
}

func NewProgressRepository(db *gorm.DB) *ProgressStore {
	return &ProgressStore{db: db}
}

func (r *ProgressStore) FindByUser(ctx context.Context, userID uint, mediaType models.MediaType, limit, offset int) ([]models.WatchProgress, int64, error) {
	var progress []models.WatchProgress
	var total int64
	query := r.db.WithContext(ctx).
		Preload("Media"). // «продолжить просмотр» — клиенту нужен объект медиа
		Model(&models.WatchProgress{}).
		Where("user_id = ?", userID)
	// Корзина: прогресс по удалённым медиа скрываем (возобновлять
	// нечего). Подзапрос — имя таблицы прогресса не хардкодим.
	trashed := r.db.Model(&models.Media{}).Unscoped().Where("deleted_at IS NOT NULL").Select("id")
	query = query.Where("media_id NOT IN (?)", trashed)
	// Тип фильтруется в БД, а не на клиенте: общая страница последних
	// записей вытесняла бы блок одного типа записями другого.
	if mediaType != "" {
		typed := r.db.Model(&models.Media{}).Where("type = ?", mediaType).Select("id")
		query = query.Where("media_id IN (?)", typed)
	}
	// «Продолжить» — только незавершённые записи. Фильтр в БД обязателен:
	// иначе 20 свежих completed вытесняют более старые незавершённые.
	query = query.Where("completed = ?", false).
		Where("(reported_duration <= 0 OR position * 10 < reported_duration * 9)")
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}
	// Stable pagination order — most recently watched first.
	query = query.Order("updated_at DESC, id DESC")
	err := query.Find(&progress).Error
	if err != nil {
		return progress, total, err
	}
	media := make([]models.Media, 0, len(progress))
	for i := range progress {
		if progress[i].Media != nil {
			media = append(media, *progress[i].Media)
		}
	}
	if err := attachTagsToMediaRows(r.db.WithContext(ctx), media); err != nil {
		return progress, total, err
	}
	tagsByID := make(map[uint][]models.Tag, len(media))
	for i := range media {
		tagsByID[media[i].ID] = media[i].Tags
	}
	for i := range progress {
		if progress[i].Media != nil {
			progress[i].Media.Tags = tagsByID[progress[i].Media.ID]
		}
	}
	return progress, total, nil
}

func (r *ProgressStore) FindByUserAndMedia(ctx context.Context, userID, mediaID uint) (*models.WatchProgress, error) {
	var progress models.WatchProgress
	err := r.db.WithContext(ctx).Where("user_id = ? AND media_id = ?", userID, mediaID).First(&progress).Error
	return &progress, err
}

// Upsert creates or updates watch progress using a true upsert (ON CONFLICT).
// This avoids the UNIQUE violation that Save would cause on a race between
// two concurrent creations for the same (user_id, media_id).
func (r *ProgressStore) Upsert(ctx context.Context, progress *models.WatchProgress) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "media_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"position", "reported_duration", "completed", "updated_at"}),
	}).Create(progress).Error
}

func (r *ProgressStore) Delete(ctx context.Context, userID, mediaID uint) error {
	return r.db.WithContext(ctx).Where("user_id = ? AND media_id = ?", userID, mediaID).Delete(&models.WatchProgress{}).Error
}
