package repository

import (
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/victorhslito/ticketsystem/internal/domain"
	dialect "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const (
	dbName     = "ticketbooking_test"
	dbUser     = "ticketbooking_test"
	dbPassword = "ticketbooking_test"
	dbImage    = "postgres:18.3"
)

func TestShouldInsertAndReadSeat(t *testing.T) {
	// Arrange
	conn := createPostgres(t)
	seat := domain.Seat{SeatCode: "SA0", SeatStatus: domain.StatusAvailable}
	event := domain.Event{Name: "event_test", Description: "", Seats: []domain.Seat{seat}}
	eventRepo := NewEventRepository(conn)

	// Act & Assert
	_, err := eventRepo.Create(&event)
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if event.ID == 0 {
		t.Fatalf("got event ID 0 after Create, want non-zero")
	}

	createdSeat := event.Seats[0]
	if createdSeat.ID == 0 {
		t.Fatalf("got seat ID 0 after Create, want non-zero")
	}
	if createdSeat.EventID == 0 {
		t.Fatalf("got seat EventID 0 after Create, want non-zero")
	}

	got, err := eventRepo.GetByID(event.ID)
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if got.ID != event.ID {
		t.Errorf("got event ID as %v, want %v", got.ID, event.ID)
	}

	if got.Name != event.Name {
		t.Errorf("got event name as %v, want %v", got.Name, event.Name)
	}

	if len(got.Seats) != 1 {
		t.Fatalf("got %d seats, want 1", len(got.Seats))
	}

	gotSeat := got.Seats[0]

	if gotSeat.ID != createdSeat.ID {
		t.Errorf("got seat ID %v, want %v", gotSeat.ID, createdSeat.ID)
	}
	if gotSeat.EventID != createdSeat.EventID {
		t.Errorf("got seat EventID %v, want %v", gotSeat.EventID, createdSeat.EventID)
	}
	if gotSeat.SeatCode != createdSeat.SeatCode {
		t.Errorf("got seat code %v, want %v", gotSeat.SeatCode, createdSeat.SeatCode)
	}
	if gotSeat.SeatStatus != createdSeat.SeatStatus {
		t.Errorf("got seat status %v, want %v", gotSeat.SeatStatus, createdSeat.SeatStatus)
	}
}

func createPostgres(t *testing.T) *gorm.DB {
	t.Helper()
	ctx := t.Context()

	container, err := postgres.Run(ctx, dbImage,
		postgres.WithDatabase(dbName),
		postgres.WithUsername(dbUser),
		postgres.WithPassword(dbPassword),
		postgres.BasicWaitStrategies())
	if err != nil {
		t.Fatalf("failed to initiate container: %v", err)
		return nil
	}

	t.Cleanup(func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			t.Fatalf("failed to terminate container: %v", err)
		}
	})

	dbURL, err := container.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("failed to generate dbURL: %v", err)
	}

	conn, err := gorm.Open(dialect.Open(dbURL), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to generate connection: %v", err)
	}

	if err = conn.AutoMigrate(
		&domain.Event{},
		&domain.Seat{},
	); err != nil {
		t.Fatalf("failed to run migrations: %v", err)
	}

	return conn
}
