//go:build integration

package testutil

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/localstack"
	appaws "github.com/victorhslito/ticketsystem/internal/aws"
)

// Pinned to 4.0.3: newer LocalStack images require LOCALSTACK_AUTH_TOKEN to
// start.
const defaultLocalStackImage = "localstack/localstack:4.0.3"

const localStackRegion = "sa-east-1"

func StartLocalStack(ctx context.Context) (*sqs.Client, func(), error) {
	image := os.Getenv("LOCALSTACK_IMAGE")
	if image == "" {
		image = defaultLocalStackImage
	}

	env := map[string]string{"SERVICES": "sqs"}
	if token := os.Getenv("LOCALSTACK_AUTH_TOKEN"); token != "" {
		env["LOCALSTACK_AUTH_TOKEN"] = token
	}

	container, err := localstack.Run(ctx, image, testcontainers.WithEnv(env))
	if err != nil {
		if container != nil {
			_ = testcontainers.TerminateContainer(container)
		}
		return nil, nil, fmt.Errorf("start localstack container: %w", err)
	}

	terminate := func() { _ = testcontainers.TerminateContainer(container) }

	endpoint, err := container.PortEndpoint(ctx, "4566/tcp", "http")
	if err != nil {
		terminate()
		return nil, nil, fmt.Errorf("localstack endpoint: %w", err)
	}

	client, err := appaws.NewSQSClient(ctx, &appaws.Config{
		Region:          localStackRegion,
		AccessKeyID:     "test", // LocalStack accepts any credentials
		SecretAccessKey: "test",
		Endpoint:        endpoint,
	})
	if err != nil {
		terminate()
		return nil, nil, fmt.Errorf("create sqs client: %w", err)
	}

	return client, terminate, nil
}

func UniqueQueueName(t *testing.T) string {
	t.Helper()
	return "test-" + uuid.NewString()[:8]
}
