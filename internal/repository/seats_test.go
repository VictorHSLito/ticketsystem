//go:build integration

package repository

import (
	"testing"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

func TestSeatsRepoFindAll(t *testing.T) {
	conn := newTestDB(t)
	event := mustCreateEvent(t, conn, "seats_event", availableSeats("SA0", "SA1", "SA2")...)
	repo := NewSeatsRepository(conn)

	t.Run("returns only the requested ids", func(t *testing.T) {
		seats, err := repo.FindAll([]uint{event.Seats[0].ID, event.Seats[2].ID})
		if err != nil {
			t.Fatalf("got error %v, want nil", err)
		}
		if len(seats) != 2 {
			t.Errorf("got %d seats, want 2", len(seats))
		}
	})

	// Without this guard, gorm would build "WHERE id IN (NULL)", and the
	// expire flow calls FindAll with whatever ids the tickets have, even none.
	t.Run("empty id list short-circuits without querying", func(t *testing.T) {
		seats, err := repo.FindAll(nil)
		if err != nil {
			t.Fatalf("got error %v, want nil", err)
		}
		if seats != nil {
			t.Errorf("got %v, want nil", seats)
		}
	})
}

// UpdateAll groups the seats by status and runs one UPDATE per status.
// A mixed batch checks that each group gets its own status.
func TestSeatsRepoUpdateAllWithMixedStatuses(t *testing.T) {
	conn := newTestDB(t)
	event := mustCreateEvent(t, conn, "update_all_event",
		domain.Seat{SeatCode: "SA0", SeatStatus: domain.StatusBooked},
		domain.Seat{SeatCode: "SA1", SeatStatus: domain.StatusBooked},
		domain.Seat{SeatCode: "SA2", SeatStatus: domain.StatusAvailable},
	)
	repo := NewSeatsRepository(conn)

	toUpdate := []*domain.Seat{
		{ID: event.Seats[0].ID, SeatStatus: domain.StatusAvailable},
		{ID: event.Seats[1].ID, SeatStatus: domain.StatusAvailable},
		{ID: event.Seats[2].ID, SeatStatus: domain.StatusBooked},
	}

	if err := repo.UpdateAll(toUpdate); err != nil {
		t.Fatalf("got error %v, want nil", err)
	}

	want := map[uint]domain.SeatStatus{
		event.Seats[0].ID: domain.StatusAvailable,
		event.Seats[1].ID: domain.StatusAvailable,
		event.Seats[2].ID: domain.StatusBooked,
	}
	var reloaded []domain.Seat
	if err := conn.Where("event_id = ?", event.ID).Find(&reloaded).Error; err != nil {
		t.Fatalf("failed to reload seats: %v", err)
	}
	for _, s := range reloaded {
		if s.SeatStatus != want[s.ID] {
			t.Errorf("got seat %d with status %q, want %q", s.ID, s.SeatStatus, want[s.ID])
		}
	}
}

func TestSeatsRepoUpdateAllEmptyIsNoop(t *testing.T) {
	conn := newTestDB(t)
	repo := NewSeatsRepository(conn)

	if err := repo.UpdateAll(nil); err != nil {
		t.Errorf("got error %v, want nil", err)
	}
}

func TestSeatsRepoUpdate(t *testing.T) {
	conn := newTestDB(t)
	event := mustCreateEvent(t, conn, "update_event", availableSeats("SA0")...)
	repo := NewSeatsRepository(conn)

	seat := event.Seats[0]
	seat.SeatStatus = domain.StatusBooked
	if err := repo.Update(&seat); err != nil {
		t.Fatalf("got error %v, want nil", err)
	}

	var reloaded domain.Seat
	if err := conn.First(&reloaded, seat.ID).Error; err != nil {
		t.Fatalf("failed to reload seat: %v", err)
	}
	if reloaded.SeatStatus != domain.StatusBooked {
		t.Errorf("got status %q, want %q", reloaded.SeatStatus, domain.StatusBooked)
	}
}
