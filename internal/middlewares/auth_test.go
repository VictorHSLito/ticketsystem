package middlewares

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/victorhslito/ticketsystem/internal/auth"
	"github.com/victorhslito/ticketsystem/internal/handler"
)

func init() { gin.SetMode(gin.TestMode) }

// Two key pairs: the server's, and an attacker's that the server doesn't trust.
var (
	keysOnce               sync.Once
	serverKey, attackerKey *rsa.PrivateKey
)

func keys(t *testing.T) (*rsa.PrivateKey, *rsa.PrivateKey) {
	t.Helper()
	keysOnce.Do(func() {
		serverKey, _ = rsa.GenerateKey(rand.Reader, 2048)
		attackerKey, _ = rsa.GenerateKey(rand.Reader, 2048)
	})
	return serverKey, attackerKey
}

func newMiddleware(t *testing.T) *APIMiddleware {
	server, _ := keys(t)
	return NewMiddleware(&server.PublicKey, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func claimsWith(scopes []string, expiresIn time.Duration) *auth.CustomClaims {
	now := time.Now()
	return &auth.CustomClaims{
		TokenType: auth.User,
		Scopes:    scopes,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "alice",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(expiresIn)),
		},
	}
}

func sign(t *testing.T, method jwt.SigningMethod, key any, claims jwt.Claims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}
	return token
}

func protectedRouter(m *APIMiddleware, scope string) *gin.Engine {
	r := gin.New()
	r.Use(handler.ErrorHandler())
	r.GET("/protected", m.AuthMiddleware(), m.RequireScope(scope), func(c *gin.Context) {
		claims := c.MustGet("claims").(*auth.CustomClaims)
		c.String(http.StatusOK, claims.Subject)
	})
	return r
}

func get(r *gin.Engine, authHeader string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/protected", http.NoBody)
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestAuthMiddlewareAcceptsValidToken(t *testing.T) {
	server, _ := keys(t)
	r := protectedRouter(newMiddleware(t), "events:list")
	token := sign(t, jwt.SigningMethodRS256, server, claimsWith([]string{"events:list"}, time.Hour))

	for _, scheme := range []string{"Bearer", "bearer"} { // the scheme is case-insensitive (RFC 7235)
		t.Run(scheme, func(t *testing.T) {
			rec := get(r, scheme+" "+token)
			if rec.Code != http.StatusOK || rec.Body.String() != "alice" {
				t.Errorf("got %d %q, want 200 alice", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestAuthMiddlewareRejectsBadTokens(t *testing.T) {
	server, attacker := keys(t)
	valid := claimsWith([]string{"events:list"}, time.Hour)

	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: mustMarshalPKIX(t, &server.PublicKey)})

	tests := []struct {
		name   string
		header string
	}{
		{"no header", ""},
		{"wrong scheme", "Basic dXNlcjpwYXNz"},
		{"scheme only", "Bearer"},
		{"blank token", "Bearer    "},
		{"garbage token", "Bearer not.a.jwt"},
		{"expired token", "Bearer " + sign(t, jwt.SigningMethodRS256, server, claimsWith(nil, -time.Minute))},
		// Signed by a key the server doesn't trust: a forged token.
		{"signed by another key", "Bearer " + sign(t, jwt.SigningMethodRS256, attacker, valid)},
		// Classic "algorithm confusion" attack: the attacker signs with HMAC,
		// using the server's PUBLIC key (which is public!) as the secret. A
		// server that trusts the token's "alg" header would accept it. The
		// signing-method check in AuthMiddleware is what stops this.
		{"HS256 signed with the public key", "Bearer " + sign(t, jwt.SigningMethodHS256, publicPEM, valid)},
		// "alg: none" means no signature at all.
		{"alg none", "Bearer " + sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid)},
	}

	r := protectedRouter(newMiddleware(t), "events:list")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := get(r, tt.header)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("got status %d, want 401\nbody: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestRequireScope(t *testing.T) {
	server, _ := keys(t)
	m := newMiddleware(t)

	t.Run("missing scope is 403, not 401", func(t *testing.T) {
		token := sign(t, jwt.SigningMethodRS256, server, claimsWith([]string{"events:list"}, time.Hour))
		rec := get(protectedRouter(m, "events:create"), "Bearer "+token)
		if rec.Code != http.StatusForbidden {
			t.Errorf("got status %d, want 403", rec.Code)
		}
	})

	t.Run("no scopes at all", func(t *testing.T) {
		token := sign(t, jwt.SigningMethodRS256, server, claimsWith(nil, time.Hour))
		rec := get(protectedRouter(m, "events:list"), "Bearer "+token)
		if rec.Code != http.StatusForbidden {
			t.Errorf("got status %d, want 403", rec.Code)
		}
	})

	t.Run("used without AuthMiddleware fails closed", func(t *testing.T) {
		r := gin.New()
		r.Use(handler.ErrorHandler())
		reached := false
		r.GET("/protected", m.RequireScope("events:list"), func(c *gin.Context) { reached = true })

		rec := get(r, "")
		if rec.Code != http.StatusInternalServerError || reached {
			t.Errorf("got status %d (handler reached: %v), want 500 and not reached", rec.Code, reached)
		}
	})

	t.Run("claims of the wrong type fail closed", func(t *testing.T) {
		r := gin.New()
		r.Use(handler.ErrorHandler())
		r.GET("/protected", func(c *gin.Context) { c.Set("claims", "not claims") }, m.RequireScope("events:list"), func(c *gin.Context) {})

		if rec := get(r, ""); rec.Code != http.StatusInternalServerError {
			t.Errorf("got status %d, want 500", rec.Code)
		}
	})
}

func mustMarshalPKIX(t *testing.T, key *rsa.PublicKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		t.Fatalf("failed to marshal public key: %v", err)
	}
	return der
}
