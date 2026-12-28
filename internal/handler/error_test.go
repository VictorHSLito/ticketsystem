package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/domain"
)

func TestMapDomainErrorCoversEverySentinel(t *testing.T) {
	for sentinel, want := range domainErrorMap {
		t.Run(sentinel.Error(), func(t *testing.T) {
			if got := MapDomainError(sentinel); got != want {
				t.Errorf("plain: got %q, want %q", got.Detail, want.Detail)
			}
			wrapped := fmt.Errorf("layer two: %w", fmt.Errorf("layer one: %w", sentinel))
			if got := MapDomainError(wrapped); got != want {
				t.Errorf("wrapped: got %q, want %q", got.Detail, want.Detail)
			}
		})
	}
}

func TestMapDomainErrorUnknownIsInternalServerError(t *testing.T) {
	if got := MapDomainError(errors.New("pq: relation users does not exist")); got != ErrInternalServer {
		t.Errorf("got %+v, want ErrInternalServer", got)
	}
}

func TestMapDomainErrorStatusContract(t *testing.T) {
	tests := []struct {
		err        error
		wantStatus int
	}{
		{domain.ErrUserNotFound, http.StatusNotFound},
		{domain.ErrEventNotFound, http.StatusNotFound},
		{domain.ErrBookingNotFound, http.StatusNotFound},
		{domain.ErrSeatAlreadyBooked, http.StatusConflict},
		{domain.ErrBookingInvalidState, http.StatusConflict},
		{domain.ErrInvalidCredentials, http.StatusBadRequest},
		{domain.ErrApplicationNotFound, http.StatusBadRequest}, // unknown client looks like bad credentials
		{domain.ErrAdminSetupDisabled, http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.err.Error(), func(t *testing.T) {
			if got := MapDomainError(tt.err).Status; got != tt.wantStatus {
				t.Errorf("got status %d, want %d", got, tt.wantStatus)
			}
		})
	}
}

func TestErrorHandler(t *testing.T) {
	r := newRouter()
	r.GET("/api-error", func(c *gin.Context) { c.Error(ErrSeatAlreadyBooked) })
	r.GET("/plain-error", func(c *gin.Context) { c.Error(errors.New("secret internal detail")) })
	r.GET("/ok", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })

	t.Run("APIError becomes a problem response", func(t *testing.T) {
		rec := doRequest(t, r, http.MethodGet, "/api-error", nil)
		p := assertProblem(t, rec, ErrSeatAlreadyBooked)
		if p.Instance != "/api-error" {
			t.Errorf("got instance %q, want the request URI", p.Instance)
		}
	})

	t.Run("plain error becomes 500 without leaking details", func(t *testing.T) {
		rec := doRequest(t, r, http.MethodGet, "/plain-error", nil)
		assertProblem(t, rec, ErrInternalServer)
		if body := rec.Body.String(); strings.Contains(body, "secret internal detail") {
			t.Errorf("response leaked the internal error: %s", body)
		}
	})

	t.Run("no error leaves the response alone", func(t *testing.T) {
		rec := doRequest(t, r, http.MethodGet, "/ok", nil)
		assertStatus(t, rec, http.StatusOK)
	})
}

type bindTarget struct {
	Name   string `json:"name" binding:"required"`
	Email  string `json:"email" binding:"required,email"`
	Code   string `json:"code" binding:"min=3,max=5"`
	Seats  int    `json:"seats" binding:"gte=10"`
	Grant  string `json:"grant" binding:"oneof=a b"`
	Number string `json:"number" binding:"numeric"`
}

func TestBindAndValidate(t *testing.T) {
	r := newRouter()
	r.POST("/bind", func(c *gin.Context) {
		var body bindTarget
		if BindAndValidate(c, &body) {
			c.Status(http.StatusNoContent)
		}
	})

	t.Run("valid body", func(t *testing.T) {
		rec := doRequest(t, r, http.MethodPost, "/bind", bindTarget{Name: "n", Email: "a@b.com", Code: "abcd", Seats: 10, Grant: "a", Number: "1"})
		assertStatus(t, rec, http.StatusNoContent)
	})

	t.Run("malformed JSON", func(t *testing.T) {
		rec := doRequest(t, r, http.MethodPost, "/bind", `{"name": `)
		assertStatus(t, rec, http.StatusBadRequest)
		if p := decode[problem](t, rec); p.Title != "Malformed JSON" {
			t.Errorf("got title %q, want Malformed JSON", p.Title)
		}
	})

	// Each field breaks a different rule, so one request covers every
	// branch of reasonFor, and the client gets ALL the problems at once.
	t.Run("every invalid field is reported with a reason", func(t *testing.T) {
		rec := doRequest(t, r, http.MethodPost, "/bind", map[string]any{
			"email": "not-an-email", "code": "ab", "seats": 1, "grant": "z", "number": "x",
		})
		assertStatus(t, rec, http.StatusBadRequest)

		p := decode[problem](t, rec)
		if p.Title != "Validation Error" {
			t.Errorf("got title %q, want Validation Error", p.Title)
		}
		want := map[string]string{
			"Name":   "This field is required",
			"Email":  "Invalid email format",
			"Code":   "The value is shorter than the minimum of 3",
			"Seats":  "The value should be greater than or equal to 10",
			"Grant":  "The value must be one of: a b",
			"Number": "Failed on rule: numeric",
		}
		got := map[string]string{}
		for _, ip := range p.InvalidParams {
			got[ip.Name] = ip.Reason
		}
		for field, reason := range want {
			if got[field] != reason {
				t.Errorf("field %s: got reason %q, want %q", field, got[field], reason)
			}
		}
	})

	t.Run("max rule", func(t *testing.T) {
		rec := doRequest(t, r, http.MethodPost, "/bind", bindTarget{Name: "n", Email: "a@b.com", Code: "toolong", Seats: 10, Grant: "a", Number: "1"})
		p := decode[problem](t, rec)
		if len(p.InvalidParams) != 1 || p.InvalidParams[0].Reason != "The value is longer than the maximum of 5" {
			t.Errorf("got %+v, want one max violation", p.InvalidParams)
		}
	})
}
