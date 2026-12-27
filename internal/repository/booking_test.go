//go:build integration

package repository

import (
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
)

func TestShouldInsertAndReadSeat(t *testing.T) {
	// Arrange
	conn := newTestDB(t)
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
	conn := newTestDB(t)
	eventRepo := NewEventRepository(conn)
	bookingRepo := NewBookingRepository(conn)
	firstUser := mustCreateBookingUser(t, conn, "first")
	secondUser := mustCreateBookingUser(t, conn, "second")
	event, err := eventRepo.Create(&domain.Event{Name: "event_double_booking", Seats: []domain.Seat{{SeatCode: "SA0", SeatStatus: domain.StatusAvailable}}})
	if err != nil {
		t.Fatalf("failed to create event: %v", err)
	}

	if len(event.Seats) == 0 {
		t.Fatal("no seats availables to continue the test")
	}

	seatID := event.Seats[0].ID

	// Act & Assert
	err = bookingRepo.CreateBookingTx(&domain.Booking{UserID: firstUser.ID}, []domain.Ticket{{ExternalID: uuid.NewString(), SeatID: seatID}}, []uint{seatID})
	if err != nil {
		t.Fatalf("got error in first attempt of creating booking %v, want nil", err)
	}

	err = bookingRepo.CreateBookingTx(&domain.Booking{UserID: secondUser.ID}, []domain.Ticket{{ExternalID: uuid.NewString(), SeatID: seatID}}, []uint{seatID})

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
	if err := conn.Model(&domain.Booking{}).Where("user_id IN ?", []uint{firstUser.ID, secondUser.ID}).Count(&bookingCount).Error; err != nil {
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
	conn := newTestDB(t)
	user := mustCreateBookingUser(t, conn, "concurrent")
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
				&domain.Booking{UserID: user.ID},
				[]domain.Ticket{
					{ExternalID: uuid.NewString(), SeatID: event.Seats[0].ID},
					{ExternalID: uuid.NewString(), SeatID: event.Seats[1].ID},
				}, seatIDs,
			)

			checkErrors[index] = err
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

func TestCreateBookingTxUnknownSeatRollsBack(t *testing.T) {
	// Arrange
	conn := newTestDB(t)
	user := mustCreateBookingUser(t, conn, "rollback")
	event := mustCreateEvent(t, conn, "rollback_event", availableSeats("SA0")...)
	existingSeatID := event.Seats[0].ID
	unknownSeatID := existingSeatID + 999
	repo := NewBookingRepository(conn)

	// Act
	err := repo.CreateBookingTx(
		&domain.Booking{UserID: user.ID, BookingStatus: domain.Pending},
		[]domain.Ticket{
			{ExternalID: uuid.NewString(), SeatID: existingSeatID},
			{ExternalID: uuid.NewString(), SeatID: unknownSeatID},
		},
		[]uint{existingSeatID, unknownSeatID},
	)

	// Assert
	if !errors.Is(err, domain.ErrSeatNotFound) {
		t.Fatalf("got error %v, want %v", err, domain.ErrSeatNotFound)
	}

	assertTableCount(t, conn, &domain.Booking{}, 0)
	assertTableCount(t, conn, &domain.Ticket{}, 0)

	var seat domain.Seat
	if err := conn.First(&seat, existingSeatID).Error; err != nil {
		t.Fatalf("failed to reload seat: %v", err)
	}
	if seat.SeatStatus != domain.StatusAvailable {
		t.Errorf("got seat status %q, want %q", seat.SeatStatus, domain.StatusAvailable)
	}
}

func TestCreateBookingTxLinksTicketsToBooking(t *testing.T) {
	// Arrange
	conn := newTestDB(t)
	user := mustCreateBookingUser(t, conn, "linker")
	event := mustCreateEvent(t, conn, "link_event", availableSeats("SA0", "SA1")...)
	repo := NewBookingRepository(conn)
	booking := &domain.Booking{UserID: user.ID, BookingStatus: domain.Pending}
	seatIDs := []uint{event.Seats[0].ID, event.Seats[1].ID}

	// Act
	err := repo.CreateBookingTx(booking, []domain.Ticket{
		{ExternalID: uuid.NewString(), SeatID: seatIDs[0]},
		{ExternalID: uuid.NewString(), SeatID: seatIDs[1]},
	}, seatIDs)
	// Assert
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if booking.ID == 0 {
		t.Fatal("got booking ID 0, want the id generated by the database")
	}

	var linked int64
	if err := conn.Model(&domain.Ticket{}).Where("booking_id = ?", booking.ID).Count(&linked).Error; err != nil {
		t.Fatalf("failed to count tickets: %v", err)
	}
	if linked != 2 {
		t.Errorf("got %d tickets linked to booking %d, want 2", linked, booking.ID)
	}
}

func TestBookingRepoFindByID(t *testing.T) {
	conn := newTestDB(t)
	user := mustCreateBookingUser(t, conn, "finder")
	existing := domain.Booking{UserID: user.ID, BookingStatus: domain.Pending}
	if err := conn.Create(&existing).Error; err != nil {
		t.Fatalf("failed to create booking: %v", err)
	}
	repo := NewBookingRepository(conn)

	t.Run("existing booking", func(t *testing.T) {
		got, err := repo.FindByID(existing.ID)
		if err != nil {
			t.Fatalf("got error %v, want nil", err)
		}
		if got.UserID != user.ID || got.BookingStatus != domain.Pending {
			t.Errorf("got booking %+v, want user %d with status %q", got, user.ID, domain.Pending)
		}
	})

	t.Run("unknown booking returns ErrBookingNotFound", func(t *testing.T) {
		got, err := repo.FindByID(existing.ID + 100)
		if !errors.Is(err, domain.ErrBookingNotFound) {
			t.Errorf("got error %v, want %v", err, domain.ErrBookingNotFound)
		}
		if got != nil {
			t.Errorf("got booking %+v, want nil", got)
		}
	})
}

func TestBookingRepoUpdatePersistsStatus(t *testing.T) {
	// Arrange
	conn := newTestDB(t)
	user := mustCreateBookingUser(t, conn, "updater")
	booking := domain.Booking{UserID: user.ID, BookingStatus: domain.Pending}
	if err := conn.Create(&booking).Error; err != nil {
		t.Fatalf("failed to create booking: %v", err)
	}
	repo := NewBookingRepository(conn)

	// Act
	booking.BookingStatus = domain.Confirmed
	if err := repo.Update(&booking); err != nil {
		t.Fatalf("got error %v, want nil", err)
	}

	// Assert: read it back with a fresh query, not the in-memory struct.
	var reloaded domain.Booking
	if err := conn.First(&reloaded, booking.ID).Error; err != nil {
		t.Fatalf("failed to reload booking: %v", err)
	}
	if reloaded.BookingStatus != domain.Confirmed {
		t.Errorf("got status %q, want %q", reloaded.BookingStatus, domain.Confirmed)
	}
}

func pendingBookingWithSeats(t *testing.T, conn *gorm.DB, username string, event domain.Event, seatIdx ...int) *domain.Booking {
	t.Helper()

	user := mustCreateBookingUser(t, conn, username)
	booking := &domain.Booking{UserID: user.ID, BookingStatus: domain.Pending}
	tickets := make([]domain.Ticket, 0, len(seatIdx))
	seatIDs := make([]uint, 0, len(seatIdx))
	for _, i := range seatIdx {
		tickets = append(tickets, domain.Ticket{ExternalID: uuid.NewString(), SeatID: event.Seats[i].ID})
		seatIDs = append(seatIDs, event.Seats[i].ID)
	}
	if err := NewBookingRepository(conn).CreateBookingTx(booking, tickets, seatIDs); err != nil {
		t.Fatalf("failed to create pending booking: %v", err)
	}
	return booking
}

func seatStatuses(t *testing.T, conn *gorm.DB, eventID uint) map[string]domain.SeatStatus {
	t.Helper()

	var seats []domain.Seat
	if err := conn.Where("event_id = ?", eventID).Find(&seats).Error; err != nil {
		t.Fatalf("failed to load seats: %v", err)
	}
	statuses := make(map[string]domain.SeatStatus, len(seats))
	for _, s := range seats {
		statuses[s.SeatCode] = s.SeatStatus
	}
	return statuses
}

func bookingStatus(t *testing.T, conn *gorm.DB, id uint) domain.BookingStatus {
	t.Helper()

	var b domain.Booking
	if err := conn.First(&b, id).Error; err != nil {
		t.Fatalf("failed to reload booking: %v", err)
	}
	return b.BookingStatus
}

func TestUpdatePendingStatusTxExpiresAndReleasesOnlyItsSeats(t *testing.T) {
	conn := newTestDB(t)
	event := mustCreateEvent(t, conn, "expire_event", availableSeats("SA0", "SA1", "SA2")...)
	mine := pendingBookingWithSeats(t, conn, "mine", event, 0, 1)
	pendingBookingWithSeats(t, conn, "other", event, 2)

	err := NewBookingRepository(conn).UpdatePendingStatusTx(mine.ID, domain.Expired, true)
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if got := bookingStatus(t, conn, mine.ID); got != domain.Expired {
		t.Errorf("got booking status %q, want %q", got, domain.Expired)
	}
	want := map[string]domain.SeatStatus{"SA0": domain.StatusAvailable, "SA1": domain.StatusAvailable, "SA2": domain.StatusBooked}
	got := seatStatuses(t, conn, event.ID)
	for code, status := range want {
		if got[code] != status {
			t.Errorf("got seat %s %q, want %q", code, got[code], status)
		}
	}
}

func TestUpdatePendingStatusTxConfirmKeepsSeatsBooked(t *testing.T) {
	conn := newTestDB(t)
	event := mustCreateEvent(t, conn, "confirm_event", availableSeats("SA0")...)
	booking := pendingBookingWithSeats(t, conn, "payer", event, 0)

	if err := NewBookingRepository(conn).UpdatePendingStatusTx(booking.ID, domain.Confirmed, false); err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if got := bookingStatus(t, conn, booking.ID); got != domain.Confirmed {
		t.Errorf("got booking status %q, want %q", got, domain.Confirmed)
	}
	if got := seatStatuses(t, conn, event.ID)["SA0"]; got != domain.StatusBooked {
		t.Errorf("got seat %q, want %q", got, domain.StatusBooked)
	}
}

// Regression test for the double-booking bug. Timeline:
//  1. A's booking expires and its seat goes back to AVAILABLE
//  2. B books that same seat (BOOKED again, now B's)
//  3. A's expiry message is delivered AGAIN (SQS is at-least-once)
//
// Step 3 must be a no-op that leaves B's seat BOOKED. The same holds for
// every non-PENDING status, so the test runs from each one.
func TestUpdatePendingStatusTxOnNonPendingBookingChangesNothing(t *testing.T) {
	for _, from := range []domain.BookingStatus{domain.Expired, domain.Confirmed, domain.Rejected} {
		t.Run(string(from), func(t *testing.T) {
			conn := newTestDB(t)
			event := mustCreateEvent(t, conn, "replay_event", availableSeats("SA0")...)
			repo := NewBookingRepository(conn)

			a := pendingBookingWithSeats(t, conn, "a", event, 0)
			if err := repo.UpdatePendingStatusTx(a.ID, from, true); err != nil {
				t.Fatalf("failed to move A to %q: %v", from, err)
			}
			pendingBookingWithSeats(t, conn, "b", event, 0)

			err := repo.UpdatePendingStatusTx(a.ID, domain.Expired, true)

			if !errors.Is(err, domain.ErrBookingInvalidState) {
				t.Errorf("got error %v, want %v", err, domain.ErrBookingInvalidState)
			}
			if got := bookingStatus(t, conn, a.ID); got != from {
				t.Errorf("got A status %q, want it unchanged (%q)", got, from)
			}
			if got := seatStatuses(t, conn, event.ID)["SA0"]; got != domain.StatusBooked {
				t.Errorf("got seat %q, want %q: the replay took B's seat", got, domain.StatusBooked)
			}
		})
	}
}

func TestUpdatePendingStatusTxUnknownBooking(t *testing.T) {
	conn := newTestDB(t)

	err := NewBookingRepository(conn).UpdatePendingStatusTx(999, domain.Expired, true)

	if !errors.Is(err, domain.ErrBookingNotFound) {
		t.Errorf("got error %v, want %v", err, domain.ErrBookingNotFound)
	}
}

// The row lock is what makes "check PENDING, then update" safe. Without it,
// a payment confirmation and an expiry running at the same moment could both
// read PENDING, leaving a CONFIRMED booking whose seats were released, ready
// to be sold again. With the lock, exactly one wins and the other gets
// ErrBookingInvalidState. The test runs many rounds, because a race only
// shows up some of the time.
func TestUpdatePendingStatusTxConcurrentConfirmAndExpireOnlyOneWins(t *testing.T) {
	conn := newTestDB(t)
	repo := NewBookingRepository(conn)

	for round := range 20 {
		event := mustCreateEvent(t, conn, "race_event", availableSeats("SA0")...)
		booking := pendingBookingWithSeats(t, conn, "racer"+uuid.NewString()[:6], event, 0)

		start := make(chan struct{})
		var wg sync.WaitGroup
		var confirmErr, expireErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			confirmErr = repo.UpdatePendingStatusTx(booking.ID, domain.Confirmed, false)
		}()
		go func() {
			defer wg.Done()
			<-start
			expireErr = repo.UpdatePendingStatusTx(booking.ID, domain.Expired, true)
		}()
		close(start)
		wg.Wait()

		if (confirmErr == nil) == (expireErr == nil) {
			t.Fatalf("round %d: got confirm=%v expire=%v, want exactly one to succeed", round, confirmErr, expireErr)
		}

		// Status and seat must agree with whichever transition won.
		status := bookingStatus(t, conn, booking.ID)
		seat := seatStatuses(t, conn, event.ID)["SA0"]
		switch status {
		case domain.Confirmed:
			if seat != domain.StatusBooked {
				t.Fatalf("round %d: CONFIRMED booking with seat %q, want BOOKED", round, seat)
			}
		case domain.Expired:
			if seat != domain.StatusAvailable {
				t.Fatalf("round %d: EXPIRED booking with seat %q, want AVAILABLE", round, seat)
			}
		default:
			t.Fatalf("round %d: got status %q, want CONFIRMED or EXPIRED", round, status)
		}
	}
}
