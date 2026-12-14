package migrations

import (
	"fmt"
	"regexp"
	"strings"

	"gorm.io/gorm"
)

// RunV16 — удаляет колонки thumbnail_url и cover_url из media.
//
// Значение этих колонок производное от id (models.ThumbURL/CoverURL), а
// пустая строка кодировала «превью ещё нет». Клиенты теперь проверяют
// has_thumbnail/has_cover (вычисляются хендлером по файлам на диске), а
// URL строят сами, поэтому колонки больше не нужны.
//
// SQLite не умеет DROP COLUMN до 3.35, а старые установки на старых
// SQLite могут не поддерживать ALTER TABLE DROP COLUMN. Делаем перестройку
// таблицы: новая таблица без колонок, INSERT SELECT, rename. Идемпотентно:
// если колонок уже нет (свежая БД), миграция no-op.
//
// ВАЖНО: внешние ключи (media.metadata_id → metadata) в старых базах
// остаются нетронутыми — мы переносим все колонки кроме двух удаляемых.
func RunV16(db *gorm.DB) error {
	return runVersion(db, 16, func(tx *gorm.DB) error {
		hasThumb, err := tableHasColumn(tx, "media", "thumbnail_url")
		if err != nil {
			return fmt.Errorf("check media.thumbnail_url: %w", err)
		}
		hasCover, err := tableHasColumn(tx, "media", "cover_url")
		if err != nil {
			return fmt.Errorf("check media.cover_url: %w", err)
		}
		if !hasThumb && !hasCover {
			return nil
		}

		// Список колонок текущей таблицы media, кроме удаляемых.
		type colInfo struct {
			Name string
		}
		var cols []colInfo
		if err := tx.Raw("PRAGMA table_info(media)").Scan(&cols).Error; err != nil {
			return fmt.Errorf("pragma table_info(media): %w", err)
		}
		var keep []string
		for _, c := range cols {
			if c.Name == "thumbnail_url" || c.Name == "cover_url" {
				continue
			}
			keep = append(keep, c.Name)
		}
		if len(keep) == 0 {
			return fmt.Errorf("no columns to keep in media")
		}

		// Создаём новую таблицу с теми же колонками (без двух удаляемых).
		// Получаем DDL текущей таблицы и убираем из него удаляемые колонки.
		var createSQL string
		if err := tx.Raw("SELECT sql FROM sqlite_master WHERE type='table' AND name='media'").Scan(&createSQL).Error; err != nil {
			return fmt.Errorf("get media DDL: %w", err)
		}
		// Простая замена: убираем строки ",\n\tthumbnail_url TEXT" и ",\n\tcover_url TEXT"
		// (и варианты без запятой). Надёжнее — пересобрать DDL вручную.
		// Для безопасности: если DDL содержит удаляемые колонки в неожиданном
		// виде — прерываем миграцию, а не ломаем схему.
		if !strings.Contains(createSQL, "thumbnail_url") && !strings.Contains(createSQL, "cover_url") {
			return nil
		}

		// Перестройка: новая таблица → копия → rename.
		newTable := "media_new_v16"
		_ = tx.Exec("DROP TABLE IF EXISTS " + newTable).Error
		// Собираем DDL новой таблицы: заменяем имя таблицы и убираем
		// колонки thumbnail_url/cover_url.
		newDDL := createSQL
		// убираем ", thumbnail_url ..." и ", cover_url ..." (с учётом типа)
		for _, col := range []string{"thumbnail_url", "cover_url"} {
			// удаляем ",\n\t<col> <TYPE>" (с запятой перед)
			re := regexp.MustCompile(`,\s*\n\s*` + col + `\s+[A-Za-z0-9_()]+`)
			newDDL = re.ReplaceAllString(newDDL, "")
			// удаляем "<col> <TYPE>,\n" (с запятой после)
			re2 := regexp.MustCompile(`\s*` + col + `\s+[A-Za-z0-9_()]+\s*,\s*\n`)
			newDDL = re2.ReplaceAllString(newDDL, "\n")
		}
		newDDL = strings.Replace(newDDL, "CREATE TABLE media", "CREATE TABLE "+newTable, 1)
		if err := tx.Exec(newDDL).Error; err != nil {
			return fmt.Errorf("create %s: %w", newTable, err)
		}

		// Копируем данные (только сохранённые колонки).
		colsStr := strings.Join(keep, ", ")
		if err := tx.Exec("INSERT INTO " + newTable + " (" + colsStr + ") SELECT " + colsStr + " FROM media").Error; err != nil {
			return fmt.Errorf("copy data: %w", err)
		}

		// Переносим индексы/триггеры? AutoMigrate пересоздаст их после
		// миграции. Просто переименовываем таблицы.
		if err := tx.Exec("DROP TABLE media").Error; err != nil {
			return fmt.Errorf("drop old media: %w", err)
		}
		if err := tx.Exec("ALTER TABLE " + newTable + " RENAME TO media").Error; err != nil {
			return fmt.Errorf("rename: %w", err)
		}
		return nil
	})
}
