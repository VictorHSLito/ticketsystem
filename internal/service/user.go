package service

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

type UserService struct {
	users  repository.UserRepository
	roles  repository.RoleRepository
	logger *slog.Logger
}

func NewUserService(users repository.UserRepository, roles repository.RoleRepository, logger *slog.Logger) *UserService {
	return &UserService{
		users:  users,
		roles:  roles,
		logger: logger.With("component", "user_service"),
	}
}

func (s *UserService) CreateUser(username, email, password string) (uint, error) {
	if s.isUserAlreadyExists(email) {
		return 0, domain.ErrUserAlreadyExists
	}

	userRole, err := s.roles.FindByName(domain.RoleUser)
	if err != nil {
		return 0, fmt.Errorf("create user: %w", err)
	}

	user := &domain.User{
		Username: username,
		Email:    email,
		RoleID:   userRole.ID,
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Error("Error trying to encrypt password", "error", err)
		return 0, fmt.Errorf("create user: %w", err)
	}

	user.Password = string(hashedPassword)

	userCreated, err := s.users.Create(user)
	if err != nil {
		return 0, fmt.Errorf("create user: %w", err)
	}

	return userCreated.ID, nil
}

func (s *UserService) FindByID(userID uint) *domain.User {
	user, err := s.users.GetByID(userID)
	if err != nil {
		return nil
	}

	return user
}

func (s *UserService) isUserAlreadyExists(email string) bool {
	user, err := s.users.GetByEmail(email)

	if user != nil {
		return true
	}

	if err != nil && errors.Is(err, domain.ErrUserNotFound) {
		return false
	}

	return false
}
