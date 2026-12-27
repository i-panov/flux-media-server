package migrations

import (
	"fmt"

	"flux/internal/models"

	"gorm.io/gorm"
)

func v6(tx *gorm.DB) error {
	if ok, err := tableExists(tx, "watch_progresses"); err != nil {
		return fmt.Errorf("check watch_progresses: %w", err)
	} else if ok {
		if ok, err := tableExists(tx, "media"); err != nil {
			return fmt.Errorf("check media for v6: %w", err)
		} else if ok {
			if err := tx.Exec(`DELETE FROM watch_progresses
			WHERE media_id IN (SELECT id FROM media WHERE type <> 'video')`).Error; err != nil {
				return fmt.Errorf("delete non-video progress: %w", err)
			}
		}
	}
	return nil
}

func v7(tx *gorm.DB) error { return nil }

func v8(tx *gorm.DB) error { return nil }

func v9(tx *gorm.DB) error { return nil }

func v10(tx *gorm.DB) error { return nil }

func v11(tx *gorm.DB) error { return nil }

func v12(tx *gorm.DB) error {
	// На свежей БД таблиц ещё нет: миграция идёт до AutoMigrate.
	if !tx.Migrator().HasTable(&models.Tag{}) {
		return nil
	}
	const moodTags = `(SELECT id FROM tags WHERE tag_group = 'mood')`
	for _, table := range []string{"media_tags", "work_tags", "franchise_tags"} {
		if err := tx.Exec("DELETE FROM " + table + " WHERE tag_id IN " + moodTags).Error; err != nil {
			return fmt.Errorf("delete mood links from %s: %w", table, err)
		}
	}
	if err := tx.Exec("DELETE FROM tags WHERE tag_group = 'mood'").Error; err != nil {
		return fmt.Errorf("delete mood tags: %w", err)
	}
	return nil
}

func v13(tx *gorm.DB) error { return nil }
