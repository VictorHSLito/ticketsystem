package repository

import (
	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
)

type SeatsRepo struct {
	db *gorm.DB
}

func NewSeatsRepository(db *gorm.DB) *SeatsRepo {
	return &SeatsRepo{db: db}
}

func (r *SeatsRepo) FindAll(seatsID []uint) []*domain.Seat {
	var seats []*domain.Seat

	if len(seatsID) == 0 {
		return nil
	}

	r.db.Where("id IN ?", seatsID).Find(&seats)

	return seats
}

func (r *SeatsRepo) Update(seat *domain.Seat) {
	r.db.Save(seat)
}

func (r *SeatsRepo) UpdateAll(seats []*domain.Seat) {
	for _, seat := range seats {
		r.db.Save(seat)
	}
}
