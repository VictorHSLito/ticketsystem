//go:build integration

package service

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/google/uuid"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/repository"
)

// SendMessage is checked by reading the RAW SQS message with the plain SDK,
// not with our Consumer. If both sides used our code, a bug shared by the
// producer and the consumer (a wrong JSON field name, say) would cancel out
// and go unnoticed.
func TestQueueServiceSendMessageIntegration(t *testing.T) {
	client := integrationSQS(t)
	queueURL := newTestQueue(t, client)
	queue := NewQueueService(client, queueURL)

	msgID, err := queue.SendMessage(t.Context(), &Message{
		Type:    "booking",
		Payload: map[string]any{"bookingId": 7},
	}, 0)
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}

	out, err := client.ReceiveMessage(t.Context(), &sqs.ReceiveMessageInput{
		QueueUrl:              aws.String(queueURL),
		WaitTimeSeconds:       2,
		MessageAttributeNames: []string{"All"},
	})
	if err != nil {
		t.Fatalf("failed to receive: %v", err)
	}
	if len(out.Messages) != 1 {
		t.Fatalf("got %d messages, want 1", len(out.Messages))
	}
	raw := out.Messages[0]

	if *raw.MessageId != msgID {
		t.Errorf("got SQS message id %q, want the one SendMessage returned (%q)", *raw.MessageId, msgID)
	}

	var body map[string]any
	if err := json.Unmarshal([]byte(*raw.Body), &body); err != nil {
		t.Fatalf("body is not valid JSON: %v", err)
	}
	if body["type"] != "booking" {
		t.Errorf("got body type %v, want booking", body["type"])
	}
	payload, _ := body["payload"].(map[string]any)
	if payload["bookingId"] != float64(7) {
		t.Errorf("got payload.bookingId %v, want 7", payload["bookingId"])
	}
	correlationID, _ := body["id"].(string)
	if _, err := uuid.Parse(correlationID); err != nil {
		t.Errorf("got body id %q, want a generated UUID", correlationID)
	}

	if got := *raw.MessageAttributes["MessageType"].StringValue; got != "booking" {
		t.Errorf("got MessageType attribute %q, want booking", got)
	}
	if got := *raw.MessageAttributes["CorrelationId"].StringValue; got != correlationID {
		t.Errorf("got CorrelationId attribute %q, want the body id %q", got, correlationID)
	}
}

// The expiry design depends on DelaySeconds: the booking must NOT be checked
// before the delay ends. This checks that the delay really reaches SQS.
//
// It measures WHEN the message becomes visible, instead of doing an
// "immediate" receive. In SDK v2, WaitTimeSeconds: 0 is the zero value and
// gets omitted, so the queue default (20s long poll) would apply and the
// "immediate" receive would just wait for the delayed message.
func TestQueueServiceSendMessageRespectsDelayIntegration(t *testing.T) {
	const delay = 3 * time.Second
	client := integrationSQS(t)
	queueURL := newTestQueue(t, client)
	queue := NewQueueService(client, queueURL)

	sentAt := time.Now()
	if _, err := queue.SendMessage(t.Context(), &Message{Type: "booking"}, int32(delay.Seconds())); err != nil {
		t.Fatalf("got error %v, want nil", err)
	}

	out, err := client.ReceiveMessage(t.Context(), &sqs.ReceiveMessageInput{QueueUrl: aws.String(queueURL), WaitTimeSeconds: 10})
	if err != nil {
		t.Fatalf("failed to receive: %v", err)
	}
	elapsed := time.Since(sentAt)

	if len(out.Messages) != 1 {
		t.Fatalf("got %d messages, want 1", len(out.Messages))
	}
	// A small tolerance for clock and network jitter.
	if elapsed < delay-500*time.Millisecond {
		t.Errorf("message became visible after %v, want at least %v", elapsed, delay)
	}
}

// Contract: a handler success means "processed", so the message is deleted
// and SQS never delivers it again.
func TestConsumerDeletesMessageAfterHandlerSuccessIntegration(t *testing.T) {
	client := integrationSQS(t)
	queueURL := newTestQueue(t, client)

	var calls atomic.Int32
	var received atomic.Pointer[Message]
	consumer := NewConsumer(client, ConsumerConfig{QueueURL: queueURL, WaitTimeSeconds: 1, WorkerCount: 1}, discardLogger(),
		func(_ context.Context, msg *Message) error {
			received.Store(msg)
			calls.Add(1)
			return nil
		})
	startConsumer(t, consumer)

	if _, err := NewQueueService(client, queueURL).SendMessage(t.Context(), &Message{
		Type:    "booking",
		Payload: map[string]any{"bookingId": 1},
	}, 0); err != nil {
		t.Fatalf("failed to send: %v", err)
	}

	eventually(t, 10*time.Second, "handler was never called", func() bool { return calls.Load() == 1 })
	eventually(t, 10*time.Second, "message was not deleted from the queue", func() bool {
		return queueIsEmpty(t, client, queueURL)
	})

	msg := received.Load()
	if msg.Type != "booking" || msg.ReceiptHandler == "" {
		t.Errorf("got message %+v, want type booking with a receipt handle", msg)
	}
}

// Contract: a handler error means "retry later", so the message must NOT be
// deleted and SQS redelivers it once the visibility timeout ends. That is the
// whole at-least-once guarantee the expiry flow relies on.
func TestConsumerRedeliversMessageAfterHandlerErrorIntegration(t *testing.T) {
	client := integrationSQS(t)
	queueURL := newTestQueue(t, client)

	var calls atomic.Int32
	consumer := NewConsumer(client, ConsumerConfig{
		QueueURL:          queueURL,
		WaitTimeSeconds:   1,
		VisibilityTimeout: 1, // short, so the redelivery happens fast
		WorkerCount:       1,
	}, discardLogger(), func(context.Context, *Message) error {
		calls.Add(1)
		return errors.New("temporary failure")
	})
	startConsumer(t, consumer)

	if _, err := NewQueueService(client, queueURL).SendMessage(t.Context(), &Message{Type: "booking"}, 0); err != nil {
		t.Fatalf("failed to send: %v", err)
	}

	eventually(t, 15*time.Second, "message was not redelivered after a handler error", func() bool {
		return calls.Load() >= 2
	})
}

// End to end, with no HTTP layer: create a booking in Postgres, publish the
// same message the BookingHandler publishes, and let the real Consumer +
// ExpireBookingService process it. This is the only test that covers the
// JSON round trip of bookingId (uint → JSON number → float64 → uint).
func TestBookingExpiresThroughQueueEndToEndIntegration(t *testing.T) {
	db := integrationDB(t)
	client := integrationSQS(t)
	queueURL := newTestQueue(t, client)

	role := domain.Role{Name: domain.RoleUser}
	if err := db.Create(&role).Error; err != nil {
		t.Fatalf("failed to create role: %v", err)
	}
	user := domain.User{Username: "e2e", Email: "e2e@test.com", RoleID: role.ID}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("failed to create user: %v", err)
	}

	userRepo := repository.NewUserRepository(db)
	eventRepo := repository.NewEventRepository(db)
	bookingRepo := repository.NewBookingRepository(db)

	eventID, err := NewEventService(eventRepo).CreateEvent("e2e event", "desc", 10)
	if err != nil {
		t.Fatalf("failed to create event: %v", err)
	}

	booking, err := NewBookingService(bookingRepo, userRepo, eventRepo).CreateBooking(Caller{UserID: user.ID}, eventID, []string{"SA0", "SA1"})
	if err != nil {
		t.Fatalf("failed to create booking: %v", err)
	}

	expirer := NewExpireBookingService(bookingRepo, discardLogger())
	startConsumer(t, NewConsumer(client, ConsumerConfig{QueueURL: queueURL, WaitTimeSeconds: 1, WorkerCount: 1}, discardLogger(), expirer.HandleMessage))

	// Same message shape as BookingHandler.CreateBooking.
	if _, err := NewQueueService(client, queueURL).SendMessage(t.Context(), &Message{
		Type:    bookingMessageType,
		Payload: map[string]any{"bookingId": booking.ID},
	}, 0); err != nil {
		t.Fatalf("failed to send: %v", err)
	}

	eventually(t, 15*time.Second, "booking was not expired", func() bool {
		var b domain.Booking
		return db.First(&b, booking.ID).Error == nil && b.BookingStatus == domain.Expired
	})

	eventually(t, 5*time.Second, "seats were not released", func() bool {
		var booked int64
		db.Model(&domain.Seat{}).Where("event_id = ? AND seat_status = ?", eventID, domain.StatusBooked).Count(&booked)
		return booked == 0
	})
}
