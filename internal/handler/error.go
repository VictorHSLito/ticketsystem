package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/victorhslito/ticketsystem/internal/domain"
)

type InvalidParam struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type APIError struct {
	Status        int            `json:"-"`
	Title         string         `json:"title"`
	Type          string         `json:"type"`
	Detail        string         `json:"detail"`
	Instance      string         `json:"instance,omitempty"`
	InvalidParams []InvalidParam `json:"invalid_params,omitempty"`
}

func (e *APIError) Error() string {
	return e.Detail
}

var (
	ErrUserNotFound        = &APIError{Status: http.StatusNotFound, Type: "about:blank", Title: "Not Found", Detail: "User not found!"}
	ErrEventNotFound       = &APIError{Status: http.StatusNotFound, Type: "about:blank", Title: "Not Found", Detail: "Event not found!"}
	ErrEventAlreadyExists  = &APIError{Status: http.StatusBadRequest, Type: "about:blank", Title: "Event Duplicated", Detail: "Event already exists!"}
	ErrBookingNotFound     = &APIError{Status: http.StatusNotFound, Type: "about:blank", Title: "Not Found", Detail: "Booking not found"}
	ErrInvalidBookingState = &APIError{Status: http.StatusConflict, Type: "about:blank", Title: "Conflict", Detail: "Booking is not in a state that can be updated"}
	ErrUserAlreadyExists   = &APIError{Status: http.StatusBadRequest, Type: "about:blank", Title: "User Duplicated", Detail: "User with this data already exists"}
	ErrInternalServer      = &APIError{Status: http.StatusInternalServerError, Type: "about:blank", Title: "Internal Server Error", Detail: "An unexpected error occurred"}
	ErrDuplicatedResource  = &APIError{Status: http.StatusBadRequest, Type: "about:blank", Title: "Bad Request", Detail: "Duplicated resource!"}
	ErrSeatNotFound        = &APIError{Status: http.StatusNotFound, Type: "about:blank", Title: "Not Found", Detail: "Seat not found or not available"}
	ErrSeatAlreadyBooked   = &APIError{Status: http.StatusConflict, Type: "about:blank", Title: "Conflict", Detail: "Seat already booked"}
	ErrAdminSetupDisabled  = &APIError{Status: http.StatusForbidden, Type: "about:blank", Title: "Forbidden Action", Detail: "Admin user already exists"}
	ErrAppAlreadyExists    = &APIError{Status: http.StatusConflict, Type: "about:blank", Title: "Conflict", Detail: "Application with this name already exists"}
	ErrInvalidScopes       = &APIError{Status: http.StatusBadRequest, Type: "about:blank", Title: "Bad Request", Detail: "One or more scopes do not exist"}
	ErrInvalidCredentials  = &APIError{Status: http.StatusBadRequest, Type: "about:blank", Title: "Invalid Credentials", Detail: "One or more credentials are invalid"}
	ErrUnauthorized        = &APIError{Status: http.StatusUnauthorized, Type: "about:blank", Title: "Not Authorized", Detail: "Not authenticated or expired"}
	ErrPasswordTooLong     = &APIError{Status: http.StatusBadRequest, Type: "about:blank", Title: "Bad Request", Detail: "Password must be at most 72 bytes long"}
	ErrForbidden           = &APIError{Status: http.StatusForbidden, Type: "about:blank", Title: "Forbidden", Detail: "You don't have enough permissions to realize this operation"}
)

var domainErrorMap = map[error]*APIError{
	domain.ErrUserNotFound:               ErrUserNotFound,
	domain.ErrUserAlreadyExists:          ErrUserAlreadyExists,
	domain.ErrEventNotFound:              ErrEventNotFound,
	domain.ErrEventAlreadyExists:         ErrEventAlreadyExists,
	domain.ErrBookingNotFound:            ErrBookingNotFound,
	domain.ErrBookingInvalidState:        ErrInvalidBookingState,
	domain.ErrSeatNotFound:               ErrSeatNotFound,
	domain.ErrSeatAlreadyBooked:          ErrSeatAlreadyBooked,
	domain.ErrSeatNotValidOrNotAvailable: ErrSeatNotFound,
	domain.ErrSeatsNotAvailable:          ErrSeatNotFound,
	domain.ErrAdminSetupDisabled:         ErrAdminSetupDisabled,
	domain.ErrApplicationAlreadyExists:   ErrAppAlreadyExists,
	domain.ErrApplicationNotFound:        ErrInvalidCredentials,
	domain.ErrInvalidScopes:              ErrInvalidScopes,
	domain.ErrInvalidCredentials:         ErrInvalidCredentials,
	domain.ErrPasswordTooLong:            ErrPasswordTooLong,
	domain.ErrUserTokenRequired:          ErrForbidden,
}

func MapDomainError(err error) *APIError {
	for sentinel, apiErr := range domainErrorMap {
		if errors.Is(err, sentinel) {
			return apiErr
		}
	}
	return ErrInternalServer
}

func ErrorHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		if len(c.Errors) == 0 {
			return
		}

		err := c.Errors.Last().Err

		if apiError, ok := errors.AsType[*APIError](err); ok {
			c.JSON(apiError.Status, gin.H{
				"type":           apiError.Type,
				"title":          apiError.Title,
				"status":         apiError.Status,
				"detail":         apiError.Detail,
				"instance":       c.Request.RequestURI,
				"invalid_params": apiError.InvalidParams,
			})
			return
		}

		c.JSON(http.StatusInternalServerError, gin.H{
			"type":     "about:blank",
			"title":    ErrInternalServer.Title,
			"status":   http.StatusInternalServerError,
			"detail":   ErrInternalServer.Detail,
			"instance": c.Request.RequestURI,
		})
	}
}

func BindAndValidate(c *gin.Context, obj any) bool {
	err := c.ShouldBindJSON(obj)
	if err == nil {
		return true
	}

	if validationErrs, ok := errors.AsType[validator.ValidationErrors](err); ok {
		invalidParams := make([]InvalidParam, 0, len(validationErrs))
		for _, e := range validationErrs {
			invalidParams = append(invalidParams, InvalidParam{
				Name:   e.Field(),
				Reason: reasonFor(e),
			})
		}

		c.Error(&APIError{
			Status:        http.StatusBadRequest,
			Title:         "Validation Error",
			Type:          "about:blank",
			Detail:        "The request contain invalid fields",
			Instance:      c.Request.RequestURI,
			InvalidParams: invalidParams,
		})
		return false
	}

	c.Error(&APIError{
		Status:   http.StatusBadRequest,
		Type:     "about:blank",
		Title:    "Malformed JSON",
		Detail:   err.Error(),
		Instance: c.Request.RequestURI,
	})
	return false
}

func reasonFor(e validator.FieldError) string {
	switch e.Tag() {
	case "required":
		return "This field is required"
	case "email":
		return "Invalid email format"
	case "gte":
		return "The value should be greater than or equal to " + e.Param()
	case "min":
		return "The value is shorter than the minimum of " + e.Param()
	case "max":
		return "The value is longer than the maximum of " + e.Param()
	case "oneof":
		return "The value must be one of: " + e.Param()
	default:
		return "Failed on rule: " + e.Tag()
	}
}
