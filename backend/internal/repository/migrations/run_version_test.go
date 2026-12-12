package migrations

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"flux/internal/models"
)

// newRunVersionDB открывает in-memory SQLite с одним соединением.
func newRunVersionDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared&_foreign_keys=on"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	return db
}

// appliedVersions перечисляет зафиксированные версии. Неудачная версия
// откатывает транзакцию целиком — вместе с созданием самой schema_migrations
// на свежей базе, поэтому таблицы может не быть.
func appliedVersions(t *testing.T, db *gorm.DB) []uint {
	t.Helper()
	if !db.Migrator().HasTable(&models.SchemaMigration{}) {
		return nil
	}
	var versions []uint
	require.NoError(t, db.Model(&models.SchemaMigration{}).Order("version").Pluck("version", &versions).Error)
	return versions
}

func TestRunVersionAppliesBodyOnce(t *testing.T) {
	db := newRunVersionDB(t)
	calls := 0
	body := func(tx *gorm.DB) error {
		calls++
		return tx.Exec(`CREATE TABLE probe (id INTEGER)`).Error
	}

	require.NoError(t, runVersion(db, 1, body))
	require.NoError(t, runVersion(db, 1, body), "повторный запуск — no-op")

	assert.Equal(t, 1, calls)
	assert.Equal(t, []uint{1}, appliedVersions(t, db))
}

func TestRunVersionFailureKeepsVersionUnapplied(t *testing.T) {
	db := newRunVersionDB(t)
	boom := errors.New("boom")

	require.ErrorIs(t, runVersion(db, 2, func(tx *gorm.DB) error { return boom }), boom)
	assert.Empty(t, appliedVersions(t, db), "неудачная версия не фиксируется")

	require.NoError(t, runVersion(db, 2, func(tx *gorm.DB) error { return nil }))
	assert.Equal(t, []uint{2}, appliedVersions(t, db), "после исправления версия применяется")
}
