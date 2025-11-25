package notification

import (
	"context"
	"fmt"
	"sync"

	"go.uber.org/zap"
)

// NotificationProvider defines the interface for notification providers
type NotificationProvider interface {
	Send(ctx context.Context, notification *Notification) error
}

// ProviderFactory manages notification providers
type ProviderFactory struct {
	providers map[ProviderType]NotificationProvider
	mu        sync.RWMutex
	logger    *zap.Logger
}

// NewProviderFactory creates a new provider factory
func NewProviderFactory(logger *zap.Logger) *ProviderFactory {
	return &ProviderFactory{
		providers: make(map[ProviderType]NotificationProvider),
		logger:    logger,
	}
}

// RegisterProvider registers a notification provider
func (f *ProviderFactory) RegisterProvider(providerType ProviderType, provider NotificationProvider) {
	f.mu.Lock()
	defer f.mu.Unlock()
	
	f.providers[providerType] = provider
	f.logger.Info("provider registered", zap.String("type", string(providerType)))
}

// GetProvider retrieves a notification provider
func (f *ProviderFactory) GetProvider(providerType ProviderType) (NotificationProvider, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	
	provider, exists := f.providers[providerType]
	if !exists {
		return nil, fmt.Errorf("provider %s not registered", providerType)
	}
	
	return provider, nil
}

// EventHandler is a function that handles events
type EventHandler func(ctx context.Context, event Event) error

// EventBus defines the interface for event bus
type EventBus interface {
	Publish(ctx context.Context, event Event) error
	Subscribe(eventType EventType, handler EventHandler) error
	Close() error
}

// inMemoryEventBus implements EventBus in memory
type inMemoryEventBus struct {
	handlers map[EventType][]EventHandler
	mu       sync.RWMutex
	logger   *zap.Logger
}

// NewInMemoryEventBus creates a new in-memory event bus
func NewInMemoryEventBus(logger *zap.Logger) EventBus {
	return &inMemoryEventBus{
		handlers: make(map[EventType][]EventHandler),
		logger:   logger,
	}
}

func (b *inMemoryEventBus) Publish(ctx context.Context, event Event) error {
	b.mu.RLock()
	handlers, exists := b.handlers[event.Type]
	b.mu.RUnlock()
	
	if !exists {
		return nil
	}
	
	for _, handler := range handlers {
		go func(h EventHandler) {
			if err := h(ctx, event); err != nil {
				b.logger.Error("event handler failed",
					zap.String("event_type", string(event.Type)),
					zap.Error(err),
				)
			}
		}(handler)
	}
	
	return nil
}

func (b *inMemoryEventBus) Subscribe(eventType EventType, handler EventHandler) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	
	b.handlers[eventType] = append(b.handlers[eventType], handler)
	return nil
}

func (b *inMemoryEventBus) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	
	b.handlers = make(map[EventType][]EventHandler)
	return nil
}

// EventPublisher publishes domain events
type EventPublisher struct {
	eventBus EventBus
	logger   *zap.Logger
	source   string
}

// NewEventPublisher creates a new event publisher
func NewEventPublisher(eventBus EventBus, logger *zap.Logger, source string) *EventPublisher {
	return &EventPublisher{
		eventBus: eventBus,
		logger:   logger,
		source:   source,
	}
}

// PublishNotificationSent publishes notification sent event
func (p *EventPublisher) PublishNotificationSent(ctx context.Context, notification *Notification, messageID string) error {
	event := Event{
		Type:   EventNotificationSent,
		Source: p.source,
		Payload: map[string]interface{}{
			"notification_id": notification.ID,
			"user_id":         notification.UserID,
			"message_id":      messageID,
		},
	}
	return p.eventBus.Publish(ctx, event)
}

// PublishNotificationFailed publishes notification failed event
func (p *EventPublisher) PublishNotificationFailed(ctx context.Context, notification *Notification, err error) error {
	event := Event{
		Type:   EventNotificationFailed,
		Source: p.source,
		Payload: map[string]interface{}{
			"notification_id": notification.ID,
			"user_id":         notification.UserID,
			"error":           err.Error(),
		},
	}
	return p.eventBus.Publish(ctx, event)
}

// PublishNotificationCancelled publishes notification cancelled event
func (p *EventPublisher) PublishNotificationCancelled(ctx context.Context, notification *Notification) error {
	event := Event{
		Type:   EventNotificationCancelled,
		Source: p.source,
		Payload: map[string]interface{}{
			"notification_id": notification.ID,
			"user_id":         notification.UserID,
		},
	}
	return p.eventBus.Publish(ctx, event)
}

// AuditLogger handles audit logging
type AuditLogger struct {
	repo   AuditRepository
	logger *zap.Logger
	config AuditConfig
}

// NewAuditLogger creates a new audit logger
func NewAuditLogger(repo AuditRepository, queue interface{}, logger *zap.Logger, config AuditConfig) *AuditLogger {
	return &AuditLogger{
		repo:   repo,
		logger: logger,
		config: config,
	}
}

// Log logs an audit event
func (a *AuditLogger) Log(ctx context.Context, log *AuditLog) error {
	if !a.config.Enabled {
		return nil
	}
	
	if a.repo == nil {
		return nil
	}
	
	return a.repo.Create(ctx, log)
}

// Query queries audit logs
func (a *AuditLogger) Query(ctx context.Context, filter AuditFilter) ([]*AuditLog, error) {
	if a.repo == nil {
		return nil, fmt.Errorf("repository not initialized")
	}
	return a.repo.Query(ctx, filter)
}

// Close closes the audit logger
func (a *AuditLogger) Close() error {
	return nil
}

// Cache interface for caching
type Cache interface {
	GetUserPreferences(ctx context.Context, userID string) (*UserPreferences, error)
	CacheUserPreferences(ctx context.Context, userID string, prefs *UserPreferences) error
	GetTemplate(ctx context.Context, templateID string) (*NotificationTemplate, error)
	CacheTemplate(ctx context.Context, template *NotificationTemplate) error
	InvalidateUserCache(ctx context.Context, userID string) error
}

// Worker represents a notification worker
type Worker struct {
	id      int
	service *Service
	logger  *zap.Logger
}

// Start starts the worker
func (w *Worker) Start(ctx context.Context) error {
	w.logger.Info("worker started", zap.Int("worker_id", w.id))
	<-ctx.Done()
	return nil
}
