//go:build integration

// Package testutil holds helpers shared by the integration tests.
// It is only compiled with the "integration" build tag, so it never ends up
// in the production binary nor slows down the unit test run.
package testutil

import (
	"context"
	"fmt"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/victorhslito/ticketsystem/internal/database"
	dialect "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const (
	pgImage    = "postgres:18.3"
	pgDatabase = "ticketsystem_test"
	pgUser     = "ticketsystem_test"
	pgPassword = "ticketsystem_test"
)

func StartPostgres(ctx context.Context) (*gorm.DB, func(), error) {
	container, err := postgres.Run(
		ctx, pgImage,
		postgres.WithDatabase(pgDatabase),
		postgres.WithUsername(pgUser),
		postgres.WithPassword(pgPassword),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("start postgres container: %w", err)
	}

	terminate := func() { _ = testcontainers.TerminateContainer(container) }

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		terminate()
		return nil, nil, fmt.Errorf("postgres connection string: %w", err)
	}

	db, err := gorm.Open(dialect.Open(dsn), database.GormConfig())
	if err != nil {
		terminate()
		return nil, nil, fmt.Errorf("open gorm connection: %w", err)
	}

	if err := database.Migrate(db); err != nil {
		terminate()
		return nil, nil, fmt.Errorf("run migrations: %w", err)
	}

	return db, terminate, nil
}

func ResetDB(t *testing.T, db *gorm.DB) {
	t.Helper()

	err := db.Exec(`TRUNCATE TABLE
		apps_scopes, roles_scopes, tickets, bookings, seats, events,
		applications, users, roles, scopes
		RESTART IDENTITY CASCADE`).Error
	if err != nil {
		t.Fatalf("failed to reset database: %v", err)
	}
}
