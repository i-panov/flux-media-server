package migrations

import (
	"fmt"

	"gorm.io/gorm"
)

// RunV5 — висящие source_media_id. Работа с таблицей metadata
// (1:1, external_id) убрана вместе с моделью: таблица больше не
// используется кодом. В старых базах она остаётся пустым балластом —
// удалять её нельзя: внешний ключ media.metadata_id (созданный AutoMigrate
// в старых версиях) после DROP TABLE ломает INSERT INTO media.
func RunV5(db *gorm.DB) error {
	return runVersion(db, 5, func(tx *gorm.DB) error {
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
	})
}
