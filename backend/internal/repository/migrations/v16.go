package migrations

import (
	"fmt"

	"gorm.io/gorm"
)

// RunV16 — удаляет колонки media.thumbnail_url и media.cover_url.
//
// Значение этих колонок было производным от id (models.ThumbURL/CoverURL),
// а пустая строка кодировала «превью ещё нет». Теперь наличие файла отдают
// вычисляемые has_thumbnail/has_cover (хендлер смотрит каталог превью), а
// адрес клиент строит сам, поэтому хранить колонки незачем.
//
// Используется нативный ALTER TABLE … DROP COLUMN: драйвер mattn/go-sqlite3
// несёт SQLite 3.54, где он поддерживается (появился в 3.35). Это сохраняет
// индексы, внешние ключи и триггеры — в отличие от перестройки таблицы.
// Миграция идемпотентна: уже отсутствующие колонки пропускаются.
func RunV16(db *gorm.DB) error {
	return runVersion(db, 16, func(tx *gorm.DB) error {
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
	})
}
