package repository

import (
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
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

func TestCreateBookingTxRejectsAlreadyBookedSeat(t *testing.T) {
	// Arrange
	conn := createPostgres(t)
	eventRepo := NewEventRepository(conn)
	bookingRepo := NewBookingRepository(conn)
	event, err := eventRepo.Create(&domain.Event{Name: "event_double_booking", Seats: []domain.Seat{{SeatCode: "SA0", SeatStatus: domain.StatusAvailable}}})
	if err != nil {
		t.Fatalf("failed to create event: %v", err)
	}

	if len(event.Seats) == 0 {
		t.Fatal("no seats availables to continue the test")
	}

	seatID := event.Seats[0].ID

	// Act & Assert
	err = bookingRepo.CreateBookingTx(&domain.Booking{UserID: 1}, []domain.Ticket{{ExternalID: uuid.NewString(), SeatID: seatID}}, []uint{seatID})
	if err != nil {
		t.Fatalf("got error in first attempt of creating booking %v, want nil", err)
	}

	err = bookingRepo.CreateBookingTx(&domain.Booking{UserID: 2}, []domain.Ticket{{ExternalID: uuid.NewString(), SeatID: seatID}}, []uint{seatID})

	if !errors.Is(err, domain.ErrSeatAlreadyBooked) {
		t.Errorf("got error of type %v, want %v", err, domain.ErrSeatAlreadyBooked)
	}

	var ticketCount int64
	if err := conn.Model(&domain.Ticket{}).Where("seat_id = ?", seatID).Count(&ticketCount).Error; err != nil {
		t.Fatalf("failed to count tickets for seat %d: %v", seatID, err)
	}
	if ticketCount != 1 {
		t.Errorf("got ticket count %d for seat %d, want 1", ticketCount, seatID)
	}

	var bookingCount int64
	if err := conn.Model(&domain.Booking{}).Where("user_id IN ?", []uint{1, 2}).Count(&bookingCount).Error; err != nil {
		t.Fatalf("failed to count bookings: %v", err)
	}
	if bookingCount != 1 {
		t.Errorf("got booking count %d, want 1", bookingCount)
	}

	updatedEvent, err := eventRepo.GetByID(event.ID)
	if err != nil {
		t.Fatalf("failed to reload event %d: %v", event.ID, err)
	}
	var seatStatus domain.SeatStatus
	for _, s := range updatedEvent.Seats {
		if s.ID == seatID {
			seatStatus = s.SeatStatus
			break
		}
	}
	if seatStatus != domain.StatusBooked {
		t.Errorf("got seat status %q, want %q", seatStatus, domain.StatusBooked)
	}
}

func TestCreateBookingTxSimultaneousBookingScenarioConcurrentRequestOnlyOneSucceeds(t *testing.T) {
	var wg sync.WaitGroup
	conn := createPostgres(t)
	seats := []domain.Seat{
		{SeatCode: "SA0", SeatStatus: domain.StatusAvailable},
		{SeatCode: "SA1", SeatStatus: domain.StatusAvailable},
	}

	event := domain.Event{Seats: seats}
	eventRepo := NewEventRepository(conn)
	if _, err := eventRepo.Create(&event); err != nil {
		t.Fatalf("failed to create event: %v", err)
	}
	bookingRepo := NewBookingRepository(conn)
	seatIDs := []uint{event.Seats[0].ID, event.Seats[1].ID}
	start := make(chan struct{})

	checkErrors := make([]error, 3)

	for i := range 3 {
		wg.Add(1)
		go func(index int, wg *sync.WaitGroup, locker <-chan struct{}) {
			defer wg.Done()
			<-locker
			err := bookingRepo.CreateBookingTx(
				&domain.Booking{},
				[]domain.Ticket{
					{ExternalID: uuid.NewString(), SeatID: event.Seats[0].ID},
					{ExternalID: uuid.NewString(), SeatID: event.Seats[1].ID},
				}, seatIDs,
			)

			checkErrors[i] = err
		}(i, &wg, start)
	}
	close(start)
	wg.Wait()

	var successCount int
	var alreadyBookedCount int

	for _, err := range checkErrors {
		switch {
		case err == nil:
			successCount++
		case errors.Is(err, domain.ErrSeatAlreadyBooked):
			alreadyBookedCount++
		default:
			t.Fatalf("erro inesperado na transação concorrente: %v", err)
		}
	}

	// Em um cenário com 3 disputas pelos mesmos assentos, 1 vence e 2 falham por já estarem reservados.
	if successCount != 1 {
		t.Errorf("got %d counts, want 1", successCount)
	}
	if alreadyBookedCount != 2 {
		t.Errorf("got %d errors of ErrSeatAlreadBooked, want 2", alreadyBookedCount)
	}

	// Confere a quantidade de bookings e tickets persistidos após o rollback das transações perdedoras.
	var bookingsCount int64
	if err := conn.Model(&domain.Booking{}).Count(&bookingsCount).Error; err != nil {
		t.Errorf("failed counting bookings: %v", err)
	}
	if bookingsCount != 1 {
		t.Errorf("got %d bookings, want 1", bookingsCount)
	}

	var ticketsCount int64
	if err := conn.Model(&domain.Ticket{}).Count(&ticketsCount).Error; err != nil {
		t.Errorf("failed counting tickets: %v", err)
	}
	if ticketsCount != 2 {
		t.Errorf("got %d tickets, want 2", ticketsCount)
	}

	// Confere que ambos os assentos ficaram marcados como reservados.
	var updatedSeats []domain.Seat
	if err := conn.Where("id IN ?", seatIDs).Find(&updatedSeats).Error; err != nil {
		t.Errorf("failed to check seats: %v", err)
	}
	if len(updatedSeats) != len(seatIDs) {
		t.Errorf("got %d seats, want %d", len(updatedSeats), len(seatIDs))
	}
	for _, seat := range updatedSeats {
		if seat.SeatStatus != domain.StatusBooked {
			t.Errorf("got seat %d with status %v, want %v", seat.ID, seat.SeatStatus, domain.StatusBooked)
		}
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
		&domain.Ticket{},
		&domain.Booking{},
	); err != nil {
		t.Fatalf("failed to run migrations: %v", err)
	}

	return conn
}
