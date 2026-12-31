package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/auth"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/service"
)

type bookingDeps struct {
	bookings *bookingRepoStub
	users    *userRepoStub
	events   *eventRepoStub
	sqs      *sqsSenderStub
	claims   *auth.CustomClaims
}

func userClaims(userID uint, roles ...string) *auth.CustomClaims {
	return &auth.CustomClaims{TokenType: auth.User, UserID: userID, Roles: roles}
}

func newBookingDeps() *bookingDeps {
	return &bookingDeps{
		bookings: &bookingRepoStub{},
		users:    &userRepoStub{existing: &domain.User{}},
		events: &eventRepoStub{event: &domain.Event{Seats: []domain.Seat{
			{ID: 1, SeatCode: "SA0", SeatStatus: domain.StatusAvailable},
		}}},
		sqs:    &sqsSenderStub{},
		claims: userClaims(1),
	}
}

// testQueueDelaySeconds is the delay the test QueueService is built with.
// An unusual value, so an assertion can't pass by accident with a default.
const testQueueDelaySeconds int32 = 42

func (d *bookingDeps) router() *gin.Engine {
	h := NewBookingHandler(
		service.NewBookingService(d.bookings, d.users, d.events),
		service.NewQueueService(d.sqs, "queue-url", testQueueDelaySeconds),
		service.NewUpdateBookingStatusService(d.bookings, discardLogger()),
		discardLogger(),
	)
	r := newRouter()
	r.Use(func(c *gin.Context) {
		if d.claims != nil {
			c.Set(auth.ClaimsContextKey, d.claims)
		}
	})
	r.POST("/bookings", h.CreateBooking)
	r.GET("/bookings/:id", h.GetByID)
	r.POST("/bookings/:id/confirm", h.ConfirmBooking)
	r.POST("/bookings/:id/reject", h.RejectBooking)
	return r
}

var validBooking = CreateBookingDTO{EventID: 1, Seats: []string{"SA0"}}

func TestCreateBookingHandlerSuccessSchedulesExpiry(t *testing.T) {
	deps := newBookingDeps()

	rec := doRequest(t, deps.router(), http.MethodPost, "/bookings", validBooking)

	assertStatus(t, rec, http.StatusCreated)
	if loc := rec.Header().Get("Location"); loc != "/bookings/77" {
		t.Errorf("got Location %q, want /bookings/77", loc)
	}

	in := deps.sqs.input
	if in == nil {
		t.Fatal("no expiry message was sent")
	}
	// The handler no longer decides the delay: it must arrive at SQS exactly
	// as configured in the QueueService.
	if in.DelaySeconds != testQueueDelaySeconds {
		t.Errorf("got delay %d, want the configured %d", in.DelaySeconds, testQueueDelaySeconds)
	}
	var msg service.Message
	if err := json.Unmarshal([]byte(*in.MessageBody), &msg); err != nil {
		t.Fatalf("message body is not valid JSON: %v", err)
	}
	if msg.Type != "booking" || msg.Payload["bookingId"] != float64(77) {
		t.Errorf("got message %+v, want type booking for booking 77", msg)
	}
}

func TestCreateBookingHandlerErrors(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*bookingDeps)
		body  any
		want  *APIError
	}{
		{"seat already booked", func(d *bookingDeps) { d.bookings.createErr = domain.ErrSeatAlreadyBooked }, validBooking, ErrSeatAlreadyBooked},
		{"unknown seat", func(*bookingDeps) {}, CreateBookingDTO{EventID: 1, Seats: []string{"ZZ"}}, ErrSeatNotFound},
		{"event not found", func(d *bookingDeps) { d.events.event = nil }, validBooking, ErrEventNotFound},
		{"user not found", func(d *bookingDeps) { d.users.existing = nil }, validBooking, ErrUserNotFound},
		{"queue unavailable", func(d *bookingDeps) { d.sqs.err = errors.New("sqs down") }, validBooking, ErrInternalServer},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps := newBookingDeps()
			tt.setup(deps)

			rec := doRequest(t, deps.router(), http.MethodPost, "/bookings", tt.body)

			assertProblem(t, rec, tt.want)
		})
	}

	t.Run("no seats fails validation", func(t *testing.T) {
		rec := doRequest(t, newBookingDeps().router(), http.MethodPost, "/bookings", CreateBookingDTO{EventID: 1})
		assertStatus(t, rec, http.StatusBadRequest)
	})
}

func TestCreateBookingHandlerUsesUserFromToken(t *testing.T) {
	deps := newBookingDeps()
	deps.claims = userClaims(5)

	body := map[string]any{"userId": 99, "eventId": 1, "seats": []string{"SA0"}}
	rec := doRequest(t, deps.router(), http.MethodPost, "/bookings", body)

	assertStatus(t, rec, http.StatusCreated)
	if got := deps.bookings.created.UserID; got != 5 {
		t.Errorf("got booking for user %d, want 5 (the token's user, not the body's 99)", got)
	}
}

func TestCreateBookingHandlerRejectsClientToken(t *testing.T) {
	deps := newBookingDeps()
	deps.claims = &auth.CustomClaims{TokenType: auth.Client, Scopes: []string{"bookings:reserve"}}

	rec := doRequest(t, deps.router(), http.MethodPost, "/bookings", validBooking)

	assertProblem(t, rec, ErrForbidden)
}

func TestGetBookingHandlerOwnership(t *testing.T) {
	tests := []struct {
		name   string
		claims *auth.CustomClaims
		want   int
	}{
		{"owner", userClaims(1, domain.RoleUser), http.StatusOK},
		{"another user", userClaims(2, domain.RoleUser), http.StatusNotFound},
		{"admin", userClaims(3, domain.RoleAdmin), http.StatusOK},
		{"client token", &auth.CustomClaims{TokenType: auth.Client}, http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps := newBookingDeps()
			deps.claims = tt.claims
			deps.bookings.booking = &domain.Booking{UserID: 1, BookingStatus: domain.Pending}

			rec := doRequest(t, deps.router(), http.MethodGet, "/bookings/1", nil)

			assertStatus(t, rec, tt.want)
			if tt.want == http.StatusNotFound {
				assertProblem(t, rec, ErrBookingNotFound)
			}
		})
	}
}

func TestGetBookingHandler(t *testing.T) {
	deps := newBookingDeps()
	deps.bookings.booking = &domain.Booking{UserID: 1, BookingStatus: domain.Pending}

	assertProblem(t, doRequest(t, deps.router(), http.MethodGet, "/bookings/abc", nil), ErrBookingNotFound)

	deps.bookings.booking = nil
	assertProblem(t, doRequest(t, deps.router(), http.MethodGet, "/bookings/1", nil), ErrBookingNotFound)
}

func TestBookingHandlersFailClosedWithoutClaims(t *testing.T) {
	deps := newBookingDeps()
	deps.claims = nil
	deps.bookings.booking = &domain.Booking{UserID: 0, BookingStatus: domain.Pending}

	assertProblem(t, doRequest(t, deps.router(), http.MethodGet, "/bookings/1", nil), ErrInternalServer)
	assertProblem(t, doRequest(t, deps.router(), http.MethodPost, "/bookings", validBooking), ErrInternalServer)
	if deps.bookings.created != nil {
		t.Error("a booking was created without an authenticated caller")
	}
}

func TestConfirmAndRejectBookingHandler(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		from       domain.BookingStatus
		wantStatus int
		wantSaved  domain.BookingStatus
	}{
		{"confirm pending", "/bookings/1/confirm", domain.Pending, http.StatusNoContent, domain.Confirmed},
		{"reject pending", "/bookings/1/reject", domain.Pending, http.StatusNoContent, domain.Rejected},
		{"confirm already confirmed", "/bookings/1/confirm", domain.Confirmed, http.StatusConflict, ""},
		{"confirm expired", "/bookings/1/confirm", domain.Expired, http.StatusConflict, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps := newBookingDeps()
			deps.bookings.booking = &domain.Booking{BookingStatus: tt.from}

			rec := doRequest(t, deps.router(), http.MethodPost, tt.path, nil)

			assertStatus(t, rec, tt.wantStatus)
			if tt.wantSaved != "" && (deps.bookings.updated == nil || deps.bookings.updated.BookingStatus != tt.wantSaved) {
				t.Errorf("got saved %+v, want status %q", deps.bookings.updated, tt.wantSaved)
			}
		})
	}

	t.Run("invalid id", func(t *testing.T) {
		assertProblem(t, doRequest(t, newBookingDeps().router(), http.MethodPost, "/bookings/x/confirm", nil), ErrBookingNotFound)
	})
}
