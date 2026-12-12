package migrations

import (
	"fmt"

	"gorm.io/gorm"
)

// RunV15 — обнуляет clip_source_media_id, ссылающиеся на удалённые медиа.
// Колонка появилась раньше защиты на уровне БД, поэтому в существующих
// базах могла остаться висящая ссылка. Триггеры media_clip_source_*
// (те же, что у source_media_id) создаёт AutoMigrate — здесь только данные.
func RunV15(db *gorm.DB) error {
	return runVersion(db, 15, func(tx *gorm.DB) error {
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
	})
}
