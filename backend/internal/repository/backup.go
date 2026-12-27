package repository

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"flux/internal/repository/migrations"

	"gorm.io/gorm"
)

const (
	backupPrefix = ".bak-"
	backupKeep   = 3
)

// BackupBeforeMigrations снимает копию файловой SQLite-БД перед миграциями.
// Для :memory:, новой/пустой БД и когда все миграции уже применены —
// ничего не делает. Хранит последние backupKeep копий.
func BackupBeforeMigrations(db *gorm.DB, path string) error {
	if path == "" || isMemoryPath(path) || strings.HasPrefix(path, "file:") {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Size() == 0 {
		return nil
	}
	var applied int64
	if err := db.Raw(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&applied).Error; err != nil {
		// Таблицы миграций ещё нет — это тоже повод сохранить копию.
		applied = 0
	}
	if applied >= int64(migrations.LatestVersion) {
		return nil
	}
	dir := filepath.Dir(path)
	stamp := time.Now().UTC().Format("20060102-150405")
	dest := path + backupPrefix + stamp
	if _, statErr := os.Stat(dest); statErr == nil {
		dest += "-" + fmt.Sprintf("%d", time.Now().UnixNano())
	}
	if err := db.Exec("VACUUM INTO ?", dest).Error; err != nil {
		return fmt.Errorf("sqlite backup: %w", err)
	}
	if err := pruneBackups(path); err != nil {
		return err
	}
	_ = dir
	return nil
}

func pruneBackups(dbPath string) error {
	dir := filepath.Dir(dbPath)
	base := filepath.Base(dbPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var backups []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasPrefix(entry.Name(), base+backupPrefix) {
			backups = append(backups, filepath.Join(dir, entry.Name()))
		}
	}
	sort.Strings(backups)
	for len(backups) > backupKeep {
		_ = os.Remove(backups[0])
		backups = backups[1:]
	}
	return nil
}
