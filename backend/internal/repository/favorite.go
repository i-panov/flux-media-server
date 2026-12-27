package repository

import (
	"context"
	"errors"

	"flux/internal/models"

	"gorm.io/gorm"
)

type FavoriteStore struct {
	db *gorm.DB
}

func NewFavoriteRepository(db *gorm.DB) *FavoriteStore {
	return &FavoriteStore{db: db}
}

func (r *FavoriteStore) FindByUser(ctx context.Context, userID uint, mediaType string, limit, offset int) ([]models.Favorite, int64, error) {
	var favs []models.Favorite
	var total int64
	query := r.db.WithContext(ctx).Model(&models.Favorite{}).Where("user_id = ?", userID)
	// Корзина: избранное на удалённые медиа скрываем подзапросом, а не
	// JOIN — у artist-избранного media_id NULL, INNER JOIN его бы уронил.
	// Подзапрос вместо JOIN заодно не требует знать имя таблицы media.
	trashed := r.db.Model(&models.Media{}).Unscoped().Where("deleted_at IS NOT NULL").Select("id")
	query = query.Where("favorites.media_id IS NULL OR favorites.media_id NOT IN (?)", trashed)
	if mediaType != "" {
		// Filter media favorites by the media's type (video/audio).
		query = query.Joins("JOIN media ON media.id = favorites.media_id").
			Where("media.type = ? AND favorites.media_id IS NOT NULL", mediaType)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}
	// Stable pagination order.
	query = query.Order("favorites.id ASC")
	// Preload the media object so the client does not need an N+1 request
	// per favorite row.
	err := query.Preload("Media").Find(&favs).Error
	if err != nil {
		return favs, total, err
	}
	// Preload artists отдельным запросом: many2many preload через GORM
	// даёт декартово произведение, а карточке аудио нужны исполнители.
	media := make([]models.Media, 0, len(favs))
	for i := range favs {
		if favs[i].Media != nil {
			media = append(media, *favs[i].Media)
		}
	}
	if len(media) > 0 {
		if err := LoadArtistsForMedia(r.db.WithContext(ctx), media); err != nil {
			return favs, total, err
		}
		artistsByID := make(map[uint][]models.Artist, len(media))
		for i := range media {
			artistsByID[media[i].ID] = media[i].Artists
		}
		for i := range favs {
			if favs[i].Media != nil {
				favs[i].Media.Artists = artistsByID[favs[i].Media.ID]
			}
		}
		if err := attachTagsToMediaRows(r.db.WithContext(ctx), media); err != nil {
			return favs, total, err
		}
		tagsByID := make(map[uint][]models.Tag, len(media))
		for i := range media {
			tagsByID[media[i].ID] = media[i].Tags
		}
		for i := range favs {
			if favs[i].Media != nil {
				favs[i].Media.Tags = tagsByID[favs[i].Media.ID]
			}
		}
	}
	return favs, total, nil
}

func (r *FavoriteStore) FindByUserAndMedia(ctx context.Context, userID, mediaID uint) (*models.Favorite, error) {
	var fav models.Favorite
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND media_id = ?", userID, mediaID).
		First(&fav).Error
	return &fav, err
}

func (r *FavoriteStore) FindArtistIDsByUser(ctx context.Context, userID uint) ([]uint, error) {
	var ids []uint
	err := r.db.WithContext(ctx).Model(&models.Favorite{}).
		Where("user_id = ? AND artist_id IS NOT NULL", userID).
		Pluck("artist_id", &ids).Error
	return ids, err
}

func (r *FavoriteStore) FindByUserAndArtist(ctx context.Context, userID, artistID uint) (*models.Favorite, error) {
	var fav models.Favorite
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND artist_id = ?", userID, artistID).
		First(&fav).Error
	return &fav, err
}

// IsFavorited сообщает, есть ли у пользователя медиа-фavorite на запись.
// Общая логика с FindByUserAndMedia — тот же WHERE (user_id, media_id).
func (r *FavoriteStore) IsFavorited(ctx context.Context, userID, mediaID uint) (bool, error) {
	_, err := r.FindByUserAndMedia(ctx, userID, mediaID)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return false, err
}

func (r *FavoriteStore) IsArtistFavorited(ctx context.Context, userID, artistID uint) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.Favorite{}).
		Where("user_id = ? AND artist_id = ?", userID, artistID).
		Count(&count).Error
	return count > 0, err
}

func (r *FavoriteStore) Create(ctx context.Context, favorite *models.Favorite) error {
	return r.db.WithContext(ctx).Create(favorite).Error
}

func (r *FavoriteStore) Delete(ctx context.Context, userID, mediaID uint) error {
	result := r.db.WithContext(ctx).
		Where("user_id = ? AND media_id = ?", userID, mediaID).
		Delete(&models.Favorite{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *FavoriteStore) DeleteArtist(ctx context.Context, userID, artistID uint) error {
	result := r.db.WithContext(ctx).
		Where("user_id = ? AND artist_id = ?", userID, artistID).
		Delete(&models.Favorite{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
