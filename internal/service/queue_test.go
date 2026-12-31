package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/google/uuid"
)

// fakeSender stands in for *sqs.Client. It records the input so the test can
// check exactly what would be sent over the wire.
type fakeSender struct {
	input *sqs.SendMessageInput
	err   error
}

func (f *fakeSender) SendMessage(_ context.Context, in *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	f.input = in
	if f.err != nil {
		return nil, f.err
	}
	return &sqs.SendMessageOutput{MessageId: aws.String("sqs-msg-1")}, nil
}

func TestQueueServiceSendMessageBuildsRequest(t *testing.T) {
	// Arrange
	sender := &fakeSender{}
	svc := NewQueueService(sender, "http://queue/url", 10)
	msg := &Message{Type: "booking", Payload: map[string]any{"bookingId": 3}}
	before := time.Now().UTC()

	// Act
	id, err := svc.SendMessage(t.Context(), msg)
	// Assert
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if id != "sqs-msg-1" {
		t.Errorf("got id %q, want the SQS message id", id)
	}

	in := sender.input
	if *in.QueueUrl != "http://queue/url" {
		t.Errorf("got queue url %q", *in.QueueUrl)
	}
	// The delay is configuration of the service (SQS_DELAY_SECONDS_MESSAGE),
	// so it must be the one given to NewQueueService.
	if in.DelaySeconds != 10 {
		t.Errorf("got delay %d, want the configured 10", in.DelaySeconds)
	}

	// The service fills in the ID and timestamp when they're missing.
	if _, err := uuid.Parse(msg.ID); err != nil {
		t.Errorf("got message id %q, want a generated UUID", msg.ID)
	}
	if msg.Timestamp.Before(before) {
		t.Errorf("got timestamp %v, want now", msg.Timestamp)
	}

	// The body has to decode back into the same Message the consumer expects.
	var decoded Message
	if err := json.Unmarshal([]byte(*in.MessageBody), &decoded); err != nil {
		t.Fatalf("body is not valid JSON: %v", err)
	}
	if decoded.ID != msg.ID || decoded.Type != "booking" || decoded.Payload["bookingId"] != float64(3) {
		t.Errorf("got decoded body %+v, want it to match the sent message", decoded)
	}

	if got := *in.MessageAttributes["MessageType"].StringValue; got != "booking" {
		t.Errorf("got MessageType attribute %q, want booking", got)
	}
	if got := *in.MessageAttributes["CorrelationId"].StringValue; got != msg.ID {
		t.Errorf("got CorrelationId attribute %q, want %q", got, msg.ID)
	}
}

// A caller-provided id is kept: it's what allows tracing one message
// across services (correlation id).
func TestQueueServiceSendMessageKeepsExistingID(t *testing.T) {
	svc := NewQueueService(&fakeSender{}, "url", 0)
	msg := &Message{ID: "my-id", Type: "booking"}

	if _, err := svc.SendMessage(t.Context(), msg); err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if msg.ID != "my-id" {
		t.Errorf("got id %q, want my-id", msg.ID)
	}
}

func TestQueueServiceSendMessageErrors(t *testing.T) {
	t.Run("sqs failure is wrapped", func(t *testing.T) {
		errSQS := errors.New("throttled")
		_, err := NewQueueService(&fakeSender{err: errSQS}, "url", 0).SendMessage(t.Context(), &Message{})
		if !errors.Is(err, errSQS) {
			t.Errorf("got error %v, want it to wrap %v", err, errSQS)
		}
	})

	// A payload json can't encode (a channel) must fail BEFORE calling SQS.
	t.Run("unmarshalable payload", func(t *testing.T) {
		sender := &fakeSender{}
		_, err := NewQueueService(sender, "url", 0).SendMessage(t.Context(), &Message{Payload: map[string]any{"bad": make(chan int)}})
		if err == nil {
			t.Error("got nil error, want a marshaling error")
		}
		if sender.input != nil {
			t.Error("SQS was called with a message that could not be encoded")
		}
	})
}
