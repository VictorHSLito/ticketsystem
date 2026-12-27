package service

import (
	"errors"
	"testing"

	"github.com/victorhslito/ticketsystem/internal/domain"
)

func TestUpdateBookingRequestsTransition(t *testing.T) {
	tests := []struct {
		name string
		to   domain.BookingStatus
		want pendingStatusCall
	}{
		{"confirm keeps seats", domain.Confirmed, pendingStatusCall{bookingID: 3, status: domain.Confirmed, releaseSeats: false}},
		{"reject releases seats", domain.Rejected, pendingStatusCall{bookingID: 3, status: domain.Rejected, releaseSeats: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bookings := &pendingStatusStub{}
			svc := NewUpdateBookingStatusService(bookings, discardLogger())

			if err := svc.UpdateBooking(3, tt.to); err != nil {
				t.Fatalf("got error %v, want nil", err)
			}
			if len(bookings.calls) != 1 || bookings.calls[0] != tt.want {
				t.Errorf("got calls %+v, want [%+v]", bookings.calls, tt.want)
			}
		})
	}
}

func TestUpdateBookingPropagatesErrors(t *testing.T) {
	errDB := errors.New("db down")

	for _, wantErr := range []error{domain.ErrBookingInvalidState, domain.ErrBookingNotFound, errDB} {
		t.Run(wantErr.Error(), func(t *testing.T) {
			svc := NewUpdateBookingStatusService(&pendingStatusStub{err: wantErr}, discardLogger())

			if err := svc.UpdateBooking(1, domain.Confirmed); !errors.Is(err, wantErr) {
				t.Errorf("got error %v, want %v", err, wantErr)
			}
		})
	}
}
