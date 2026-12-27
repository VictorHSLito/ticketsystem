package handler

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/victorhslito/ticketsystem/internal/domain"
)

// Repository stubs used to build REAL services for the handler tests.
// A handler test then checks the whole HTTP → service → error mapping path,
// with only the database swapped out. Each stub covers several of the
// service interfaces (Go interfaces are implicit), so there are few of them.

type userRepoStub struct {
	existing  *domain.User
	count     int64
	createErr error
	role      *domain.Role
	roleErr   error
	authUser  *domain.User
}

func (s *userRepoStub) GetByID(uint) (*domain.User, error) {
	if s.existing == nil {
		return nil, domain.ErrUserNotFound
	}
	return s.existing, nil
}

func (s *userRepoStub) GetByEmail(string) (*domain.User, error) {
	if s.existing == nil {
		return nil, domain.ErrUserNotFound
	}
	return s.existing, nil
}

func (s *userRepoStub) Create(u *domain.User) (*domain.User, error) {
	if s.createErr != nil {
		return nil, s.createErr
	}
	u.ID = 21
	return u, nil
}

func (s *userRepoStub) CountUsers() (int64, error) { return s.count, nil }

func (s *userRepoStub) FindByName(string) (*domain.Role, error) {
	if s.roleErr != nil {
		return nil, s.roleErr
	}
	if s.role == nil {
		return &domain.Role{ID: 1}, nil
	}
	return s.role, nil
}

func (s *userRepoStub) FindByUsername(string) (*domain.User, error) {
	if s.authUser == nil {
		return nil, domain.ErrUserNotFound
	}
	return s.authUser, nil
}

type appRepoStub struct {
	scopes    []domain.Scope
	createErr error
	authApp   *domain.Application
}

func (s *appRepoStub) FindByNames([]string) ([]domain.Scope, error) { return s.scopes, nil }

func (s *appRepoStub) Create(a *domain.Application) (*domain.Application, error) {
	if s.createErr != nil {
		return nil, s.createErr
	}
	a.ID = 8
	return a, nil
}

func (s *appRepoStub) FindByID(string) (*domain.Application, error) {
	if s.authApp == nil {
		return nil, domain.ErrApplicationNotFound
	}
	return s.authApp, nil
}

type eventRepoStub struct {
	event     *domain.Event
	createErr error
	events    []*domain.Event
	total     int64
	seats     []*domain.Seat

	listPage, listPageSize int
	statusArg              domain.SeatStatus
}

func (s *eventRepoStub) Create(e *domain.Event) (*domain.Event, error) {
	if s.createErr != nil {
		return nil, s.createErr
	}
	e.ID = 4
	return e, nil
}

func (s *eventRepoStub) ListAll(page, pageSize int) ([]*domain.Event, int64) {
	s.listPage, s.listPageSize = page, pageSize
	return s.events, s.total
}

func (s *eventRepoStub) GetByID(uint) (*domain.Event, error) {
	if s.event == nil {
		return nil, domain.ErrEventNotFound
	}
	return s.event, nil
}

func (s *eventRepoStub) ListAllSeats(_ uint, page, pageSize int) ([]*domain.Seat, int64) {
	s.listPage, s.listPageSize = page, pageSize
	return s.seats, s.total
}

func (s *eventRepoStub) ListSeatsByStatus(_ uint, status domain.SeatStatus) []*domain.Seat {
	s.statusArg = status
	return s.seats
}

type bookingRepoStub struct {
	booking   *domain.Booking
	createErr error
	updated   *domain.Booking
	created   *domain.Booking
}

func (s *bookingRepoStub) FindByID(uint) (*domain.Booking, error) {
	if s.booking == nil {
		return nil, domain.ErrBookingNotFound
	}
	return s.booking, nil
}

func (s *bookingRepoStub) CreateBookingTx(b *domain.Booking, _ []domain.Ticket, _ []uint) error {
	if s.createErr != nil {
		return s.createErr
	}
	b.ID = 77
	s.created = b
	return nil
}

// UpdatePendingStatusTx mimics the real repository's rule (only PENDING can
// change), so the handler tests still see the 404/409 the real one gives.
func (s *bookingRepoStub) UpdatePendingStatusTx(_ uint, status domain.BookingStatus, _ bool) error {
	if s.booking == nil {
		return domain.ErrBookingNotFound
	}
	if s.booking.BookingStatus != domain.Pending {
		return domain.ErrBookingInvalidState
	}
	s.booking.BookingStatus = status
	s.updated = s.booking
	return nil
}

type sqsSenderStub struct {
	input *sqs.SendMessageInput
	err   error
}

func (s *sqsSenderStub) SendMessage(_ context.Context, in *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	s.input = in
	if s.err != nil {
		return nil, s.err
	}
	return &sqs.SendMessageOutput{MessageId: aws.String("m-1")}, nil
}
