package repository

import (
	"errors"
	"fmt"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
)

type ApplicationRepository interface {
	CreateApplication(application *domain.Application) (*domain.Application, error)
	FindByID(clientID string) (*domain.Application, error)
}

type applicationRepositoryImpl struct {
	db *gorm.DB
}

func NewApplicationRepository(db *gorm.DB) ApplicationRepository {
	return &applicationRepositoryImpl{db: db}
}

func (r *applicationRepositoryImpl) CreateApplication(application *domain.Application) (*domain.Application, error) {
	err := r.db.Create(application).Error
	if err != nil && errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, domain.ErrApplicationAlreadyExists
	}

	if err != nil {
		return nil, fmt.Errorf("create application: %w", err)
	}

	return application, nil
}

func (r *applicationRepositoryImpl) FindByID(clientID string) (*domain.Application, error) {
	var application domain.Application

	err := r.db.Preload("Scopes").Where("client_id = ?", clientID).First(&application).Error
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrApplicationNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("find by id: %w", err)
	}

	return &application, nil
}
