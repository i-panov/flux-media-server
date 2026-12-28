package migrations

import (
	"fmt"

	"gorm.io/gorm"
)

func v15(tx *gorm.DB) error {
	// На свежей БД таблицы media ещё нет: миграция идёт до AutoMigrate.
	hasColumn, err := tableHasColumn(tx, "media", "clip_source_media_id")
	if err != nil {
		return fmt.Errorf("check media.clip_source_media_id: %w", err)
	}
	if hasColumn {
		if err := tx.Exec(`UPDATE media SET clip_source_media_id = NULL
			WHERE clip_source_media_id IS NOT NULL
			  AND NOT EXISTS (SELECT 1 FROM media src WHERE src.id = media.clip_source_media_id)`).Error; err != nil {
			return fmt.Errorf("clean media.clip_source_media_id: %w", err)
		}
	}
	return nil
}
