package auth

type JWTService interface {
	GenerateToken(userID uint, email string) (string, error)
	GenerateRefreshToken(userID uint, email string) (string, error)
	GenerateTokenPair(userID uint, email string) (*TokenPair, error)
	GenerateTokenPairForSession(userID uint, email, sessionID string) (*TokenPair, error)
	ValidateToken(tokenString string) (*Claims, error)
	ValidateRefreshToken(tokenString string) (*Claims, error)
}

type OTPStoreInterface interface {
	Generate(addr string) (string, error)
	Verify(email, code string) bool
	Remove(addr string)
	Stop()
}
