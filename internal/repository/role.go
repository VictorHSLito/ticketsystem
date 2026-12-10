package repository

import (
	"errors"
	"fmt"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
)

type RoleRepo struct {
	db *gorm.DB
}

func NewRoleRepository(db *gorm.DB) *RoleRepo {
	return &RoleRepo{db: db}
}

func (r *RoleRepo) FindByName(name string) (*domain.Role, error) {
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
