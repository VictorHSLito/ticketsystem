package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/joho/godotenv"

	"github.com/victorhslito/ticketsystem/internal/aws"
	"github.com/victorhslito/ticketsystem/internal/database"
	"github.com/victorhslito/ticketsystem/internal/domain"
	"github.com/victorhslito/ticketsystem/internal/handler"
	"github.com/victorhslito/ticketsystem/internal/logger"
	"github.com/victorhslito/ticketsystem/internal/middlewares"
	"github.com/victorhslito/ticketsystem/internal/repository"
	"github.com/victorhslito/ticketsystem/internal/routes"
	"github.com/victorhslito/ticketsystem/internal/service"
)

type App struct {
	Router               *gin.Engine
	Ctx                  context.Context
	QueueManager         *aws.QueueManager
	QueueURL             string
	SQSClient            *sqs.Client
	ExpireBookingService *service.ExpireBookingService
	Logger               *slog.Logger
}

func NewApp() (*App, error) {
	ctx := context.Background()

	loadDotenv()

	apiLogger := logger.NewLogger()
	slog.SetDefault(apiLogger)

	privateKeyPath := os.Getenv("JWT_PRIVATE_KEY_PATH")
	publicKeyPath := os.Getenv("JWT_PUBLIC_KEY_PATH")
	expiresInStr := os.Getenv("JWT_EXPIRES_IN")

	expiresInSec, err := strconv.Atoi(expiresInStr)
	if err != nil {
		expiresInSec = 3600
	}
	expiresIn := time.Duration(expiresInSec) * time.Second

	signBytes, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return nil, fmt.Errorf("read private key at %q: %w", privateKeyPath, err)
	}

	signKey, err := jwt.ParseRSAPrivateKeyFromPEM(signBytes)
	if err != nil {
		return nil, fmt.Errorf("parse RSA private key: %w", err)
	}

	verifyBytes, err := os.ReadFile(publicKeyPath)
	if err != nil {
		return nil, fmt.Errorf("read public key at %q: %w", publicKeyPath, err)
	}

	publicKey, err := jwt.ParseRSAPublicKeyFromPEM(verifyBytes)
	if err != nil {
		return nil, fmt.Errorf("parse RSA public key: %w", err)
	}

	queueName := os.Getenv("AWS_SQS_NAME")

	cfg := aws.LoadFromEnv()
	sqsClient, err := aws.NewSQSClient(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to AWS SQS: %w", err)
	}

	queueManager := aws.NewQueueManager(sqsClient)
	queueURL, err := queueManager.GetQueueUrl(ctx, queueName)
	if err != nil {
		return nil, fmt.Errorf("get queue URL for %q: %w", queueName, err)
	}
	apiLogger.Info("Queue Manager connected", "queueURL", queueURL)

	db, err := database.CreateDatabaseConnection()
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	if err := db.AutoMigrate(
		&domain.Event{},
		&domain.Seat{},
		&domain.Role{},
		&domain.Scope{},
		&domain.User{},
		&domain.Booking{},
		&domain.Ticket{},
		&domain.Application{},
	); err != nil {
		return nil, fmt.Errorf("failed to auto-migrate database: %w", err)
	}

	err = database.SeedDatabase(db)
	if err != nil {
		return nil, fmt.Errorf("failed to initiate seed: %w", err)
	}

	userRepository := repository.NewUserRepository(db)
	eventRepository := repository.NewEventRepository(db)
	bookingRepository := repository.NewBookingRepository(db)
	seatRepository := repository.NewSeatsRepository(db)
	ticketRepository := repository.NewTicketRepository(db)
	applicationRepository := repository.NewApplicationRepository(db)
	scopeRepository := repository.NewScopeRepository(db)
	roleRepository := repository.NewRoleRepository(db)

	userService := service.NewUserService(userRepository, roleRepository, apiLogger)
	eventService := service.NewEventService(eventRepository)
	bookingService := service.NewBookingService(bookingRepository, userRepository, eventRepository)
	queueService := service.NewQueueService(sqsClient, queueURL)
	updateBookingStatusService := service.NewUpdateBookingStatusService(bookingRepository, apiLogger)
	expireBookingService := service.NewExpireBookingService(bookingRepository, seatRepository, ticketRepository, apiLogger)
	authService := service.NewAuthService(userRepository, applicationRepository, signKey, publicKey, expiresIn, apiLogger)
	adminService := service.NewAdminService(userRepository, roleRepository)
	applicationService := service.NewApplicationService(applicationRepository, scopeRepository, apiLogger)

	userHandler := handler.NewUserHandler(userService, apiLogger)
	eventHandler := handler.NewEventHandler(eventService, apiLogger)
	bookingHandler := handler.NewBookingHandler(bookingService, queueService, updateBookingStatusService, apiLogger)
	authHandler := handler.NewAuthHandler(authService, apiLogger)
	adminHandler := handler.NewAdminHandler(adminService, apiLogger)
	applicationHandler := handler.NewApplicationHandler(applicationService, apiLogger)

	router := gin.Default()
	router.Use(handler.ErrorHandler())

	apiMiddleware := middlewares.NewMiddleware(publicKey, apiLogger)

	routes.RegisterBookingGroup(router, bookingHandler, apiMiddleware)
	routes.RegisterEventsGroup(router, eventHandler, apiMiddleware)
	routes.RegisterUserGroup(router, userHandler)
	routes.RegisterAuthGroup(router, authHandler)
	routes.RegisterAdminGroup(router, adminHandler)
	routes.RegisterApplicationGroup(router, applicationHandler, apiMiddleware)

	return &App{
		Router:               router,
		Ctx:                  ctx,
		QueueManager:         queueManager,
		QueueURL:             queueURL,
		SQSClient:            sqsClient,
		ExpireBookingService: expireBookingService,
		Logger:               apiLogger,
	}, nil
}

func loadDotenv() {
	path := os.Getenv("DOTENV_PATH")
	if path == "" {
		path = ".env"
	}

	if _, err := os.Stat(path); err != nil {
		return
	}

	if err := godotenv.Load(path); err != nil {
		fmt.Fprintf(os.Stderr, "[WARN] could not load dotenv file %q: %v\n", path, err)
	}
}
