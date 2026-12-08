package migrations

import (
	"fmt"
	"time"

	"flux/internal/models"

	"gorm.io/gorm"
)

// RunV2 добавляет video_kind. Новые таблицы каталога создаёт
// AutoMigrate; здесь только данные, которые AutoMigrate не заполняет.
func RunV2(db *gorm.DB) error {
	const schemaVersion = 2
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 2: %w", err)
		}
		if applied > 0 {
			return nil
		}
		hasMedia, err := tableExists(tx, "media")
		if err != nil {
			return fmt.Errorf("check media for v2: %w", err)
		}
		if hasMedia {
			hasVideoKind, err := tableHasColumn(tx, "media", "video_kind")
			if err != nil {
				return fmt.Errorf("check media.video_kind: %w", err)
			}
			if !hasVideoKind {
				if err := tx.Exec("ALTER TABLE media ADD COLUMN video_kind TEXT").Error; err != nil {
					return fmt.Errorf("add media.video_kind: %w", err)
				}
			}
			// Старые видео считаем фильмами. NULL у audio/image сохраняем.
			if err := repairVideoKind(tx); err != nil {
				return fmt.Errorf("repair media.video_kind: %w", err)
			}
		}
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

// RunV3 исправляет данные, которые могла оставить v2 на уже
// существующей БД: аудио/картинки с video_kind, видео с мусорным kind.
func RunV3(db *gorm.DB) error {
	const schemaVersion = 3
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 3: %w", err)
		}
		if applied > 0 {
			return nil
		}
		if ok, err := tableExists(tx, "media"); err != nil {
			return fmt.Errorf("check media for v3: %w", err)
		} else if ok {
			hasVideoKind, err := tableHasColumn(tx, "media", "video_kind")
			if err != nil {
				return fmt.Errorf("check media.video_kind v3: %w", err)
			}
			if !hasVideoKind {
				// v2 должен был добавить колонку; при экзотической БД не валим старт.
				return tx.Create(&models.SchemaMigration{
					Version:   schemaVersion,
					AppliedAt: time.Now().UTC(),
				}).Error
			}
			if err := repairVideoKind(tx); err != nil {
				return fmt.Errorf("repair media.video_kind v3: %w", err)
			}
		}
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

// RunV4 — нормализация прогресса и субтитров.
func RunV4(db *gorm.DB) error {
	const schemaVersion = 4
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 4: %w", err)
		}
		if applied > 0 {
			return nil
		}
		hasProgress, err := tableExists(tx, "watch_progresses")
		if err != nil {
			return fmt.Errorf("check watch_progresses: %w", err)
		}
		if hasProgress {
			hasOld, err := tableHasColumn(tx, "watch_progresses", "duration")
			if err != nil {
				return fmt.Errorf("check watch_progresses.duration: %w", err)
			}
			hasNew, err := tableHasColumn(tx, "watch_progresses", "reported_duration")
			if err != nil {
				return fmt.Errorf("check watch_progresses.reported_duration: %w", err)
			}
			if hasOld && !hasNew {
				if err := tx.Exec("ALTER TABLE watch_progresses RENAME COLUMN duration TO reported_duration").Error; err != nil {
					return fmt.Errorf("rename watch_progresses.duration: %w", err)
				}
			}
		}
		hasSubtitles, err := tableExists(tx, "subtitles")
		if err != nil {
			return fmt.Errorf("check subtitles: %w", err)
		}
		if hasSubtitles {
			// Оставляем новейшую дорожку на язык: дубликаты старого сканера.
			if err := tx.Exec(`DELETE FROM subtitles WHERE id NOT IN (
				SELECT MAX(id) FROM subtitles GROUP BY media_id, lang)`).Error; err != nil {
				return fmt.Errorf("dedupe subtitles: %w", err)
			}
			if err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_subtitles_media_lang
				ON subtitles(media_id, lang)`).Error; err != nil {
				return fmt.Errorf("create subtitles unique index: %w", err)
			}
		}
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

// repairVideoKind приводит невалидные значения к инварианту:
// video -> movie/episode, всё остальное -> NULL.
func repairVideoKind(tx *gorm.DB) error {
	return tx.Exec(`UPDATE media
		SET video_kind = CASE WHEN type = 'video' THEN 'movie' ELSE NULL END
		WHERE (type = 'video' AND (video_kind IS NULL OR video_kind NOT IN ('movie','episode')))
		   OR (COALESCE(type, '') <> 'video' AND video_kind IS NOT NULL)`).Error
}
