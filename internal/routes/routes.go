package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/controllers"
	"github.com/victorhslito/ticketsystem/internal/middlewares"
)

func RegisterEventsGroup(
	rg *gin.Engine,
	h *controllers.EventController,
	apiMiddleware *middlewares.ApiMiddleware,
) {
	events := rg.Group("/events")
	events.Use(apiMiddleware.AuthMiddleware())
	{
		events.GET("/", apiMiddleware.RequireScope("events:list"), h.ListEvents)

		events.GET("/:id", apiMiddleware.RequireScope("events:read"), h.ListEventByID)

		events.GET("/:id/seats", apiMiddleware.RequireScope("seats:list"), h.ListAllSeats)
		events.GET("/:id/seatStatus", apiMiddleware.RequireScope("seats:list"), h.ListSeatsByStatus)

		events.POST("/", apiMiddleware.RequireScope("events:create"), h.CreateEvent)
	}
}

func RegisterUserGroup(rg *gin.Engine, h *controllers.UserController) {
	user := rg.Group("/users")
	{
		user.POST("/", h.CreateUser)
	}
}

func RegisterBookingGroup(
	rg *gin.Engine,
	h *controllers.BookingController,
	apiMiddleware *middlewares.ApiMiddleware,
) {
	booking := rg.Group("/booking")
	booking.Use(apiMiddleware.AuthMiddleware())
	{
		booking.GET("/:id", h.ListBookingByID)

		booking.POST("/reserve", apiMiddleware.RequireScope("bookings:reserve"), h.CreateBooking)

		booking.POST("/confirm", apiMiddleware.RequireScope("bookings:confirm"), h.ConfirmBooking)

		booking.POST("/reject", apiMiddleware.RequireScope("bookings:reject"), h.RejectBooking)
	}
}

func RegisterAuthGroup(rg *gin.Engine, h *controllers.AuthController) {
	auth := rg.Group("/auth")
	{
		auth.POST("/token", h.GenerateToken)
	}
}

func RegisterAdminGroup(rg *gin.Engine, h *controllers.AdminController) {
	admin := rg.Group("/setup-admin")
	{
		admin.POST("/", h.CreateAdmin)
	}
}

func RegisterApplicationGroup(
	rg *gin.Engine,
	h *controllers.ApplicationController,
	apiMiddleware *middlewares.ApiMiddleware,
) {
	applications := rg.Group("/apps")
	applications.Use(apiMiddleware.AuthMiddleware())
	{
		applications.POST("/", apiMiddleware.RequireScope("application:create"), h.CreateApplication)
	}
}
