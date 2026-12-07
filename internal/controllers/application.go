package controllers

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/service"
)

type ApplicationController struct {
	applicationService *service.ApplicationService
	logger             *slog.Logger
}

type CreateAppDTO struct {
	Name   string   `json:"name" binding:"required"`
	Scopes []string `json:"scopes" binding:"required,min=1"`
}

type CreateAppResponseDTO struct {
	Name         string   `json:"name"`
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret"`
	Scopes       []string `json:"scopes"`
}

func NewApplicationController(applicationService *service.ApplicationService, logger *slog.Logger) *ApplicationController {
	return &ApplicationController{applicationService: applicationService, logger: logger.With("component", "application_handler")}
}

func (h *ApplicationController) CreateApplication(c *gin.Context) {
	var createAppDTO CreateAppDTO

	if !BindAndValidate(c, &createAppDTO) {
		return
	}

	app, err := h.applicationService.CreateApplication(createAppDTO.Name, createAppDTO.Scopes)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidScopes):
			c.Error(ErrInvalidScopes)
		case errors.Is(err, domain.ErrApplicationAlreadyExists):
			c.Error(ErrAppAlreadyExists)
		default:
			h.logger.Error("failed to create application", "error", err)
			c.Error(ErrInternalServer)
		}
		return
	}

	c.Header("Location", "/apps/"+strconv.FormatUint(uint64(app.ID), 10))

	c.JSON(http.StatusCreated, CreateAppResponseDTO{
		Name:         app.Name,
		ClientID:     app.ClientID,
		ClientSecret: app.ClientSecret,
		Scopes:       app.Scopes,
	})
}
