package handler

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/service"
	"golang.org/x/crypto/bcrypt"
)

func TestCreateAdminHandler(t *testing.T) {
	newAdminRouter := func(repo *userRepoStub) *gin.Engine {
		r := newRouter()
		r.POST("/setup-admin", NewAdminHandler(service.NewAdminService(repo, repo), discardLogger()).CreateAdmin)
		return r
	}
	valid := CreateAdminRequestDTO{Username: "root", Password: "password123", Email: "root@test.com"}

	t.Run("first admin is created", func(t *testing.T) {
		rec := doRequest(t, newAdminRouter(&userRepoStub{count: 0}), http.MethodPost, "/setup-admin", valid)
		assertStatus(t, rec, http.StatusCreated)
	})

	t.Run("disabled once users exist", func(t *testing.T) {
		rec := doRequest(t, newAdminRouter(&userRepoStub{count: 3}), http.MethodPost, "/setup-admin", valid)
		assertProblem(t, rec, ErrAdminSetupDisabled)
	})

	t.Run("invalid body", func(t *testing.T) {
		rec := doRequest(t, newAdminRouter(&userRepoStub{}), http.MethodPost, "/setup-admin", map[string]string{"username": "root"})
		assertStatus(t, rec, http.StatusBadRequest)
	})
}

func TestCreateApplicationHandler(t *testing.T) {
	newAppRouter := func(repo *appRepoStub) *gin.Engine {
		r := newRouter()
		r.POST("/apps", NewApplicationHandler(service.NewApplicationService(repo, repo, discardLogger()), discardLogger()).CreateApplication)
		return r
	}
	scopes := []domain.Scope{{Name: "bookings:confirm"}}

	t.Run("created returns the plain secret once", func(t *testing.T) {
		rec := doRequest(t, newAppRouter(&appRepoStub{scopes: scopes}), http.MethodPost, "/apps", CreateAppDTO{Name: "pay", Scopes: []string{"bookings:confirm"}})

		assertStatus(t, rec, http.StatusCreated)
		if loc := rec.Header().Get("Location"); loc != "/apps/8" {
			t.Errorf("got Location %q, want /apps/8", loc)
		}
		body := decode[CreateAppResponseDTO](t, rec)
		if body.ClientID == "" || body.ClientSecret == "" || body.Name != "pay" {
			t.Errorf("got %+v, want name, client id and client secret", body)
		}
	})

	t.Run("unknown scope", func(t *testing.T) {
		rec := doRequest(t, newAppRouter(&appRepoStub{scopes: nil}), http.MethodPost, "/apps", CreateAppDTO{Name: "pay", Scopes: []string{"nope"}})
		assertProblem(t, rec, ErrInvalidScopes)
	})

	t.Run("duplicated name", func(t *testing.T) {
		rec := doRequest(t, newAppRouter(&appRepoStub{scopes: scopes, createErr: domain.ErrApplicationAlreadyExists}), http.MethodPost, "/apps", CreateAppDTO{Name: "pay", Scopes: []string{"bookings:confirm"}})
		assertProblem(t, rec, ErrAppAlreadyExists)
	})

	t.Run("empty scopes rejected by validation", func(t *testing.T) {
		rec := doRequest(t, newAppRouter(&appRepoStub{}), http.MethodPost, "/apps", CreateAppDTO{Name: "pay", Scopes: []string{}})
		assertStatus(t, rec, http.StatusBadRequest)
	})
}

func TestGenerateTokenHandler(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	hash := func(s string) string {
		h, _ := bcrypt.GenerateFromPassword([]byte(s), bcrypt.MinCost)
		return string(h)
	}

	users := &userRepoStub{authUser: &domain.User{Username: "alice", Password: hash("password123"), Role: domain.Role{Name: "user"}}}
	apps := &appRepoStub{authApp: &domain.Application{ClientID: "c1", ClientSecret: hash("secret")}}
	authSvc := service.NewAuthService(users, apps, key, &key.PublicKey, time.Hour, discardLogger())
	r := newRouter()
	r.POST("/auth/token", NewAuthHandler(authSvc, discardLogger()).GenerateToken)

	tests := []struct {
		name       string
		body       LoginRequestDTO
		wantStatus int
	}{
		{"password grant", LoginRequestDTO{GrantType: GrantPassword, Username: "alice", Password: "password123"}, http.StatusOK},
		{"client credentials grant", LoginRequestDTO{GrantType: GrantClientCredentials, ClientID: "c1", ClientSecret: "secret"}, http.StatusOK},
		{"wrong password", LoginRequestDTO{GrantType: GrantPassword, Username: "alice", Password: "wrong"}, http.StatusBadRequest},
		{"wrong client secret", LoginRequestDTO{GrantType: GrantClientCredentials, ClientID: "c1", ClientSecret: "wrong"}, http.StatusBadRequest},
		{"unknown grant type", LoginRequestDTO{GrantType: "implicit"}, http.StatusBadRequest},
		{"password grant without username", LoginRequestDTO{GrantType: GrantPassword, Password: "password123"}, http.StatusBadRequest},
		{"client grant without secret", LoginRequestDTO{GrantType: GrantClientCredentials, ClientID: "c1"}, http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, r, http.MethodPost, "/auth/token", tt.body)

			assertStatus(t, rec, tt.wantStatus)
			if tt.wantStatus == http.StatusOK {
				token := decode[service.AccessTokenResponseDTO](t, rec)
				if token.AccessToken == "" || token.ExpiresIn != 3600 {
					t.Errorf("got %+v, want a token valid for 3600s", token)
				}
			}
		})
	}

	// Both credential failures must look identical to the client.
	t.Run("credential errors are indistinguishable", func(t *testing.T) {
		badUser := doRequest(t, r, http.MethodPost, "/auth/token", LoginRequestDTO{GrantType: GrantPassword, Username: "ghost", Password: "x"})
		badPass := doRequest(t, r, http.MethodPost, "/auth/token", LoginRequestDTO{GrantType: GrantPassword, Username: "alice", Password: "x"})
		assertProblem(t, badUser, ErrInvalidCredentials)
		assertProblem(t, badPass, ErrInvalidCredentials)
	})
}
