package repository

import (
	"errors"
	"fmt"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
)

type RoleRepository interface {
	FindByName(name string) (*domain.Role, error)
}

type roleRepositoryImpl struct {
	db *gorm.DB
}

func NewRoleRepository(db *gorm.DB) RoleRepository {
	return &roleRepositoryImpl{db: db}
}

func (r *roleRepositoryImpl) FindByName(name string) (*domain.Role, error) {
	var role domain.Role

	err := r.db.Where("name = ?", name).First(&role).Error
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrRoleNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("find role by name: %w", err)
	}

	return &role, nil
}
