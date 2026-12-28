package service

import (
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/victorhslito/ticketsystem/internal/auth"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

var testKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
})

func mustHash(t *testing.T, plain string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("failed to hash: %v", err)
	}
	return string(h)
}

type userAuthStub struct {
	user *domain.User
	err  error
}

func (s *userAuthStub) FindByUsername(string) (*domain.User, error) { return s.user, s.err }

type appAuthStub struct {
	app *domain.Application
	err error
}

func (s *appAuthStub) FindByID(string) (*domain.Application, error) { return s.app, s.err }

const testExpiresIn = 15 * time.Minute

func newTestAuthService(users userAuthenticator, apps applicationAuthenticator) *AuthService {
	key := testKey()
	return NewAuthService(users, apps, key, &key.PublicKey, testExpiresIn, discardLogger())
}

func parseToken(t *testing.T, token string) *auth.CustomClaims {
	t.Helper()

	claims := &auth.CustomClaims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return &testKey().PublicKey, nil
	}, jwt.WithValidMethods([]string{"RS256"}))
	if err != nil {
		t.Fatalf("token does not verify with the public key: %v", err)
	}
	return claims
}

func TestGeneratePasswordTokenSuccess(t *testing.T) {
	// Arrange
	user := &domain.User{
		Username: "alice",
		Email:    "alice@test.com",
		Password: mustHash(t, "right-password"),
		Role:     domain.Role{Name: domain.RoleUser, Scopes: []domain.Scope{{Name: "events:list"}, {Name: "bookings:reserve"}}},
	}
	user.ID = 9
	svc := newTestAuthService(&userAuthStub{user: user}, &appAuthStub{})

	// Act
	got, err := svc.GeneratePasswordToken("alice", "right-password")
	// Assert
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if got.ExpiresIn != int64(testExpiresIn.Seconds()) {
		t.Errorf("got expiresIn %d, want %d", got.ExpiresIn, int64(testExpiresIn.Seconds()))
	}

	claims := parseToken(t, got.AccessToken)
	if claims.TokenType != auth.User {
		t.Errorf("got token type %q, want %q", claims.TokenType, auth.User)
	}
	if claims.Subject != "alice" || claims.Email != "alice@test.com" || claims.UserID != 9 {
		t.Errorf("got sub=%q email=%q userId=%d, want alice/alice@test.com/9", claims.Subject, claims.Email, claims.UserID)
	}
	if !slices.Equal(claims.Roles, []string{domain.RoleUser}) {
		t.Errorf("got roles %v, want [user]", claims.Roles)
	}
	if !slices.Equal(claims.Scopes, []string{"events:list", "bookings:reserve"}) {
		t.Errorf("got scopes %v, want the role scopes", claims.Scopes)
	}
	if claims.Issuer != "ticketsystem" {
		t.Errorf("got issuer %q, want ticketsystem", claims.Issuer)
	}
	if lifetime := claims.ExpiresAt.Sub(claims.IssuedAt.Time); lifetime != testExpiresIn {
		t.Errorf("got token lifetime %v, want %v", lifetime, testExpiresIn)
	}
}

func TestGeneratePasswordTokenInvalidCredentials(t *testing.T) {
	user := &domain.User{Username: "alice", Password: mustHash(t, "right-password")}

	tests := []struct {
		name     string
		stub     *userAuthStub
		password string
	}{
		{"unknown user", &userAuthStub{err: domain.ErrUserNotFound}, "anything"},
		{"wrong password", &userAuthStub{user: user}, "wrong-password"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := newTestAuthService(tt.stub, &appAuthStub{}).GeneratePasswordToken("alice", tt.password)

			if !errors.Is(err, domain.ErrInvalidCredentials) {
				t.Errorf("got error %v, want %v", err, domain.ErrInvalidCredentials)
			}
			if got != nil {
				t.Errorf("got token %+v, want nil", got)
			}
		})
	}
}

func TestGenerateClientCredentialsTokenSuccess(t *testing.T) {
	app := &domain.Application{
		ClientID:     "client-123",
		ClientSecret: mustHash(t, "client-secret"),
		Scopes:       []domain.Scope{{Name: "bookings:confirm"}},
	}
	svc := newTestAuthService(&userAuthStub{}, &appAuthStub{app: app})

	got, err := svc.GenerateClientCredentialsToken("client-123", "client-secret")
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	claims := parseToken(t, got.AccessToken)
	if claims.TokenType != auth.Client {
		t.Errorf("got token type %q, want %q", claims.TokenType, auth.Client)
	}
	if claims.Subject != "client-123" {
		t.Errorf("got subject %q, want client-123", claims.Subject)
	}
	if !slices.Equal(claims.Scopes, []string{"bookings:confirm"}) {
		t.Errorf("got scopes %v, want [bookings:confirm]", claims.Scopes)
	}
	// A machine client is not a user: it must not carry user roles or an id.
	if len(claims.Roles) != 0 || claims.UserID != 0 {
		t.Errorf("got roles %v userId %d, want none", claims.Roles, claims.UserID)
	}
}

func TestGenerateClientCredentialsTokenInvalidCredentials(t *testing.T) {
	app := &domain.Application{ClientID: "client-123", ClientSecret: mustHash(t, "client-secret")}

	tests := []struct {
		name   string
		stub   *appAuthStub
		secret string
	}{
		{"unknown client", &appAuthStub{err: domain.ErrApplicationNotFound}, "anything"},
		{"wrong secret", &appAuthStub{app: app}, "wrong-secret"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newTestAuthService(&userAuthStub{}, tt.stub).GenerateClientCredentialsToken("client-123", tt.secret)

			if !errors.Is(err, domain.ErrInvalidCredentials) {
				t.Errorf("got error %v, want %v", err, domain.ErrInvalidCredentials)
			}
		})
	}
}
