package migrations

import (
	"fmt"
	"time"

	"flux/internal/models"

	"gorm.io/gorm"
)

// RunV5 — metadata 1:1/external unique и source_media_id.
func RunV5(db *gorm.DB) error {
	const schemaVersion = 5
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version 5: %w", err)
		}
		if applied > 0 {
			return nil
		}
		if ok, err := tableExists(tx, "media"); err != nil {
			return fmt.Errorf("check media for v5: %w", err)
		} else if ok {
			// Легаси-индекс мог остаться с pre-v1 и мешает клонированию
			// metadata с пустым external_id.
			if err := dropUniqueIndexesOnColumn(tx, "metadata", "external_id"); err != nil {
				return fmt.Errorf("drop legacy metadata external index: %w", err)
			}
			if err := tx.Exec(`UPDATE media SET metadata_id = NULL
				WHERE metadata_id IS NOT NULL
				  AND NOT EXISTS (SELECT 1 FROM metadata WHERE metadata.id = media.metadata_id)`).Error; err != nil {
				return fmt.Errorf("clean media.metadata_id: %w", err)
			}
			if err := makeMetadataOneToOne(tx); err != nil {
				return err
			}
			if err := dedupeMetadataExternal(tx); err != nil {
				return err
			}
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
		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

func dedupeMetadataExternal(tx *gorm.DB) error {
	var groups []struct {
		Source     string
		ExternalID string
		Keeper     uint
	}
	if err := tx.Raw(`SELECT source, external_id, MIN(id) AS keeper FROM metadata
		WHERE COALESCE(external_id, '') <> ''
		GROUP BY source, external_id HAVING COUNT(*) > 1`).Scan(&groups).Error; err != nil {
		return fmt.Errorf("find duplicate metadata: %w", err)
	}
	for _, group := range groups {
		var ids []uint
		if err := tx.Model(&models.Metadata{}).
			Where("source = ? AND external_id = ? AND id <> ?", group.Source, group.ExternalID, group.Keeper).
			Pluck("id", &ids).Error; err != nil {
			return fmt.Errorf("metadata dup ids: %w", err)
		}
		if len(ids) == 0 {
			continue
		}
		// Поля дублей сохраняем: чистим только внешнюю идентичность,
		// иначе ручные постеры/рейтинги/описания терялись бы.
		if err := tx.Model(&models.Metadata{}).Where("id IN ?", ids).
			Update("external_id", "").Error; err != nil {
			return fmt.Errorf("clear duplicate metadata external id: %w", err)
		}
	}
	return nil
}

func makeMetadataOneToOne(tx *gorm.DB) error {
	var metadataIDs []uint
	if err := tx.Unscoped().Model(&models.Media{}).Where("metadata_id IS NOT NULL").
		Group("metadata_id").Having("COUNT(*) > 1").Pluck("metadata_id", &metadataIDs).Error; err != nil {
		return fmt.Errorf("find shared metadata: %w", err)
	}
	for _, metadataID := range metadataIDs {
		var medias []models.Media
		if err := tx.Unscoped().Where("metadata_id = ?", metadataID).Order("id").Find(&medias).Error; err != nil {
			return err
		}
		var original models.Metadata
		if err := tx.First(&original, metadataID).Error; err != nil {
			return err
		}
		for _, media := range medias[1:] {
			clone := original
			clone.ID = 0
			// У клона та же внешняя идентичность недопустима: unique
			// (source, external_id) остаётся за оригиналом.
			clone.ExternalID = ""
			if err := tx.Create(&clone).Error; err != nil {
				return fmt.Errorf("clone metadata: %w", err)
			}
			if err := tx.Unscoped().Model(&models.Media{}).Where("id = ?", media.ID).
				Update("metadata_id", clone.ID).Error; err != nil {
				return fmt.Errorf("repoint media metadata: %w", err)
			}
		}
	}
	return nil
}
