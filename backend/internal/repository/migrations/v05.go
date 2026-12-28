package migrations

import (
	"fmt"

	"gorm.io/gorm"
)

func v5(tx *gorm.DB) error {
	if ok, err := tableExists(tx, "media"); err != nil {
		return fmt.Errorf("check media for v5: %w", err)
	} else if ok {
		hasSource, err := tableHasColumn(tx, "media", "source_media_id")
		if err != nil {
			return fmt.Errorf("check media.source_media_id: %w", err)
		}
		if hasSource {
			if err := tx.Exec(`UPDATE media SET source_media_id = NULL
				WHERE source_media_id IS NOT NULL
				  AND NOT EXISTS (SELECT 1 FROM media src WHERE src.id = media.source_media_id)`).Error; err != nil {
				return fmt.Errorf("clean media.source_media_id: %w", err)
			}
		}
	}
	return nil
}
