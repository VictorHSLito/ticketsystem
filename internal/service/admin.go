package service

import (
	"fmt"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

type AdminService struct {
	ur repository.UserRepository
	rr repository.RoleRepository
}

func NewAdminService(ur repository.UserRepository, rr repository.RoleRepository) *AdminService {
	return &AdminService{ur: ur, rr: rr}
}

func (s *AdminService) SetupAdminUser(username, password, email string) error {
	users := s.ur.CountUsers()

	if users > 0 {
		return domain.ErrAdminSetupDisabled
	}

	adminRole, err := s.rr.FindByName(domain.RoleAdmin)
	if err != nil {
		return fmt.Errorf("setup admin: %w", err)
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("setup admin: %w", err)
	}

	user := &domain.User{Username: username, Password: string(hashedPassword), Email: email, RoleID: adminRole.ID}

	if _, err := s.ur.Create(user); err != nil {
		return fmt.Errorf("setup admin: %w", err)
	}

	return nil
}
