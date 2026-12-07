package repository

import (
	"fmt"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
)

type ScopeRepository interface {
	FindScopes() ([]*domain.Scope, error)
	FindByNames(names []string) ([]domain.Scope, error)
}

type scopeRepositoryImpl struct {
	db *gorm.DB
}

func NewScopeRepository(db *gorm.DB) ScopeRepository {
	return &scopeRepositoryImpl{db: db}
}

func (r *scopeRepositoryImpl) FindScopes() ([]*domain.Scope, error) {
	var scopes []*domain.Scope
	err := r.db.Model(&domain.Scope{}).Find(&scopes).Error
	if err != nil {
		return nil, err
	}

	return scopes, nil
}

func (r *scopeRepositoryImpl) FindByNames(names []string) ([]domain.Scope, error) {
	var scopes []domain.Scope

	err := r.db.Where("name IN ?", names).Find(&scopes).Error
	if err != nil {
		return nil, fmt.Errorf("find scopes by names: %w", err)
	}

	return scopes, nil
}
