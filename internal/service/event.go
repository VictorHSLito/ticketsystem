package service

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

type eventStore interface {
	Create(event *domain.Event) (*domain.Event, error)
	ListAll(page, pageSize int) ([]*domain.Event, int64)
	GetByID(eventID uint) (*domain.Event, error)
	ListAllSeats(eventID uint, page, pageSize int) ([]*domain.Seat, int64)
	ListSeatsByStatus(eventID uint, seatStatus domain.SeatStatus) []*domain.Seat
}

type EventService struct {
	events eventStore
}

func NewEventService(events eventStore) *EventService {
	return &EventService{events: events}
}

func (s *EventService) CreateEvent(name, description string, quantityOfSeats int) (uint, error) {
	seats := s.createSeats(quantityOfSeats)

	event := &domain.Event{
		Name:        name,
		Description: description,
		Seats:       seats,
	}

	event, err := s.events.Create(event)
	if err != nil {
		return 0, fmt.Errorf("create event: %w", err)
	}

	return event.ID, nil
}

func (s *EventService) createSeats(quantity int) []domain.Seat {
	seats := make([]domain.Seat, 0, quantity)

	for i := range quantity {
		seats = append(seats, domain.Seat{
			SeatCode:   "SA" + strconv.Itoa(i),
			SeatStatus: domain.StatusAvailable,
		})
	}
	return seats
}

func (s *EventService) ListEvents(page, pageSize int) ([]*domain.Event, int64) {
	return s.events.ListAll(page, pageSize)
}

func (s *EventService) GetByID(eventID uint) (*domain.Event, error) {
	event, err := s.events.GetByID(eventID)
	if err != nil {
		return nil, fmt.Errorf("list by id: %w", err)
	}

	return event, nil
}

func (s *EventService) ListAllSeats(eventID uint, page, pageSize int) ([]*domain.Seat, int64) {
	return s.events.ListAllSeats(eventID, page, pageSize)
}

func (s *EventService) ListSeatsByStatus(eventID uint, seatStatus string) []*domain.Seat {
	seatStatus = strings.ToUpper(seatStatus)

	if seatStatus == string(domain.StatusBooked) {
		return s.events.ListSeatsByStatus(eventID, domain.StatusBooked)
	} else {
		return s.events.ListSeatsByStatus(eventID, domain.StatusAvailable)
	}
}
