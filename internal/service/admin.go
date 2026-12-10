package service

import (
	"fmt"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type adminUserStore interface {
	CountUsers() (int64, error)
	Create(user *domain.User) (*domain.User, error)
}

type AdminService struct {
	users adminUserStore
	roles roleReader
}

func NewAdminService(users adminUserStore, roles roleReader) *AdminService {
	return &AdminService{users: users, roles: roles}
}

func (s *AdminService) SetupAdminUser(username, password, email string) error {
	userCount, err := s.users.CountUsers()
	if err != nil {
		return fmt.Errorf("setup admin: %w", err)
	}

	if userCount > 0 {
		return domain.ErrAdminSetupDisabled
	}

	adminRole, err := s.roles.FindByName(domain.RoleAdmin)
	if err != nil {
		return fmt.Errorf("setup admin: %w", err)
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("setup admin: %w", err)
	}

	user := &domain.User{Username: username, Password: string(hashedPassword), Email: email, RoleID: adminRole.ID}

	if _, err := s.users.Create(user); err != nil {
		return fmt.Errorf("setup admin: %w", err)
	}

	return nil
}
