package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

type fakeReceiver struct {
	mu         sync.Mutex
	batch      []types.Message
	receiveErr error
	served     bool
	lastInput  *sqs.ReceiveMessageInput
	deleted    []string
}

func (f *fakeReceiver) ReceiveMessage(ctx context.Context, in *sqs.ReceiveMessageInput, _ ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error) {
	f.mu.Lock()
	f.lastInput = in
	if f.receiveErr != nil {
		f.mu.Unlock()
		return nil, f.receiveErr
	}
	if !f.served {
		f.served = true
		batch := f.batch
		f.mu.Unlock()
		return &sqs.ReceiveMessageOutput{Messages: batch}, nil
	}
	f.mu.Unlock()

	<-ctx.Done()
	return nil, ctx.Err()
}

func (f *fakeReceiver) DeleteMessage(_ context.Context, in *sqs.DeleteMessageInput, _ ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, *in.ReceiptHandle)
	return &sqs.DeleteMessageOutput{}, nil
}

func (f *fakeReceiver) deletedHandles() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deleted...)
}

func sqsMessage(id, receipt, body string) types.Message {
	return types.Message{MessageId: aws.String(id), ReceiptHandle: aws.String(receipt), Body: aws.String(body)}
}

// The defaults guard against values SQS rejects (MaxNumberOfMessages must
// be 1..10) and against a zero-worker consumer that would never process.
func TestNewConsumerAppliesDefaults(t *testing.T) {
	tests := []struct {
		name string
		cfg  ConsumerConfig
		want Consumer
	}{
		{"zero config", ConsumerConfig{}, Consumer{maxMessages: 10, visibilityTimeout: 30, waitTimeSeconds: 20, workerCount: 5}},
		{"max messages above SQS limit", ConsumerConfig{MaxMessages: 50}, Consumer{maxMessages: 10, visibilityTimeout: 30, waitTimeSeconds: 20, workerCount: 5}},
		{"custom values kept", ConsumerConfig{MaxMessages: 3, VisibilityTimeout: 60, WaitTimeSeconds: 5, WorkerCount: 2}, Consumer{maxMessages: 3, visibilityTimeout: 60, waitTimeSeconds: 5, workerCount: 2}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewConsumer(&fakeReceiver{}, tt.cfg, discardLogger(), nil)

			if c.maxMessages != tt.want.maxMessages || c.visibilityTimeout != tt.want.visibilityTimeout ||
				c.waitTimeSeconds != tt.want.waitTimeSeconds || c.workerCount != tt.want.workerCount {
				t.Errorf("got max=%d vis=%d wait=%d workers=%d, want max=%d vis=%d wait=%d workers=%d",
					c.maxMessages, c.visibilityTimeout, c.waitTimeSeconds, c.workerCount,
					tt.want.maxMessages, tt.want.visibilityTimeout, tt.want.waitTimeSeconds, tt.want.workerCount)
			}
		})
	}
}

// One malformed message must not poison the batch: it gets skipped and the
// valid ones still come through.
func TestReceiveMessagesSkipsInvalidMessages(t *testing.T) {
	receiver := &fakeReceiver{batch: []types.Message{
		sqsMessage("1", "rh-1", `{"id":"a","type":"booking","payload":{"bookingId":1}}`),
		sqsMessage("2", "rh-2", `not json`),
		{MessageId: aws.String("3"), ReceiptHandle: aws.String("rh-3")}, // nil body
		{MessageId: aws.String("4"), Body: aws.String(`{"id":"d"}`)},    // nil receipt handle
	}}
	c := NewConsumer(receiver, ConsumerConfig{QueueURL: "url", MaxMessages: 5, VisibilityTimeout: 40, WaitTimeSeconds: 7}, discardLogger(), nil)

	msgs, err := c.receiveMessages(t.Context())
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want only the valid one", len(msgs))
	}
	if msgs[0].ID != "a" || msgs[0].ReceiptHandler != "rh-1" {
		t.Errorf("got message %+v, want id a with receipt rh-1", msgs[0])
	}

	// The consumer config has to reach the SQS request.
	in := receiver.lastInput
	if *in.QueueUrl != "url" || in.MaxNumberOfMessages != 5 || in.VisibilityTimeout != 40 || in.WaitTimeSeconds != 7 {
		t.Errorf("got request %+v, want the consumer config", in)
	}
}

func TestReceiveMessagesWrapsError(t *testing.T) {
	errSQS := errors.New("access denied")
	c := NewConsumer(&fakeReceiver{receiveErr: errSQS}, ConsumerConfig{}, discardLogger(), nil)

	if _, err := c.receiveMessages(t.Context()); !errors.Is(err, errSQS) {
		t.Errorf("got error %v, want it to wrap %v", err, errSQS)
	}
}

// The delete rule is the core of at-least-once processing: delete only
// after the handler succeeds.
func TestProcessMessageDeleteRules(t *testing.T) {
	tests := []struct {
		name       string
		handler    Handler
		wantDelete bool
	}{
		{"handler succeeds", func(context.Context, *Message) error { return nil }, true},
		{"handler fails", func(context.Context, *Message) error { return errors.New("boom") }, false},
		{"no handler configured", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			receiver := &fakeReceiver{}
			c := NewConsumer(receiver, ConsumerConfig{}, discardLogger(), tt.handler)

			c.processMessage(t.Context(), &Message{ID: "m", ReceiptHandler: "rh"})

			deleted := len(receiver.deletedHandles()) == 1
			if deleted != tt.wantDelete {
				t.Errorf("deleted = %v, want %v", deleted, tt.wantDelete)
			}
		})
	}
}

// The handler must stop before the visibility timeout ends. Otherwise SQS
// hands the message to another worker while the first one is still on it.
func TestProcessMessageGivesHandlerADeadline(t *testing.T) {
	var remaining time.Duration
	c := NewConsumer(&fakeReceiver{}, ConsumerConfig{VisibilityTimeout: 30}, discardLogger(), func(ctx context.Context, _ *Message) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("handler context has no deadline")
		}
		remaining = time.Until(deadline)
		return nil
	})

	c.processMessage(t.Context(), &Message{ReceiptHandler: "rh"})

	if remaining <= 0 || remaining > 25*time.Second {
		t.Errorf("got %v left for the handler, want at most visibilityTimeout-5s (25s)", remaining)
	}
}

// Start, end to end with the fake: messages get processed, and cancelling
// the context stops every goroutine (Start returns context.Canceled).
func TestConsumerStartProcessesAndStops(t *testing.T) {
	receiver := &fakeReceiver{batch: []types.Message{
		sqsMessage("1", "rh-1", `{"id":"a","type":"booking"}`),
		sqsMessage("2", "rh-2", `{"id":"b","type":"booking"}`),
	}}

	var mu sync.Mutex
	var handled []string
	c := NewConsumer(receiver, ConsumerConfig{WorkerCount: 2}, discardLogger(), func(_ context.Context, m *Message) error {
		mu.Lock()
		defer mu.Unlock()
		handled = append(handled, m.ID)
		return nil
	})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- c.Start(ctx) }()

	eventually(t, 2*time.Second, "messages were not deleted", func() bool { return len(receiver.deletedHandles()) == 2 })

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got Start error %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Start did not return after the context was cancelled")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(handled) != 2 {
		t.Errorf("got %d messages handled, want 2", len(handled))
	}
}
