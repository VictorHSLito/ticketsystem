package service

import (
	"fmt"
	"log/slog"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/repository"
)

type UpdateBookingStatusService struct {
	bookings repository.BookingRepository
	logger   *slog.Logger
}

func NewUpdateBookingStatusService(bookings repository.BookingRepository, logger *slog.Logger) *UpdateBookingStatusService {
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
	s.bookings.Update(booking)
	return nil
}
