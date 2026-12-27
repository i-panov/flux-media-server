package migrations

import (
	"fmt"

	"gorm.io/gorm"
)

// RunV18 добавляет file_mtime в media и rotated_to в refresh_tokens.
// Идемпотентно: отсутствующие таблицы (старые/минимальные БД в тестах)
// пропускаются, уже существующие колонки не пересоздаются.
func RunV18(db *gorm.DB) error {
	return runVersion(db, 18, v18)
}

func v18(tx *gorm.DB) error {
	columns := []struct{ table, column, ddl string }{
		{"media", "file_mtime", "ALTER TABLE media ADD COLUMN file_mtime integer DEFAULT 0"},
		{"refresh_tokens", "rotated_to", "ALTER TABLE refresh_tokens ADD COLUMN rotated_to text"},
	}
	for _, c := range columns {
		exists, err := tableHasColumn(tx, c.table, c.column)
		if err != nil {
			return fmt.Errorf("check %s.%s: %w", c.table, c.column, err)
		}
		if exists {
			continue
		}
		tableExistsOK, err := tableExists(tx, c.table)
		if err != nil {
			return err
		}
		if !tableExistsOK {
			continue
		}
		if err := tx.Exec(c.ddl).Error; err != nil {
			return fmt.Errorf("add %s.%s: %w", c.table, c.column, err)
		}
	}
	return nil
}
