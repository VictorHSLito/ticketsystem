package service

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type userStore interface {
	GetByID(userID uint) (*domain.User, error)
	GetByEmail(email string) (*domain.User, error)
	Create(user *domain.User) (*domain.User, error)
}

type roleReader interface {
	FindByName(name string) (*domain.Role, error)
}

type UserService struct {
	users  userStore
	roles  roleReader
	logger *slog.Logger
}

func NewUserService(users userStore, roles roleReader, logger *slog.Logger) *UserService {
	return &UserService{
		users:  users,
		roles:  roles,
		logger: logger.With("component", "user_service"),
	}
}

func (s *UserService) CreateUser(username, email, password string) (uint, error) {
	exists, err := s.isUserAlreadyExists(email)
	if err != nil {
		return 0, fmt.Errorf("create user: %w", err)
	}

	if exists {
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

func (s *UserService) isUserAlreadyExists(email string) (bool, error) {
	user, err := s.users.GetByEmail(email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return false, nil
		}

		return false, fmt.Errorf("failed to verify user existence: %w", err)
	}

	return user != nil, nil
}
