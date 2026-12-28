package handler

import (
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/auth"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/service"
)

func callerFrom(c *gin.Context) (service.Caller, bool) {
	raw, exists := c.Get(auth.ClaimsContextKey)
	claims, ok := raw.(*auth.CustomClaims)
	if !exists || !ok {
		c.Error(ErrInternalServer)
		return service.Caller{}, false
	}

	return service.Caller{
		UserID:   claims.UserID,
		IsAdmin:  slices.Contains(claims.Roles, domain.RoleAdmin),
		IsClient: claims.TokenType == auth.Client,
	}, true
}
