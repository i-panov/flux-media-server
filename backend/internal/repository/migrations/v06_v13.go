package migrations

import (
	"fmt"

	"flux/internal/models"

	"gorm.io/gorm"
)

// RunV6 — прогресс существует только для видео.
func RunV6(db *gorm.DB) error {
	return runVersion(db, 6, v6)
}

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

// RunV7 — теги и связи. Таблицы создаёт AutoMigrate; версия
// фиксирует этап для старых установок.
func RunV7(db *gorm.DB) error {
	return runVersion(db, 7, v7)
}

func v7(tx *gorm.DB) error { return nil }

// RunV8 — системные теги формата, без которых вкладка «Фильмы»
// не может найти контент.
func RunV8(db *gorm.DB) error {
	return runVersion(db, 8, v8)
}

func v8(tx *gorm.DB) error { return nil }

// RunV9 — признак попытки извлечения встроенной обложки.
func RunV9(db *gorm.DB) error {
	return runVersion(db, 9, v9)
}

func v9(tx *gorm.DB) error { return nil }

// RunV10 — импорт сезонов/сериалов из media-loader.
func RunV10(db *gorm.DB) error {
	return runVersion(db, 10, v10)
}

func v10(tx *gorm.DB) error { return nil }

// RunV11 — задачи обрезки медиа.
func RunV11(db *gorm.DB) error {
	return runVersion(db, 11, v11)
}

func v11(tx *gorm.DB) error { return nil }

// RunV12 — удаление группы настроений: она оказалась лишней,
// теги и связи с ними больше не нужны.
func RunV12(db *gorm.DB) error {
	return runVersion(db, 12, v12)
}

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

// RunV13 — постоянная очередь превью и обложек.
func RunV13(db *gorm.DB) error {
	return runVersion(db, 13, v13)
}

func v13(tx *gorm.DB) error { return nil }
