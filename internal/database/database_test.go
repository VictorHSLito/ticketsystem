//go:build integration

package database_test

import (
	"context"
	"log"
	"os"
	"slices"
	"testing"

	"github.com/victorhslito/ticketsystem/internal/database"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/testutil"
	"gorm.io/gorm"
)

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

// SeedDatabase runs on EVERY application start, so it has to be idempotent
// a second run must not duplicate scopes or roles, or fail on the unique
// constraints.
func TestSeedDatabaseIsIdempotent(t *testing.T) {
	testutil.ResetDB(t, sharedDB)

	for run := 1; run <= 2; run++ {
		if err := database.SeedDatabase(sharedDB); err != nil {
			t.Fatalf("seed run %d: got error %v, want nil", run, err)
		}
	}

	assertCount(t, &domain.Scope{}, 9)
	assertCount(t, &domain.Role{}, 3)
}

func TestSeedDatabaseAssignsScopesToRoles(t *testing.T) {
	testutil.ResetDB(t, sharedDB)
	if err := database.SeedDatabase(sharedDB); err != nil {
		t.Fatalf("seed: got error %v, want nil", err)
	}

	want := map[string][]string{
		domain.RoleUser: {"bookings:read", "bookings:reserve", "events:list", "events:read", "seats:list"},
		domain.RoleAdmin: {
			"application:create", "bookings:confirm", "bookings:read", "bookings:reject", "bookings:reserve",
			"events:create", "events:list", "events:read", "seats:list",
		},
		domain.RolePaymentGtw: {"bookings:confirm", "bookings:reject"},
	}

	for roleName, wantScopes := range want {
		t.Run(roleName, func(t *testing.T) {
			var role domain.Role
			if err := sharedDB.Preload("Scopes").Where("name = ?", roleName).First(&role).Error; err != nil {
				t.Fatalf("failed to load role: %v", err)
			}

			got := make([]string, 0, len(role.Scopes))
			for _, s := range role.Scopes {
				got = append(got, s.Name)
			}
			slices.Sort(got)

			if !slices.Equal(got, wantScopes) {
				t.Errorf("got scopes %v, want %v", got, wantScopes)
			}
		})
	}
}

func TestPaginate(t *testing.T) {
	testutil.ResetDB(t, sharedDB)
	for i := 1; i <= 120; i++ {
		if err := sharedDB.Create(&domain.Event{Name: "event"}).Error; err != nil {
			t.Fatalf("failed to create event: %v", err)
		}
	}

	tests := []struct {
		name     string
		page     int
		pageSize int
		wantLen  int
		wantFrom uint // id of the first row of the page
	}{
		{"first page", 1, 10, 10, 1},
		{"second page", 2, 10, 10, 11},
		{"page zero behaves like first page", 0, 10, 10, 1},
		{"negative page behaves like first page", -3, 10, 10, 1},
		{"page size above 100 is capped", 1, 500, 100, 1},
		{"zero page size falls back to 10", 1, 0, 10, 1},
		{"negative page size falls back to 10", 2, -1, 10, 11},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var events []domain.Event
			err := sharedDB.Order("id").Scopes(database.Paginate(tt.page, tt.pageSize)).Find(&events).Error
			if err != nil {
				t.Fatalf("got error %v, want nil", err)
			}

			if len(events) != tt.wantLen {
				t.Fatalf("got %d rows, want %d", len(events), tt.wantLen)
			}
			if events[0].ID != tt.wantFrom {
				t.Errorf("got first id %d, want %d", events[0].ID, tt.wantFrom)
			}
		})
	}
}

func assertCount(t *testing.T, model any, want int64) {
	t.Helper()

	var got int64
	if err := sharedDB.Model(model).Count(&got).Error; err != nil {
		t.Fatalf("failed to count %T: %v", model, err)
	}
	if got != want {
		t.Errorf("got %d rows of %T, want %d", got, model, want)
	}
}
