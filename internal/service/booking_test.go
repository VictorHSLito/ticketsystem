package service

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

type userCheckStub struct{}

type eventReaderStub struct {
	getByIDfn func(eventID uint) (*domain.Event, error)
}

type bookingCreatorStub struct {
	mu       sync.Mutex
	tickets  []domain.Ticket
	seatsIDs []uint
	calls    int
}

func (users *userCheckStub) GetByID(userID uint) (*domain.User, error) {
	return &domain.User{}, nil
}

func (events *eventReaderStub) GetByID(eventID uint) (*domain.Event, error) {
	if events.getByIDfn == nil {
		return nil, errors.New("getByIDfn not configured in test")
	}
	return events.getByIDfn(eventID)
}

func (bookings *bookingCreatorStub) FindByID(bookingID uint) (*domain.Booking, error) {
	return &domain.Booking{UserID: 1, BookingStatus: domain.Pending}, nil
}

func (bookings *bookingCreatorStub) CreateBookingTx(booking *domain.Booking, tickets []domain.Ticket, seatIDs []uint) error {
	bookings.mu.Lock()
	defer bookings.mu.Unlock()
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
	bookingStub := &bookingCreatorStub{}
	userStub := &userCheckStub{}
	eventStub := &eventReaderStub{getByIDfn: func(eventID uint) (*domain.Event, error) {
		return &domain.Event{
			Seats: []domain.Seat{
				{ID: 1, EventID: 1, SeatCode: "SA0", SeatStatus: domain.StatusAvailable},
				{ID: 2, EventID: 1, SeatCode: "SA1", SeatStatus: domain.StatusAvailable},
				{ID: 3, EventID: 1, SeatCode: "SA2", SeatStatus: domain.StatusAvailable},
			},
		}, nil
	}}

	wantedCalls := 1
	wantedSeatsIDs := []uint{1, 2, 3}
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

func TestCreateBookingSeatAlreadyBooked(t *testing.T) {
	// Arrange
	eventID := uint(1)
	userID := uint(1)
	bookingStub := &bookingCreatorStub{}
	seats := []domain.Seat{
		{ID: 1, EventID: 1, SeatCode: "SA0", SeatStatus: domain.StatusAvailable},
		{ID: 2, EventID: 1, SeatCode: "SA1", SeatStatus: domain.StatusBooked},
	}
	userStub := &userCheckStub{}
	eventStub := &eventReaderStub{getByIDfn: func(eventID uint) (*domain.Event, error) {
		return &domain.Event{
			Seats: seats,
		}, nil
	}}
	bookingService := NewBookingService(bookingStub, userStub, eventStub)

	// Act
	got, err := bookingService.CreateBooking(userID, eventID, []string{seats[0].SeatCode, seats[1].SeatCode})

	// Asserts
	if got != nil {
		t.Fatalf("got booking %v, want nil", got)
	}

	if !errors.Is(err, domain.ErrSeatAlreadyBooked) {
		t.Errorf("got error from type %v, want error from type %v", err, domain.ErrSeatAlreadyBooked)
	}

	if bookingStub.calls != 0 {
		t.Errorf("got booking creator calls %v, want %v", bookingStub.calls, 0)
	}
}

func assertSameIDs(t *testing.T, verifyIDs, wantedIDs []uint) {
	t.Helper()
	got := slices.Clone(verifyIDs)
	slices.Sort(got)

	if !slices.Equal(got, wantedIDs) {
		t.Errorf("got wrong seatsIDs %v, want %v", verifyIDs, wantedIDs)
	}
}

func TestCreateBookingConcurrentRequestsBothReachRepository(t *testing.T) {
	// Arrange
	var wg sync.WaitGroup
	var readWg sync.WaitGroup
	readWg.Add(2)

	eventID := uint(1)
	seat := []domain.Seat{{ID: 1, SeatCode: "SA0", SeatStatus: domain.StatusAvailable}}
	eventStub := &eventReaderStub{getByIDfn: func(eventID uint) (*domain.Event, error) {
		defer readWg.Wait()
		readWg.Done()
		return &domain.Event{
			Seats: seat,
		}, nil
	}}
	userStub := &userCheckStub{}
	bookingStub := &bookingCreatorStub{}

	bookingService := NewBookingService(bookingStub, userStub, eventStub)

	checkErrors := make([]error, 2)
	// Act
	for i := range 2 {
		wg.Add(1)
		go func(index int, wg *sync.WaitGroup) {
			defer wg.Done()
			_, err := bookingService.CreateBooking(uint(i+1), eventID, []string{seat[0].SeatCode})
			checkErrors[index] = err
		}(i, &wg)
	}

	wg.Wait()

	// Assert
	if bookingStub.calls != 2 {
		t.Errorf("got booking creator calls %v, want %v", bookingStub.calls, 2)
	}

	for _, err := range checkErrors {
		if err != nil {
			t.Errorf("got error from type of %q, want nil", err)
		}
	}
}
