package service

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type scopeFinderStub struct {
	found      []domain.Scope
	err        error
	calledWith []string
}

func (s *scopeFinderStub) FindByNames(names []string) ([]domain.Scope, error) {
	s.calledWith = names
	return s.found, s.err
}

type applicationCreatorStub struct {
	err     error
	created []*domain.Application
}

func (s *applicationCreatorStub) Create(app *domain.Application) (*domain.Application, error) {
	s.created = append(s.created, app)
	if s.err != nil {
		return nil, s.err
	}
	app.ID = 42
	return app, nil
}

func TestCreateApplicationSuccess(t *testing.T) {
	// Arrange
	scopes := &scopeFinderStub{found: []domain.Scope{{ID: 1, Name: "bookings:confirm"}, {ID: 2, Name: "bookings:reject"}}}
	apps := &applicationCreatorStub{}
	svc := NewApplicationService(apps, scopes, discardLogger())

	// Act
	got, err := svc.CreateApplication("payments", []string{"bookings:reject", "bookings:confirm"})
	// Assert
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if got.ID != 42 || got.Name != "payments" {
		t.Errorf("got app %+v, want id 42 named payments", got)
	}
	if _, err := uuid.Parse(got.ClientID); err != nil {
		t.Errorf("got client id %q, want a UUID", got.ClientID)
	}
	if !slices.Equal(got.Scopes, []string{"bookings:confirm", "bookings:reject"}) {
		t.Errorf("got scopes %v", got.Scopes)
	}

	stored := apps.created[0]
	if stored.ClientSecret == got.ClientSecret {
		t.Fatal("client secret was stored in plain text")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(stored.ClientSecret), []byte(got.ClientSecret)); err != nil {
		t.Errorf("stored hash does not match the returned secret: %v", err)
	}
}

func TestCreateApplicationDeduplicatesScopes(t *testing.T) {
	scopes := &scopeFinderStub{found: []domain.Scope{{Name: "a"}, {Name: "b"}}}
	svc := NewApplicationService(&applicationCreatorStub{}, scopes, discardLogger())

	_, err := svc.CreateApplication("app", []string{"b", "a", "b", "a"})
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if !slices.Equal(scopes.calledWith, []string{"a", "b"}) {
		t.Errorf("got FindByNames(%v), want [a b]", scopes.calledWith)
	}
}

func TestCreateApplicationErrors(t *testing.T) {
	errDB := errors.New("db down")

	tests := []struct {
		name       string
		scopes     *scopeFinderStub
		apps       *applicationCreatorStub
		wantErr    error
		wantCreate bool
	}{
		{
			name:    "unknown scope",
			scopes:  &scopeFinderStub{found: []domain.Scope{{Name: "a"}}},
			apps:    &applicationCreatorStub{},
			wantErr: domain.ErrInvalidScopes,
		},
		{
			name:    "scope lookup fails",
			scopes:  &scopeFinderStub{err: errDB},
			apps:    &applicationCreatorStub{},
			wantErr: errDB,
		},
		{
			name:       "duplicated application",
			scopes:     &scopeFinderStub{found: []domain.Scope{{Name: "a"}, {Name: "b"}}},
			apps:       &applicationCreatorStub{err: domain.ErrApplicationAlreadyExists},
			wantErr:    domain.ErrApplicationAlreadyExists,
			wantCreate: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewApplicationService(tt.apps, tt.scopes, discardLogger()).CreateApplication("app", []string{"a", "b"})

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
			if got != nil {
				t.Errorf("got app %+v, want nil", got)
			}
			if created := len(tt.apps.created) > 0; created != tt.wantCreate {
				t.Errorf("Create called = %v, want %v", created, tt.wantCreate)
			}
		})
	}
}
