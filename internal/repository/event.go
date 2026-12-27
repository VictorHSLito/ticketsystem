package repository

import (
	"errors"
	"fmt"

	"github.com/victorhslito/ticketsystem/internal/database"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
)

type EventRepo struct {
	db *gorm.DB
}

func NewEventRepository(db *gorm.DB) *EventRepo {
	return &EventRepo{db: db}
}

func (r *EventRepo) GetByID(eventID uint) (*domain.Event, error) {
	var event domain.Event

	err := r.db.Preload("Seats").Where("id = ?", eventID).First(&event).Error
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrEventNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("list event by id: %w", err)
	}

	return &event, nil
}

func (r *EventRepo) ListAll(page, pageSize int) ([]*domain.Event, int64) {
	var events []*domain.Event
	var totalElements int64

	r.db.Model(&domain.Event{}).Count(&totalElements)
	r.db.Scopes(database.Paginate(page, pageSize)).Find(&events)

	return events, totalElements
}

func (r *EventRepo) Create(event *domain.Event) (*domain.Event, error) {
	err := r.db.Create(event).Error

	if err != nil && errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, domain.ErrEventAlreadyExists
	}

	if err != nil {
		return nil, fmt.Errorf("create event: %w", err)
	}

	return event, nil
}

func (r *EventRepo) ListSeatsByStatus(eventID uint, seatStatus domain.SeatStatus) []*domain.Seat {
	var seats []*domain.Seat
	r.db.Where("event_id = ? and seat_status = ?", eventID, seatStatus).Find(&seats)

	return seats
}

func (r *EventRepo) ListAllSeats(eventID uint, page, pageSize int) ([]*domain.Seat, int64) {
	var seats []*domain.Seat
	var totalElements int64

	r.db.Model(&domain.Seat{}).Where("event_id = ?", eventID).Count(&totalElements)
	r.db.Where("event_id = ?", eventID).Scopes(database.Paginate(page, pageSize)).Find(&seats)

	return seats, totalElements
}
