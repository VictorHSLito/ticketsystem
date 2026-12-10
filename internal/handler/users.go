package handler

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/service"
)

type UserHandler struct {
	users  *service.UserService
	logger *slog.Logger
}

type CreateUserDTO struct {
	Username string `json:"username" binding:"required,min=3,max=64"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

func NewUserHandler(s *service.UserService, logger *slog.Logger) *UserHandler {
	return &UserHandler{users: s, logger: logger.With("component", "user_handler")}
}

func (h *UserHandler) CreateUser(c *gin.Context) {
	var createUserDTO CreateUserDTO
	if !BindAndValidate(c, &createUserDTO) {
		return
	}

	userID, err := h.users.CreateUser(createUserDTO.Username, createUserDTO.Email, createUserDTO.Password)
	if err != nil {
		h.logger.Error("Failed to create user", "error", err)
		c.Error(MapDomainError(err))
		return
	}

	c.Header("Location", "/users/"+strconv.FormatUint(uint64(userID), 10))
	c.JSON(http.StatusCreated, gin.H{"message": "User created!"})
}
