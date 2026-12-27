package repository

import (
	"errors"
	"fmt"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
		var seats []domain.Seat
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", seatIDs).Order("id").Find(&seats).Error
		if err != nil {
			return fmt.Errorf("create booking failed to load seats: %w", err)
		}

		if len(seats) != len(seatIDs) {
			return domain.ErrSeatNotFound
		}

		for _, seat := range seats {
			if seat.SeatStatus != domain.StatusAvailable {
				return domain.ErrSeatAlreadyBooked
			}
		}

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

func (r *BookingRepo) UpdatePendingStatusTx(bookingID uint, status domain.BookingStatus, releaseSeats bool) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var booking domain.Booking
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&booking, bookingID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.ErrBookingNotFound
		}
		if err != nil {
			return fmt.Errorf("lock booking: %w", err)
		}

		if booking.BookingStatus != domain.Pending {
			return domain.ErrBookingInvalidState
		}

		if err := tx.Model(&booking).Update("booking_status", status).Error; err != nil {
			return fmt.Errorf("update booking status: %w", err)
		}

		if !releaseSeats {
			return nil
		}

		bookingSeatIDs := tx.Model(&domain.Ticket{}).Select("seat_id").Where("booking_id = ?", bookingID)
		err = tx.Model(&domain.Seat{}).
			Where("id IN (?)", bookingSeatIDs).
			Update("seat_status", domain.StatusAvailable).Error
		if err != nil {
			return fmt.Errorf("release seats: %w", err)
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
