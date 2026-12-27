package auth

import "github.com/golang-jwt/jwt/v5"

type TokenType string

const (
	User   TokenType = "user"
	Client TokenType = "client"
)

const ClaimsContextKey = "claims"

type CustomClaims struct {
	TokenType TokenType `json:"token_type"`
	Roles     []string  `json:"roles,omitempty"`
	Scopes    []string  `json:"scopes,omitempty"`
	Email     string    `json:"email,omitempty"`
	UserId    uint      `json:"userId,omitempty"`
	jwt.RegisteredClaims
}
