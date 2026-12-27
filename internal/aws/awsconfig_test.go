package aws

import (
	"testing"
)

func TestLoadFromEnv(t *testing.T) {
	t.Setenv("AWS_REGION", "sa-east-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
	t.Setenv("AWS_ENDPOINT", "http://localhost:4566")

	got := LoadFromEnv()

	want := Config{Region: "sa-east-1", AccessKeyID: "key", SecretAccessKey: "secret", Endpoint: "http://localhost:4566"}
	if *got != want {
		t.Errorf("got %+v, want %+v", *got, want)
	}
}

func TestNewSQSClient(t *testing.T) {
	t.Run("custom endpoint and static credentials", func(t *testing.T) {
		cfg := &Config{Region: "sa-east-1", AccessKeyID: "key", SecretAccessKey: "secret", Endpoint: "http://localhost:4566"}

		client, err := NewSQSClient(t.Context(), cfg)
		if err != nil {
			t.Fatalf("got error %v, want nil", err)
		}

		opts := client.Options()
		if opts.Region != "sa-east-1" {
			t.Errorf("got region %q, want %q", opts.Region, "sa-east-1")
		}
		if opts.BaseEndpoint == nil || *opts.BaseEndpoint != "http://localhost:4566" {
			t.Errorf("got endpoint %v, want %q", opts.BaseEndpoint, "http://localhost:4566")
		}

		creds, err := opts.Credentials.Retrieve(t.Context())
		if err != nil {
			t.Fatalf("failed to retrieve credentials: %v", err)
		}
		if creds.AccessKeyID != "key" || creds.SecretAccessKey != "secret" {
			t.Errorf("got credentials %q/%q, want key/secret", creds.AccessKeyID, creds.SecretAccessKey)
		}
	})

	t.Run("no endpoint keeps the AWS default", func(t *testing.T) {
		client, err := NewSQSClient(t.Context(), &Config{Region: "us-east-1"})
		if err != nil {
			t.Fatalf("got error %v, want nil", err)
		}
		if ep := client.Options().BaseEndpoint; ep != nil {
			t.Errorf("got endpoint %q, want nil", *ep)
		}
	})
}
