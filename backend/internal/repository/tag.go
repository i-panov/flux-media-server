package repository

import (
	"context"
	"errors"
	"strings"

	"flux/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrTagGroupInvalid   = errors.New("invalid tag group")
	ErrTagSlugRequired   = errors.New("tag slug is required")
	ErrTagNameRequired   = errors.New("tag name is required")
	ErrTagSlugTaken      = errors.New("tag slug already exists in this group")
	ErrTooManyFormatTags = errors.New("only one format tag is allowed")
	ErrFormatOnWork      = errors.New("format tags apply only to media")
	ErrTagsForImage      = errors.New("images cannot have tags")
	ErrTagNotFound       = errors.New("tag not found")
	ErrTagGroupImmutable = errors.New("tag group cannot be changed")
	ErrSystemTagDelete   = errors.New("system format tags cannot be deleted")
)

type TagStore struct {
	db *gorm.DB
}

func NewTagRepository(db *gorm.DB) *TagStore {
	return &TagStore{db: db}
}

func validTagGroup(group string) bool {
	return group == models.TagGroupFormat || group == models.TagGroupGenre
}

func normalizeTagSlug(slug string) string {
	return strings.ToLower(strings.TrimSpace(slug))
}

func (r *TagStore) List(ctx context.Context, group string) ([]models.Tag, error) {
	var rows []models.Tag
	query := r.db.WithContext(ctx)
	if group != "" {
		if !validTagGroup(group) {
			return nil, ErrTagGroupInvalid
		}
		query = query.Where("tag_group = ?", group)
	}
	err := query.Order("tag_group ASC, name COLLATE NOCASE ASC, id ASC").Find(&rows).Error
	return rows, err
}

func (r *TagStore) Create(ctx context.Context, tag *models.Tag) error {
	if !validTagGroup(tag.Group) {
		return ErrTagGroupInvalid
	}
	tag.Slug = normalizeTagSlug(tag.Slug)
	tag.Name = strings.TrimSpace(tag.Name)
	if tag.Slug == "" {
		return ErrTagSlugRequired
	}
	if tag.Name == "" {
		return ErrTagNameRequired
	}
	if err := r.db.WithContext(ctx).Create(tag).Error; err != nil {
		if isUniqueViolation(err) {
			return ErrTagSlugTaken
		}
		return err
	}
	return nil
}

func (r *TagStore) Update(ctx context.Context, id uint, group, slug, name string) (*models.Tag, error) {
	var tag models.Tag
	if err := r.db.WithContext(ctx).First(&tag, id).Error; err != nil {
		return nil, err
	}
	if group != "" && !validTagGroup(group) {
		return nil, ErrTagGroupInvalid
	}
	if group != "" && group != tag.Group {
		return nil, ErrTagGroupImmutable
	}
	updates := map[string]any{}
	if slug != "" {
		normalized := normalizeTagSlug(slug)
		if normalized == "" {
			return nil, ErrTagSlugRequired
		}
		updates["slug"] = normalized
	}
	if name != "" {
		normalized := strings.TrimSpace(name)
		if normalized == "" {
			return nil, ErrTagNameRequired
		}
		updates["name"] = normalized
	}
	if len(updates) > 0 {
		if err := r.db.WithContext(ctx).Model(&tag).Updates(updates).Error; err != nil {
			if isUniqueViolation(err) {
				return nil, ErrTagSlugTaken
			}
			return nil, err
		}
	}
	if err := r.db.WithContext(ctx).First(&tag, id).Error; err != nil {
		return nil, err
	}
	return &tag, nil
}

func (r *TagStore) Delete(ctx context.Context, id uint) error {
	var tag models.Tag
	if err := r.db.WithContext(ctx).First(&tag, id).Error; err != nil {
		return err
	}
	// Системные теги формата пересоздаются при старте, а каскад удаления
	// снял бы их со всех медиа и оставил фильтры пустыми.
	if tag.Group == models.TagGroupFormat {
		return ErrSystemTagDelete
	}
	return r.db.WithContext(ctx).Delete(&models.Tag{}, id).Error
}

func loadTagsByIDs(tx *gorm.DB, tagIDs []uint) ([]models.Tag, error) {
	if len(tagIDs) == 0 {
		return nil, nil
	}
	var tags []models.Tag
	if err := tx.Where("id IN ?", tagIDs).Find(&tags).Error; err != nil {
		return nil, err
	}
	if len(tags) != len(uniqueIDs(tagIDs)) {
		return nil, ErrTagNotFound
	}
	return tags, nil
}

// replaceTags — общий каркас установки тегов сущности: проверить владельца,
// загрузить и провалидировать теги, заменить связи. Различаются только
// таблица связи, модель владельца и правило групп (format-теги).
func replaceTags[T any](
	db *gorm.DB,
	ownerID uint,
	tagIDs []uint,
	table, ownerColumn string,
	validate func(T, []models.Tag) error,
) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var owner T
		if err := tx.First(&owner, ownerID).Error; err != nil {
			return err
		}
		tags, err := loadTagsByIDs(tx, tagIDs)
		if err != nil {
			return err
		}
		if validate != nil {
			if err := validate(owner, tags); err != nil {
				return err
			}
		}
		if err := tx.Exec("DELETE FROM "+table+" WHERE "+ownerColumn+" = ?", ownerID).Error; err != nil {
			return err
		}
		for _, id := range uniqueIDs(tagIDs) {
			if err := tx.Exec("INSERT INTO "+table+" ("+ownerColumn+", tag_id) VALUES (?, ?)", ownerID, id).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func uniqueIDs(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// formatForbidden — format-теги относятся к файлу, а не к произведению
// или франшизе.
func formatForbidden(tags []models.Tag) error {
	for _, tag := range tags {
		if tag.Group == models.TagGroupFormat {
			return ErrFormatOnWork
		}
	}
	return nil
}

func checkFormatExclusive(tags []models.Tag) error {
	count := 0
	for _, tag := range tags {
		if tag.Group == models.TagGroupFormat {
			count++
		}
	}
	if count > 1 {
		return ErrTooManyFormatTags
	}
	return nil
}

func (r *TagStore) SetMediaTags(ctx context.Context, mediaID uint, tagIDs []uint) error {
	return replaceTags(r.db.WithContext(ctx), mediaID, tagIDs, "media_tags", "media_id",
		func(media models.Media, tags []models.Tag) error {
			if media.Type == models.MediaTypeImage {
				return ErrTagsForImage
			}
			return checkFormatExclusive(tags)
		})
}

func (r *TagStore) SetWorkTags(ctx context.Context, workID uint, tagIDs []uint) error {
	return replaceTags(r.db.WithContext(ctx), workID, tagIDs, "work_tags", "work_id",
		func(_ models.Work, tags []models.Tag) error { return formatForbidden(tags) })
}

func (r *TagStore) SetFranchiseTags(ctx context.Context, franchiseID uint, tagIDs []uint) error {
	return replaceTags(r.db.WithContext(ctx), franchiseID, tagIDs, "franchise_tags", "franchise_id",
		func(_ models.Franchise, tags []models.Tag) error { return formatForbidden(tags) })
}

// BulkMediaTags добавляет или снимает тег у набора медиа. Для
// format-тега добавление заменяет текущий формат, сохраняя инвариант
// «один формат на видео».
func (r *TagStore) BulkMediaTags(ctx context.Context, mediaIDs []uint, tagID uint, add bool) (int, error) {
	ids := uniqueIDs(mediaIDs)
	if len(ids) == 0 {
		return 0, nil
	}
	affected := 0
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var tag models.Tag
		if err := tx.First(&tag, tagID).Error; err != nil {
			return err
		}
		var medias []models.Media
		if err := tx.Where("id IN ?", ids).Find(&medias).Error; err != nil {
			return err
		}
		if len(medias) != len(ids) {
			return ErrTagNotFound
		}
		for _, media := range medias {
			if media.Type == models.MediaTypeImage {
				return ErrTagsForImage
			}
		}
		if !add {
			res := tx.Where("tag_id = ? AND media_id IN ?", tagID, ids).Delete(&models.MediaTag{})
			if res.Error != nil {
				return res.Error
			}
			affected = int(res.RowsAffected)
			return nil
		}
		if tag.Group == models.TagGroupFormat {
			if err := tx.Where(`media_id IN ? AND tag_id IN (
				SELECT id FROM tags WHERE tag_group = ?)`, ids, models.TagGroupFormat).
				Delete(&models.MediaTag{}).Error; err != nil {
				return err
			}
		}
		for _, id := range ids {
			res := tx.Clauses(clause.OnConflict{DoNothing: true}).
				Create(&models.MediaTag{MediaID: id, TagID: tagID})
			if res.Error != nil {
				return res.Error
			}
			affected += int(res.RowsAffected)
		}
		return nil
	})
	return affected, err
}

func (r *TagStore) MediaTags(ctx context.Context, mediaID uint) ([]models.Tag, error) {
	var rows []models.Tag
	err := r.db.WithContext(ctx).
		Table("tags").
		Joins("JOIN media_tags ON media_tags.tag_id = tags.id").
		Where("media_tags.media_id = ?", mediaID).
		Order("tags.tag_group ASC, tags.name ASC").Find(&rows).Error
	return rows, err
}

func (r *TagStore) WorkTags(ctx context.Context, workID uint) ([]models.Tag, error) {
	var rows []models.Tag
	err := r.db.WithContext(ctx).
		Table("tags").
		Joins("JOIN work_tags ON work_tags.tag_id = tags.id").
		Where("work_tags.work_id = ?", workID).
		Order("tags.tag_group ASC, tags.name ASC").Find(&rows).Error
	return rows, err
}

func (r *TagStore) FranchiseTags(ctx context.Context, franchiseID uint) ([]models.Tag, error) {
	var rows []models.Tag
	err := r.db.WithContext(ctx).
		Table("tags").
		Joins("JOIN franchise_tags ON franchise_tags.tag_id = tags.id").
		Where("franchise_tags.franchise_id = ?", franchiseID).
		Order("tags.tag_group ASC, tags.name ASC").Find(&rows).Error
	return rows, err
}
