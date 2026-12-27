//go:build integration

package repository

import (
	"context"
	"log"
	"os"
	"testing"

	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/testutil"
	"gorm.io/gorm"
)

// sharedDB is created once for the whole package in TestMain.
var sharedDB *gorm.DB

func TestMain(m *testing.M) {
	db, terminate, err := testutil.StartPostgres(context.Background())
	if err != nil {
		log.Fatalf("failed to start postgres: %v", err)
	}
	sharedDB = db

	code := m.Run()

	terminate()
	os.Exit(code)
}

// newTestDB hands each test the shared connection with all tables empty.
func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	testutil.ResetDB(t, sharedDB)
	return sharedDB
}

// --- fixtures -------------------------------------------------------------
// They insert straight through gorm, not through the repository under test,
// so a bug in the repository can't hide itself by also breaking the setup.

func mustCreateRole(t *testing.T, db *gorm.DB, name string, scopeNames ...string) domain.Role {
	t.Helper()

	role := domain.Role{Name: name}
	for _, s := range scopeNames {
		role.Scopes = append(role.Scopes, domain.Scope{Name: s})
	}
	if err := db.Create(&role).Error; err != nil {
		t.Fatalf("failed to create role %q: %v", name, err)
	}
	return role
}

func mustCreateUser(t *testing.T, db *gorm.DB, username, email string, roleID uint) domain.User {
	t.Helper()

	user := domain.User{Username: username, Email: email, Password: "hashed", RoleID: roleID}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("failed to create user %q: %v", username, err)
	}
	return user
}

// mustCreateBookingUser creates the role + user a booking needs
// (bookings.user_id has a foreign key to users.id).
func mustCreateBookingUser(t *testing.T, db *gorm.DB, username string) domain.User {
	t.Helper()

	var role domain.Role
	if err := db.Where(domain.Role{Name: domain.RoleUser}).FirstOrCreate(&role).Error; err != nil {
		t.Fatalf("failed to create role: %v", err)
	}
	return mustCreateUser(t, db, username, username+"@test.com", role.ID)
}

func mustCreateEvent(t *testing.T, db *gorm.DB, name string, seats ...domain.Seat) domain.Event {
	t.Helper()

	event := domain.Event{Name: name, Description: name + " description", Seats: seats}
	if err := db.Create(&event).Error; err != nil {
		t.Fatalf("failed to create event %q: %v", name, err)
	}
	return event
}

func assertTableCount(t *testing.T, db *gorm.DB, model any, want int64) {
	t.Helper()

	var got int64
	if err := db.Model(model).Count(&got).Error; err != nil {
		t.Fatalf("failed to count %T: %v", model, err)
	}
	if got != want {
		t.Errorf("got %d rows of %T, want %d", got, model, want)
	}
}

func availableSeats(codes ...string) []domain.Seat {
	seats := make([]domain.Seat, 0, len(codes))
	for _, c := range codes {
		seats = append(seats, domain.Seat{SeatCode: c, SeatStatus: domain.StatusAvailable})
	}
	return seats
}
