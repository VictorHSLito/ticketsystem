package repository

import (
	"fmt"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
)

type BookingRepo struct {
	db *gorm.DB
}

func NewBookingRepository(db *gorm.DB) *BookingRepo {
	return &BookingRepo{db: db}
}

func (r *BookingRepo) FindByID(bookingID uint) (*domain.Booking, error) {
	var booking domain.Booking
	if err := r.db.First(&booking, bookingID).Error; err != nil {
		return nil, domain.ErrBookingNotFound
	}
	return &booking, nil
}

func (r *BookingRepo) CreateBookingTx(booking *domain.Booking, tickets []domain.Ticket, seatIDs []uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(booking).Error; err != nil {
			return err
		}

		for i := range tickets {
			tickets[i].BookingID = booking.ID
		}

		if err := tx.Create(&tickets).Error; err != nil {
			return err
		}

		// Atualiza o status dos assentos
		if err := tx.Model(&domain.Seat{}).Where("id IN ?", seatIDs).Update("seat_status", domain.StatusBooked).Error; err != nil {
			return err
		}

		return nil
	})
}

func (r *BookingRepo) Update(booking *domain.Booking) error {
	if err := r.db.Save(booking).Error; err != nil {
		return fmt.Errorf("update booking: %w", err)
	}
	return nil
}
