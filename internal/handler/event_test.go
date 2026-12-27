package handler

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/service"
)

func newEventRouter(repo *eventRepoStub) *gin.Engine {
	h := NewEventHandler(service.NewEventService(repo), discardLogger())
	r := newRouter()
	r.POST("/events", h.CreateEvent)
	r.GET("/events", h.ListEvents)
	r.GET("/events/:id", h.GetByID)
	r.GET("/events/:id/seats", h.ListAllSeats)
	r.GET("/events/:id/seatStatus", h.ListSeatsByStatus)
	return r
}

type listResponse[T any] struct {
	Data       []T        `json:"data"`
	Pagination Pagination `json:"pagination"`
}

func TestCreateEventHandler(t *testing.T) {
	valid := CreateEventDTO{Name: "Show", Description: "desc", EventSettings: EventSettings{NumberOfSeats: 10}}

	t.Run("created", func(t *testing.T) {
		rec := doRequest(t, newEventRouter(&eventRepoStub{}), http.MethodPost, "/events", valid)
		assertStatus(t, rec, http.StatusCreated)
		if loc := rec.Header().Get("Location"); loc != "/events/4" {
			t.Errorf("got Location %q, want /events/4", loc)
		}
	})

	t.Run("fewer than 10 seats", func(t *testing.T) {
		body := valid
		body.EventSettings.NumberOfSeats = 9
		rec := doRequest(t, newEventRouter(&eventRepoStub{}), http.MethodPost, "/events", body)
		assertStatus(t, rec, http.StatusBadRequest)
	})

	t.Run("repository error is mapped", func(t *testing.T) {
		rec := doRequest(t, newEventRouter(&eventRepoStub{createErr: domain.ErrEventAlreadyExists}), http.MethodPost, "/events", valid)
		assertProblem(t, rec, ErrEventAlreadyExists)
	})
}

func TestListEventsHandler(t *testing.T) {
	t.Run("defaults to page 1 size 10", func(t *testing.T) {
		repo := &eventRepoStub{events: []*domain.Event{{Name: "a", Description: "da"}}, total: 1}
		rec := doRequest(t, newEventRouter(repo), http.MethodGet, "/events", nil)

		assertStatus(t, rec, http.StatusOK)
		if repo.listPage != 1 || repo.listPageSize != 10 {
			t.Errorf("got page=%d size=%d, want 1 and 10", repo.listPage, repo.listPageSize)
		}
		body := decode[listResponse[EventsDTO]](t, rec)
		if len(body.Data) != 1 || body.Data[0].Name != "a" {
			t.Errorf("got data %+v", body.Data)
		}
	})

	t.Run("query params and total pages", func(t *testing.T) {
		repo := &eventRepoStub{total: 25}
		rec := doRequest(t, newEventRouter(repo), http.MethodGet, "/events?page=2&pageSize=10", nil)

		body := decode[listResponse[EventsDTO]](t, rec)
		want := Pagination{PageNumber: 2, PageSize: 10, TotalItems: 25, TotalPages: 3}
		if body.Pagination != want {
			t.Errorf("got pagination %+v, want %+v", body.Pagination, want)
		}
		if body.Data == nil {
			t.Error("got data null, want []")
		}
	})
}

func TestNewPagination(t *testing.T) {
	tests := []struct {
		name           string
		page, pageSize int
		total          int64
		wantPages      int
	}{
		{"exact division", 1, 10, 20, 2},
		{"rounds up", 1, 10, 21, 3},
		{"no items", 1, 10, 0, 0},
		{"zero page size avoids division by zero", 1, 0, 50, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := newPagination(tt.page, tt.pageSize, tt.total).TotalPages; got != tt.wantPages {
				t.Errorf("got %d pages, want %d", got, tt.wantPages)
			}
		})
	}
}

func TestGetEventByIDHandler(t *testing.T) {
	tests := []struct {
		name string
		repo *eventRepoStub
		path string
		want int
	}{
		{"found", &eventRepoStub{event: &domain.Event{Name: "Show"}}, "/events/1", http.StatusOK},
		{"not found", &eventRepoStub{}, "/events/1", http.StatusNotFound},
		{"non numeric id", &eventRepoStub{}, "/events/abc", http.StatusNotFound},
		{"negative id", &eventRepoStub{}, "/events/-1", http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, newEventRouter(tt.repo), http.MethodGet, tt.path, nil)
			assertStatus(t, rec, tt.want)
		})
	}
}

func TestListAllSeatsHandler(t *testing.T) {
	repo := &eventRepoStub{seats: []*domain.Seat{{SeatCode: "SA0"}}, total: 1}

	rec := doRequest(t, newEventRouter(repo), http.MethodGet, "/events/1/seats?page=1&pageSize=5", nil)

	assertStatus(t, rec, http.StatusOK)
	body := decode[listResponse[domain.Seat]](t, rec)
	if len(body.Data) != 1 || body.Pagination.PageSize != 5 {
		t.Errorf("got %+v", body)
	}

	if rec := doRequest(t, newEventRouter(repo), http.MethodGet, "/events/x/seats", nil); rec.Code != http.StatusNotFound {
		t.Errorf("invalid id: got status %d, want 404", rec.Code)
	}
}

func TestListSeatsByStatusHandler(t *testing.T) {
	tests := []struct {
		query string
		want  domain.SeatStatus
	}{
		{"", domain.StatusAvailable},
		{"?seatStatus=booked", domain.StatusBooked},
	}

	for _, tt := range tests {
		t.Run("query="+tt.query, func(t *testing.T) {
			repo := &eventRepoStub{}
			rec := doRequest(t, newEventRouter(repo), http.MethodGet, "/events/1/seatStatus"+tt.query, nil)

			assertStatus(t, rec, http.StatusOK)
			if repo.statusArg != tt.want {
				t.Errorf("got status %q passed to repository, want %q", repo.statusArg, tt.want)
			}
		})
	}

	if rec := doRequest(t, newEventRouter(&eventRepoStub{}), http.MethodGet, "/events/x/seatStatus", nil); rec.Code != http.StatusNotFound {
		t.Errorf("invalid id: got status %d, want 404", rec.Code)
	}
}
