package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"flux/internal/models"

	"gorm.io/gorm"
)

// RefreshTokenStore stores refresh tokens. Only SHA-256 hashes of the
// tokens are persisted, so a database leak does not compromise live sessions.
type RefreshTokenStore struct {
	db *gorm.DB
}

func NewRefreshTokenRepository(db *gorm.DB) *RefreshTokenStore {
	return &RefreshTokenStore{db: db}
}

// HashRefreshToken returns the SHA-256 hash of a raw refresh token.
func HashRefreshToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

// SessionMeta — человекочитаемые данные устройства для списка сессий.
type SessionMeta struct {
	DeviceID   string
	DeviceName string
	Platform   string
}

// Create stores a new refresh token (as a hash) for the user.
func (r *RefreshTokenStore) Create(ctx context.Context, userID uint, rawToken string, expiresAt time.Time) error {
	return r.CreateSession(ctx, userID, rawToken, expiresAt, SessionMeta{})
}

func (r *RefreshTokenStore) CreateSession(ctx context.Context, userID uint, rawToken string, expiresAt time.Time, meta SessionMeta) error {
	record := &models.RefreshToken{
		UserID:     userID,
		Token:      HashRefreshToken(rawToken),
		ExpiresAt:  expiresAt,
		DeviceID:   meta.DeviceID,
		DeviceName: meta.DeviceName,
		Platform:   meta.Platform,
	}
	return r.db.WithContext(ctx).Create(record).Error
}

// refreshRotationOverlap — сколько старый refresh-токен остаётся валидным
// после ротации. Ответ с новым токеном может не дойти до клиента (убитое
// приложение, обрыв сети, установка обновления): без окна клиент остался
// бы со «сгоревшим» токеном и вынужденным повторным логином. За окно
// повторный refresh тем же токеном разрешён и выдаёт свежую пару.
const refreshRotationOverlap = 5 * time.Minute

// RotateToken атомарно заменяет старый токен новым. Старый не удаляется
// сразу, а живёт ещё refreshRotationOverlap: повторное использование в
// этом окне — не кража, а потерянный ответ. По истечении окна токен
// становится недействительным (его удаляет DeleteExpired).
// Возвращается НОВЫЙ токен; старый действует только в пределах окна.
func (r *RefreshTokenStore) RotateToken(ctx context.Context, oldRawToken string, userID uint, newRawToken string, expiresAt time.Time) (*models.RefreshToken, error) {
	oldHash := HashRefreshToken(oldRawToken)
	rt := &models.RefreshToken{
		UserID:    userID,
		Token:     HashRefreshToken(newRawToken),
		ExpiresAt: expiresAt,
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		var old models.RefreshToken
		// Истёкший/чужой токен — недействителен: окно перекрытия не
		// продлевает жизнь протухшим записям.
		if err := tx.Where("token = ? AND user_id = ? AND expires_at > ?", oldHash, userID, now).First(&old).Error; err != nil {
			return err
		}
		rt.DeviceID = old.DeviceID
		rt.DeviceName = old.DeviceName
		rt.Platform = old.Platform
		rt.LastUsedAt = &now
		if err := tx.Create(rt).Error; err != nil {
			return err
		}
		// Сокращаем жизнь старого токена до конца окна (но не продлеваем,
		// если он и так истекает раньше).
		overlapUntil := now.Add(refreshRotationOverlap)
		if old.ExpiresAt.After(overlapUntil) {
			return tx.Model(&models.RefreshToken{}).
				Where("id = ?", old.ID).
				Update("expires_at", overlapUntil).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rt, nil
}

// RotateTokenOnce — идемпотентная ротация: если старый токен уже был
// заменён (RotatedTo заполнен) и ещё жив в окне перекрытия, возвращается
// существующая запись замены (alreadyRotated=true) без создания новой.
func (r *RefreshTokenStore) RotateTokenOnce(ctx context.Context, oldRawToken string, userID uint, newRawToken string, issuedAt, expiresAt time.Time) (*models.RefreshToken, bool, error) {
	oldHash := HashRefreshToken(oldRawToken)
	var result *models.RefreshToken
	already := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		var old models.RefreshToken
		if err := tx.Where("token = ? AND user_id = ? AND expires_at > ?", oldHash, userID, now).First(&old).Error; err != nil {
			return err
		}
		if old.RotatedTo != "" {
			var replacement models.RefreshToken
			if err := tx.Where("token = ? AND user_id = ?", old.RotatedTo, userID).First(&replacement).Error; err != nil {
				return err
			}
			result = &replacement
			already = true
			return nil
		}
		rt := &models.RefreshToken{
			UserID:     userID,
			Token:      HashRefreshToken(newRawToken),
			ExpiresAt:  expiresAt,
			CreatedAt:  issuedAt,
			DeviceID:   old.DeviceID,
			DeviceName: old.DeviceName,
			Platform:   old.Platform,
			LastUsedAt: &now,
		}
		if err := tx.Create(rt).Error; err != nil {
			return err
		}
		overlapUntil := now.Add(refreshRotationOverlap)
		updates := map[string]any{"rotated_to": rt.Token}
		if old.ExpiresAt.After(overlapUntil) {
			updates["expires_at"] = overlapUntil
		}
		if err := tx.Model(&models.RefreshToken{}).Where("id = ?", old.ID).Updates(updates).Error; err != nil {
			return err
		}
		result = rt
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return result, already, nil
}

func (r *RefreshTokenStore) FindByToken(ctx context.Context, rawToken string) (*models.RefreshToken, error) {
	var rt models.RefreshToken
	err := r.db.WithContext(ctx).Where("token = ?", HashRefreshToken(rawToken)).First(&rt).Error
	if err != nil {
		return nil, err
	}
	return &rt, nil
}

func (r *RefreshTokenStore) DeleteByToken(ctx context.Context, rawToken string) error {
	return r.db.WithContext(ctx).Where("token = ?", HashRefreshToken(rawToken)).Delete(&models.RefreshToken{}).Error
}

// DeleteByID deletes a refresh token by ID, scoped to the given userID to
// prevent IDOR (revoking another user's token).
func (r *RefreshTokenStore) DeleteByID(ctx context.Context, id, userID uint) error {
	return r.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&models.RefreshToken{}).Error
}

// HasActiveDeviceSession сообщает, есть ли у пользователя живая сессия
// данного устройства (для проверки sid в signed stream URL).
func (r *RefreshTokenStore) HasActiveDeviceSession(ctx context.Context, userID uint, deviceID string) (bool, error) {
	if deviceID == "" {
		return false, nil
	}
	var count int64
	err := r.db.WithContext(ctx).Model(&models.RefreshToken{}).
		Where("user_id = ? AND device_id = ? AND expires_at > ?", userID, deviceID, time.Now()).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// ListByUserID returns active sessions for the device/session list.
func (r *RefreshTokenStore) ListByUserID(ctx context.Context, userID uint) ([]models.RefreshToken, error) {
	var tokens []models.RefreshToken
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND expires_at > ?", userID, time.Now()).
		Order("created_at DESC").
		Find(&tokens).Error
	return tokens, err
}

// DeleteByDeviceID revokes every session of one device.
func (r *RefreshTokenStore) DeleteByDeviceID(ctx context.Context, deviceID string, userID uint) error {
	if deviceID == "" {
		return gorm.ErrRecordNotFound
	}
	return r.db.WithContext(ctx).
		Where("device_id = ? AND user_id = ?", deviceID, userID).
		Delete(&models.RefreshToken{}).Error
}

func (r *RefreshTokenStore) RenameDevice(ctx context.Context, userID uint, deviceID, name string) error {
	if deviceID == "" {
		return gorm.ErrRecordNotFound
	}
	result := r.db.WithContext(ctx).Model(&models.RefreshToken{}).
		Where("user_id = ? AND device_id = ?", userID, deviceID).
		Update("device_name", name)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *RefreshTokenStore) DeleteByUserID(ctx context.Context, userID uint) error {
	return r.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&models.RefreshToken{}).Error
}

// DeleteExpired removes all expired refresh tokens. Should be called
// periodically to keep the table from growing unboundedly.
func (r *RefreshTokenStore) DeleteExpired(ctx context.Context) error {
	return r.db.WithContext(ctx).Where("expires_at < ?", time.Now()).Delete(&models.RefreshToken{}).Error
}
