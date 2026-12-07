package controllers

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/domain"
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

type AuthController struct {
	authService *service.AuthService
	logger      *slog.Logger
}

func NewAuthController(authService *service.AuthService, logger *slog.Logger) *AuthController {
	return &AuthController{authService: authService, logger: logger.With("component", "auth_handler")}
}

func (h *AuthController) GenerateToken(c *gin.Context) {
	var loginRequest LoginRequestDTO

	if !BindAndValidate(c, &loginRequest) {
		return
	}

	switch loginRequest.GrantType {
	case GrantPassword:
		token, err := h.authService.GeneratePasswordToken(loginRequest.Username, loginRequest.Password)
		if err != nil && errors.Is(err, domain.ErrUserNotFound) || errors.Is(err, domain.ErrInvalidCredentials) {
			c.Error(ErrInvalidCredentials)
			return
		}

		if err != nil {
			c.Error(ErrInternalServer)
			return
		}

		c.JSON(http.StatusOK, token)

	case GrantClientCredentials:
		token, err := h.authService.GenerateClientCredentialsToken(loginRequest.ClientID, loginRequest.ClientSecret)
		if err != nil && errors.Is(err, domain.ErrInvalidCredentials) {
			c.Error(ErrInvalidCredentials)
		}

		c.JSON(http.StatusOK, token)

	default:
		h.logger.Info("unsupported grant type")
		c.Error(ErrInternalServer)
		return
	}
}
