package service

import (
	"fmt"
	"log/slog"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

type bookingStatusUpdater interface {
	FindByID(bookingID uint) (*domain.Booking, error)
	Update(booking *domain.Booking) error
}

type UpdateBookingStatusService struct {
	bookings bookingStatusUpdater
	logger   *slog.Logger
}

func NewUpdateBookingStatusService(bookings bookingStatusUpdater, logger *slog.Logger) *UpdateBookingStatusService {
	return &UpdateBookingStatusService{
		bookings: bookings,
		logger:   logger.With("component", "update_booking_status_service"),
	}
}

func (s *UpdateBookingStatusService) UpdateBooking(bookingID uint, bookingStatus domain.BookingStatus) error {
	booking, err := s.bookings.FindByID(bookingID)
	if err != nil {
		return fmt.Errorf("update booking status: %w", err)
	}

	if booking.BookingStatus != domain.Pending {
		s.logger.Error("Tried to execute an unsupported operation")
		return fmt.Errorf("update booking status: %w", domain.ErrBookingInvalidState)
	}

	booking.BookingStatus = bookingStatus
	if err := s.bookings.Update(booking); err != nil {
		return fmt.Errorf("update booking status: %w", err)
	}
	return nil
}
