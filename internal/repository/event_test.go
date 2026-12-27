//go:build integration

package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

func TestEventRepoGetByIDUnknownReturnsErrEventNotFound(t *testing.T) {
	conn := newTestDB(t)
	repo := NewEventRepository(conn)

	got, err := repo.GetByID(999)

	if !errors.Is(err, domain.ErrEventNotFound) {
		t.Errorf("got error %v, want %v", err, domain.ErrEventNotFound)
	}
	if got != nil {
		t.Errorf("got event %+v, want nil", got)
	}
}

// ListAll returns one page of events and the TOTAL count (not the page
// size); the handler uses that total to work out totalPages.
func TestEventRepoListAllPaginates(t *testing.T) {
	conn := newTestDB(t)
	for _, name := range []string{"e1", "e2", "e3", "e4", "e5"} {
		mustCreateEvent(t, conn, name)
	}
	repo := NewEventRepository(conn)

	tests := []struct {
		name      string
		page      int
		pageSize  int
		wantNames []string
	}{
		{"first page", 1, 2, []string{"e1", "e2"}},
		{"middle page", 2, 2, []string{"e3", "e4"}},
		{"last partial page", 3, 2, []string{"e5"}},
		{"page past the end", 4, 2, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events, total := repo.ListAll(tt.page, tt.pageSize)

			if total != 5 {
				t.Errorf("got total %d, want 5", total)
			}
			if len(events) != len(tt.wantNames) {
				t.Fatalf("got %d events, want %d", len(events), len(tt.wantNames))
			}
			for i, e := range events {
				if e.Name != tt.wantNames[i] {
					t.Errorf("got event[%d] %q, want %q", i, e.Name, tt.wantNames[i])
				}
			}
		})
	}
}

// Seats from other events must never leak into the result, so the test
// creates two events on purpose.
func TestEventRepoListAllSeatsOnlyReturnsSeatsOfTheEvent(t *testing.T) {
	conn := newTestDB(t)
	target := mustCreateEvent(t, conn, "target", availableSeats("SA0", "SA1", "SA2")...)
	mustCreateEvent(t, conn, "other", availableSeats("SA0", "SA1")...)
	repo := NewEventRepository(conn)

	seats, total := repo.ListAllSeats(target.ID, 1, 2)

	if total != 3 {
		t.Errorf("got total %d, want 3", total)
	}
	if len(seats) != 2 {
		t.Fatalf("got %d seats on the page, want 2", len(seats))
	}
	for _, s := range seats {
		if s.EventID != target.ID {
			t.Errorf("got seat from event %d, want only event %d", s.EventID, target.ID)
		}
	}
}

func TestEventRepoListSeatsByStatus(t *testing.T) {
	conn := newTestDB(t)
	event := mustCreateEvent(t, conn, "status_event",
		domain.Seat{SeatCode: "SA0", SeatStatus: domain.StatusAvailable},
		domain.Seat{SeatCode: "SA1", SeatStatus: domain.StatusBooked},
		domain.Seat{SeatCode: "SA2", SeatStatus: domain.StatusBooked},
	)
	mustCreateEvent(t, conn, "other_event", domain.Seat{SeatCode: "SA0", SeatStatus: domain.StatusBooked})
	repo := NewEventRepository(conn)

	tests := []struct {
		status    domain.SeatStatus
		wantCodes []string
	}{
		{domain.StatusAvailable, []string{"SA0"}},
		{domain.StatusBooked, []string{"SA1", "SA2"}},
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			seats := repo.ListSeatsByStatus(event.ID, tt.status)

			if len(seats) != len(tt.wantCodes) {
				t.Fatalf("got %d seats, want %d", len(seats), len(tt.wantCodes))
			}
			for i, s := range seats {
				if s.SeatCode != tt.wantCodes[i] || s.EventID != event.ID {
					t.Errorf("got seat %+v, want code %q of event %d", s, tt.wantCodes[i], event.ID)
				}
			}
		})
	}
}

// Regression test: Create used to check only for ErrDuplicatedKey and return
// (event, nil) for every other error, so the API answered "Event created!"
// for an event that was never saved. To force a database error, the
// repository gets a connection whose context is already cancelled.
func TestEventRepoCreateReturnsDatabaseErrors(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	repo := NewEventRepository(conn.WithContext(ctx))

	_, err := repo.Create(&domain.Event{Name: "never_saved"})

	if err == nil {
		t.Error("got nil error for a failed insert, want an error")
	}
}
