//go:build integration

package aws_test

import (
	"context"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	appaws "github.com/victorhslito/ticketsystem/internal/aws"
	"github.com/victorhslito/ticketsystem/internal/testutil"
)

var sqsClient *sqs.Client

func TestMain(m *testing.M) {
	client, terminate, err := testutil.StartLocalStack(context.Background())
	if err != nil {
		log.Fatalf("failed to start localstack: %v", err)
	}
	sqsClient = client

	code := m.Run()

	terminate()
	os.Exit(code)
}

// The attributes are asserted against what SQS (LocalStack) reports back,
// not against the input struct, so this proves the queue really got them.
func TestQueueManagerCreateStandardQueueAppliesAttributes(t *testing.T) {
	ctx := t.Context()
	manager := appaws.NewQueueManager(sqsClient)
	name := testutil.UniqueQueueName(t)

	queueURL, err := manager.CreateStandardQueue(ctx, name, 45, 3600)
	if err != nil {
		t.Fatalf("got error %v, want nil", err)
	}
	if !strings.HasSuffix(queueURL, "/"+name) {
		t.Errorf("got queue URL %q, want it to end with %q", queueURL, "/"+name)
	}

	attrs, err := sqsClient.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl:       aws.String(queueURL),
		AttributeNames: []types.QueueAttributeName{types.QueueAttributeNameAll},
	})
	if err != nil {
		t.Fatalf("failed to read queue attributes: %v", err)
	}

	want := map[string]string{
		"VisibilityTimeout":             "45",
		"MessageRetentionPeriod":        "3600",
		"ReceiveMessageWaitTimeSeconds": "20",
	}
	for key, value := range want {
		if attrs.Attributes[key] != value {
			t.Errorf("got attribute %s=%q, want %q", key, attrs.Attributes[key], value)
		}
	}
}

// The application finds its queue with GetQueueUrl at startup (setup.go),
// so it must return the same URL CreateQueue gave back.
func TestQueueManagerGetQueueUrl(t *testing.T) {
	ctx := t.Context()
	manager := appaws.NewQueueManager(sqsClient)
	name := testutil.UniqueQueueName(t)

	createdURL, err := manager.CreateStandardQueue(ctx, name, 30, 3600)
	if err != nil {
		t.Fatalf("failed to create queue: %v", err)
	}

	t.Run("existing queue", func(t *testing.T) {
		got, err := manager.GetQueueUrl(ctx, name)
		if err != nil {
			t.Fatalf("got error %v, want nil", err)
		}
		if got != createdURL {
			t.Errorf("got URL %q, want %q", got, createdURL)
		}
	})

	// The app has to fail fast at startup when the queue is missing
	// (for example, when start_local.sh wasn't run).
	t.Run("missing queue returns error", func(t *testing.T) {
		_, err := manager.GetQueueUrl(ctx, "queue-that-does-not-exist")
		if err == nil {
			t.Error("got nil error, want an error for a missing queue")
		}
	})
}
