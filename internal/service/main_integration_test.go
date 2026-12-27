//go:build integration

package service

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	appaws "github.com/victorhslito/ticketsystem/internal/aws"
	"github.com/victorhslito/ticketsystem/internal/testutil"
	"gorm.io/gorm"
)

// This package mixes unit tests (most of them) with a few integration tests.
// Containers start LAZILY, the first time an integration test asks for one,
// so `go test -tags integration -run TestEventService` doesn't pay for
// LocalStack + Postgres.

var (
	sqsOnce   sync.Once
	sqsClient *sqs.Client
	sqsErr    error

	pgOnce sync.Once
	pgDB   *gorm.DB
	pgErr  error

	terminateMu sync.Mutex
	terminators []func()
)

func TestMain(m *testing.M) {
	code := m.Run()

	terminateMu.Lock()
	for _, terminate := range terminators {
		terminate()
	}
	terminateMu.Unlock()

	os.Exit(code)
}

func integrationSQS(t *testing.T) *sqs.Client {
	t.Helper()
	sqsOnce.Do(func() {
		var terminate func()
		sqsClient, terminate, sqsErr = testutil.StartLocalStack(context.Background())
		if sqsErr == nil {
			addTerminator(terminate)
		}
	})
	if sqsErr != nil {
		t.Fatalf("failed to start localstack: %v", sqsErr)
	}
	return sqsClient
}

func integrationDB(t *testing.T) *gorm.DB {
	t.Helper()
	pgOnce.Do(func() {
		var terminate func()
		pgDB, terminate, pgErr = testutil.StartPostgres(context.Background())
		if pgErr == nil {
			addTerminator(terminate)
		}
	})
	if pgErr != nil {
		t.Fatalf("failed to start postgres: %v", pgErr)
	}
	testutil.ResetDB(t, pgDB)
	return pgDB
}

func addTerminator(f func()) {
	terminateMu.Lock()
	defer terminateMu.Unlock()
	terminators = append(terminators, f)
}

// newTestQueue creates an isolated queue through the app's own QueueManager.
func newTestQueue(t *testing.T, client *sqs.Client) string {
	t.Helper()

	url, err := appaws.NewQueueManager(client).CreateStandardQueue(t.Context(), testutil.UniqueQueueName(t), 30, 3600)
	if err != nil {
		t.Fatalf("failed to create queue: %v", err)
	}
	return url
}

// startConsumer runs Start in the background and makes sure it stops when
// the test ends, so no goroutine leaks into the next test.
func startConsumer(t *testing.T, consumer *Consumer) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- consumer.Start(ctx) }()

	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			t.Error("consumer did not stop after its context was cancelled")
		}
	})
}

// queueIsEmpty reports whether no message is waiting AND none is in flight.
// A message being processed is "not visible", so checking only
// ApproximateNumberOfMessages would pass before the delete happens.
func queueIsEmpty(t *testing.T, client *sqs.Client, queueURL string) bool {
	t.Helper()

	out, err := client.GetQueueAttributes(t.Context(), &sqs.GetQueueAttributesInput{
		QueueUrl: aws.String(queueURL),
		AttributeNames: []types.QueueAttributeName{
			types.QueueAttributeNameApproximateNumberOfMessages,
			types.QueueAttributeNameApproximateNumberOfMessagesNotVisible,
			types.QueueAttributeNameApproximateNumberOfMessagesDelayed,
		},
	})
	if err != nil {
		t.Fatalf("failed to read queue attributes: %v", err)
	}
	for _, v := range out.Attributes {
		if v != "0" {
			return false
		}
	}
	return true
}
