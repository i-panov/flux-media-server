package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"flux/internal/models"
)

const testPepper = "test-pepper"

func TestNewDeviceAuthRepositoryRejectsEmptyPepper(t *testing.T) {
	db := setupCatalogDB(t)
	require.Panics(t, func() { NewDeviceAuthRepository(db, "") })
}

func TestDeviceAuthApproveConsume(t *testing.T) {
	db := setupCatalogDB(t)
	store := NewDeviceAuthRepository(db, testPepper)
	ctx := context.Background()
	require.NoError(t, db.Create(&models.User{ID: 42, Email: "device@test.com"}).Error)
	record, err := store.Create(ctx, store.HashCode("device"), store.HashCode("123456"), "tv-1", "TV", "tv", time.Now().Add(time.Minute), 3)
	require.NoError(t, err)

	pending, err := store.FindPendingByUserCode(ctx, store.HashCode("123456"))
	require.NoError(t, err)
	require.Equal(t, record.ID, pending.ID)

	approved, err := store.Approve(ctx, store.HashCode("123456"), 42)
	require.NoError(t, err)
	require.NotNil(t, approved.UserID)
	require.Equal(t, uint(42), *approved.UserID)
	require.Equal(t, models.DeviceAuthApproved, approved.Status)
	_, err = store.FindPendingByUserCode(ctx, store.HashCode("123456"))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	_, err = store.Approve(ctx, store.HashCode("123456"), 42)
	require.ErrorIs(t, err, ErrDeviceCodeInvalid)

	consumed, err := store.Consume(ctx, store.HashCode("device"))
	require.NoError(t, err)
	require.Equal(t, models.DeviceAuthConsumed, consumed.Status)
	_, err = store.Consume(ctx, store.HashCode("device"))
	require.ErrorIs(t, err, ErrDeviceCodeConsumed)
}

func TestDeviceAuthRejectsExpiredAndPendingConsume(t *testing.T) {
	db := setupCatalogDB(t)
	store := NewDeviceAuthRepository(db, testPepper)
	ctx := context.Background()
	_, err := store.Create(ctx, store.HashCode("expired-device"), store.HashCode("654321"), "tv-2", "TV", "tv", time.Now().Add(-time.Second), 3)
	require.NoError(t, err)
	_, err = store.Approve(ctx, store.HashCode("654321"), 1)
	require.ErrorIs(t, err, ErrDeviceCodeInvalid)
	_, err = store.Consume(ctx, store.HashCode("expired-device"))
	require.ErrorIs(t, err, ErrDeviceCodeConsumed)
}

// Список устройств строится по refresh_tokens, поэтому consumed/denied
// записи после истечения срока никому не нужны. Раньше удалялись только
// pending/approved: таблица росла с каждым входом через TV/QR.
func TestDeviceAuthDeleteExpiredRemovesFinishedRecords(t *testing.T) {
	db := setupCatalogDB(t)
	store := NewDeviceAuthRepository(db, testPepper)
	ctx := context.Background()
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	records := []struct {
		status  string
		expires time.Time
	}{
		{models.DeviceAuthPending, past},
		{models.DeviceAuthApproved, past},
		{models.DeviceAuthConsumed, past},
		{models.DeviceAuthDenied, past},
		{models.DeviceAuthPending, future},
		{models.DeviceAuthConsumed, future},
	}
	for i, record := range records {
		created, err := store.Create(ctx, fmt.Sprintf("device-%d", i), fmt.Sprintf("user-%d", i),
			"tv", "TV", "tv", record.expires, 3)
		require.NoError(t, err)
		require.NoError(t, db.Model(created).Update("status", record.status).Error)
	}

	require.NoError(t, store.DeleteExpired(ctx))

	var remaining []models.DeviceAuth
	require.NoError(t, db.Order("id").Find(&remaining).Error)
	require.Len(t, remaining, 2, "должны остаться только неистёкшие записи")
	require.Equal(t, models.DeviceAuthPending, remaining[0].Status)
	require.Equal(t, models.DeviceAuthConsumed, remaining[1].Status)
}

func TestHashDeviceCodeWithPepper(t *testing.T) {
	a := HashDeviceCodeWithPepper("123456", "pepper-one")
	b := HashDeviceCodeWithPepper("123456", "pepper-one")
	require.Equal(t, a, b)
	c := HashDeviceCodeWithPepper("123456", "pepper-two")
	require.NotEqual(t, a, c)
	sum := sha256.Sum256([]byte("123456"))
	legacy := hex.EncodeToString(sum[:])
	require.NotEqual(t, legacy, a)
	require.Len(t, a, 64)
}
