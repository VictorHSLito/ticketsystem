package service

import (
	"errors"
	"testing"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

func TestSetupAdminUserSuccess(t *testing.T) {
	// Arrange
	users := &userStoreStub{count: 0}
	roles := &roleReaderStub{role: &domain.Role{ID: 7, Name: domain.RoleAdmin}}
	svc := NewAdminService(users, roles)

	// Act
	err := svc.SetupAdminUser("root", "s3cret-pass", "root@test.com")

	// Assert
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if len(roles.calledWith) != 1 || roles.calledWith[0] != domain.RoleAdmin {
		t.Errorf("got role lookups %v, want [%q]", roles.calledWith, domain.RoleAdmin)
	}
	if len(users.created) != 1 {
		t.Fatalf("got %d users created, want 1", len(users.created))
	}

	created := users.created[0]
	if created.RoleID != 7 || created.Username != "root" || created.Email != "root@test.com" {
		t.Errorf("got user %+v, want root/root@test.com with role 7", created)
	}
	// Never store the plain password; check the hash really matches it.
	if created.Password == "s3cret-pass" {
		t.Fatal("password was stored in plain text")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(created.Password), []byte("s3cret-pass")); err != nil {
		t.Errorf("stored hash does not match the password: %v", err)
	}
}

// Security rule: /setup-admin is a public endpoint, so it must stop working
// as soon as ANY user exists. Otherwise anyone could create an admin.
func TestSetupAdminUserDisabledWhenUsersExist(t *testing.T) {
	users := &userStoreStub{count: 1}
	roles := &roleReaderStub{role: &domain.Role{ID: 7}}
	svc := NewAdminService(users, roles)

	err := svc.SetupAdminUser("root", "s3cret-pass", "root@test.com")

	if !errors.Is(err, domain.ErrAdminSetupDisabled) {
		t.Errorf("got error %v, want %v", err, domain.ErrAdminSetupDisabled)
	}
	if len(users.created) != 0 {
		t.Errorf("got %d users created, want 0", len(users.created))
	}
}

// Every dependency failure must stop the flow and keep the original error
// (wrapped), so the handler can still map it with errors.Is.
func TestSetupAdminUserPropagatesDependencyErrors(t *testing.T) {
	errDB := errors.New("db down")

	tests := []struct {
		name    string
		users   *userStoreStub
		roles   *roleReaderStub
		wantErr error
	}{
		{"count fails", &userStoreStub{countErr: errDB}, &roleReaderStub{role: &domain.Role{}}, errDB},
		{"admin role missing", &userStoreStub{}, &roleReaderStub{err: domain.ErrRoleNotFound}, domain.ErrRoleNotFound},
		{"create fails", &userStoreStub{createErr: domain.ErrUserAlreadyExists}, &roleReaderStub{role: &domain.Role{}}, domain.ErrUserAlreadyExists},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewAdminService(tt.users, tt.roles).SetupAdminUser("root", "s3cret-pass", "root@test.com")

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}
