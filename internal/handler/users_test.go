package handler

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/service"
)

func newUserRouter(repo *userRepoStub) *gin.Engine {
	r := newRouter()
	r.POST("/users", NewUserHandler(service.NewUserService(repo, repo, discardLogger()), discardLogger()).CreateUser)
	return r
}

func TestCreateUserHandler(t *testing.T) {
	valid := CreateUserDTO{Username: "bob", Email: "bob@test.com", Password: "password123"}

	t.Run("created", func(t *testing.T) {
		rec := doRequest(t, newUserRouter(&userRepoStub{}), http.MethodPost, "/users", valid)
		assertStatus(t, rec, http.StatusCreated)
		if loc := rec.Header().Get("Location"); loc != "/users/21" {
			t.Errorf("got Location %q, want /users/21", loc)
		}
	})

	t.Run("duplicated email", func(t *testing.T) {
		rec := doRequest(t, newUserRouter(&userRepoStub{existing: &domain.User{}}), http.MethodPost, "/users", valid)
		assertProblem(t, rec, ErrUserAlreadyExists)
	})

	t.Run("invalid body", func(t *testing.T) {
		rec := doRequest(t, newUserRouter(&userRepoStub{}), http.MethodPost, "/users", CreateUserDTO{Username: "b", Email: "x", Password: "short"})
		assertStatus(t, rec, http.StatusBadRequest)
		if p := decode[problem](t, rec); len(p.InvalidParams) != 3 {
			t.Errorf("got %d invalid params, want 3 (username, email, password)", len(p.InvalidParams))
		}
	})
}

// Regression test: "max=72" counts characters, but bcrypt's limit is 72 BYTES.
// The boundary rows show the rule is about bytes, not characters.
func TestCreateUserHandlerPasswordByteLimit(t *testing.T) {
	tests := []struct {
		name     string
		password string
		want     int
	}{
		{"72 ASCII bytes is accepted", strings.Repeat("a", 72), http.StatusCreated},
		{"36 two-byte runes (72 bytes) is accepted", strings.Repeat("é", 36), http.StatusCreated},
		{"40 two-byte runes (80 bytes) is rejected", strings.Repeat("é", 40), http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := CreateUserDTO{Username: "bob", Email: "bob@test.com", Password: tt.password}

			rec := doRequest(t, newUserRouter(&userRepoStub{}), http.MethodPost, "/users", body)

			if tt.want == http.StatusBadRequest {
				assertProblem(t, rec, ErrPasswordTooLong)
				return
			}
			assertStatus(t, rec, tt.want)
		})
	}
}
