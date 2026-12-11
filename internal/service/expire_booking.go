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
	FindByID(bookingID uint) (*domain.Booking, error)
	Update(booking *domain.Booking) error
}

type seatExpirer interface {
	FindAll(seatIDs []uint) ([]*domain.Seat, error)
	UpdateAll(seats []*domain.Seat) error
}

type ticketReader interface {
	FindTicketsByBookingID(bookingID uint) ([]*domain.Ticket, error)
}

type ExpireBookingService struct {
	bookings bookingExpirer
	seats    seatExpirer
	tickets  ticketReader
	logger   *slog.Logger
}

func NewExpireBookingService(
	bookings bookingExpirer,
	seats seatExpirer,
	tickets ticketReader,
	logger *slog.Logger,
) *ExpireBookingService {
	return &ExpireBookingService{
		bookings: bookings,
		seats:    seats,
		tickets:  tickets,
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

	s.ExpireBookings(int(rawID))
	return nil
}

func (s *ExpireBookingService) ExpireBookings(id int) {
	s.logger.Info("Processing booking", "bookingID", id)

	booking, err := s.findBooking(uint(id))
	if err != nil {
		return
	}

	s.expireBooking(booking)

	s.logger.Info("Booking processed", "bookingID", id)
}

func (s *ExpireBookingService) findBooking(bookingID uint) (*domain.Booking, error) {
	var booking *domain.Booking

	booking, err := s.bookings.FindByID(bookingID)
	if err != nil {
		s.logger.Info("Booking ID not found!")
		return nil, fmt.Errorf("find booking: %w", err)
	}

	return booking, nil
}

func (s *ExpireBookingService) expireBooking(booking *domain.Booking) {
	switch booking.BookingStatus {
	case domain.Pending:
		booking.BookingStatus = domain.Expired
	case domain.Confirmed:
		return
	}

	if err := s.bookings.Update(booking); err != nil {
		s.logger.Error("Failed to update booking status", "error", err, "bookingID", booking.ID)
	}

	s.turnSeatsAvailable(uint(booking.ID))
}

func (s *ExpireBookingService) turnSeatsAvailable(bookingID uint) {
	seatsIDs := s.findSeats(bookingID)
	if len(seatsIDs) == 0 {
		return
	}

	seats, err := s.seats.FindAll(seatsIDs)
	if err != nil {
		s.logger.Error("Failed to load seats", "error", err, "bookingID", bookingID)
		return
	}

	for _, seat := range seats {
		if seat.SeatStatus == domain.StatusBooked {
			seat.SeatStatus = domain.StatusAvailable
		}
	}

	if err := s.seats.UpdateAll(seats); err != nil {
		s.logger.Error("Failed to release seats", "error", err, "bookingID", bookingID)
	}
}

func (s *ExpireBookingService) findSeats(bookingID uint) []uint {
	tickets, err := s.tickets.FindTicketsByBookingID(bookingID)
	if err != nil {
		s.logger.Error("Couldn't process tickets")
		return nil
	}

	seatsIDs := make([]uint, 0)
	for _, ticket := range tickets {
		seatsIDs = append(seatsIDs, ticket.SeatID)
	}

	return seatsIDs
}
