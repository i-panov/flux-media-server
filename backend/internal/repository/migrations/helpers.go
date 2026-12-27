package migrations

import (
	"fmt"
	"log"
	"strings"

	"gorm.io/gorm"
)

// tableExists reports whether a table exists in the SQLite database.
func tableExists(db *gorm.DB, table string) (bool, error) {
	var count int64
	if err := db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// columnExists reports whether a column exists in the given table.
func columnExists(db *gorm.DB, table, column string) (bool, error) {
	var count int64
	if err := db.Raw("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?", table, column).Scan(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// tableHasColumn reports whether the table exists and has the given column.
func tableHasColumn(db *gorm.DB, table, column string) (bool, error) {
	ok, err := tableExists(db, table)
	if err != nil || !ok {
		return false, err
	}
	return columnExists(db, table, column)
}

// dropColumnIfExists drops a column from a table if it exists.
// First drops any indexes that reference the column (SQLite does not do
// this automatically with ALTER TABLE DROP COLUMN).
// Uses ALTER TABLE DROP COLUMN (SQLite >= 3.35.0).
func dropColumnIfExists(db *gorm.DB, table, column string) error {
	exists, err := columnExists(db, table, column)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	// Drop all indexes that include this column.
	if err := dropIndexesOnColumn(db, table, column); err != nil {
		return fmt.Errorf("drop indexes on %s.%s: %w", table, column, err)
	}

	log.Printf("migration: dropping column %s.%s", table, column)
	// table и column — константы миграций, не пользовательский ввод;
	// идентификаторы DDL нельзя параметризовать плейсхолдерами.
	// nosemgrep: string-formatted-query
	return db.Exec("ALTER TABLE " + table + " DROP COLUMN " + column).Error
}

// dropIndexesOnColumn drops every index (unique or not) on table that
// includes the given column.
func dropIndexesOnColumn(db *gorm.DB, table, column string) error {
	var indexes []struct {
		Name   string
		Unique bool `gorm:"column:unique"`
	}
	if err := db.Raw("PRAGMA index_list(" + table + ")").Scan(&indexes).Error; err != nil {
		return err
	}

	for _, idx := range indexes {
		if strings.HasPrefix(idx.Name, "sqlite_autoindex_") {
			continue
		}
		var cols []struct {
			Name string
		}
		if err := db.Raw("PRAGMA index_info(" + idx.Name + ")").Scan(&cols).Error; err != nil {
			return err
		}
		for _, c := range cols {
			if c.Name == column {
				log.Printf("migration: dropping index %s on %s (references %s)", idx.Name, table, column)
				// idx.Name приходит из PRAGMA index_list, а не из запроса;
				// имя индекса в DDL нельзя параметризовать.
				// nosemgrep: string-formatted-query
				if err := db.Exec("DROP INDEX IF EXISTS " + idx.Name).Error; err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}

// dropUniqueIndexesOnColumn drops every unique index on table whose only
// column is column. Used to replace wrongly defined unique indexes.
func dropUniqueIndexesOnColumn(db *gorm.DB, table, column string) error {
	var indexes []struct {
		Name   string
		Unique bool `gorm:"column:unique"`
	}
	if err := db.Raw("PRAGMA index_list(" + table + ")").Scan(&indexes).Error; err != nil {
		return err
	}

	for _, idx := range indexes {
		if !idx.Unique {
			continue
		}
		// Системные автоиндексы inline-ограничений (UNIQUE в CREATE TABLE)
		// дропать нельзя: DROP INDEX на них уронит миграцию и старт
		// сервера целиком. Сейчас таких нет (GORM создаёт отдельные
		// индексы), guard — на будущее.
		if strings.HasPrefix(idx.Name, "sqlite_autoindex_") {
			continue
		}
		var cols []struct {
			Name string
		}
		if err := db.Raw("PRAGMA index_info(" + idx.Name + ")").Scan(&cols).Error; err != nil {
			return err
		}
		if len(cols) == 1 && cols[0].Name == column {
			log.Printf("migration: dropping wrong unique index %s on %s(%s)", idx.Name, table, column)
			// idx.Name приходит из PRAGMA index_list, а не из запроса;
			// имя индекса в DDL нельзя параметризовать.
			// nosemgrep: string-formatted-query
			if err := db.Exec("DROP INDEX IF EXISTS " + idx.Name).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
