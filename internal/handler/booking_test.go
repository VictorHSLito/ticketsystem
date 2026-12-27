package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/service"
)

type bookingDeps struct {
	bookings *bookingRepoStub
	users    *userRepoStub
	events   *eventRepoStub
	sqs      *sqsSenderStub
}

func newBookingDeps() *bookingDeps {
	return &bookingDeps{
		bookings: &bookingRepoStub{},
		users:    &userRepoStub{existing: &domain.User{}},
		events: &eventRepoStub{event: &domain.Event{Seats: []domain.Seat{
			{ID: 1, SeatCode: "SA0", SeatStatus: domain.StatusAvailable},
		}}},
		sqs: &sqsSenderStub{},
	}
}

func (d *bookingDeps) router() *gin.Engine {
	h := NewBookingHandler(
		service.NewBookingService(d.bookings, d.users, d.events),
		service.NewQueueService(d.sqs, "queue-url"),
		service.NewUpdateBookingStatusService(d.bookings, discardLogger()),
		discardLogger(),
	)
	r := newRouter()
	r.POST("/bookings", h.CreateBooking)
	r.GET("/bookings/:id", h.GetByID)
	r.POST("/bookings/:id/confirm", h.ConfirmBooking)
	r.POST("/bookings/:id/reject", h.RejectBooking)
	return r
}

var validBooking = CreateBookingDTO{UserID: 1, EventID: 1, Seats: []string{"SA0"}}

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
	if in.DelaySeconds != bookingPendingVisibilityDelaySeconds {
		t.Errorf("got delay %d, want %d", in.DelaySeconds, bookingPendingVisibilityDelaySeconds)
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
		want  *ApiError
	}{
		{"seat already booked", func(d *bookingDeps) { d.bookings.createErr = domain.ErrSeatAlreadyBooked }, validBooking, ErrSeatAlreadyBooked},
		{"unknown seat", func(*bookingDeps) {}, CreateBookingDTO{UserID: 1, EventID: 1, Seats: []string{"ZZ"}}, ErrSeatNotFound},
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
		rec := doRequest(t, newBookingDeps().router(), http.MethodPost, "/bookings", CreateBookingDTO{UserID: 1, EventID: 1})
		assertStatus(t, rec, http.StatusBadRequest)
	})
}

func TestGetBookingHandler(t *testing.T) {
	deps := newBookingDeps()
	deps.bookings.booking = &domain.Booking{UserID: 1, BookingStatus: domain.Pending}

	assertStatus(t, doRequest(t, deps.router(), http.MethodGet, "/bookings/1", nil), http.StatusOK)
	assertProblem(t, doRequest(t, deps.router(), http.MethodGet, "/bookings/abc", nil), ErrBookingNotFound)

	deps.bookings.booking = nil
	assertProblem(t, doRequest(t, deps.router(), http.MethodGet, "/bookings/1", nil), ErrBookingNotFound)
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
