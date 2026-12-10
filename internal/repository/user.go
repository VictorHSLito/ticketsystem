package repository

import (
	"errors"
	"fmt"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
)

type UserRepository interface {
	GetByID(userID uint) (*domain.User, error)
	GetByEmail(email string) (*domain.User, error)
	CountUsers() int64
	Create(user *domain.User) (*domain.User, error)
	Update(user *domain.User) (*domain.User, error)
	FindByUsername(username string) (*domain.User, error)
}

type userRepo struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepo{db: db}
}

func (r *userRepo) CountUsers() int64 {
	var count int64

	r.db.Model(&domain.User{}).Count(&count)

	return count
}

func (r *userRepo) GetByID(userID uint) (*domain.User, error) {
	var user domain.User

	err := r.db.Where("id = ?", userID).First(&user).Error
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("list user by id: %w", err)
	}

	return &user, nil
}

func (r *userRepo) GetByEmail(email string) (*domain.User, error) {
	var user domain.User

	err := r.db.Where("email = ?", email).First(&user).Error
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("list user by email: %w", err)
	}

	return &user, nil
}

func (r *userRepo) Create(user *domain.User) (*domain.User, error) {
	err := r.db.Create(user).Error
	if err != nil && errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, domain.ErrUserAlreadyExists
	}

	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}

	return user, nil
}

func (r *userRepo) Update(user *domain.User) (*domain.User, error) {
	err := r.db.Save(user).Error
	if err != nil {
		return nil, fmt.Errorf("update user: %w", err)
	}

	return user, nil
}

func (r *userRepo) FindByUsername(username string) (*domain.User, error) {
	var user domain.User

	err := r.db.Preload("Role.Scopes").Where("username = ?", username).First(&user).Error
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("find by username: %w", err)
	}

	return &user, nil
}
