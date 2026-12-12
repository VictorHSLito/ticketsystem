package service

import (
	"errors"
	"slices"
	"testing"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

type userCheckStub struct{}

type eventReaderStub struct{}

type bookingCreatorStub struct {
	tickets  []domain.Ticket
	seatsIDs []uint
	calls    int
}

func (users *userCheckStub) GetByID(userID uint) (*domain.User, error) {
	return &domain.User{}, nil
}

func (events *eventReaderStub) GetByID(eventID uint) (*domain.Event, error) {
	if eventID == 1 {
		return &domain.Event{
			Seats: []domain.Seat{
				{ID: 1, EventID: 1, SeatCode: "SA0", SeatStatus: domain.StatusAvailable},
				{ID: 2, EventID: 1, SeatCode: "SA1", SeatStatus: domain.StatusAvailable},
				{ID: 3, EventID: 1, SeatCode: "SA2", SeatStatus: domain.StatusAvailable},
			},
		}, nil
	}

	return &domain.Event{}, errors.New("event not found")
}

func (bookings *bookingCreatorStub) FindByID(bookingID uint) (*domain.Booking, error) {
	return &domain.Booking{UserID: 1, BookingStatus: domain.Pending}, nil
}

func (bookings *bookingCreatorStub) CreateBookingTx(booking *domain.Booking, tickets []domain.Ticket, seatIDs []uint) error {
	bookings.calls++
	bookings.tickets = tickets
	bookings.seatsIDs = seatIDs
	return nil
}

func TestCreateBookingHappyPath(t *testing.T) {
	// Arrange
	eventID := uint(1)
	userID := uint(1)
	seatCodes := []string{"SA0", "SA1", "SA2"}
	bookingStub := &bookingCreatorStub{calls: 0}
	userStub := &userCheckStub{}
	eventStub := &eventReaderStub{}
	wantedCalls := 1
	bookingService := NewBookingService(bookingStub, userStub, eventStub)
	want := &domain.Booking{UserID: userID, BookingStatus: domain.Pending}

	// Act
	got, err := bookingService.CreateBooking(userID, eventID, seatCodes)
	// Assert - Verify if Error occurred
	if err != nil {
		t.Fatalf("an error occurred during the test: %q", err)
	}

	// Assert - Verify if booking was created correctly
	if got == nil {
		t.Fatal("got booking as nil")
	}
	if got.BookingStatus != want.BookingStatus {
		t.Errorf("got booking status %v, want booking status %v", got.BookingStatus, want.BookingStatus)
	}
	if got.UserID != want.UserID {
		t.Errorf("got user id %v, want user id %v", got.UserID, want.UserID)
	}

	// Assert - Verify if stubs was called correctly
	if bookingStub.calls != wantedCalls {
		t.Errorf("got booking creator calls %v, want booking creator calls %v", bookingStub.calls, wantedCalls)
	}

	// Assert - Verify if the seats booked were the corrects ones
	wantedSeatsIDs := []uint{1, 2, 3}
	assertSameIDs(t, bookingStub.seatsIDs, wantedSeatsIDs)
	ticketsSeatsIDs := make([]uint, 0, len(bookingStub.tickets))
	for _, ticket := range bookingStub.tickets {
		ticketsSeatsIDs = append(ticketsSeatsIDs, ticket.SeatID)
		if ticket.ExternalID == "" {
			t.Error("got empty ticket id, want not empty")
		}
	}
	assertSameIDs(t, ticketsSeatsIDs, wantedSeatsIDs)
}

func assertSameIDs(t *testing.T, verifyIDs, wantedIDs []uint) {
	t.Helper()
	got := slices.Clone(verifyIDs)
	slices.Sort(got)

	if !slices.Equal(got, wantedIDs) {
		t.Errorf("got wrong seatsIDs %v, want %v", verifyIDs, wantedIDs)
	}
}
