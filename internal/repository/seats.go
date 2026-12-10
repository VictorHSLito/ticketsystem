package repository

import (
	"fmt"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
)

type SeatsRepo struct {
	db *gorm.DB
}

func NewSeatsRepository(db *gorm.DB) *SeatsRepo {
	return &SeatsRepo{db: db}
}

func (r *SeatsRepo) FindAll(seatsID []uint) ([]*domain.Seat, error) {
	if len(seatsID) == 0 {
		return nil, nil
	}

	var seats []*domain.Seat
	if err := r.db.Where("id IN ?", seatsID).Find(&seats).Error; err != nil {
		return nil, fmt.Errorf("find seats: %w", err)
	}
	return seats, nil
}

func (r *SeatsRepo) Update(seat *domain.Seat) error {
	if err := r.db.Save(seat).Error; err != nil {
		return fmt.Errorf("update seat: %w", err)
	}
	return nil
}

func (r *SeatsRepo) UpdateAll(seats []*domain.Seat) error {
	if len(seats) == 0 {
		return nil
	}

	idsByStatus := make(map[domain.SeatStatus][]uint)
	for _, seat := range seats {
		idsByStatus[seat.SeatStatus] = append(idsByStatus[seat.SeatStatus], seat.ID)
	}

	for status, ids := range idsByStatus {
		if err := r.db.Model(&domain.Seat{}).
			Where("id IN ?", ids).
			Update("seat_status", status).Error; err != nil {
			return fmt.Errorf("update seats to %q: %w", status, err)
		}
	}

	return nil
}
