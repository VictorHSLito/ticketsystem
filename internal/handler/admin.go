package handler

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/service"
)

type AdminHandler struct {
	adminService *service.AdminService
	logger       *slog.Logger
}

type CreateAdminRequestDTO struct {
	Username string `json:"username" binding:"required,min=3,max=64"`
	Password string `json:"password" binding:"required,min=8,max=72"`
	Email    string `json:"email" binding:"required,email"`
}

func NewAdminHandler(adminService *service.AdminService, logger *slog.Logger) *AdminHandler {
	return &AdminHandler{adminService: adminService, logger: logger.With("component", "admin_handler")}
}

func (h *AdminHandler) CreateAdmin(c *gin.Context) {
	var createAdminDTO CreateAdminRequestDTO
	if !BindAndValidate(c, &createAdminDTO) {
		return
	}

	if err := h.adminService.SetupAdminUser(createAdminDTO.Username, createAdminDTO.Password, createAdminDTO.Email); err != nil {
		h.logger.Error("Failed to setup admin", "error", err)
		c.Error(MapDomainError(err))
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Admin created!"})
}
