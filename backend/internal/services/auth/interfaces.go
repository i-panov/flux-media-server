package auth

import "time"

type JWTService interface {
	GenerateTokenPairForSession(userID uint, email, sessionID string) (*TokenPair, error)
	GenerateAccessTokenForSession(userID uint, email, sessionID string) (string, error)
	GenerateRotatedRefreshToken(userID uint, email, sessionID, oldRawToken string, issuedAt, expiresAt time.Time) (string, error)
	ValidateToken(tokenString string) (*Claims, error)
	ValidateRefreshToken(tokenString string) (*Claims, error)
}

type OTPStoreInterface interface {
	Generate(addr string) (string, error)
	Verify(email, code string) bool
	Remove(addr string)
	RemoveCode(addr, code string)
	Stop()
}
