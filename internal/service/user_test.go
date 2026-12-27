package service

import (
	"errors"
	"testing"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

func TestCreateUserSuccess(t *testing.T) {
	// Arrange
	users := &userStoreStub{byEmailErr: domain.ErrUserNotFound, createdID: 11}
	roles := &roleReaderStub{role: &domain.Role{ID: 3, Name: domain.RoleUser}}
	svc := NewUserService(users, roles, discardLogger())

	// Act
	id, err := svc.CreateUser("bob", "bob@test.com", "password123")
	// Assert
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if id != 11 {
		t.Errorf("got id %d, want 11", id)
	}
	if len(roles.calledWith) != 1 || roles.calledWith[0] != domain.RoleUser {
		t.Errorf("got role lookups %v, want [%q]", roles.calledWith, domain.RoleUser)
	}

	created := users.created[0]
	if created.RoleID != 3 {
		t.Errorf("got role id %d, want 3", created.RoleID)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(created.Password), []byte("password123")); err != nil {
		t.Errorf("stored password is not a bcrypt hash of the input: %v", err)
	}
}

func TestCreateUserAlreadyExists(t *testing.T) {
	users := &userStoreStub{byEmail: &domain.User{Email: "bob@test.com"}}
	roles := &roleReaderStub{role: &domain.Role{ID: 3}}
	svc := NewUserService(users, roles, discardLogger())

	_, err := svc.CreateUser("bob", "bob@test.com", "password123")

	if !errors.Is(err, domain.ErrUserAlreadyExists) {
		t.Errorf("got error %v, want %v", err, domain.ErrUserAlreadyExists)
	}
	if len(users.created) != 0 {
		t.Errorf("got %d users created, want 0", len(users.created))
	}
}

func TestCreateUserPropagatesErrors(t *testing.T) {
	errDB := errors.New("db down")

	tests := []struct {
		name    string
		users   *userStoreStub
		roles   *roleReaderStub
		wantErr error
	}{
		{"role lookup fails", &userStoreStub{byEmailErr: domain.ErrUserNotFound}, &roleReaderStub{err: domain.ErrRoleNotFound}, domain.ErrRoleNotFound},
		{"create fails", &userStoreStub{byEmailErr: domain.ErrUserNotFound, createErr: errDB}, &roleReaderStub{role: &domain.Role{}}, errDB},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewUserService(tt.users, tt.roles, discardLogger()).CreateUser("bob", "bob@test.com", "password123")
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestCreateUserFailsWhenEmailLookupFails(t *testing.T) {
	errDB := errors.New("db down")
	users := &userStoreStub{byEmailErr: errDB}
	roles := &roleReaderStub{role: &domain.Role{ID: 3}}
	svc := NewUserService(users, roles, discardLogger())

	_, err := svc.CreateUser("bob", "bob@test.com", "password123")

	if !errors.Is(err, errDB) {
		t.Errorf("got error %v, want the lookup error %v", err, errDB)
	}
	if len(users.created) != 0 {
		t.Errorf("got Create called %d times after a failed lookup, want 0", len(users.created))
	}
}

func TestUserServiceFindByID(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		want := &domain.User{Username: "bob"}
		if got := NewUserService(&userStoreStub{byID: want}, &roleReaderStub{}, discardLogger()).FindByID(1); got != want {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("error returns nil", func(t *testing.T) {
		if got := NewUserService(&userStoreStub{byIDErr: domain.ErrUserNotFound}, &roleReaderStub{}, discardLogger()).FindByID(1); got != nil {
			t.Errorf("got %v, want nil", got)
		}
	})
}
