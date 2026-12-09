package repository

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"flux/internal/models"
)

// fileDB создаёт файловую БД (не :memory:): при параллельных транзакциях
// пул открывает несколько соединений, а каждая новая connection к ":memory:"
// получает свою пустую копию БД.
func fileDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := InitDB(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))
	return db
}

// TestRefreshTokenStore_RotateTokenOverlap — параллельный refresh одним
// токеном в окне перекрытия: оба запроса получают новую пару, старый токен
// живёт ещё refreshRotationOverlap. Это защита от потерянного ответа, а не
// replay-окно: за пределами окна старый токен недействителен.
func TestRefreshTokenStore_RotateTokenOverlap(t *testing.T) {
	db := fileDB(t)
	require.NoError(t, db.Create(&models.User{ID: 1, Email: "u1@test.com"}).Error)

	store := NewRefreshTokenRepository(db)
	ctx := context.Background()

	require.NoError(t, store.Create(ctx, 1, "token-old", time.Now().Add(time.Hour)))

	for i := 0; i < 2; i++ {
		_, err := store.RotateToken(ctx, "token-old", 1,
			fmt.Sprintf("token-new-%d", i), time.Now().Add(time.Hour))
		require.NoError(t, err, "в окне перекрытия повторная ротация разрешена")
	}

	// Старый токен жив ровно до конца окна и не продлевается.
	old, err := store.FindByToken(ctx, "token-old")
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(refreshRotationOverlap), old.ExpiresAt, time.Minute,
		"старый токен должен жить до конца окна перекрытия")
}

// TestRefreshTokenStore_RotateTokenRejectsExpiredOld — истёкший старый
// токен не ротируется: окно перекрытия не продлевает протухшие записи.
func TestRefreshTokenStore_RotateTokenRejectsExpiredOld(t *testing.T) {
	db := fileDB(t)
	require.NoError(t, db.Create(&models.User{ID: 1, Email: "u1@test.com"}).Error)

	store := NewRefreshTokenRepository(db)
	ctx := context.Background()

	require.NoError(t, store.Create(ctx, 1, "token-old", time.Now().Add(-time.Minute)))
	_, err := store.RotateToken(ctx, "token-old", 1, "token-new", time.Now().Add(time.Hour))
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

// Regression test (MAJOR): RotateToken happy-path — старый токен удаляется,
// возвращается НОВЫЙ токен с хешем нового значения.
func TestRefreshTokenStore_RotateTokenHappyPath(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))
	require.NoError(t, db.Create(&models.User{ID: 1, Email: "u1@test.com"}).Error)

	store := NewRefreshTokenRepository(db)
	ctx := context.Background()

	require.NoError(t, store.Create(ctx, 1, "token-old", time.Now().Add(time.Hour)))

	rt, err := store.RotateToken(ctx, "token-old", 1, "token-new", time.Now().Add(2*time.Hour))
	require.NoError(t, err)
	assert.NotNil(t, rt)
	assert.Equal(t, HashRefreshToken("token-new"), rt.Token, "must return the NEW token")

	// Старый токен ещё доступен в окне перекрытия, новый — тоже.
	_, err = store.FindByToken(ctx, "token-old")
	assert.NoError(t, err, "old token lives during the overlap window")

	found, err := store.FindByToken(ctx, "token-new")
	require.NoError(t, err)
	assert.Equal(t, HashRefreshToken("token-new"), found.Token)
}

// Regression test (MAJOR БЕЗОПАСНОСТЬ): в БД хранится только SHA-256 хеш
// токена, никогда — сырое значение.
func TestRefreshTokenStore_StoresHashOnly(t *testing.T) {
	db, err := InitDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db))
	require.NoError(t, db.Create(&models.User{ID: 1, Email: "u1@test.com"}).Error)

	store := NewRefreshTokenRepository(db)
	ctx := context.Background()

	require.NoError(t, store.Create(ctx, 1, "super-secret-raw-token", time.Now().Add(time.Hour)))

	var stored models.RefreshToken
	require.NoError(t, db.First(&stored).Error)
	assert.Equal(t, HashRefreshToken("super-secret-raw-token"), stored.Token, "DB must contain the hash")
	assert.NotEqual(t, "super-secret-raw-token", stored.Token, "raw token must never be stored")

	// Поиск по сырому токену работает, по хешу (как сырому) — нет.
	_, err = store.FindByToken(ctx, "super-secret-raw-token")
	assert.NoError(t, err)
	_, err = store.FindByToken(ctx, stored.Token)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound, "the hash itself must not work as a token")

	// DeleteByToken также оперирует хешем.
	require.NoError(t, store.DeleteByToken(ctx, "super-secret-raw-token"))
	_, err = store.FindByToken(ctx, "super-secret-raw-token")
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

// TestUserStore_DeleteCascades — удаление пользователя каскадно удаляет
// refresh-токены, избранное, прогресс, коллекции и их элементы.
// Lyrics при этом остаются: они привязаны к медиа, а не к пользователю.
func TestUserStore_DeleteCascades(t *testing.T) {
	db := fileDB(t)

	userRepo := NewUserRepository(db)
	mediaRepo := NewMediaRepository(db)
	favRepo := NewFavoriteRepository(db)
	progressRepo := NewProgressRepository(db)
	refreshRepo := NewRefreshTokenRepository(db)
	colRepo := NewCollectionRepository(db)
	itemRepo := NewCollectionItemRepository(db)
	lyricsRepo := NewLyricsRepository(db)
	ctx := context.Background()

	// Данные двух пользователей — каскад должен задеть только первого.
	user := &models.User{Email: "victim@test.com"}
	require.NoError(t, userRepo.Create(ctx, user))
	other := &models.User{Email: "other@test.com"}
	require.NoError(t, userRepo.Create(ctx, other))
	// victim — первый пользователь, т.е. админ; удаление единственного
	// админа запрещено (ErrLastAdmin), поэтому второй — тоже админ.
	require.NoError(t, userRepo.SetAdmin(ctx, other.ID, true))

	media := &models.Media{Title: "Shared Movie", Type: models.MediaTypeVideo, FilePath: "/m.mkv"}
	require.NoError(t, mediaRepo.Create(ctx, media))

	require.NoError(t, favRepo.Create(ctx, &models.Favorite{UserID: user.ID, MediaID: &media.ID}))
	require.NoError(t, favRepo.Create(ctx, &models.Favorite{UserID: other.ID, MediaID: &media.ID}))
	require.NoError(t, progressRepo.Upsert(ctx, &models.WatchProgress{UserID: user.ID, MediaID: media.ID, Position: 10}))
	require.NoError(t, refreshRepo.Create(ctx, user.ID, "raw-token", time.Now().Add(time.Hour)))
	col := &models.Collection{UserID: user.ID, Name: "ToDelete"}
	require.NoError(t, colRepo.Create(ctx, col))
	require.NoError(t, itemRepo.Add(ctx, &models.CollectionItem{CollectionID: col.ID, MediaID: media.ID}))
	require.NoError(t, lyricsRepo.Upsert(ctx, &models.Lyrics{MediaID: media.ID, LyricsText: "La"}))

	require.NoError(t, userRepo.Delete(ctx, user.ID))

	count := func(model interface{}, where string, args ...interface{}) int64 {
		var n int64
		require.NoError(t, db.Model(model).Where(where, args...).Count(&n).Error)
		return n
	}

	// Пользователь удалён.
	_, err := userRepo.FindByID(ctx, user.ID)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	// Все зависимые записи пользователя удалены.
	assert.Equal(t, int64(0), count(&models.RefreshToken{}, "user_id = ?", user.ID))
	assert.Equal(t, int64(0), count(&models.Favorite{}, "user_id = ?", user.ID))
	assert.Equal(t, int64(0), count(&models.WatchProgress{}, "user_id = ?", user.ID))
	assert.Equal(t, int64(0), count(&models.Collection{}, "user_id = ?", user.ID))
	assert.Equal(t, int64(0), count(&models.CollectionItem{}, "collection_id = ?", col.ID))

	// Данные других пользователей и общие данные не тронуты.
	assert.Equal(t, int64(1), count(&models.Favorite{}, "user_id = ?", other.ID))
	assert.Equal(t, int64(1), count(&models.Lyrics{}, "media_id = ?", media.ID))
}
