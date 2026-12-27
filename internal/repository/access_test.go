//go:build integration

package repository

import (
	"errors"
	"slices"
	"testing"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

// Tests for the access-control repositories: roles, scopes and applications.

func TestRoleRepoFindByName(t *testing.T) {
	conn := newTestDB(t)
	mustCreateRole(t, conn, domain.RoleUser)
	repo := NewRoleRepository(conn)

	t.Run("existing role", func(t *testing.T) {
		got, err := repo.FindByName(domain.RoleUser)
		if err != nil {
			t.Fatalf("got error %v, want nil", err)
		}
		if got.Name != domain.RoleUser {
			t.Errorf("got role %q, want %q", got.Name, domain.RoleUser)
		}
	})

	t.Run("unknown role returns ErrRoleNotFound", func(t *testing.T) {
		_, err := repo.FindByName("ghost")
		if !errors.Is(err, domain.ErrRoleNotFound) {
			t.Errorf("got error %v, want %v", err, domain.ErrRoleNotFound)
		}
	})
}

// FindByNames returns only the scopes that exist. ApplicationService then
// compares the count with what was asked to spot invalid scopes, so a
// partial match must return the partial list, not an error.
func TestScopeRepoFindByNames(t *testing.T) {
	conn := newTestDB(t)
	for _, name := range []string{"events:list", "events:read", "bookings:reserve"} {
		if err := conn.Create(&domain.Scope{Name: name}).Error; err != nil {
			t.Fatalf("failed to create scope: %v", err)
		}
	}
	repo := NewScopeRepository(conn)

	tests := []struct {
		name  string
		input []string
		want  []string
	}{
		{"all exist", []string{"events:list", "events:read"}, []string{"events:list", "events:read"}},
		{"partial match", []string{"events:list", "does:not-exist"}, []string{"events:list"}},
		{"none exist", []string{"nope"}, []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scopes, err := repo.FindByNames(tt.input)
			if err != nil {
				t.Fatalf("got error %v, want nil", err)
			}
			got := scopeNames(scopes)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScopeRepoFindScopes(t *testing.T) {
	conn := newTestDB(t)
	for _, name := range []string{"a", "b"} {
		if err := conn.Create(&domain.Scope{Name: name}).Error; err != nil {
			t.Fatalf("failed to create scope: %v", err)
		}
	}
	repo := NewScopeRepository(conn)

	scopes, err := repo.FindScopes()
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if len(scopes) != 2 {
		t.Errorf("got %d scopes, want 2", len(scopes))
	}
}

// The client_credentials flow reads the scopes of the application, so
// FindByID must preload the many2many apps_scopes relation.
func TestApplicationRepoCreateAndFindByIDPreloadsScopes(t *testing.T) {
	conn := newTestDB(t)
	scopes := []domain.Scope{{Name: "bookings:confirm"}, {Name: "bookings:reject"}}
	if err := conn.Create(&scopes).Error; err != nil {
		t.Fatalf("failed to create scopes: %v", err)
	}
	repo := NewApplicationRepository(conn)

	_, err := repo.Create(&domain.Application{Name: "payments", ClientID: "client-123", ClientSecret: "hashed", Scopes: scopes})
	if err != nil {
		t.Fatalf("Create: got error %v, want nil", err)
	}

	got, err := repo.FindByID("client-123")
	if err != nil {
		t.Fatalf("FindByID: got error %v, want nil", err)
	}
	if got.Name != "payments" {
		t.Errorf("got name %q, want %q", got.Name, "payments")
	}
	want := []string{"bookings:confirm", "bookings:reject"}
	if names := scopeNames(got.Scopes); !slices.Equal(names, want) {
		t.Errorf("got scopes %v, want %v", names, want)
	}
}

func TestApplicationRepoFindByIDUnknownReturnsErrApplicationNotFound(t *testing.T) {
	conn := newTestDB(t)
	repo := NewApplicationRepository(conn)

	_, err := repo.FindByID("unknown-client")

	if !errors.Is(err, domain.ErrApplicationNotFound) {
		t.Errorf("got error %v, want %v", err, domain.ErrApplicationNotFound)
	}
}

// Regression test, same root cause as
// TestUserRepoCreateDuplicateEmailReturnsErrUserAlreadyExists.
func TestApplicationRepoCreateDuplicateNameReturnsErrApplicationAlreadyExists(t *testing.T) {
	conn := newTestDB(t)
	repo := NewApplicationRepository(conn)

	if _, err := repo.Create(&domain.Application{Name: "dup", ClientID: "c1", ClientSecret: "s"}); err != nil {
		t.Fatalf("first Create: got error %v, want nil", err)
	}

	_, err := repo.Create(&domain.Application{Name: "dup", ClientID: "c2", ClientSecret: "s"})

	if !errors.Is(err, domain.ErrApplicationAlreadyExists) {
		t.Errorf("got error %v, want %v", err, domain.ErrApplicationAlreadyExists)
	}
}

func scopeNames(scopes []domain.Scope) []string {
	names := make([]string, 0, len(scopes))
	for _, s := range scopes {
		names = append(names, s.Name)
	}
	slices.Sort(names)
	return names
}
