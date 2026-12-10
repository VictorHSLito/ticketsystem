package service

import (
	"fmt"
	"log/slog"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/repository"
)

type ExpireBookingService struct {
	bookings repository.BookingRepository
	seats    repository.SeatsRepository
	tickets  repository.TicketRepository
	logger   *slog.Logger
}

func NewExpireBookingService(
	bookings repository.BookingRepository,
	seats repository.SeatsRepository,
	tickets repository.TicketRepository,
	logger *slog.Logger,
) *ExpireBookingService {
	return &ExpireBookingService{
		bookings: bookings,
		seats:    seats,
		tickets:  tickets,
		logger:   logger.With("component", "expire_booking_service"),
	}
}

func (s *ExpireBookingService) ExpireBookings(id int) {
	booking, err := s.findBooking(uint(id))
	if err != nil {
		return
	}

	s.expireBooking(booking)

	s.turnSeatsAvailable(uint(id))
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
	if booking.BookingStatus == domain.Pending {
		booking.BookingStatus = domain.Expired
	}

	s.bookings.Update(booking)
}

func (s *ExpireBookingService) turnSeatsAvailable(bookingID uint) {
	seatsIDs := s.findSeats(bookingID)

	if len(seatsIDs) == 0 {
		return
	}

	seats := s.seats.FindAll(seatsIDs)

	for _, seat := range seats {
		if seat.SeatStatus == domain.StatusBooked {
			seat.SeatStatus = domain.StatusAvailable
		}
	}

	s.seats.UpdateAll(seats)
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
