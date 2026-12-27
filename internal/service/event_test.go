package service

import (
	"errors"
	"strconv"
	"testing"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

type eventStoreStub struct {
	createErr  error
	created    *domain.Event
	getByID    *domain.Event
	getByIDErr error
	statusArg  domain.SeatStatus
}

func (s *eventStoreStub) Create(event *domain.Event) (*domain.Event, error) {
	s.created = event
	if s.createErr != nil {
		return nil, s.createErr
	}
	event.ID = 5
	return event, nil
}

func (s *eventStoreStub) ListAll(int, int) ([]*domain.Event, int64) {
	return []*domain.Event{{Name: "e1"}}, 1
}

func (s *eventStoreStub) GetByID(uint) (*domain.Event, error) { return s.getByID, s.getByIDErr }

func (s *eventStoreStub) ListAllSeats(uint, int, int) ([]*domain.Seat, int64) {
	return []*domain.Seat{{SeatCode: "SA0"}}, 1
}

func (s *eventStoreStub) ListSeatsByStatus(_ uint, status domain.SeatStatus) []*domain.Seat {
	s.statusArg = status
	return nil
}

func TestCreateEventGeneratesSeats(t *testing.T) {
	store := &eventStoreStub{}
	svc := NewEventService(store)

	id, err := svc.CreateEvent("Show", "desc", 12)
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if id != 5 {
		t.Errorf("got id %d, want 5", id)
	}
	if store.created.Name != "Show" || store.created.Description != "desc" {
		t.Errorf("got event %+v, want name Show and description desc", store.created)
	}

	seats := store.created.Seats
	if len(seats) != 12 {
		t.Fatalf("got %d seats, want 12", len(seats))
	}
	for i, seat := range seats {
		wantCode := "SA" + strconv.Itoa(i)
		if seat.SeatCode != wantCode {
			t.Errorf("got seat[%d] code %q, want %q", i, seat.SeatCode, wantCode)
		}
		if seat.SeatStatus != domain.StatusAvailable {
			t.Errorf("got seat[%d] status %q, want %q", i, seat.SeatStatus, domain.StatusAvailable)
		}
	}
}

func TestCreateEventPropagatesError(t *testing.T) {
	svc := NewEventService(&eventStoreStub{createErr: domain.ErrEventAlreadyExists})

	_, err := svc.CreateEvent("Show", "desc", 10)

	if !errors.Is(err, domain.ErrEventAlreadyExists) {
		t.Errorf("got error %v, want %v", err, domain.ErrEventAlreadyExists)
	}
}

func TestEventServiceGetByID(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		want := &domain.Event{Name: "Show"}
		got, err := NewEventService(&eventStoreStub{getByID: want}).GetByID(1)
		if err != nil || got != want {
			t.Errorf("got (%v, %v), want (%v, nil)", got, err, want)
		}
	})

	t.Run("not found keeps the domain error", func(t *testing.T) {
		_, err := NewEventService(&eventStoreStub{getByIDErr: domain.ErrEventNotFound}).GetByID(1)
		if !errors.Is(err, domain.ErrEventNotFound) {
			t.Errorf("got error %v, want %v", err, domain.ErrEventNotFound)
		}
	})
}

func TestListSeatsByStatusNormalizesInput(t *testing.T) {
	tests := []struct {
		input string
		want  domain.SeatStatus
	}{
		{"BOOKED", domain.StatusBooked},
		{"booked", domain.StatusBooked},
		{"Booked", domain.StatusBooked},
		{"AVAILABLE", domain.StatusAvailable},
		{"available", domain.StatusAvailable},
		{"", domain.StatusAvailable},
		{"garbage", domain.StatusAvailable},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			store := &eventStoreStub{}
			NewEventService(store).ListSeatsByStatus(1, tt.input)

			if store.statusArg != tt.want {
				t.Errorf("got repository called with %q, want %q", store.statusArg, tt.want)
			}
		})
	}
}

func TestEventServicePassThroughLists(t *testing.T) {
	svc := NewEventService(&eventStoreStub{})

	if events, total := svc.ListEvents(1, 10); len(events) != 1 || total != 1 {
		t.Errorf("ListEvents: got %d events and total %d, want 1 and 1", len(events), total)
	}
	if seats, total := svc.ListAllSeats(1, 1, 10); len(seats) != 1 || total != 1 {
		t.Errorf("ListAllSeats: got %d seats and total %d, want 1 and 1", len(seats), total)
	}
}
