package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
)

// TokenPair — пара access- и refresh-токенов после входа или обновления.
type TokenPair struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
}

// MeProfile — профиль текущего пользователя для GET /me.
type MeProfile struct {
	ID                 uuid.UUID
	Username           string
	FullName           string
	Role               platformauth.Role
	FacultyID          *uuid.UUID
	MustChangePassword bool
	Permissions        []string
}

// Service реализует бизнес-правила аутентификации и ротации refresh-токенов.
type Service struct {
	repo   *Repo
	tokens *platformauth.TokenManager
}

// NewService создаёт сервис аутентификации.
func NewService(repo *Repo, tokens *platformauth.TokenManager) *Service {
	return &Service{repo: repo, tokens: tokens}
}

// Login проверяет логин/пароль (argon2id), выпускает access JWT и refresh-токен.
func (s *Service) Login(ctx context.Context, username, password string) (TokenPair, error) {
	u, err := s.repo.FindUserByUsername(ctx, username)
	if errors.Is(err, ErrUserNotFound) || !u.IsActive {
		return TokenPair{}, ErrInvalidCredentials
	}
	if err != nil {
		return TokenPair{}, err
	}

	ok, err := platformauth.VerifyPassword(password, u.PasswordHash)
	if err != nil || !ok {
		return TokenPair{}, ErrInvalidCredentials
	}

	access, err := s.tokens.IssueAccess(u.ID.String(), u.Username, u.Role, uuidPtrToStringPtr(u.FacultyID))
	if err != nil {
		return TokenPair{}, fmt.Errorf("выпуск access-токена: %w", err)
	}

	rawRefresh, hashRefresh, err := platformauth.NewRefreshToken()
	if err != nil {
		return TokenPair{}, err
	}

	err = s.repo.InsertRefreshToken(ctx, RefreshTokenRecord{
		ID:        uuid.New(),
		UserID:    u.ID,
		FamilyID:  uuid.New(),
		TokenHash: hashRefresh,
		ExpiresAt: time.Now().UTC().Add(platformauth.RefreshTokenTTL),
	})
	if err != nil {
		return TokenPair{}, err
	}

	return TokenPair{
		AccessToken:  access,
		RefreshToken: rawRefresh,
		ExpiresIn:    int(platformauth.AccessTokenTTL.Seconds()),
	}, nil
}

// Refresh ротирует refresh-токен; при повторном использовании отзывает всё семейство (§8).
func (s *Service) Refresh(ctx context.Context, rawRefresh string) (TokenPair, error) {
	if rawRefresh == "" {
		return TokenPair{}, ErrInvalidRefresh
	}
	rec, err := s.repo.FindRefreshByHash(ctx, platformauth.HashToken(rawRefresh))
	if err != nil {
		return TokenPair{}, err
	}

	// Повторное использование уже отозванного/заменённого токена → отзыв всего семейства.
	if rec.RevokedAt != nil || rec.ReplacedBy != nil {
		_ = s.repo.RevokeFamily(ctx, rec.FamilyID) // отзываем семейство в любом случае
		return TokenPair{}, ErrInvalidRefresh
	}
	if time.Now().UTC().After(rec.ExpiresAt) {
		return TokenPair{}, ErrInvalidRefresh
	}

	u, err := s.repo.FindUserByID(ctx, rec.UserID)
	if err != nil || !u.IsActive {
		return TokenPair{}, ErrInvalidRefresh
	}

	access, err := s.tokens.IssueAccess(u.ID.String(), u.Username, u.Role, uuidPtrToStringPtr(u.FacultyID))
	if err != nil {
		return TokenPair{}, fmt.Errorf("выпуск access-токена при обновлении: %w", err)
	}

	nextRaw, nextHash, err := platformauth.NewRefreshToken()
	if err != nil {
		return TokenPair{}, err
	}

	err = s.repo.RotateRefreshToken(ctx, rec.ID, RefreshTokenRecord{
		ID:        uuid.New(),
		UserID:    u.ID,
		FamilyID:  rec.FamilyID,
		TokenHash: nextHash,
		ExpiresAt: time.Now().UTC().Add(platformauth.RefreshTokenTTL),
	})
	if err != nil {
		return TokenPair{}, err
	}

	return TokenPair{
		AccessToken:  access,
		RefreshToken: nextRaw,
		ExpiresIn:    int(platformauth.AccessTokenTTL.Seconds()),
	}, nil
}

// Logout отзывает текущий refresh-токен.
func (s *Service) Logout(ctx context.Context, rawRefresh string) error {
	if rawRefresh == "" {
		return nil
	}
	return s.repo.RevokeByHash(ctx, platformauth.HashToken(rawRefresh))
}

// Me возвращает профиль текущего пользователя и список его разрешений.
func (s *Service) Me(ctx context.Context, userID uuid.UUID) (MeProfile, error) {
	u, err := s.repo.FindUserByID(ctx, userID)
	if err != nil {
		return MeProfile{}, err
	}
	if !u.IsActive {
		return MeProfile{}, ErrInvalidCredentials
	}
	return MeProfile{
		ID:                 u.ID,
		Username:           u.Username,
		FullName:           u.FullName,
		Role:               u.Role,
		FacultyID:          u.FacultyID,
		MustChangePassword: u.MustChangePassword,
		Permissions:        platformauth.PermissionsForRole(u.Role),
	}, nil
}

func uuidPtrToStringPtr(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}
