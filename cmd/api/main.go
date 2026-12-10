package main

import (
	"context"
	"errors"
	"log"
	"os"

	"github.com/victorhslito/ticketsystem/internal/service"
)

const defaultPort = "8080"

func main() {
	app, err := NewApp()
	if err != nil {
		log.Fatalf("Failed to initialize application: %v", err)
	}

	logger := app.Logger

	bookingConsumer := service.NewConsumer(
		app.SQSClient,
		service.ConsumerConfig{
			QueueURL:          app.QueueURL,
			VisibilityTimeout: 30,
			WaitTimeSeconds:   20,
			MaxMessages:       10,
			WorkerCount:       2,
		},
		logger,
		app.ExpireBookingService.HandleMessage,
	)

	go func() {
		if err := bookingConsumer.Start(app.Ctx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("SQS consumer stopped", "error", err)
		}
	}()

	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}
	addr := ":" + port

	logger.Info("Starting server", "addr", addr)
	if err := app.Router.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
