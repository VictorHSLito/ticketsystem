package service

import (
	"crypto/rand"
	"fmt"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type applicationCreator interface {
	Create(application *domain.Application) (*domain.Application, error)
}

type scopeFinder interface {
	FindByNames(names []string) ([]domain.Scope, error)
}

type ApplicationService struct {
	apps   applicationCreator
	scopes scopeFinder
	logger *slog.Logger
}

type CreatedApplication struct {
	ID           uint
	Name         string
	ClientID     string
	ClientSecret string
	Scopes       []string
}

func NewApplicationService(apps applicationCreator, scopes scopeFinder, logger *slog.Logger) *ApplicationService {
	return &ApplicationService{
		apps:   apps,
		scopes: scopes,
		logger: logger.With("component", "application_service"),
	}
}

func (s *ApplicationService) CreateApplication(name string, scopes []string) (*CreatedApplication, error) {
	appScopes, err := s.fetchScopesByName(scopes)
	if err != nil {
		s.logger.Info("Failed to fetch scopes")
		return nil, fmt.Errorf("create application: %w", err)
	}

	clientID := uuid.NewString()
	clientSecret := rand.Text()

	hashedSecret, err := bcrypt.GenerateFromPassword([]byte(clientSecret), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Info("Failed to hash the client secret")
		return nil, fmt.Errorf("create application: hash secret: %w", domain.ErrRoleNotFound)
	}

	application := &domain.Application{
		Name:         name,
		ClientID:     clientID,
		ClientSecret: string(hashedSecret),
		Scopes:       appScopes,
	}

	app, err := s.apps.Create(application)
	if err != nil {
		s.logger.Info("Failed to create application")
		return nil, fmt.Errorf("create application: %w", err)
	}

	scopeNames := make([]string, 0, len(appScopes))
	for _, sc := range appScopes {
		scopeNames = append(scopeNames, sc.Name)
	}

	return &CreatedApplication{
		ID:           app.ID,
		Name:         application.Name,
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Scopes:       scopeNames,
	}, nil
}

func (s *ApplicationService) fetchScopesByName(scopes []string) ([]domain.Scope, error) {
	unique := slices.Clone(scopes)
	slices.Sort(unique)
	unique = slices.Compact(unique)

	found, err := s.scopes.FindByNames(unique)
	if err != nil {
		return nil, err
	}

	if len(found) != len(unique) {
		return nil, domain.ErrInvalidScopes
	}

	return found, nil
}
