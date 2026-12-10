package handler

import (
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/service"
)

type EventHandler struct {
	events *service.EventService
	logger *slog.Logger
}

type CreateEventDTO struct {
	Name          string        `json:"name" binding:"required"`
	Description   string        `json:"description" binding:"required"`
	EventSettings EventSettings `json:"eventSettings" binding:"required"`
}

type EventsDTO struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description" binding:"required"`
}

type EventSettings struct {
	NumberOfSeats int `json:"numberOfSeats" binding:"required,gte=10"`
}

type SeatDTO struct {
	SeatID     string            `json:"seatId"`
	SeatStatus domain.SeatStatus `json:"seatStatus"`
}

type Pagination struct {
	PageNumber int   `json:"pageNumber"`
	PageSize   int   `json:"pageSize"`
	TotalItems int64 `json:"totalItems"`
	TotalPages int   `json:"totalPages"`
}

func newPagination(page, pageSize int, totalElements int64) Pagination {
	totalPages := 0
	if pageSize > 0 {
		totalPages = int(math.Ceil(float64(totalElements) / float64(pageSize)))
	}
	return Pagination{
		PageNumber: page,
		PageSize:   pageSize,
		TotalItems: totalElements,
		TotalPages: totalPages,
	}
}

func NewEventHandler(s *service.EventService, logger *slog.Logger) *EventHandler {
	return &EventHandler{events: s, logger: logger.With("component", "event_controller")}
}

func (h *EventHandler) CreateEvent(c *gin.Context) {
	var eventDTO CreateEventDTO

	if !BindAndValidate(c, &eventDTO) {
		return
	}

	eventID, err := h.events.CreateEvent(eventDTO.Name, eventDTO.Description, eventDTO.EventSettings.NumberOfSeats)
	if err != nil {
		h.logger.Error("Failed to create event", "error", err)
		c.Error(MapDomainError(err))
		return
	}

	c.Header("Location", "/events/"+strconv.FormatUint(uint64(eventID), 10))

	c.JSON(http.StatusCreated, gin.H{"message": "Event created!"})
}

func (h *EventHandler) ListEvents(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))

	events, totalElements := h.events.ListEvents(page, pageSize)

	eventDTO := make([]EventsDTO, 0, len(events))
	for _, event := range events {
		eventDTO = append(eventDTO, EventsDTO{event.Name, event.Description})
	}

	c.JSON(http.StatusOK, gin.H{
		"data":       eventDTO,
		"pagination": newPagination(page, pageSize, totalElements),
	})
}

func (h *EventHandler) GetByID(c *gin.Context) {
	eventID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		h.logger.Error("Could not parse eventID", "error", err)
		c.Error(ErrEventNotFound)
		return
	}

	event, err := h.events.GetByID(uint(eventID))
	if err != nil {
		h.logger.Error("Failed to fetch event", "error", err)
		c.Error(MapDomainError(err))
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": EventsDTO{event.Name, event.Description}})
}

func (h *EventHandler) ListAllSeats(c *gin.Context) {
	eventID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		h.logger.Error("Could not parse eventID", "error", err)
		c.Error(ErrEventNotFound)
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))

	seats, totalElements := h.events.ListAllSeats(uint(eventID), page, pageSize)

	c.JSON(http.StatusOK, gin.H{
		"data":       seats,
		"pagination": newPagination(page, pageSize, totalElements),
	})
}

func (h *EventHandler) ListSeatsByStatus(c *gin.Context) {
	eventID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		h.logger.Error("Could not parse eventID", "error", err)
		c.Error(ErrEventNotFound)
		return
	}

	status := c.DefaultQuery("seatStatus", string(domain.StatusAvailable))

	seats := h.events.ListSeatsByStatus(uint(eventID), status)

	c.JSON(http.StatusOK, gin.H{
		"data": seats,
	})
}
