package repository

import (
	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
)

type SeatsRepository interface {
	FindAll(seatsID []uint) []*domain.Seat
	Update(seat *domain.Seat)
	UpdateAll(seats []*domain.Seat)
}

type seatsRepo struct {
	db *gorm.DB
}

func NewSeatsRepository(db *gorm.DB) SeatsRepository {
	return &seatsRepo{db: db}
}

func (r *seatsRepo) FindAll(seatsID []uint) []*domain.Seat {
	var seats []*domain.Seat

	if len(seatsID) == 0 {
		return nil
	}

	r.db.Where("id IN ?", seatsID).Find(&seats)

	return seats
}

func (r *seatsRepo) Update(seat *domain.Seat) {
	r.db.Save(seat)
}

func (r *seatsRepo) UpdateAll(seats []*domain.Seat) {
	for _, seat := range seats {
		r.db.Save(seat)
	}
}
