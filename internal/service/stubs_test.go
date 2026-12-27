package service

import (
	"github.com/victorhslito/ticketsystem/internal/domain"
)

// Hand-written stubs shared by more than one test file.
//
// Style: each stub holds the values it should return and records what it was
// called with. Tests then assert on BEHAVIOR ("Create was not called",
// "FindByNames got the de-duplicated list"), not only on return values.

type roleReaderStub struct {
	role       *domain.Role
	err        error
	calledWith []string
}

func (s *roleReaderStub) FindByName(name string) (*domain.Role, error) {
	s.calledWith = append(s.calledWith, name)
	return s.role, s.err
}

type userStoreStub struct {
	byEmail    *domain.User
	byEmailErr error
	byID       *domain.User
	byIDErr    error
	count      int64
	countErr   error
	createErr  error
	createdID  uint

	created []*domain.User
}

func (s *userStoreStub) GetByID(uint) (*domain.User, error) { return s.byID, s.byIDErr }

func (s *userStoreStub) GetByEmail(string) (*domain.User, error) { return s.byEmail, s.byEmailErr }

func (s *userStoreStub) CountUsers() (int64, error) { return s.count, s.countErr }

func (s *userStoreStub) Create(user *domain.User) (*domain.User, error) {
	s.created = append(s.created, user)
	if s.createErr != nil {
		return nil, s.createErr
	}
	user.ID = s.createdID
	return user, nil
}

type bookingStoreStub struct {
	booking   *domain.Booking
	findErr   error
	updateErr error

	updated []domain.Booking
}

func (s *bookingStoreStub) FindByID(uint) (*domain.Booking, error) {
	if s.findErr != nil {
		return nil, s.findErr
	}
	return s.booking, nil
}

func (s *bookingStoreStub) Update(booking *domain.Booking) error {
	s.updated = append(s.updated, *booking)
	return s.updateErr
}
