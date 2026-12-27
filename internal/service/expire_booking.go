package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

const bookingMessageType = "booking"

var (
	ErrUnsupportedMessageType = errors.New("unsupported message type")
	ErrInvalidBookingID       = errors.New("invalid bookingId")
)

type bookingExpirer interface {
	UpdatePendingStatusTx(bookingID uint, status domain.BookingStatus, releaseSeats bool) error
}

type ExpireBookingService struct {
	bookings bookingExpirer
	logger   *slog.Logger
}

func NewExpireBookingService(bookings bookingExpirer, logger *slog.Logger) *ExpireBookingService {
	return &ExpireBookingService{
		bookings: bookings,
		logger:   logger.With("component", "expire_booking_service"),
	}
}

func (s *ExpireBookingService) HandleMessage(_ context.Context, msg *Message) error {
	if msg.Type != bookingMessageType {
		return fmt.Errorf("%w: %q", ErrUnsupportedMessageType, msg.Type)
	}

	rawID, ok := msg.Payload["bookingId"].(float64)
	if !ok {
		return ErrInvalidBookingID
	}

	return s.ExpireBooking(uint(rawID))
}

func (s *ExpireBookingService) ExpireBooking(bookingID uint) error {
	s.logger.Info("Processing booking", "bookingID", bookingID)

	err := s.bookings.UpdatePendingStatusTx(bookingID, domain.Expired, true)
	switch {
	case err == nil:
		s.logger.Info("Booking expired", "bookingID", bookingID)
		return nil
	case errors.Is(err, domain.ErrBookingInvalidState):
		s.logger.Info("Booking is not pending anymore, nothing to expire", "bookingID", bookingID)
		return nil
	case errors.Is(err, domain.ErrBookingNotFound):
		// Retrying would not make the booking appear.
		s.logger.Warn("Booking to expire not found", "bookingID", bookingID)
		return nil
	default:
		return fmt.Errorf("expire booking %d: %w", bookingID, err)
	}
}
