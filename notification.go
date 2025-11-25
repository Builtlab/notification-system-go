// Package notification provides an enterprise-grade notification system for Go applications.
//
// This library supports multiple notification providers (FCM, APNS, SMS, Email),
// event-driven architecture, comprehensive audit logging, and horizontal scalability.
//
// Basic Usage:
//
//	import "github.com/QuDaMyker/notification-system-go"
//
//	// Initialize the system
//	config := notification.Config{
//	    Database: notification.DatabaseConfig{
//	        Host: "localhost",
//	        Port: 5432,
//	        Database: "notifications",
//	    },
//	    FCM: notification.FCMConfig{
//	        ProjectID: "your-project-id",
//	        ServiceAccountJSON: []byte("..."),
//	    },
//	}
//
//	system, err := notification.NewSystem(config)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer system.Close()
//
//	// Send a notification
//	notif := &notification.Notification{
//	    UserID:   "user-123",
//	    Type:     notification.TypePush,
//	    Provider: notification.ProviderFCM,
//	    Subject:  "Hello",
//	    Body:     "Welcome to our app!",
//	}
//
//	err = system.Send(context.Background(), notif)
package notification

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"go.uber.org/zap"
)

// Version is the library version
const Version = "1.0.0"

// System is the main notification system
type System struct {
	config          *Config
	db              *sqlx.DB
	redis           *redis.Client
	service         *Service
	fcmProvider     *FCMProvider
	auditLogger     *AuditLogger
	eventPublisher  *EventPublisher
	logger          *zap.Logger
	workerPool      []*Worker
}

// Config holds the system configuration
type Config struct {
	// Database configuration
	Database DatabaseConfig
	
	// Redis configuration
	Redis RedisConfig
	
	// FCM provider configuration
	FCM FCMConfig
	
	// Kafka/Message queue configuration
	MessageQueue MessageQueueConfig
	
	// Audit logging configuration
	Audit AuditConfig
	
	// Worker configuration
	Worker WorkerConfig
	
	// Logger configuration
	Logger LoggerConfig
}

// DatabaseConfig holds database configuration
type DatabaseConfig struct {
	Host            string
	Port            int
	Database        string
	User            string
	Password        string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

// RedisConfig holds Redis configuration
type RedisConfig struct {
	Host     string
	Port     int
	Password string
	DB       int
	PoolSize int
}

// FCMConfig holds Firebase Cloud Messaging configuration
type FCMConfig struct {
	ProjectID          string
	ServiceAccountJSON []byte
	MaxConcurrentSends int
	RequestsPerSecond  int
	Timeout            time.Duration
}

// MessageQueueConfig holds message queue configuration
type MessageQueueConfig struct {
	Type    string   // "kafka", "nats", "rabbitmq"
	Brokers []string
	Topic   string
	GroupID string
}

// AuditConfig holds audit logging configuration
type AuditConfig struct {
	Enabled        bool
	AsyncMode      bool
	BufferSize     int
	FlushInterval  time.Duration
	RetentionDays  int
	SensitiveFields []string
}

// WorkerConfig holds worker configuration
type WorkerConfig struct {
	Enabled     bool
	NumWorkers  int
	Concurrency int
	BatchSize   int
}

// LoggerConfig holds logger configuration
type LoggerConfig struct {
	Level       string // "debug", "info", "warn", "error"
	Development bool
}

// NewSystem creates a new notification system
func NewSystem(config Config) (*System, error) {
	// Initialize logger
	logger, err := initLogger(config.Logger)
	if err != nil {
		return nil, fmt.Errorf("init logger: %w", err)
	}

	// Initialize database
	db, err := initDatabase(config.Database)
	if err != nil {
		return nil, fmt.Errorf("init database: %w", err)
	}

	// Initialize Redis
	redisClient, err := initRedis(config.Redis)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("init redis: %w", err)
	}

	// Initialize providers
	fcmProvider, err := NewFCMProvider(config.FCM, logger)
	if err != nil {
		db.Close()
		redisClient.Close()
		return nil, fmt.Errorf("init FCM provider: %w", err)
	}

	// Initialize repositories
	notifRepo := NewNotificationRepository(db)
	prefsRepo := NewUserPreferencesRepository(db)
	templateRepo := NewTemplateRepository(db)
	auditRepo := NewAuditRepository(db)

	// Initialize cache
	cache := NewRedisCache(redisClient, 5*time.Minute)

	// Initialize audit logger
	var auditLogger *AuditLogger
	if config.Audit.Enabled {
		auditLogger = NewAuditLogger(auditRepo, nil, logger, config.Audit)
	}

	// Initialize event system
	eventBus := NewInMemoryEventBus(logger)
	eventPublisher := NewEventPublisher(eventBus, logger, "notification-system")

	// Initialize provider factory
	providerFactory := NewProviderFactory(logger)
	providerFactory.RegisterProvider(ProviderFCM, fcmProvider)

	// Initialize service
	service := NewService(
		notifRepo,
		prefsRepo,
		templateRepo,
		providerFactory,
		eventPublisher,
		auditLogger,
		cache,
		logger,
	)

	system := &System{
		config:          &config,
		db:              db,
		redis:           redisClient,
		service:         service,
		fcmProvider:     fcmProvider,
		auditLogger:     auditLogger,
		eventPublisher:  eventPublisher,
		logger:          logger,
	}

	// Initialize workers if enabled
	if config.Worker.Enabled {
		system.workerPool = make([]*Worker, config.Worker.NumWorkers)
		// Workers would be initialized here with message queue
	}

	logger.Info("notification system initialized",
		zap.String("version", Version),
		zap.Int("workers", config.Worker.NumWorkers),
	)

	return system, nil
}

// Send sends a notification immediately
func (s *System) Send(ctx context.Context, notif *Notification) error {
	return s.service.Send(ctx, notif)
}

// Create creates a notification without sending it
func (s *System) Create(ctx context.Context, notif *Notification) error {
	return s.service.Create(ctx, notif)
}

// SendBatch sends multiple notifications in batch
func (s *System) SendBatch(ctx context.Context, notifications []*Notification) error {
	return s.service.SendBatch(ctx, notifications)
}

// GetByID retrieves a notification by ID
func (s *System) GetByID(ctx context.Context, id string) (*Notification, error) {
	return s.service.GetByID(ctx, id)
}

// GetByUserID retrieves notifications for a user
func (s *System) GetByUserID(ctx context.Context, userID string, limit int) ([]*Notification, error) {
	return s.service.GetByUserID(ctx, userID, limit)
}

// Cancel cancels a pending notification
func (s *System) Cancel(ctx context.Context, notificationID string) error {
	return s.service.Cancel(ctx, notificationID)
}

// UpdateUserPreferences updates user notification preferences
func (s *System) UpdateUserPreferences(ctx context.Context, prefs *UserPreferences) error {
	repo := NewUserPreferencesRepository(s.db)
	return repo.Update(ctx, prefs)
}

// GetUserPreferences retrieves user notification preferences
func (s *System) GetUserPreferences(ctx context.Context, userID string) (*UserPreferences, error) {
	repo := NewUserPreferencesRepository(s.db)
	return repo.GetByUserID(ctx, userID)
}

// CreateTemplate creates a notification template
func (s *System) CreateTemplate(ctx context.Context, template *NotificationTemplate) error {
	repo := NewTemplateRepository(s.db)
	return repo.Create(ctx, template)
}

// GetTemplate retrieves a notification template
func (s *System) GetTemplate(ctx context.Context, templateID string) (*NotificationTemplate, error) {
	repo := NewTemplateRepository(s.db)
	return repo.GetByID(ctx, templateID)
}

// Subscribe subscribes to notification events
func (s *System) Subscribe(eventType EventType, handler EventHandler) error {
	if s.eventPublisher == nil || s.eventPublisher.eventBus == nil {
		return fmt.Errorf("event system not initialized")
	}
	return s.eventPublisher.eventBus.Subscribe(eventType, handler)
}

// QueryAuditLogs queries audit logs
func (s *System) QueryAuditLogs(ctx context.Context, filter AuditFilter) ([]*AuditLog, error) {
	if s.auditLogger == nil {
		return nil, fmt.Errorf("audit logging not enabled")
	}
	return s.auditLogger.Query(ctx, filter)
}

// StartWorkers starts the worker pool
func (s *System) StartWorkers(ctx context.Context) error {
	if !s.config.Worker.Enabled {
		return fmt.Errorf("workers not enabled in config")
	}

	s.logger.Info("starting workers", zap.Int("count", len(s.workerPool)))

	for i, worker := range s.workerPool {
		if worker == nil {
			continue
		}
		go func(id int, w *Worker) {
			if err := w.Start(ctx); err != nil {
				s.logger.Error("worker failed", zap.Int("worker_id", id), zap.Error(err))
			}
		}(i, worker)
	}

	return nil
}

// Close gracefully closes the system
func (s *System) Close() error {
	s.logger.Info("shutting down notification system")

	// Close audit logger
	if s.auditLogger != nil {
		if err := s.auditLogger.Close(); err != nil {
			s.logger.Warn("failed to close audit logger", zap.Error(err))
		}
	}

	// Close Redis
	if s.redis != nil {
		if err := s.redis.Close(); err != nil {
			s.logger.Warn("failed to close redis", zap.Error(err))
		}
	}

	// Close database
	if s.db != nil {
		if err := s.db.Close(); err != nil {
			s.logger.Warn("failed to close database", zap.Error(err))
		}
	}

	// Sync logger
	_ = s.logger.Sync()

	return nil
}

// Helper functions

func initLogger(config LoggerConfig) (*zap.Logger, error) {
	var zapConfig zap.Config

	if config.Development {
		zapConfig = zap.NewDevelopmentConfig()
	} else {
		zapConfig = zap.NewProductionConfig()
	}

	// Set log level
	switch config.Level {
	case "debug":
		zapConfig.Level = zap.NewAtomicLevelAt(zap.DebugLevel)
	case "info":
		zapConfig.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
	case "warn":
		zapConfig.Level = zap.NewAtomicLevelAt(zap.WarnLevel)
	case "error":
		zapConfig.Level = zap.NewAtomicLevelAt(zap.ErrorLevel)
	default:
		zapConfig.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
	}

	return zapConfig.Build()
}

func initDatabase(config DatabaseConfig) (*sqlx.DB, error) {
	connStr := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		config.Host,
		config.Port,
		config.User,
		config.Password,
		config.Database,
	)

	db, err := sqlx.Connect("postgres", connStr)
	if err != nil {
		return nil, err
	}

	// Set connection pool settings
	if config.MaxOpenConns > 0 {
		db.SetMaxOpenConns(config.MaxOpenConns)
	} else {
		db.SetMaxOpenConns(100)
	}

	if config.MaxIdleConns > 0 {
		db.SetMaxIdleConns(config.MaxIdleConns)
	} else {
		db.SetMaxIdleConns(25)
	}

	if config.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(config.ConnMaxLifetime)
	} else {
		db.SetConnMaxLifetime(5 * time.Minute)
	}

	// Test connection
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return db, nil
}

func initRedis(config RedisConfig) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%d", config.Host, config.Port),
		Password: config.Password,
		DB:       config.DB,
		PoolSize: config.PoolSize,
	})

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	return client, nil
}

// SetupDatabase creates the required database tables
func SetupDatabase(db *sql.DB) error {
	schema := `
-- Notifications table
CREATE TABLE IF NOT EXISTS notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id VARCHAR(255) NOT NULL,
    type VARCHAR(50) NOT NULL,
    provider VARCHAR(50) NOT NULL,
    category VARCHAR(100),
    priority VARCHAR(20) DEFAULT 'normal',
    subject TEXT,
    body TEXT NOT NULL,
    data JSONB,
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    scheduled_at TIMESTAMPTZ,
    sent_at TIMESTAMPTZ,
    failed_at TIMESTAMPTZ,
    error_message TEXT,
    retry_count INT DEFAULT 0,
    max_retries INT DEFAULT 3,
    template_id UUID,
    template_vars JSONB,
    metadata JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_notifications_user_id ON notifications(user_id);
CREATE INDEX IF NOT EXISTS idx_notifications_status ON notifications(status) WHERE status IN ('pending', 'failed');
CREATE INDEX IF NOT EXISTS idx_notifications_created ON notifications(created_at DESC);

-- User preferences table
CREATE TABLE IF NOT EXISTS user_preferences (
    user_id VARCHAR(255) PRIMARY KEY,
    enable_push BOOLEAN DEFAULT true,
    enable_email BOOLEAN DEFAULT true,
    enable_sms BOOLEAN DEFAULT false,
    enable_in_app BOOLEAN DEFAULT true,
    quiet_hours JSONB,
    category_preferences JSONB DEFAULT '{}',
    device_tokens JSONB DEFAULT '[]',
    language VARCHAR(10) DEFAULT 'en',
    timezone VARCHAR(50) DEFAULT 'UTC',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Templates table
CREATE TABLE IF NOT EXISTS notification_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL UNIQUE,
    description TEXT,
    type VARCHAR(50) NOT NULL,
    category VARCHAR(100),
    subject TEXT,
    body TEXT NOT NULL,
    variables JSONB DEFAULT '[]',
    localization JSONB DEFAULT '{}',
    metadata JSONB DEFAULT '{}',
    active BOOLEAN DEFAULT true,
    version INT DEFAULT 1,
    created_by VARCHAR(255),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_templates_name ON notification_templates(name);

-- Audit logs table
CREATE TABLE IF NOT EXISTS audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    action VARCHAR(50) NOT NULL,
    actor_id VARCHAR(255) NOT NULL,
    actor_type VARCHAR(50) NOT NULL,
    resource_type VARCHAR(100) NOT NULL,
    resource_id VARCHAR(255) NOT NULL,
    status VARCHAR(50) NOT NULL,
    details JSONB,
    changes JSONB,
    ip_address INET,
    user_agent TEXT,
    request_id VARCHAR(255),
    trace_id VARCHAR(255),
    duration_ms BIGINT
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_timestamp ON audit_logs(timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_resource ON audit_logs(resource_type, resource_id);
`

	_, err := db.Exec(schema)
	return err
}
