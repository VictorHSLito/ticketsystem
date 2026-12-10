package service

import (
	"crypto/rsa"
	"errors"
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

	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password))
	if err != nil {
		s.logger.Info("Passwords don't match")
		return nil, fmt.Errorf("generate password token: %w", domain.ErrInvalidCredentials)
	}

	issuedAt := jwt.NewNumericDate(time.Now())

	t := jwt.New(jwt.GetSigningMethod(jwt.SigningMethodRS256.Name))

	scopes := make([]string, 0)

	for _, scope := range user.Role.Scopes {
		scopes = append(scopes, scope.Name)
	}

	t.Claims = &auth.CustomClaims{
		TokenType: auth.User,
		Roles:     []string{user.Role.Name},
		Scopes:    scopes,
		Email:     user.Email,
		UserId:    user.ID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "ticketsystem",
			Subject:   username,
			IssuedAt:  issuedAt,
			ExpiresAt: &jwt.NumericDate{Time: issuedAt.Add(s.expiresIn)},
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, t.Claims)
	ss, err := token.SignedString(s.signKey)

	return &AccessTokenResponseDTO{
		AccessToken: ss,
		ExpiresIn:   int64(s.expiresIn.Seconds()),
	}, nil
}

func (s *AuthService) GenerateClientCredentialsToken(clientId, clientSecret string) (*AccessTokenResponseDTO, error) {
	application, err := s.apps.FindByID(clientId)
	if err != nil && errors.Is(err, domain.ErrApplicationNotFound) || err != nil {
		return nil, fmt.Errorf("generate client credentials token: %w", domain.ErrInvalidCredentials)
	}

	err = bcrypt.CompareHashAndPassword([]byte(application.ClientSecret), []byte(clientSecret))
	if err != nil {
		return nil, fmt.Errorf("generate client credentials token: %w", domain.ErrInvalidCredentials)
	}

	issuedAt := jwt.NewNumericDate(time.Now())
	scopes := make([]string, 0)

	for _, scope := range application.Scopes {
		scopes = append(scopes, scope.Name)
	}
	t := jwt.New(jwt.GetSigningMethod(jwt.SigningMethodRS256.Name))

	t.Claims = &auth.CustomClaims{
		TokenType: auth.Client,
		Scopes:    scopes,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "ticketsystem",
			Subject:   clientId,
			IssuedAt:  issuedAt,
			ExpiresAt: &jwt.NumericDate{Time: issuedAt.Add(s.expiresIn)},
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, t.Claims)
	ss, err := token.SignedString(s.signKey)

	return &AccessTokenResponseDTO{
		AccessToken: ss,
		ExpiresIn:   int64(s.expiresIn.Seconds()),
	}, nil
}
