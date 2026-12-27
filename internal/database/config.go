package database

import (
	"fmt"
	"os"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func GormConfig() *gorm.Config {
	return &gorm.Config{
		TranslateError: true,
	}
}

func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&domain.Event{},
		&domain.Seat{},
		&domain.Role{},
		&domain.Scope{},
		&domain.User{},
		&domain.Booking{},
		&domain.Ticket{},
		&domain.Application{},
	)
}

func CreateDatabaseConnection() (*gorm.DB, error) {
	user := os.Getenv("POSTGRES_USER")
	password := os.Getenv("POSTGRES_PASSWORD")
	dbName := os.Getenv("POSTGRES_DB")

	dsn := fmt.Sprintf("host=localhost user=%s password=%s dbname=%s port=5432 sslmode=disable",
		user, password, dbName)
	db, err := gorm.Open(postgres.Open(dsn), GormConfig())
	if err != nil {
		return nil, fmt.Errorf("open postgres connection: %w", err)
	}

	return db, nil
}

func Paginate(page, pageSize int) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if page < 0 {
			page = 1
		}

		switch {
		case pageSize > 100:
			pageSize = 100
		case pageSize <= 0:
			pageSize = 10
		}

		offset := (page - 1) * pageSize
		return db.Offset(offset).Limit(pageSize)
	}
}
