package service

import (
	"crypto/rsa"
	"fmt"
	"log/slog"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/victorhslito/ticketsystem/internal/auth"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type userAuthenticator interface {
	FindByUsername(username string) (*domain.User, error)
}

type applicationAuthenticator interface {
	FindByID(clientID string) (*domain.Application, error)
}

type AuthService struct {
	users     userAuthenticator
	apps      applicationAuthenticator
	signKey   *rsa.PrivateKey
	verifyKey *rsa.PublicKey
	expiresIn time.Duration
	logger    *slog.Logger
}

type AccessTokenResponseDTO struct {
	AccessToken string `json:"accessToken"`
	ExpiresIn   int64  `json:"expiresIn"`
}

func NewAuthService(
	users userAuthenticator,
	apps applicationAuthenticator,
	signKey *rsa.PrivateKey,
	verifyKey *rsa.PublicKey,
	expiresIn time.Duration,
	logger *slog.Logger,
) *AuthService {
	return &AuthService{
		users:     users,
		apps:      apps,
		signKey:   signKey,
		verifyKey: verifyKey,
		expiresIn: expiresIn,
		logger:    logger.With("component", "auth_service"),
	}
}

func (s *AuthService) GeneratePasswordToken(username, password string) (*AccessTokenResponseDTO, error) {
	user, err := s.users.FindByUsername(username)
	if err != nil {
		s.logger.Info("User not found", "username", username)
		return nil, fmt.Errorf("generate password token: %w", domain.ErrInvalidCredentials)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		s.logger.Info("Passwords don't match")
		return nil, fmt.Errorf("generate password token: %w", domain.ErrInvalidCredentials)
	}

	scopes := make([]string, 0, len(user.Role.Scopes))
	for _, scope := range user.Role.Scopes {
		scopes = append(scopes, scope.Name)
	}

	claims := &auth.CustomClaims{
		TokenType:        auth.User,
		Roles:            []string{user.Role.Name},
		Scopes:           scopes,
		Email:            user.Email,
		UserId:           user.ID,
		RegisteredClaims: s.registeredClaims(username),
	}

	return s.issueToken(claims)
}

func (s *AuthService) GenerateClientCredentialsToken(clientID, clientSecret string) (*AccessTokenResponseDTO, error) {
	application, err := s.apps.FindByID(clientID)
	if err != nil {
		return nil, fmt.Errorf("generate client credentials token: %w", domain.ErrInvalidCredentials)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(application.ClientSecret), []byte(clientSecret)); err != nil {
		return nil, fmt.Errorf("generate client credentials token: %w", domain.ErrInvalidCredentials)
	}

	scopes := make([]string, 0, len(application.Scopes))
	for _, scope := range application.Scopes {
		scopes = append(scopes, scope.Name)
	}

	claims := &auth.CustomClaims{
		TokenType:        auth.Client,
		Scopes:           scopes,
		RegisteredClaims: s.registeredClaims(clientID),
	}

	return s.issueToken(claims)
}

func (s *AuthService) registeredClaims(subject string) jwt.RegisteredClaims {
	issuedAt := jwt.NewNumericDate(time.Now())
	return jwt.RegisteredClaims{
		Issuer:    "ticketsystem",
		Subject:   subject,
		IssuedAt:  issuedAt,
		ExpiresAt: jwt.NewNumericDate(issuedAt.Add(s.expiresIn)),
	}
}

func (s *AuthService) issueToken(claims *auth.CustomClaims) (*AccessTokenResponseDTO, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	signed, err := token.SignedString(s.signKey)
	if err != nil {
		s.logger.Error("Failed to sign token", "error", err)
		return nil, fmt.Errorf("sign token: %w", err)
	}

	return &AccessTokenResponseDTO{
		AccessToken: signed,
		ExpiresIn:   int64(s.expiresIn.Seconds()),
	}, nil
}
