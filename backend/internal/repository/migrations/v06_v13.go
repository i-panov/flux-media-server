package migrations

import (
	"fmt"
	"time"

	"flux/internal/models"

	"gorm.io/gorm"
)

// RunV6 — прогресс существует только для видео.
func RunV6(db *gorm.DB) error {
	const schemaVersion = 6
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 6: %w", err)
		}
		if applied > 0 {
			return nil
		}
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
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

// RunV7 — теги и связи. Таблицы создаёт AutoMigrate; версия
// фиксирует этап для старых установок.
func RunV7(db *gorm.DB) error {
	const schemaVersion = 7
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 7: %w", err)
		}
		if applied > 0 {
			return nil
		}
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

// RunV8 — системные теги формата, без которых вкладка «Фильмы»
// не может найти контент.
func RunV8(db *gorm.DB) error {
	const schemaVersion = 8
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 8: %w", err)
		}
		if applied > 0 {
			return nil
		}
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

// RunV9 — признак попытки извлечения встроенной обложки.
func RunV9(db *gorm.DB) error {
	const schemaVersion = 9
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 9: %w", err)
		}
		if applied > 0 {
			return nil
		}
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

// RunV10 — импорт сезонов/сериалов из media-loader.
func RunV10(db *gorm.DB) error {
	const schemaVersion = 10
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 10: %w", err)
		}
		if applied > 0 {
			return nil
		}
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

// RunV11 — задачи обрезки медиа.
func RunV11(db *gorm.DB) error {
	const schemaVersion = 11
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 11: %w", err)
		}
		if applied > 0 {
			return nil
		}
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

// RunV12 — удаление группы настроений: она оказалась лишней,
// теги и связи с ними больше не нужны.
func RunV12(db *gorm.DB) error {
	const schemaVersion = 12
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 12: %w", err)
		}
		if applied > 0 {
			return nil
		}
		// На свежей БД таблиц ещё нет: миграция идёт до AutoMigrate.
		if !tx.Migrator().HasTable(&models.Tag{}) {
			return tx.Create(&models.SchemaMigration{
				Version:   schemaVersion,
				AppliedAt: time.Now().UTC(),
			}).Error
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
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

// RunV13 — постоянная очередь превью и обложек.
func RunV13(db *gorm.DB) error {
	const schemaVersion = 13
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 13: %w", err)
		}
		if applied > 0 {
			return nil
		}
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}
