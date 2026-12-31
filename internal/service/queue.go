package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/google/uuid"
)

type Message struct {
	ID             string            `json:"id"`
	Type           string            `json:"type"`
	Payload        map[string]any    `json:"payload"`
	Timestamp      time.Time         `json:"timestamp"`
	ReceiptHandler string            `json:"-"`
	Attributes     map[string]string `json:"-"`
}

type sqsSender interface {
	SendMessage(ctx context.Context, params *sqs.SendMessageInput, optFns ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

type QueueService struct {
	client       sqsSender
	queueURL     string
	delaySeconds int32
}

func NewQueueService(client sqsSender, queueURL string, delaySeconds int32) *QueueService {
	return &QueueService{client: client, queueURL: queueURL, delaySeconds: delaySeconds}
}

func (s *QueueService) SendMessage(
	ctx context.Context,
	msg *Message,
) (string, error) {
	if msg.ID == "" {
		msg.ID = uuid.New().String()
	}

	msg.Timestamp = time.Now().UTC()

	body, err := json.Marshal(msg)
	if err != nil {
		return "", fmt.Errorf("marshaling message: %w", err)
	}

	input := &sqs.SendMessageInput{
		QueueUrl:     aws.String(s.queueURL),
		MessageBody:  aws.String(string(body)),
		DelaySeconds: s.delaySeconds,
		MessageAttributes: map[string]types.MessageAttributeValue{
			"MessageType": {
				DataType:    aws.String("String"),
				StringValue: aws.String(msg.Type),
			},
			"CorrelationId": {
				DataType:    aws.String("String"),
				StringValue: aws.String(msg.ID),
			},
		},
	}

	result, err := s.client.SendMessage(ctx, input)
	if err != nil {
		return "", fmt.Errorf("sending message: %w", err)
	}

	return *result.MessageId, nil
}
