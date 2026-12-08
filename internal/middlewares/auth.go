package middlewares

import (
	"crypto/rsa"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/victorhslito/ticketsystem/internal/auth"
	"github.com/victorhslito/ticketsystem/internal/controllers"
)

type ApiMiddleware struct {
	publicRSAKey *rsa.PublicKey
	logger       *slog.Logger
}

func NewMiddleware(publicKey *rsa.PublicKey, logger *slog.Logger) *ApiMiddleware {
	return &ApiMiddleware{publicRSAKey: publicKey, logger: logger.With("component", "api_middleware")}
}

func (m *ApiMiddleware) AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")

		if authHeader == "" {
			c.Error(controllers.ErrUnauthorized)
			c.Abort()
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)

		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			c.Error(controllers.ErrUnauthorized)
			c.Abort()
			return
		}

		tokenString := strings.TrimSpace(parts[1])

		token, err := jwt.ParseWithClaims(tokenString, &auth.CustomClaims{}, func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return m.publicRSAKey, nil
		})

		if err != nil || !token.Valid {
			c.Error(controllers.ErrUnauthorized)
			c.Abort()
			return
		}

		claims, ok := token.Claims.(*auth.CustomClaims)
		if !ok {
			c.Error(controllers.ErrUnauthorized)
			c.Abort()
			return
		}
		c.Set("claims", claims)
		c.Next()
	}
}

func (m *ApiMiddleware) RequireScope(requiredScope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, exists := c.Get("claims")
		if !exists {
			m.logger.Error("Failed to read claims: AuthMiddleware didn't create claims")
			c.Error(controllers.ErrInternalServer)
			c.Abort()
			return
		}

		claims, ok := raw.(*auth.CustomClaims)
		if !ok {
			m.logger.Error("Wrong type in context")
			c.Error(controllers.ErrInternalServer)
			c.Abort()
			return
		}

		if !slices.Contains(claims.Scopes, requiredScope) {
			c.Error(controllers.ErrForbidden)
			c.Abort()
			return
		}

		c.Next()
	}
}
