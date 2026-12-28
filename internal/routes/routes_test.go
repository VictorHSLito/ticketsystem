package routes

import (
	"crypto/rand"
	"crypto/rsa"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/victorhslito/ticketsystem/internal/auth"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/handler"
	"github.com/victorhslito/ticketsystem/internal/middlewares"
	"github.com/victorhslito/ticketsystem/internal/service"
)

func init() { gin.SetMode(gin.TestMode) }

type bookingStub struct{}

func (bookingStub) FindByID(uint) (*domain.Booking, error) {
	return &domain.Booking{UserID: 1, BookingStatus: domain.Pending}, nil
}
func (bookingStub) CreateBookingTx(*domain.Booking, []domain.Ticket, []uint) error { return nil }
func (bookingStub) Update(*domain.Booking) error                                   { return nil }

func newApp(t *testing.T) (*gin.Engine, *rsa.PrivateKey) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	r := gin.New()
	r.Use(handler.ErrorHandler())
	mw := middlewares.NewMiddleware(&key.PublicKey, logger)

	RegisterEventsGroup(r, handler.NewEventHandler(nil, logger), mw)
	RegisterBookingGroup(r, handler.NewBookingHandler(
		service.NewBookingService(bookingStub{}, nil, nil), nil, nil, logger,
	), mw)
	RegisterApplicationGroup(r, handler.NewApplicationHandler(nil, logger), mw)

	return r, key
}

func tokenWithScopes(t *testing.T, key *rsa.PrivateKey, scopes ...string) string {
	t.Helper()
	return userToken(t, key, 0, scopes...)
}

func userToken(t *testing.T, key *rsa.PrivateKey, userID uint, scopes ...string) string {
	t.Helper()
	now := time.Now()
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, &auth.CustomClaims{
		TokenType: auth.User,
		UserID:    userID,
		Scopes:    scopes,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}).SignedString(key)
	if err != nil {
		t.Fatalf("failed to sign: %v", err)
	}
	return token
}

func call(r *gin.Engine, method, path, token string) int {
	req := httptest.NewRequest(method, path, http.NoBody)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Code
}

var protectedRoutes = []struct {
	method, path, scope string
}{
	{http.MethodGet, "/events", "events:list"},
	{http.MethodPost, "/events", "events:create"},
	{http.MethodGet, "/events/1", "events:read"},
	{http.MethodGet, "/events/1/seats", "seats:list"},
	{http.MethodGet, "/events/1/seatStatus", "seats:list"},
	{http.MethodPost, "/bookings", "bookings:reserve"},
	{http.MethodGet, "/bookings/1", "bookings:read"},
	{http.MethodPost, "/bookings/1/confirm", "bookings:confirm"},
	{http.MethodPost, "/bookings/1/reject", "bookings:reject"},
	{http.MethodPost, "/apps", "application:create"},
}

func TestProtectedRoutesRequireToken(t *testing.T) {
	r, _ := newApp(t)

	for _, rt := range protectedRoutes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			if got := call(r, rt.method, rt.path, ""); got != http.StatusUnauthorized {
				t.Errorf("got status %d without a token, want 401", got)
			}
		})
	}
}

func TestProtectedRoutesRequireTheirScope(t *testing.T) {
	r, key := newApp(t)

	allScopes := make([]string, 0, len(protectedRoutes))
	for _, rt := range protectedRoutes {
		allScopes = append(allScopes, rt.scope)
	}

	for _, rt := range protectedRoutes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			others := make([]string, 0, len(allScopes))
			for _, s := range allScopes {
				if s != rt.scope {
					others = append(others, s)
				}
			}

			if got := call(r, rt.method, rt.path, tokenWithScopes(t, key, others...)); got != http.StatusForbidden {
				t.Errorf("got status %d without scope %q, want 403", got, rt.scope)
			}
		})
	}
}

// Regression test: GET /bookings/:id used to have no RequireScope, so any
// valid token (even a payment-gateway client token) could read any booking.
// It now needs "bookings:read". Ownership is checked separately, below.
func TestGetBookingRequiresAScope(t *testing.T) {
	r, key := newApp(t)

	if got := call(r, http.MethodGet, "/bookings/1", tokenWithScopes(t, key)); got != http.StatusForbidden {
		t.Errorf("got status %d for a token with no scopes, want 403", got)
	}
}

// Regression test for the IDOR: having bookings:read is not enough, the
// booking must also be YOURS. Real signed tokens go through the real
// AuthMiddleware, so this checks the whole chain token → claims → Caller →
// service rule. The stub booking belongs to user 1.
func TestGetBookingOnlyForItsOwner(t *testing.T) {
	r, key := newApp(t)

	if got := call(r, http.MethodGet, "/bookings/1", userToken(t, key, 1, "bookings:read")); got != http.StatusOK {
		t.Errorf("owner: got status %d, want 200", got)
	}
	if got := call(r, http.MethodGet, "/bookings/1", userToken(t, key, 2, "bookings:read")); got != http.StatusNotFound {
		t.Errorf("another user: got status %d, want 404", got)
	}
}
