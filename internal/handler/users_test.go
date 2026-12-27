package handler

import (
	"net/http"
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
