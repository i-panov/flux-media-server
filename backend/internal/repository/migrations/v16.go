package migrations

import (
	"fmt"

	"gorm.io/gorm"
)

func v16(tx *gorm.DB) error {
	// На свежей БД таблицы media ещё нет: миграция идёт до AutoMigrate.
	for _, column := range []string{"thumbnail_url", "cover_url"} {
		exists, err := tableHasColumn(tx, "media", column)
		if err != nil {
			return fmt.Errorf("check media.%s: %w", column, err)
		}
		if !exists {
			continue
		}
		if err := tx.Exec(`ALTER TABLE media DROP COLUMN ` + column).Error; err != nil {
			return fmt.Errorf("drop media.%s: %w", column, err)
		}
	}
	return nil
}
