package controllers

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/service"
)

type BookingController struct {
	bookingService             *service.BookingService
	queueService               *service.QueueService
	updateBookingStatusService *service.UpdateBookingStatusService
	logger                     *slog.Logger
}

type CreateBookingDTO struct {
	UserID  uint     `json:"userId" binding:"required"`
	EventID uint     `json:"eventId" binding:"required"`
	Seats   []string `json:"seats" binding:"required"`
}

type ConfirmBookingDTO struct {
	BookingID uint `json:"bookingId" binding:"required"`
}

type RejectBookingDTO struct {
	BookingID uint `json:"bookingId" binding:"required"`
}

func NewBookingController(
	bookingService *service.BookingService,
	queueService *service.QueueService,
	updateBookingStatusService *service.UpdateBookingStatusService,
	logger *slog.Logger,
) *BookingController {
	return &BookingController{bookingService: bookingService, queueService: queueService, updateBookingStatusService: updateBookingStatusService, logger: logger.With("component", "booking_handler")}
}

func (h *BookingController) CreateBooking(c *gin.Context) {
	var bookingDTO CreateBookingDTO

	if !BindAndValidate(c, &bookingDTO) {
		return
	}

	booking, err := h.bookingService.CreateBooking(bookingDTO.UserID, bookingDTO.EventID, bookingDTO.Seats)

	if err != nil && errors.Is(err, domain.ErrSeatAlreadyBooked) {
		c.Error(ErrSeatAlreadyBooked)
		return
	}

	if err != nil && errors.Is(err, domain.ErrSeatNotFound) {
		c.Error(ErrSeatNotFound)
		return
	}

	if err != nil && errors.Is(err, domain.ErrUserNotFound) {
		c.Error(ErrUserNotFound)
		return
	}

	if err != nil && errors.Is(err, domain.ErrEventNotFound) {
		c.Error(ErrEventNotFound)
		return
	}

	if err != nil {
		h.logger.Error("Failed to process booking", "error", err)
		c.Error(ErrInternalServer)
		return
	}

	_, err = h.queueService.SendMessage(c.Request.Context(), &service.Message{Payload: map[string]any{
		"bookingId": booking.ID,
	}, Type: "booking"}, 10)
	if err != nil {
		h.logger.Error("Failed to send message", "error", err)
		c.Error(ErrInternalServer)
		return
	}

	c.Header("Location", "/booking/"+strconv.FormatUint(uint64(booking.ID), 10))
	c.JSON(http.StatusCreated, gin.H{
		"message":   "Booking created successfully!",
		"bookingId": booking.ID,
	})
}

func (h *BookingController) ListBookingByID(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		h.logger.Error("Failed to convert id", "error", err)
		c.Error(ErrInternalServer)
		return
	}

	booking, err := h.bookingService.FindByID(uint(id))

	if err != nil && errors.Is(err, domain.ErrBookingNotFound) {
		c.Error(ErrBookingNotFound)
		return
	}

	if err != nil {
		h.logger.Error("Failed to list bookings", "error", err)
		c.Error(ErrInternalServer)
		return
	}

	c.JSON(http.StatusOK, booking)
}

func (h *BookingController) ConfirmBooking(c *gin.Context) {
	var confirmDTO ConfirmBookingDTO

	if !BindAndValidate(c, &confirmDTO) {
		return
	}

	err := h.updateBookingStatusService.UpdateBooking(confirmDTO.BookingID, domain.Confirmed)

	if err != nil && errors.Is(err, domain.ErrBookingNotFound) {
		c.Error(ErrBookingNotFound)
		return
	}

	if err != nil && errors.Is(err, domain.ErrBookingInvalidState) {
		c.Error(ErrInvalidBookingState)
		return
	}

	if err != nil {
		h.logger.Error("Failed to confirm booking", "error", err)
		c.Error(ErrInternalServer)
		return
	}

	c.JSON(http.StatusNoContent, gin.H{})
}

func (h *BookingController) RejectBooking(c *gin.Context) {
	var rejectDTO RejectBookingDTO

	if !BindAndValidate(c, &rejectDTO) {
		return
	}

	err := h.updateBookingStatusService.UpdateBooking(rejectDTO.BookingID, domain.Rejected)

	if err != nil && errors.Is(err, domain.ErrBookingNotFound) {
		c.Error(ErrBookingNotFound)
		return
	}

	if err != nil && errors.Is(err, domain.ErrBookingInvalidState) {
		c.Error(ErrInvalidBookingState)
		return
	}

	if err != nil {
		h.logger.Error("Failed to confirm booking", "error", err)
		c.Error(ErrInternalServer)
		return
	}

	c.JSON(http.StatusNoContent, gin.H{})
}
