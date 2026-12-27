//go:build integration

package repository

import (
	"testing"

	"github.com/google/uuid"
	"github.com/victorhslito/ticketsystem/internal/domain"
)

func TestTicketRepoFindTicketsByBookingID(t *testing.T) {
	conn := newTestDB(t)
	user := mustCreateBookingUser(t, conn, "ticket_owner")
	event := mustCreateEvent(t, conn, "ticket_event", availableSeats("SA0", "SA1", "SA2")...)
	bookingRepo := NewBookingRepository(conn)

	mine := &domain.Booking{UserID: user.ID, BookingStatus: domain.Pending}
	if err := bookingRepo.CreateBookingTx(mine, []domain.Ticket{
		{ExternalID: uuid.NewString(), SeatID: event.Seats[0].ID},
		{ExternalID: uuid.NewString(), SeatID: event.Seats[1].ID},
	}, []uint{event.Seats[0].ID, event.Seats[1].ID}); err != nil {
		t.Fatalf("failed to create my booking: %v", err)
	}

	other := &domain.Booking{UserID: user.ID, BookingStatus: domain.Pending}
	if err := bookingRepo.CreateBookingTx(other, []domain.Ticket{
		{ExternalID: uuid.NewString(), SeatID: event.Seats[2].ID},
	}, []uint{event.Seats[2].ID}); err != nil {
		t.Fatalf("failed to create other booking: %v", err)
	}

	repo := NewTicketRepository(conn)

	t.Run("returns only the tickets of the booking", func(t *testing.T) {
		tickets, err := repo.FindTicketsByBookingID(mine.ID)
		if err != nil {
			t.Fatalf("got error %v, want nil", err)
		}
		if len(tickets) != 2 {
			t.Fatalf("got %d tickets, want 2", len(tickets))
		}
		for _, tk := range tickets {
			if tk.BookingID != mine.ID {
				t.Errorf("got ticket of booking %d, want %d", tk.BookingID, mine.ID)
			}
		}
	})

	// Find (unlike First) never returns ErrRecordNotFound, so a booking with
	// no tickets gives an empty slice and no error. This documents that.
	t.Run("booking without tickets returns empty and no error", func(t *testing.T) {
		tickets, err := repo.FindTicketsByBookingID(other.ID + 100)
		if err != nil {
			t.Fatalf("got error %v, want nil", err)
		}
		if len(tickets) != 0 {
			t.Errorf("got %d tickets, want 0", len(tickets))
		}
	})
}
