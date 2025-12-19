package jwt

import (
	"fmt"
	"strings"
	"time"

	"demo/internal/config"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Claims JWT 声明
type Claims struct {
	jwt.RegisteredClaims
	UserID uuid.UUID `json:"user_id"`
}

// Client JWT 客户端
type Client struct {
	secret     string
	issuer     string
	expiryHour int
}

// NewClient 创建 JWT 客户端
func NewClient() *Client {
	return &Client{
		secret:     config.GetEnv("JWT_SECRET", "demo-secret-key-please-change-in-production"),
		issuer:     config.GetEnv("JWT_ISSUER", "demo"),
		expiryHour: config.GetEnvInt("JWT_EXPIRY_HOURS", 24),
	}
}

// GenerateToken 生成 JWT Token
func (c *Client) GenerateToken(userID uuid.UUID) (string, time.Time, error) {
	expiresAt := time.Now().UTC().Add(time.Hour * time.Duration(c.expiryHour))

	claims := Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    c.issuer,
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		},
	}

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(c.secret))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to sign jwt token: %w", err)
	}

	return token, expiresAt, nil
}

// VerifyToken 验证 JWT Token（从 Authorization header）
// 格式：Bearer <token>
func (c *Client) VerifyToken(authorization string) (*Claims, error) {
	if !strings.HasPrefix(authorization, "Bearer ") {
		return nil, fmt.Errorf("invalid authorization header format")
	}

	tokenString := strings.TrimPrefix(authorization, "Bearer ")

	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (any, error) {
		// 验证签名算法
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(c.secret), nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	if !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	claims, ok := token.Claims.(*Claims)
	if !ok {
		return nil, fmt.Errorf("invalid token claims")
	}

	if claims.Issuer != c.issuer {
		return nil, fmt.Errorf("invalid token issuer")
	}

	return claims, nil
}

// VerifyTokenString 直接验证 token 字符串（不带 Bearer 前缀）
func (c *Client) VerifyTokenString(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(c.secret), nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	if !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	claims, ok := token.Claims.(*Claims)
	if !ok {
		return nil, fmt.Errorf("invalid token claims")
	}

	return claims, nil
}
