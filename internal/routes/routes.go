package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/handler"
	"github.com/victorhslito/ticketsystem/internal/middlewares"
)

func RegisterEventsGroup(
	rg *gin.Engine,
	h *handler.EventHandler,
	apiMiddleware *middlewares.APIMiddleware,
) {
	events := rg.Group("/events")
	events.Use(apiMiddleware.AuthMiddleware())
	{
		events.GET("", apiMiddleware.RequireScope("events:list"), h.ListEvents)
		events.POST("", apiMiddleware.RequireScope("events:create"), h.CreateEvent)
		events.GET("/:id", apiMiddleware.RequireScope("events:read"), h.GetByID)
		events.GET("/:id/seats", apiMiddleware.RequireScope("seats:list"), h.ListAllSeats)
		events.GET("/:id/seatStatus", apiMiddleware.RequireScope("seats:list"), h.ListSeatsByStatus)
	}
}

func RegisterUserGroup(rg *gin.Engine, h *handler.UserHandler) {
	users := rg.Group("/users")
	{
		users.POST("", h.CreateUser)
	}
}

func RegisterBookingGroup(
	rg *gin.Engine,
	h *handler.BookingHandler,
	apiMiddleware *middlewares.APIMiddleware,
) {
	bookings := rg.Group("/bookings")
	bookings.Use(apiMiddleware.AuthMiddleware())
	{
		bookings.POST("", apiMiddleware.RequireScope("bookings:reserve"), h.CreateBooking)
		bookings.GET("/:id", apiMiddleware.RequireScope("bookings:read"), h.GetByID)
		bookings.POST("/:id/confirm", apiMiddleware.RequireScope("bookings:confirm"), h.ConfirmBooking)
		bookings.POST("/:id/reject", apiMiddleware.RequireScope("bookings:reject"), h.RejectBooking)
	}
}

func RegisterAuthGroup(rg *gin.Engine, h *handler.AuthHandler) {
	auth := rg.Group("/auth")
	{
		auth.POST("/token", h.GenerateToken)
	}
}

func RegisterAdminGroup(rg *gin.Engine, h *handler.AdminHandler) {
	admin := rg.Group("/setup-admin")
	{
		admin.POST("", h.CreateAdmin)
	}
}

func RegisterApplicationGroup(
	rg *gin.Engine,
	h *handler.ApplicationHandler,
	apiMiddleware *middlewares.APIMiddleware,
) {
	applications := rg.Group("/apps")
	applications.Use(apiMiddleware.AuthMiddleware())
	{
		applications.POST("", apiMiddleware.RequireScope("application:create"), h.CreateApplication)
	}
}
