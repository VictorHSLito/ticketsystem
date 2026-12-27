package service

import (
	"errors"
	"testing"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

func bookingMessage(payload map[string]any) *Message {
	return &Message{Type: bookingMessageType, Payload: payload}
}

func TestHandleMessageRejectsInvalidMessages(t *testing.T) {
	tests := []struct {
		name    string
		msg     *Message
		wantErr error
	}{
		{"unknown type", &Message{Type: "payment", Payload: map[string]any{"bookingId": float64(1)}}, ErrUnsupportedMessageType},
		{"missing bookingId", bookingMessage(map[string]any{}), ErrInvalidBookingID},
		{"bookingId as string", bookingMessage(map[string]any{"bookingId": "1"}), ErrInvalidBookingID},
		{"nil payload", bookingMessage(nil), ErrInvalidBookingID},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bookings := &pendingStatusStub{}
			svc := NewExpireBookingService(bookings, discardLogger())

			err := svc.HandleMessage(t.Context(), tt.msg)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
			if len(bookings.calls) != 0 {
				t.Error("an invalid message must not touch any booking")
			}
		})
	}
}

func TestHandleMessageExpiresBookingAndReleasesSeatsAtomically(t *testing.T) {
	bookings := &pendingStatusStub{}
	svc := NewExpireBookingService(bookings, discardLogger())

	err := svc.HandleMessage(t.Context(), bookingMessage(map[string]any{"bookingId": float64(7)}))
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	want := []pendingStatusCall{{bookingID: 7, status: domain.Expired, releaseSeats: true}}
	if len(bookings.calls) != 1 || bookings.calls[0] != want[0] {
		t.Errorf("got calls %+v, want %+v", bookings.calls, want)
	}
}

func TestHandleMessageNotPendingIsNoop(t *testing.T) {
	bookings := &pendingStatusStub{err: domain.ErrBookingInvalidState}
	svc := NewExpireBookingService(bookings, discardLogger())

	err := svc.HandleMessage(t.Context(), bookingMessage(map[string]any{"bookingId": float64(1)}))
	if err != nil {
		t.Errorf("got error %v, want nil: a non-pending booking must not be retried", err)
	}
}

func TestHandleMessageUnknownBookingIsNotRetried(t *testing.T) {
	svc := NewExpireBookingService(&pendingStatusStub{err: domain.ErrBookingNotFound}, discardLogger())

	if err := svc.HandleMessage(t.Context(), bookingMessage(map[string]any{"bookingId": float64(1)})); err != nil {
		t.Errorf("got error %v, want nil", err)
	}
}

// Regression test for the old bug where every error was swallowed. A
// TEMPORARY failure must come back as an error so the Consumer keeps the
// message and SQS redelivers it. Otherwise the booking stays PENDING with
// its seats locked forever.
func TestHandleMessageReturnsErrorOnTransientFailure(t *testing.T) {
	errDB := errors.New("connection refused")
	svc := NewExpireBookingService(&pendingStatusStub{err: errDB}, discardLogger())

	err := svc.HandleMessage(t.Context(), bookingMessage(map[string]any{"bookingId": float64(1)}))

	if !errors.Is(err, errDB) {
		t.Errorf("got error %v, want it to wrap %v so the message is retried", err, errDB)
	}
}
