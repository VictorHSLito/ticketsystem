package handler

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/service"
)

type BookingHandler struct {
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

func NewBookingHandler(
	bookingService *service.BookingService,
	queueService *service.QueueService,
	updateBookingStatusService *service.UpdateBookingStatusService,
	logger *slog.Logger,
) *BookingHandler {
	return &BookingHandler{
		bookingService:             bookingService,
		queueService:               queueService,
		updateBookingStatusService: updateBookingStatusService,
		logger:                     logger.With("component", "booking_handler"),
	}
}

func (h *BookingHandler) CreateBooking(c *gin.Context) {
	var bookingDTO CreateBookingDTO
	if !BindAndValidate(c, &bookingDTO) {
		return
	}

	booking, err := h.bookingService.CreateBooking(bookingDTO.UserID, bookingDTO.EventID, bookingDTO.Seats)
	if err != nil {
		h.logger.Error("Failed to create booking", "error", err)
		c.Error(MapDomainError(err))
		return
	}

	_, err = h.queueService.SendMessage(c.Request.Context(), &service.Message{
		Type: "booking",
		Payload: map[string]any{
			"bookingId": booking.ID,
		},
	}, 10)
	if err != nil {
		h.logger.Error("Failed to send message", "error", err)
		c.Error(ErrInternalServer)
		return
	}

	c.Header("Location", "/bookings/"+strconv.FormatUint(uint64(booking.ID), 10))
	c.JSON(http.StatusCreated, gin.H{
		"message":   "Booking created successfully!",
		"bookingId": booking.ID,
	})
}

func (h *BookingHandler) GetByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		h.logger.Error("Failed to parse booking id", "error", err)
		c.Error(ErrBookingNotFound)
		return
	}

	booking, err := h.bookingService.FindByID(uint(id))
	if err != nil {
		h.logger.Error("Failed to fetch booking", "error", err)
		c.Error(MapDomainError(err))
		return
	}

	c.JSON(http.StatusOK, booking)
}

func (h *BookingHandler) ConfirmBooking(c *gin.Context) {
	var confirmDTO ConfirmBookingDTO
	if !BindAndValidate(c, &confirmDTO) {
		return
	}

	if err := h.updateBookingStatusService.UpdateBooking(confirmDTO.BookingID, domain.Confirmed); err != nil {
		h.logger.Error("Failed to confirm booking", "error", err)
		c.Error(MapDomainError(err))
		return
	}

	c.JSON(http.StatusNoContent, gin.H{})
}

func (h *BookingHandler) RejectBooking(c *gin.Context) {
	var rejectDTO RejectBookingDTO
	if !BindAndValidate(c, &rejectDTO) {
		return
	}

	if err := h.updateBookingStatusService.UpdateBooking(rejectDTO.BookingID, domain.Rejected); err != nil {
		h.logger.Error("Failed to reject booking", "error", err)
		c.Error(MapDomainError(err))
		return
	}

	c.JSON(http.StatusNoContent, gin.H{})
}
