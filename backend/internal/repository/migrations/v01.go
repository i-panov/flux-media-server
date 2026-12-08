package migrations

import (
	"fmt"
	"log"
	"strings"
	"time"

	"flux/internal/models"

	"gorm.io/gorm"
)

// RunV1 — историческая миграция схемы. Оставлена отдельной,
// чтобы новая v2 не перезапускала неидемпотентные шаги на уже обновлённой БД.
func RunV1(db *gorm.DB) error {
	const schemaVersion = 1
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.SchemaMigration{}); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		var applied int64
		if err := tx.Model(&models.SchemaMigration{}).
			Where("version = ?", schemaVersion).Count(&applied).Error; err != nil {
			return fmt.Errorf("check schema version: %w", err)
		}
		if applied > 0 {
			return nil
		}
		// --- Phase 1: fix indexes and dedupe (from earlier migrations) ---

		// favorites: the old unique index on artist_name alone made every second
		// media-like fail ('' collided globally). Drop it and normalize '' to
		// NULL so the new composite (user_id, artist_name) index works.
		if err := dropUniqueIndexesOnColumn(tx, "favorites", "artist_name"); err != nil {
			return fmt.Errorf("migrate favorites indexes: %w", err)
		}
		hasFavArtistName, err := tableHasColumn(tx, "favorites", "artist_name")
		if err != nil {
			return fmt.Errorf("check favorites.artist_name: %w", err)
		}
		if hasFavArtistName {
			if err := tx.Exec("UPDATE favorites SET artist_name = NULL WHERE artist_name = ''").Error; err != nil {
				return fmt.Errorf("migrate favorites data: %w", err)
			}
		}

		// media: старый unique-индекс на file_path (снят из модели в пользу
		// обычного — unique конфликтовал с soft-delete: файл после
		// удаления записи уже не импортировался, сканер сыпал UNIQUE
		// constraint failed на каждом старте). AutoMigrate старые индексы
		// не дропает, чистим здесь — дальше создастся обычный.
		if err := dropUniqueIndexesOnColumn(tx, "media", "file_path"); err != nil {
			return fmt.Errorf("migrate media indexes: %w", err)
		}

		// metadata: unique external_id broke manual metadata updates (empty
		// external IDs collided after the first row). Таблица называется
		// metadata, не metadatas — старое имя было no-op.
		if err := dropUniqueIndexesOnColumn(tx, "metadata", "external_id"); err != nil {
			return fmt.Errorf("migrate metadata indexes: %w", err)
		}

		// watch_progresses / collection_items: composite unique indexes were
		// never created due to a broken tag syntax, so duplicates may exist.
		// Remove them (keeping the newest row) before the unique index is added.
		if ok, err := tableExists(tx, "watch_progresses"); err != nil {
			return fmt.Errorf("check watch_progresses: %w", err)
		} else if ok {
			if err := tx.Exec(`DELETE FROM watch_progresses WHERE id NOT IN (
				SELECT MAX(id) FROM watch_progresses GROUP BY user_id, media_id)`).Error; err != nil {
				return fmt.Errorf("dedupe watch_progresses: %w", err)
			}
		}
		if ok, err := tableExists(tx, "collection_items"); err != nil {
			return fmt.Errorf("check collection_items: %w", err)
		} else if ok {
			if err := tx.Exec(`DELETE FROM collection_items WHERE id NOT IN (
				SELECT MAX(id) FROM collection_items GROUP BY collection_id, media_id)`).Error; err != nil {
				return fmt.Errorf("dedupe collection_items: %w", err)
			}
			// Deduplicate by (collection_id, position) before adding the unique
			// index idx_collection_position. Keep the newest row per position.
			if err := tx.Exec(`DELETE FROM collection_items WHERE id NOT IN (
				SELECT MAX(id) FROM collection_items GROUP BY collection_id, position)`).Error; err != nil {
				return fmt.Errorf("dedupe collection_items by position: %w", err)
			}
		}

		// --- Phase 2: drop redundant columns and tables ---

		// media: drop library_id (FK to media_libraries, no longer needed).
		if err := dropColumnIfExists(tx, "media", "library_id"); err != nil {
			return fmt.Errorf("drop media.library_id: %w", err)
		}

		// Примечание: watch_progresses.duration и completed больше НЕ удаляются —
		// эти поля теперь часть модели WatchProgress (клиент присылает их в
		// UpdateProgress) и пересоздаются AutoMigrate.

		// favorites: drop type (redundant — media type is in the media table;
		// artist favorites are identified by artist_name IS NOT NULL).
		if err := dropColumnIfExists(tx, "favorites", "type"); err != nil {
			return fmt.Errorf("drop favorites.type: %w", err)
		}

		// media_libraries: drop the entire table (replaced by config paths).
		if ok, err := tableExists(tx, "media_libraries"); err != nil {
			return fmt.Errorf("check media_libraries: %w", err)
		} else if ok {
			log.Printf("migration: dropping table media_libraries")
			if err := tx.Exec("DROP TABLE IF EXISTS media_libraries").Error; err != nil {
				return fmt.Errorf("drop media_libraries: %w", err)
			}
		}

		// --- Phase 3: extract artists from media.artist into the artists table ---

		// Only needed while the legacy media.artist column still exists.
		hasLegacyArtist, err := tableHasColumn(tx, "media", "artist")
		if err != nil {
			return fmt.Errorf("check media.artist: %w", err)
		}
		if hasLegacyArtist {
			if ok, err := tableExists(tx, "artists"); err != nil {
				return fmt.Errorf("check artists: %w", err)
			} else if !ok {
				log.Printf("migration: creating artists table")
				if err := tx.Exec(`CREATE TABLE IF NOT EXISTS artists (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					name TEXT NOT NULL UNIQUE,
					created_at DATETIME,
					updated_at DATETIME
				)`).Error; err != nil {
					return fmt.Errorf("create artists: %w", err)
				}
			}
			if ok, err := tableExists(tx, "media_artists"); err != nil {
				return fmt.Errorf("check media_artists: %w", err)
			} else if !ok {
				log.Printf("migration: creating media_artists table")
				if err := tx.Exec(`CREATE TABLE IF NOT EXISTS media_artists (
					media_id INTEGER NOT NULL,
					artist_id INTEGER NOT NULL,
					position INTEGER DEFAULT 0,
					PRIMARY KEY (media_id, artist_id)
				)`).Error; err != nil {
					return fmt.Errorf("create media_artists: %w", err)
				}
			}

			// 1. Collect distinct non-empty artist names from media.
			if err := tx.Exec(`INSERT OR IGNORE INTO artists (name, created_at, updated_at)
				SELECT DISTINCT TRIM(artist), CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
				FROM media WHERE artist IS NOT NULL AND TRIM(artist) <> ''`).Error; err != nil {
				return fmt.Errorf("migrate artists from media: %w", err)
			}

			// 2. Collect distinct artist names from favorites (may not exist in media).
			if ok, err := tableHasColumn(tx, "favorites", "artist_name"); err != nil {
				return fmt.Errorf("check favorites.artist_name: %w", err)
			} else if ok {
				if err := tx.Exec(`INSERT OR IGNORE INTO artists (name, created_at, updated_at)
					SELECT DISTINCT TRIM(artist_name), CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
					FROM favorites WHERE artist_name IS NOT NULL AND TRIM(artist_name) <> ''`).Error; err != nil {
					return fmt.Errorf("migrate artists from favorites: %w", err)
				}
			}

			// 3. Link media to artists.
			if err := tx.Exec(`INSERT OR IGNORE INTO media_artists (media_id, artist_id, position)
				SELECT m.id, a.id, 0
				FROM media m JOIN artists a ON TRIM(m.artist) = a.name
				WHERE m.artist IS NOT NULL AND TRIM(m.artist) <> ''`).Error; err != nil {
				return fmt.Errorf("link media_artists: %w", err)
			}

			// 4. Re-point favorites from artist_name to artist_id.
			hasFavArtistName, err = tableHasColumn(tx, "favorites", "artist_name")
			if err != nil {
				return fmt.Errorf("check favorites.artist_name: %w", err)
			}
			hasFavArtistID, err := tableHasColumn(tx, "favorites", "artist_id")
			if err != nil {
				return fmt.Errorf("check favorites.artist_id: %w", err)
			}
			if hasFavArtistName && !hasFavArtistID {
				if err := tx.Exec("ALTER TABLE favorites ADD COLUMN artist_id INTEGER").Error; err != nil {
					return fmt.Errorf("add favorites.artist_id: %w", err)
				}
				if err := tx.Exec(`UPDATE favorites SET artist_id = (
					SELECT id FROM artists WHERE name = favorites.artist_name
				) WHERE artist_name IS NOT NULL AND TRIM(artist_name) <> ''`).Error; err != nil {
					return fmt.Errorf("migrate favorites.artist_id: %w", err)
				}
				if err := dropColumnIfExists(tx, "favorites", "artist_name"); err != nil {
					return fmt.Errorf("drop favorites.artist_name: %w", err)
				}
			}

			// 5. Drop the legacy media.artist column.
			if err := dropColumnIfExists(tx, "media", "artist"); err != nil {
				return fmt.Errorf("drop media.artist: %w", err)
			}
		}

		// --- Phase 4: case-insensitive artist dedup (artists.name_norm) ---
		//
		// Сравнение имён в SQLite бинарное, и «Кино»/«кино» жили дублями.
		// Канон — name_norm (trim + lower, считает Go: SQLite LOWER
		// сворачивает только ASCII). Старые дубли сливаются в минимальный
		// id, связи перевешиваются, UNIQUE-индекс создаст AutoMigrate после.
		if ok, err := tableExists(tx, "artists"); err != nil {
			return fmt.Errorf("check artists: %w", err)
		} else if ok {
			if err := NormalizeArtistNames(tx); err != nil {
				return fmt.Errorf("normalize artists: %w", err)
			}
			// Старый бинарный unique на name больше не нужен: norm строже.
			// AutoMigrate его не дропает, чистим здесь (как file_path).
			if err := dropUniqueIndexesOnColumn(tx, "artists", "name"); err != nil {
				return fmt.Errorf("migrate artists indexes: %w", err)
			}
		}

		return tx.Create(&models.SchemaMigration{
			Version:   schemaVersion,
			AppliedAt: time.Now().UTC(),
		}).Error
	})
}

// normArtistName — копия repository.normArtistName (artist.go): пакет
// migrations не может импортировать repository (цикл импорта), поэтому
// однострочная нормализация продублирована здесь явно.
// Канон обязан совпадать с repository: синхронизировать вручную.
func normArtistName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// NormalizeArtistNames backfills artists.name_norm (Go lower — юникодный,
// в отличие от SQLite LOWER) and merges case-duplicates into the minimal
// id, repointing media_artists and favorites. Idempotent: re-runs change
// nothing once norms are filled and unique.
//
// Экспортирована, т.к. используется регрессионным тестом
// TestNormalizeArtistNames_MergesDuplicates (artist_test.go).
func NormalizeArtistNames(tx *gorm.DB) error {
	if has, err := tableHasColumn(tx, "artists", "name_norm"); err != nil {
		return fmt.Errorf("check artists.name_norm: %w", err)
	} else if !has {
		if err := tx.Exec("ALTER TABLE artists ADD COLUMN name_norm TEXT").Error; err != nil {
			return fmt.Errorf("add artists.name_norm: %w", err)
		}
	}

	var artists []models.Artist
	if err := tx.Find(&artists).Error; err != nil {
		return fmt.Errorf("list artists: %w", err)
	}
	for i := range artists {
		norm := normArtistName(artists[i].Name)
		if artists[i].NameNorm == norm {
			continue
		}
		if err := tx.Model(&models.Artist{}).
			Where("id = ?", artists[i].ID).
			Update("name_norm", norm).Error; err != nil {
			return fmt.Errorf("backfill artists.name_norm: %w", err)
		}
	}

	var groups []struct {
		Norm   string
		Keeper uint
		IDs    string
	}
	if err := tx.Raw(`SELECT name_norm AS norm, MIN(id) AS keeper,
		GROUP_CONCAT(id) AS ids FROM artists
		GROUP BY name_norm HAVING COUNT(*) > 1`).Scan(&groups).Error; err != nil {
		return fmt.Errorf("find duplicate artists: %w", err)
	}
	hasMediaArtists, err := tableExists(tx, "media_artists")
	if err != nil {
		return fmt.Errorf("check media_artists: %w", err)
	}
	hasFavArtistID, err := tableHasColumn(tx, "favorites", "artist_id")
	if err != nil {
		return fmt.Errorf("check favorites.artist_id: %w", err)
	}
	for _, group := range groups {
		var dupes []uint
		for _, part := range strings.Split(group.IDs, ",") {
			var id uint64
			if _, err := fmt.Sscanf(part, "%d", &id); err != nil {
				return fmt.Errorf("parse duplicate artist id: %w", err)
			}
			if uint(id) != group.Keeper {
				dupes = append(dupes, uint(id))
			}
		}
		if len(dupes) == 0 {
			continue
		}
		if hasMediaArtists {
			// UPDATE OR IGNORE: строка stays on the dupe only when the
			// keeper link already exists; leftovers are deleted below.
			if err := tx.Exec(`UPDATE OR IGNORE media_artists SET artist_id = ?
				WHERE artist_id IN ?`, group.Keeper, dupes).Error; err != nil {
				return fmt.Errorf("repoint media_artists: %w", err)
			}
			if err := tx.Exec(`DELETE FROM media_artists
				WHERE artist_id IN ?`, dupes).Error; err != nil {
				return fmt.Errorf("delete duplicate media_artists: %w", err)
			}
		}
		if hasFavArtistID {
			if err := tx.Exec(`UPDATE OR IGNORE favorites SET artist_id = ?
				WHERE artist_id IN ?`, group.Keeper, dupes).Error; err != nil {
				return fmt.Errorf("repoint favorite artists: %w", err)
			}
			if err := tx.Exec(`DELETE FROM favorites
				WHERE artist_id IN ?`, dupes).Error; err != nil {
				return fmt.Errorf("delete duplicate favorite artists: %w", err)
			}
		}
		if err := tx.Exec(`DELETE FROM artists WHERE id IN ?`, dupes).Error; err != nil {
			return fmt.Errorf("delete duplicate artists: %w", err)
		}
		log.Printf("migration: merged %d duplicate artist(s) into id=%d (%s)",
			len(dupes), group.Keeper, group.Norm)
	}
	return nil
}
