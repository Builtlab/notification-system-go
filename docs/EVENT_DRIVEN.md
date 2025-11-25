# Event-Driven Architecture

## Overview

Implementing event-driven architecture for decoupled, scalable notification system with asynchronous event processing.

## Core Components

### 1. Event Bus

```go
package events

import (
    "context"
    "encoding/json"
    "fmt"
    "sync"
    
    "github.com/your-org/notification-system/internal/domain"
    "go.uber.org/zap"
)

type EventBus interface {
    Publish(ctx context.Context, event domain.Event) error
    Subscribe(eventType domain.EventType, handler EventHandler) error
    Unsubscribe(eventType domain.EventType, handler EventHandler) error
    Close() error
}

type EventHandler func(ctx context.Context, event domain.Event) error

type InMemoryEventBus struct {
    handlers map[domain.EventType][]EventHandler
    mu       sync.RWMutex
    logger   *zap.Logger
}

func NewInMemoryEventBus(logger *zap.Logger) *InMemoryEventBus {
    return &InMemoryEventBus{
        handlers: make(map[domain.EventType][]EventHandler),
        logger:   logger,
    }
}

func (b *InMemoryEventBus) Publish(ctx context.Context, event domain.Event) error {
    b.mu.RLock()
    handlers, exists := b.handlers[event.Type]
    b.mu.RUnlock()
    
    if !exists {
        return nil // No handlers registered
    }
    
    // Execute handlers asynchronously
    for _, handler := range handlers {
        go func(h EventHandler) {
            if err := h(ctx, event); err != nil {
                b.logger.Error("event handler failed",
                    zap.String("event_type", string(event.Type)),
                    zap.String("event_id", event.ID),
                    zap.Error(err),
                )
            }
        }(handler)
    }
    
    return nil
}

func (b *InMemoryEventBus) Subscribe(eventType domain.EventType, handler EventHandler) error {
    b.mu.Lock()
    defer b.mu.Unlock()
    
    b.handlers[eventType] = append(b.handlers[eventType], handler)
    return nil
}

func (b *InMemoryEventBus) Unsubscribe(eventType domain.EventType, handler EventHandler) error {
    b.mu.Lock()
    defer b.mu.Unlock()
    
    handlers, exists := b.handlers[eventType]
    if !exists {
        return nil
    }
    
    // Remove handler (by pointer comparison)
    for i, h := range handlers {
        if fmt.Sprintf("%p", h) == fmt.Sprintf("%p", handler) {
            b.handlers[eventType] = append(handlers[:i], handlers[i+1:]...)
            break
        }
    }
    
    return nil
}

func (b *InMemoryEventBus) Close() error {
    b.mu.Lock()
    defer b.mu.Unlock()
    
    b.handlers = make(map[domain.EventType][]EventHandler)
    return nil
}
```

### 2. Event Bus with Message Queue (Production)

```go
package events

import (
    "context"
    "encoding/json"
    
    "github.com/your-org/notification-system/internal/domain"
    "github.com/your-org/notification-system/pkg/queue"
    "go.uber.org/zap"
)

type QueueEventBus struct {
    queue    queue.MessageQueue
    logger   *zap.Logger
    handlers map[domain.EventType][]EventHandler
    mu       sync.RWMutex
}

func NewQueueEventBus(queue queue.MessageQueue, logger *zap.Logger) *QueueEventBus {
    bus := &QueueEventBus{
        queue:    queue,
        logger:   logger,
        handlers: make(map[domain.EventType][]EventHandler),
    }
    
    // Start consuming events
    go bus.startConsumer(context.Background())
    
    return bus
}

func (b *QueueEventBus) Publish(ctx context.Context, event domain.Event) error {
    data, err := json.Marshal(event)
    if err != nil {
        return fmt.Errorf("marshal event: %w", err)
    }
    
    // Publish to queue with event type as routing key
    return b.queue.Publish(ctx, string(event.Type), data)
}

func (b *QueueEventBus) Subscribe(eventType domain.EventType, handler EventHandler) error {
    b.mu.Lock()
    defer b.mu.Unlock()
    
    b.handlers[eventType] = append(b.handlers[eventType], handler)
    
    b.logger.Info("handler subscribed",
        zap.String("event_type", string(eventType)),
    )
    
    return nil
}

func (b *QueueEventBus) startConsumer(ctx context.Context) {
    b.logger.Info("starting event consumer")
    
    // Subscribe to all event types
    eventTypes := []domain.EventType{
        domain.EventNotificationCreated,
        domain.EventNotificationScheduled,
        domain.EventNotificationQueued,
        domain.EventNotificationSent,
        domain.EventNotificationFailed,
        domain.EventNotificationCancelled,
        domain.EventUserPreferencesUpdated,
        domain.EventDeviceTokenRegistered,
    }
    
    for _, eventType := range eventTypes {
        go b.consumeEventType(ctx, eventType)
    }
}

func (b *QueueEventBus) consumeEventType(ctx context.Context, eventType domain.EventType) {
    topic := string(eventType)
    
    err := b.queue.Subscribe(ctx, topic, func(data []byte) error {
        var event domain.Event
        if err := json.Unmarshal(data, &event); err != nil {
            return fmt.Errorf("unmarshal event: %w", err)
        }
        
        b.mu.RLock()
        handlers, exists := b.handlers[eventType]
        b.mu.RUnlock()
        
        if !exists {
            return nil
        }
        
        // Execute all handlers
        for _, handler := range handlers {
            if err := handler(ctx, event); err != nil {
                b.logger.Error("event handler failed",
                    zap.String("event_type", string(eventType)),
                    zap.String("event_id", event.ID),
                    zap.Error(err),
                )
                // Continue with other handlers
            }
        }
        
        return nil
    })
    
    if err != nil {
        b.logger.Error("failed to subscribe to event",
            zap.String("event_type", string(eventType)),
            zap.Error(err),
        )
    }
}

func (b *QueueEventBus) Unsubscribe(eventType domain.EventType, handler EventHandler) error {
    b.mu.Lock()
    defer b.mu.Unlock()
    
    handlers, exists := b.handlers[eventType]
    if !exists {
        return nil
    }
    
    for i, h := range handlers {
        if fmt.Sprintf("%p", h) == fmt.Sprintf("%p", handler) {
            b.handlers[eventType] = append(handlers[:i], handlers[i+1:]...)
            break
        }
    }
    
    return nil
}

func (b *QueueEventBus) Close() error {
    return b.queue.Close()
}
```

### 3. Event Publisher Service

```go
package events

import (
    "context"
    "time"
    
    "github.com/google/uuid"
    "github.com/your-org/notification-system/internal/domain"
    "go.uber.org/zap"
)

type EventPublisher struct {
    eventBus EventBus
    logger   *zap.Logger
    source   string
}

func NewEventPublisher(eventBus EventBus, logger *zap.Logger, source string) *EventPublisher {
    return &EventPublisher{
        eventBus: eventBus,
        logger:   logger,
        source:   source,
    }
}

// PublishNotificationCreated publishes notification created event
func (p *EventPublisher) PublishNotificationCreated(ctx context.Context, notification *domain.Notification) error {
    event := domain.Event{
        ID:        uuid.New().String(),
        Type:      domain.EventNotificationCreated,
        Timestamp: time.Now().UTC(),
        Source:    p.source,
        Version:   "1.0",
        Payload: map[string]interface{}{
            "notification_id": notification.ID,
            "user_id":        notification.UserID,
            "type":           notification.Type,
            "provider":       notification.Provider,
            "priority":       notification.Priority,
        },
        Metadata: domain.EventMetadata{
            CorrelationID: getCorrelationID(ctx),
            UserID:        notification.UserID,
            RequestID:     getRequestID(ctx),
        },
    }
    
    return p.publishEvent(ctx, event)
}

// PublishNotificationSent publishes notification sent event
func (p *EventPublisher) PublishNotificationSent(ctx context.Context, notification *domain.Notification, messageID string) error {
    event := domain.Event{
        ID:        uuid.New().String(),
        Type:      domain.EventNotificationSent,
        Timestamp: time.Now().UTC(),
        Source:    p.source,
        Version:   "1.0",
        Payload: map[string]interface{}{
            "notification_id": notification.ID,
            "user_id":        notification.UserID,
            "message_id":     messageID,
            "provider":       notification.Provider,
            "sent_at":        time.Now().UTC(),
        },
        Metadata: domain.EventMetadata{
            CorrelationID: getCorrelationID(ctx),
            UserID:        notification.UserID,
        },
    }
    
    return p.publishEvent(ctx, event)
}

// PublishNotificationFailed publishes notification failed event
func (p *EventPublisher) PublishNotificationFailed(ctx context.Context, notification *domain.Notification, err error) error {
    event := domain.Event{
        ID:        uuid.New().String(),
        Type:      domain.EventNotificationFailed,
        Timestamp: time.Now().UTC(),
        Source:    p.source,
        Version:   "1.0",
        Payload: map[string]interface{}{
            "notification_id": notification.ID,
            "user_id":        notification.UserID,
            "error":          err.Error(),
            "retry_count":    notification.RetryCount,
            "failed_at":      time.Now().UTC(),
        },
        Metadata: domain.EventMetadata{
            CorrelationID: getCorrelationID(ctx),
            UserID:        notification.UserID,
        },
    }
    
    return p.publishEvent(ctx, event)
}

// PublishUserPreferencesUpdated publishes preferences updated event
func (p *EventPublisher) PublishUserPreferencesUpdated(ctx context.Context, userID string, oldPrefs, newPrefs *domain.UserPreferences) error {
    event := domain.Event{
        ID:        uuid.New().String(),
        Type:      domain.EventUserPreferencesUpdated,
        Timestamp: time.Now().UTC(),
        Source:    p.source,
        Version:   "1.0",
        Payload: map[string]interface{}{
            "user_id": userID,
            "old":     oldPrefs,
            "new":     newPrefs,
        },
        Metadata: domain.EventMetadata{
            CorrelationID: getCorrelationID(ctx),
            UserID:        userID,
        },
    }
    
    return p.publishEvent(ctx, event)
}

func (p *EventPublisher) publishEvent(ctx context.Context, event domain.Event) error {
    if err := p.eventBus.Publish(ctx, event); err != nil {
        p.logger.Error("failed to publish event",
            zap.String("event_type", string(event.Type)),
            zap.String("event_id", event.ID),
            zap.Error(err),
        )
        return err
    }
    
    p.logger.Debug("event published",
        zap.String("event_type", string(event.Type)),
        zap.String("event_id", event.ID),
    )
    
    return nil
}
```

### 4. Event Handlers

```go
package handlers

import (
    "context"
    
    "github.com/your-org/notification-system/internal/audit"
    "github.com/your-org/notification-system/internal/domain"
    "github.com/your-org/notification-system/internal/service"
    "go.uber.org/zap"
)

// NotificationCreatedHandler handles notification created events
type NotificationCreatedHandler struct {
    service     *service.NotificationService
    auditLogger *audit.AuditLogger
    logger      *zap.Logger
}

func NewNotificationCreatedHandler(
    service *service.NotificationService,
    auditLogger *audit.AuditLogger,
    logger *zap.Logger,
) *NotificationCreatedHandler {
    return &NotificationCreatedHandler{
        service:     service,
        auditLogger: auditLogger,
        logger:      logger,
    }
}

func (h *NotificationCreatedHandler) Handle(ctx context.Context, event domain.Event) error {
    notificationID := event.Payload["notification_id"].(string)
    userID := event.Payload["user_id"].(string)
    
    h.logger.Info("handling notification created event",
        zap.String("notification_id", notificationID),
        zap.String("user_id", userID),
    )
    
    // Log to audit
    err := h.auditLogger.Log(ctx, &domain.AuditLog{
        Action:       domain.ActionCreate,
        ActorType:    "system",
        ResourceType: "notification",
        ResourceID:   notificationID,
        Status:       domain.AuditStatusSuccess,
        Details:      event.Payload,
    })
    
    if err != nil {
        h.logger.Warn("failed to log audit", zap.Error(err))
    }
    
    return nil
}

// NotificationSentHandler handles notification sent events
type NotificationSentHandler struct {
    metrics *Metrics
    logger  *zap.Logger
}

func NewNotificationSentHandler(metrics *Metrics, logger *zap.Logger) *NotificationSentHandler {
    return &NotificationSentHandler{
        metrics: metrics,
        logger:  logger,
    }
}

func (h *NotificationSentHandler) Handle(ctx context.Context, event domain.Event) error {
    provider := event.Payload["provider"].(string)
    
    // Update metrics
    h.metrics.NotificationsSent.WithLabelValues(provider, "success").Inc()
    
    h.logger.Info("notification sent",
        zap.String("notification_id", event.Payload["notification_id"].(string)),
        zap.String("provider", provider),
    )
    
    return nil
}

// NotificationFailedHandler handles notification failed events
type NotificationFailedHandler struct {
    service *service.NotificationService
    metrics *Metrics
    logger  *zap.Logger
}

func NewNotificationFailedHandler(
    service *service.NotificationService,
    metrics *Metrics,
    logger *zap.Logger,
) *NotificationFailedHandler {
    return &NotificationFailedHandler{
        service: service,
        metrics: metrics,
        logger:  logger,
    }
}

func (h *NotificationFailedHandler) Handle(ctx context.Context, event domain.Event) error {
    notificationID := event.Payload["notification_id"].(string)
    retryCount := int(event.Payload["retry_count"].(float64))
    
    h.logger.Error("notification failed",
        zap.String("notification_id", notificationID),
        zap.Int("retry_count", retryCount),
        zap.String("error", event.Payload["error"].(string)),
    )
    
    // Update metrics
    h.metrics.NotificationsFailed.WithLabelValues("error").Inc()
    
    // Schedule retry if applicable
    notification, err := h.service.GetByID(ctx, notificationID)
    if err != nil {
        return err
    }
    
    if notification.IsRetryable() {
        h.logger.Info("scheduling retry",
            zap.String("notification_id", notificationID),
            zap.Int("retry_count", retryCount+1),
        )
        
        return h.service.Retry(ctx, notification)
    }
    
    return nil
}

// UserPreferencesUpdatedHandler handles user preferences updated events
type UserPreferencesUpdatedHandler struct {
    cache  Cache
    logger *zap.Logger
}

func NewUserPreferencesUpdatedHandler(cache Cache, logger *zap.Logger) *UserPreferencesUpdatedHandler {
    return &UserPreferencesUpdatedHandler{
        cache:  cache,
        logger: logger,
    }
}

func (h *UserPreferencesUpdatedHandler) Handle(ctx context.Context, event domain.Event) error {
    userID := event.Payload["user_id"].(string)
    
    // Invalidate cache
    if err := h.cache.InvalidateUserCache(ctx, userID); err != nil {
        h.logger.Warn("failed to invalidate cache",
            zap.String("user_id", userID),
            zap.Error(err),
        )
    }
    
    h.logger.Info("user preferences updated",
        zap.String("user_id", userID),
    )
    
    return nil
}
```

### 5. Event Store (Optional - for Event Sourcing)

```go
package events

import (
    "context"
    "encoding/json"
    "time"
    
    "github.com/jmoiron/sqlx"
    "github.com/your-org/notification-system/internal/domain"
)

type EventStore interface {
    Append(ctx context.Context, event domain.Event) error
    GetByAggregate(ctx context.Context, aggregateID string) ([]domain.Event, error)
    GetByType(ctx context.Context, eventType domain.EventType, since time.Time) ([]domain.Event, error)
}

type PostgresEventStore struct {
    db *sqlx.DB
}

func NewPostgresEventStore(db *sqlx.DB) *PostgresEventStore {
    return &PostgresEventStore{db: db}
}

func (s *PostgresEventStore) Append(ctx context.Context, event domain.Event) error {
    query := `
        INSERT INTO event_store (
            id, event_type, timestamp, source, payload, metadata, version
        ) VALUES ($1, $2, $3, $4, $5, $6, $7)
    `
    
    payload, _ := json.Marshal(event.Payload)
    metadata, _ := json.Marshal(event.Metadata)
    
    _, err := s.db.ExecContext(ctx, query,
        event.ID,
        event.Type,
        event.Timestamp,
        event.Source,
        payload,
        metadata,
        event.Version,
    )
    
    return err
}

func (s *PostgresEventStore) GetByAggregate(ctx context.Context, aggregateID string) ([]domain.Event, error) {
    query := `
        SELECT id, event_type, timestamp, source, payload, metadata, version
        FROM event_store
        WHERE payload->>'notification_id' = $1
        ORDER BY timestamp ASC
    `
    
    return s.queryEvents(ctx, query, aggregateID)
}

func (s *PostgresEventStore) GetByType(ctx context.Context, eventType domain.EventType, since time.Time) ([]domain.Event, error) {
    query := `
        SELECT id, event_type, timestamp, source, payload, metadata, version
        FROM event_store
        WHERE event_type = $1 AND timestamp >= $2
        ORDER BY timestamp ASC
    `
    
    return s.queryEvents(ctx, query, eventType, since)
}

func (s *PostgresEventStore) queryEvents(ctx context.Context, query string, args ...interface{}) ([]domain.Event, error) {
    rows, err := s.db.QueryxContext(ctx, query, args...)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    
    var events []domain.Event
    for rows.Next() {
        var event domain.Event
        var payload, metadata []byte
        
        err := rows.Scan(
            &event.ID,
            &event.Type,
            &event.Timestamp,
            &event.Source,
            &payload,
            &metadata,
            &event.Version,
        )
        if err != nil {
            return nil, err
        }
        
        _ = json.Unmarshal(payload, &event.Payload)
        _ = json.Unmarshal(metadata, &event.Metadata)
        
        events = append(events, event)
    }
    
    return events, rows.Err()
}
```

## Usage Example

```go
package main

import (
    "context"
    
    "github.com/your-org/notification-system/internal/events"
    "github.com/your-org/notification-system/internal/handlers"
    "go.uber.org/zap"
)

func setupEventSystem(logger *zap.Logger) {
    // Create event bus
    eventBus := events.NewQueueEventBus(messageQueue, logger)
    
    // Create event publisher
    publisher := events.NewEventPublisher(eventBus, logger, "notification-service")
    
    // Register handlers
    createdHandler := handlers.NewNotificationCreatedHandler(notificationService, auditLogger, logger)
    eventBus.Subscribe(domain.EventNotificationCreated, createdHandler.Handle)
    
    sentHandler := handlers.NewNotificationSentHandler(metrics, logger)
    eventBus.Subscribe(domain.EventNotificationSent, sentHandler.Handle)
    
    failedHandler := handlers.NewNotificationFailedHandler(notificationService, metrics, logger)
    eventBus.Subscribe(domain.EventNotificationFailed, failedHandler.Handle)
    
    prefsHandler := handlers.NewUserPreferencesUpdatedHandler(cache, logger)
    eventBus.Subscribe(domain.EventUserPreferencesUpdated, prefsHandler.Handle)
    
    // Publish events
    ctx := context.Background()
    err := publisher.PublishNotificationCreated(ctx, notification)
    if err != nil {
        logger.Error("failed to publish event", zap.Error(err))
    }
}
```

## Event Schema (JSON)

```json
{
  "id": "evt_123456789",
  "type": "notification.sent",
  "timestamp": "2024-11-25T10:30:00Z",
  "source": "notification-service",
  "version": "1.0",
  "payload": {
    "notification_id": "notif_123",
    "user_id": "user_456",
    "message_id": "fcm_msg_789",
    "provider": "fcm",
    "sent_at": "2024-11-25T10:30:00Z"
  },
  "metadata": {
    "correlation_id": "corr_abc",
    "causation_id": "cause_def",
    "user_id": "user_456",
    "request_id": "req_ghi",
    "environment": "production"
  }
}
```

## Benefits

1. **Decoupling**: Services don't need to know about each other
2. **Scalability**: Process events asynchronously
3. **Reliability**: Events can be persisted and replayed
4. **Observability**: Complete audit trail of all actions
5. **Flexibility**: Easy to add new event handlers
6. **Testability**: Easy to test individual handlers
