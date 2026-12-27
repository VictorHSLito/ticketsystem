package handler

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/service"
)

const bookingPendingVisibilityDelaySeconds int32 = 10

type BookingHandler struct {
	bookingService             *service.BookingService
	queueService               *service.QueueService
	updateBookingStatusService *service.UpdateBookingStatusService
	logger                     *slog.Logger
}

type CreateBookingDTO struct {
	EventID uint     `json:"eventId" binding:"required"`
	Seats   []string `json:"seats" binding:"required,min=1"`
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
	caller, ok := callerFrom(c)
	if !ok {
		return
	}

	var bookingDTO CreateBookingDTO
	if !BindAndValidate(c, &bookingDTO) {
		return
	}

	booking, err := h.bookingService.CreateBooking(caller, bookingDTO.EventID, bookingDTO.Seats)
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
	}, bookingPendingVisibilityDelaySeconds)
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
	caller, ok := callerFrom(c)
	if !ok {
		return
	}

	bookingID, ok := parseBookingID(c)
	if !ok {
		return
	}

	booking, err := h.bookingService.FindByID(bookingID, caller)
	if err != nil {
		h.logger.Error("Failed to fetch booking", "error", err)
		c.Error(MapDomainError(err))
		return
	}

	c.JSON(http.StatusOK, booking)
}

func (h *BookingHandler) ConfirmBooking(c *gin.Context) {
	h.updateStatus(c, domain.Confirmed, "confirm")
}

func (h *BookingHandler) RejectBooking(c *gin.Context) {
	h.updateStatus(c, domain.Rejected, "reject")
}

func (h *BookingHandler) updateStatus(c *gin.Context, status domain.BookingStatus, op string) {
	bookingID, ok := parseBookingID(c)
	if !ok {
		return
	}

	if err := h.updateBookingStatusService.UpdateBooking(bookingID, status); err != nil {
		h.logger.Error("Failed to "+op+" booking", "error", err, "bookingID", bookingID)
		c.Error(MapDomainError(err))
		return
	}

	c.Status(http.StatusNoContent)
}

func parseBookingID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.Error(ErrBookingNotFound)
		return 0, false
	}
	return uint(id), true
}
