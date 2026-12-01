package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// AccessTokenTTL — время жизни access-токена (15 минут, проектный документ §8).
	AccessTokenTTL = 15 * time.Minute
	// RefreshTokenTTL — время жизни refresh-токена (30 дней, проектный документ §8).
	RefreshTokenTTL = 30 * 24 * time.Hour

	refreshTokenBytes = 32
)

var (
	// ErrInvalidToken возвращается при некорректной подписи или структуре JWT.
	ErrInvalidToken = errors.New("недействительный токен")
	// ErrExpiredToken возвращается, если срок действия access-токена истёк.
	ErrExpiredToken = errors.New("срок действия токена истёк")
)

// Claims — содержимое access-токена.
type Claims struct {
	Subject   string  `json:"sub"`
	Username  string  `json:"username"`
	Role      Role    `json:"role"`
	FacultyID *string `json:"faculty_id,omitempty"`
	IssuedAt  int64   `json:"iat"`
	ExpiresAt int64   `json:"exp"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// TokenManager выпускает и проверяет access- и refresh-токены.
type TokenManager struct {
	secret []byte
	now    func() time.Time
}

// NewTokenManager создаёт менеджер токенов с HMAC-SHA256 секретом.
func NewTokenManager(secret string) *TokenManager {
	return &TokenManager{
		secret: []byte(secret),
		now:    time.Now,
	}
}

// IssueAccess выпускает подписанный JWT (HS256) со сроком действия AccessTokenTTL.
func (m *TokenManager) IssueAccess(userID, username string, role Role, facultyID *string) (string, error) {
	now := m.now().UTC()
	claims := Claims{
		Subject:   userID,
		Username:  username,
		Role:      role,
		FacultyID: facultyID,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(AccessTokenTTL).Unix(),
	}

	headerBytes, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", fmt.Errorf("сериализация заголовка JWT: %w", err)
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("сериализация claims JWT: %w", err)
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) +
		"." +
		base64.RawURLEncoding.EncodeToString(payloadBytes)

	sig := m.sign(signingInput)
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// VerifyAccess проверяет подпись и срок действия JWT access-токена.
func (m *TokenManager) VerifyAccess(token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, ErrInvalidToken
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil || hdr.Alg != "HS256" {
		return Claims{}, ErrInvalidToken
	}

	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	expected := m.sign(parts[0] + "." + parts[1])
	if !hmac.Equal(sig, expected) {
		return Claims{}, ErrInvalidToken
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var claims Claims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if claims.Subject == "" || claims.ExpiresAt == 0 {
		return Claims{}, ErrInvalidToken
	}
	if m.now().UTC().Unix() >= claims.ExpiresAt {
		return Claims{}, ErrExpiredToken
	}

	return claims, nil
}

// NewRefreshToken генерирует криптостойкий refresh-токен и его SHA-256 хеш для хранения в БД.
func NewRefreshToken() (raw string, hash string, err error) {
	buf := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("генерация refresh-токена: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashToken(raw), nil
}

// HashToken возвращает hex-представление SHA-256 хеша токена.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (m *TokenManager) sign(input string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(input)) // hash.Hash.Write никогда не возвращает ошибку
	return mac.Sum(nil)
}
