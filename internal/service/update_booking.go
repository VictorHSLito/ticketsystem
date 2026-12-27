package service

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

type bookingStatusUpdater interface {
	UpdatePendingStatusTx(bookingID uint, status domain.BookingStatus, releaseSeats bool) error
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
	releaseSeats := bookingStatus == domain.Rejected

	if err := s.bookings.UpdatePendingStatusTx(bookingID, bookingStatus, releaseSeats); err != nil {
		if errors.Is(err, domain.ErrBookingInvalidState) {
			s.logger.Error("Tried to execute an unsupported operation", "bookingID", bookingID, "status", bookingStatus)
		}
		return fmt.Errorf("update booking status: %w", err)
	}
	return nil
}
