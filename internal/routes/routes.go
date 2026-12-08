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
		events.GET("/", h.ListEvents)
		events.GET("/:id", h.ListEventByID)
		events.POST("/", h.CreateEvent)
		events.GET("/:id/seats", h.ListAllSeats)
		events.GET("/:id/seatStatus", h.ListSeatsByStatus)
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
		booking.POST("/reserve", h.CreateBooking)
		booking.POST("/confirm", h.ConfirmBooking)
		booking.GET("/:id", h.ListBookingByID)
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
	applications.Use(apiMiddleware.RequireScope("application:create"))
	{
		applications.POST("/", h.CreateApplication)
	}
}
