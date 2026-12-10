package handler

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/service"
)

type GrantType string

const (
	GrantPassword          GrantType = "password"
	GrantClientCredentials GrantType = "client_credentials"
)

type LoginRequestDTO struct {
	GrantType    GrantType `json:"grant_type" binding:"required,oneof=password client_credentials"`
	Username     string    `json:"username" binding:"required_if=GrantType password"`
	Password     string    `json:"password" binding:"required_if=GrantType password"`
	ClientID     string    `json:"client_id" binding:"required_if=GrantType client_credentials"`
	ClientSecret string    `json:"client_secret" binding:"required_if=GrantType client_credentials"`
}

type AuthHandler struct {
	authService *service.AuthService
	logger      *slog.Logger
}

func NewAuthHandler(authService *service.AuthService, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{authService: authService, logger: logger.With("component", "auth_handler")}
}

func (h *AuthHandler) GenerateToken(c *gin.Context) {
	var loginRequest LoginRequestDTO
	if !BindAndValidate(c, &loginRequest) {
		return
	}

	var (
		token *service.AccessTokenResponseDTO
		err   error
	)

	switch loginRequest.GrantType {
	case GrantPassword:
		token, err = h.authService.GeneratePasswordToken(loginRequest.Username, loginRequest.Password)
	case GrantClientCredentials:
		token, err = h.authService.GenerateClientCredentialsToken(loginRequest.ClientID, loginRequest.ClientSecret)
	default:
		h.logger.Info("unsupported grant type", "grant_type", loginRequest.GrantType)
		c.Error(ErrInvalidCredentials)
		return
	}

	if err != nil {
		h.logger.Info("Failed to generate token", "error", err)
		c.Error(MapDomainError(err))
		return
	}

	c.JSON(http.StatusOK, token)
}
