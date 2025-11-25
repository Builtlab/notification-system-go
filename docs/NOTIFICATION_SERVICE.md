# Notification Service Implementation

Complete implementation of the notification service with business logic, validation, and orchestration.

## Implementation

```go
package service

import (
    "context"
    "fmt"
    "time"
    
    "github.com/google/uuid"
    "github.com/your-org/notification-system/internal/audit"
    "github.com/your-org/notification-system/internal/domain"
    "github.com/your-org/notification-system/internal/events"
    "github.com/your-org/notification-system/internal/provider"
    "github.com/your-org/notification-system/internal/repository"
    "go.uber.org/zap"
)

type NotificationService struct {
    repo            repository.NotificationRepository
    prefsRepo       repository.UserPreferencesRepository
    templateRepo    repository.TemplateRepository
    providerFactory *provider.ProviderFactory
    eventPublisher  *events.EventPublisher
    auditLogger     *audit.AuditLogger
    cache           Cache
    logger          *zap.Logger
}

type NotificationServiceConfig struct {
    DefaultMaxRetries int
    DefaultTTL        time.Duration
}

func NewNotificationService(
    repo repository.NotificationRepository,
    prefsRepo repository.UserPreferencesRepository,
    templateRepo repository.TemplateRepository,
    providerFactory *provider.ProviderFactory,
    eventPublisher *events.EventPublisher,
    auditLogger *audit.AuditLogger,
    cache Cache,
    logger *zap.Logger,
) *NotificationService {
    return &NotificationService{
        repo:            repo,
        prefsRepo:       prefsRepo,
        templateRepo:    templateRepo,
        providerFactory: providerFactory,
        eventPublisher:  eventPublisher,
        auditLogger:     auditLogger,
        cache:           cache,
        logger:          logger,
    }
}

// Create creates a new notification
func (s *NotificationService) Create(ctx context.Context, notif *domain.Notification) error {
    // Set defaults
    if notif.ID == "" {
        notif.ID = uuid.New().String()
    }
    if notif.Status == "" {
        notif.Status = domain.StatusPending
    }
    if notif.MaxRetries == 0 {
        notif.MaxRetries = 3
    }
    notif.CreatedAt = time.Now().UTC()
    notif.UpdatedAt = time.Now().UTC()
    
    // Validate
    if err := notif.Validate(); err != nil {
        return fmt.Errorf("validation failed: %w", err)
    }
    
    // Check user preferences
    shouldSend, err := s.shouldSendNotification(ctx, notif)
    if err != nil {
        return fmt.Errorf("check preferences: %w", err)
    }
    
    if !shouldSend {
        s.logger.Info("notification blocked by user preferences",
            zap.String("notification_id", notif.ID),
            zap.String("user_id", notif.UserID),
        )
        notif.Status = domain.StatusCancelled
    }
    
    // Render template if specified
    if notif.TemplateID != "" {
        if err := s.renderTemplate(ctx, notif); err != nil {
            return fmt.Errorf("render template: %w", err)
        }
    }
    
    // Save to database
    if err := s.repo.Create(ctx, notif); err != nil {
        return fmt.Errorf("create notification: %w", err)
    }
    
    // Publish event
    if err := s.eventPublisher.PublishNotificationCreated(ctx, notif); err != nil {
        s.logger.Warn("failed to publish event", zap.Error(err))
    }
    
    // Log audit
    if err := s.auditLogger.LogNotificationEvent(ctx, domain.ActionCreate, notif, domain.AuditStatusSuccess, nil); err != nil {
        s.logger.Warn("failed to log audit", zap.Error(err))
    }
    
    s.logger.Info("notification created",
        zap.String("notification_id", notif.ID),
        zap.String("user_id", notif.UserID),
        zap.String("status", string(notif.Status)),
    )
    
    return nil
}

// Send sends a notification immediately
func (s *NotificationService) Send(ctx context.Context, notif *domain.Notification) error {
    start := time.Now()
    
    // Update status
    notif.Status = domain.StatusSending
    notif.UpdatedAt = time.Now().UTC()
    
    if err := s.repo.UpdateStatus(ctx, notif.ID, notif.Status); err != nil {
        s.logger.Warn("failed to update status", zap.Error(err))
    }
    
    // Get provider
    providerInstance, err := s.getProvider(notif.Provider)
    if err != nil {
        return s.handleSendError(ctx, notif, err)
    }
    
    // Send notification
    err = providerInstance.Send(ctx, notif)
    
    duration := time.Since(start)
    
    if err != nil {
        return s.handleSendError(ctx, notif, err)
    }
    
    // Update notification
    now := time.Now().UTC()
    notif.Status = domain.StatusSent
    notif.SentAt = &now
    notif.UpdatedAt = now
    
    if err := s.repo.Update(ctx, notif); err != nil {
        s.logger.Warn("failed to update notification", zap.Error(err))
    }
    
    // Publish event
    if err := s.eventPublisher.PublishNotificationSent(ctx, notif, ""); err != nil {
        s.logger.Warn("failed to publish event", zap.Error(err))
    }
    
    // Log audit
    if err := s.auditLogger.LogNotificationEvent(ctx, domain.ActionSend, notif, domain.AuditStatusSuccess, map[string]interface{}{
        "duration_ms": duration.Milliseconds(),
    }); err != nil {
        s.logger.Warn("failed to log audit", zap.Error(err))
    }
    
    s.logger.Info("notification sent",
        zap.String("notification_id", notif.ID),
        zap.String("user_id", notif.UserID),
        zap.Duration("duration", duration),
    )
    
    return nil
}

// SendBatch sends multiple notifications in batch
func (s *NotificationService) SendBatch(ctx context.Context, notifications []*domain.Notification) error {
    if len(notifications) == 0 {
        return nil
    }
    
    // Group by provider
    byProvider := make(map[domain.ProviderType][]*domain.Notification)
    for _, notif := range notifications {
        byProvider[notif.Provider] = append(byProvider[notif.Provider], notif)
    }
    
    // Send by provider
    var errors []error
    for providerType, notifs := range byProvider {
        providerInstance, err := s.getProvider(providerType)
        if err != nil {
            errors = append(errors, err)
            continue
        }
        
        results, err := providerInstance.SendBatch(ctx, notifs)
        if err != nil {
            errors = append(errors, err)
            continue
        }
        
        // Update status for each notification
        for _, result := range results {
            if result.Success {
                now := time.Now().UTC()
                _ = s.repo.UpdateStatusAndSentAt(ctx, result.NotificationID, domain.StatusSent, &now)
            } else {
                _ = s.repo.UpdateStatusAndError(ctx, result.NotificationID, domain.StatusFailed, result.Error.Error())
            }
        }
    }
    
    if len(errors) > 0 {
        return fmt.Errorf("batch send had %d errors", len(errors))
    }
    
    return nil
}

// Retry retries a failed notification
func (s *NotificationService) Retry(ctx context.Context, notif *domain.Notification) error {
    if !notif.IsRetryable() {
        return domain.ErrMaxRetriesExceeded
    }
    
    // Increment retry count
    notif.RetryCount++
    notif.Status = domain.StatusPending
    notif.UpdatedAt = time.Now().UTC()
    
    if err := s.repo.Update(ctx, notif); err != nil {
        return err
    }
    
    // Log audit
    if err := s.auditLogger.LogNotificationEvent(ctx, domain.ActionRetry, notif, domain.AuditStatusSuccess, map[string]interface{}{
        "retry_count": notif.RetryCount,
    }); err != nil {
        s.logger.Warn("failed to log audit", zap.Error(err))
    }
    
    s.logger.Info("notification scheduled for retry",
        zap.String("notification_id", notif.ID),
        zap.Int("retry_count", notif.RetryCount),
    )
    
    // Re-send
    return s.Send(ctx, notif)
}

// Cancel cancels a pending notification
func (s *NotificationService) Cancel(ctx context.Context, notificationID string) error {
    notif, err := s.repo.GetByID(ctx, notificationID)
    if err != nil {
        return err
    }
    
    if notif.Status != domain.StatusPending && notif.Status != domain.StatusQueued {
        return fmt.Errorf("cannot cancel notification with status %s", notif.Status)
    }
    
    notif.Status = domain.StatusCancelled
    notif.UpdatedAt = time.Now().UTC()
    
    if err := s.repo.Update(ctx, notif); err != nil {
        return err
    }
    
    // Publish event
    if err := s.eventPublisher.PublishNotificationCancelled(ctx, notif); err != nil {
        s.logger.Warn("failed to publish event", zap.Error(err))
    }
    
    // Log audit
    if err := s.auditLogger.LogNotificationEvent(ctx, domain.ActionCancel, notif, domain.AuditStatusSuccess, nil); err != nil {
        s.logger.Warn("failed to log audit", zap.Error(err))
    }
    
    return nil
}

// GetByID retrieves a notification by ID
func (s *NotificationService) GetByID(ctx context.Context, id string) (*domain.Notification, error) {
    return s.repo.GetByID(ctx, id)
}

// GetByUserID retrieves notifications for a user
func (s *NotificationService) GetByUserID(ctx context.Context, userID string, limit int) ([]*domain.Notification, error) {
    return s.repo.GetByUserID(ctx, userID, limit)
}

// shouldSendNotification checks if notification should be sent based on user preferences
func (s *NotificationService) shouldSendNotification(ctx context.Context, notif *domain.Notification) (bool, error) {
    // Try cache first
    prefs, err := s.cache.GetUserPreferences(ctx, notif.UserID)
    if err != nil {
        s.logger.Warn("cache miss for preferences", zap.Error(err))
    }
    
    if prefs == nil {
        // Load from database
        prefs, err = s.prefsRepo.GetByUserID(ctx, notif.UserID)
        if err != nil {
            if err == domain.ErrPreferencesNotFound {
                // No preferences means all notifications enabled
                return true, nil
            }
            return false, err
        }
        
        // Cache it
        _ = s.cache.CacheUserPreferences(ctx, notif.UserID, prefs)
    }
    
    // Check notification type enabled
    switch notif.Type {
    case domain.NotificationTypePush:
        if !prefs.EnablePush {
            return false, nil
        }
    case domain.NotificationTypeEmail:
        if !prefs.EnableEmail {
            return false, nil
        }
    case domain.NotificationTypeSMS:
        if !prefs.EnableSMS {
            return false, nil
        }
    case domain.NotificationTypeInApp:
        if !prefs.EnableInApp {
            return false, nil
        }
    }
    
    // Check category preferences
    if enabled, ok := prefs.CategoryPreferences[notif.Category]; ok && !enabled {
        return false, nil
    }
    
    // Check quiet hours
    if prefs.QuietHours != nil && prefs.QuietHours.Enabled {
        if s.isInQuietHours(prefs.QuietHours, prefs.Timezone) {
            // Skip unless critical
            return notif.Priority == domain.PriorityCritical, nil
        }
    }
    
    return true, nil
}

// isInQuietHours checks if current time is within quiet hours
func (s *NotificationService) isInQuietHours(qh *domain.QuietHours, timezone string) bool {
    loc, err := time.LoadLocation(timezone)
    if err != nil {
        loc = time.UTC
    }
    
    now := time.Now().In(loc)
    currentTime := now.Format("15:04")
    
    // Simple comparison (assumes start < end)
    if qh.StartTime <= qh.EndTime {
        return currentTime >= qh.StartTime && currentTime <= qh.EndTime
    }
    
    // Handles overnight (e.g., 22:00 to 07:00)
    return currentTime >= qh.StartTime || currentTime <= qh.EndTime
}

// renderTemplate renders notification from template
func (s *NotificationService) renderTemplate(ctx context.Context, notif *domain.Notification) error {
    // Try cache
    template, err := s.cache.GetTemplate(ctx, notif.TemplateID)
    if err != nil || template == nil {
        // Load from database
        template, err = s.templateRepo.GetByID(ctx, notif.TemplateID)
        if err != nil {
            return err
        }
        
        // Cache it
        _ = s.cache.CacheTemplate(ctx, template)
    }
    
    if !template.Active {
        return fmt.Errorf("template is inactive")
    }
    
    // Render subject and body
    if notif.Subject == "" {
        notif.Subject = s.renderString(template.Subject, notif.TemplateVars)
    }
    notif.Body = s.renderString(template.Body, notif.TemplateVars)
    
    return nil
}

// renderString renders a template string with variables
func (s *NotificationService) renderString(template string, vars map[string]interface{}) string {
    result := template
    for key, value := range vars {
        placeholder := fmt.Sprintf("{{%s}}", key)
        result = strings.ReplaceAll(result, placeholder, fmt.Sprintf("%v", value))
    }
    return result
}

// getProvider gets provider instance
func (s *NotificationService) getProvider(providerType domain.ProviderType) (provider.NotificationProvider, error) {
    // This would typically load provider config from config/secrets
    // For now, assume factory has providers configured
    return s.providerFactory.GetProvider(providerType)
}

// handleSendError handles send errors
func (s *NotificationService) handleSendError(ctx context.Context, notif *domain.Notification, err error) error {
    now := time.Now().UTC()
    notif.Status = domain.StatusFailed
    notif.FailedAt = &now
    notif.ErrorMessage = err.Error()
    notif.UpdatedAt = now
    
    if updateErr := s.repo.Update(ctx, notif); updateErr != nil {
        s.logger.Error("failed to update notification after error",
            zap.String("notification_id", notif.ID),
            zap.Error(updateErr),
        )
    }
    
    // Publish event
    if pubErr := s.eventPublisher.PublishNotificationFailed(ctx, notif, err); pubErr != nil {
        s.logger.Warn("failed to publish event", zap.Error(pubErr))
    }
    
    // Log audit
    if auditErr := s.auditLogger.LogNotificationEvent(ctx, domain.ActionSend, notif, domain.AuditStatusFailure, map[string]interface{}{
        "error": err.Error(),
    }); auditErr != nil {
        s.logger.Warn("failed to log audit", zap.Error(auditErr))
    }
    
    return err
}

// Cache interface
type Cache interface {
    GetUserPreferences(ctx context.Context, userID string) (*domain.UserPreferences, error)
    CacheUserPreferences(ctx context.Context, userID string, prefs *domain.UserPreferences) error
    GetTemplate(ctx context.Context, templateID string) (*domain.NotificationTemplate, error)
    CacheTemplate(ctx context.Context, template *domain.NotificationTemplate) error
    InvalidateUserCache(ctx context.Context, userID string) error
}
```

## Usage Example

```go
package main

import (
    "context"
    
    "github.com/your-org/notification-system/internal/domain"
    "github.com/your-org/notification-system/internal/service"
)

func main() {
    // Initialize service (see main.go for full setup)
    notificationService := service.NewNotificationService(...)
    
    ctx := context.Background()
    
    // Create and send notification
    notification := &domain.Notification{
        UserID:   "user-123",
        Type:     domain.NotificationTypePush,
        Provider: domain.ProviderFCM,
        Category: "order",
        Priority: domain.PriorityHigh,
        Subject:  "Order Confirmed",
        Body:     "Your order #12345 has been confirmed!",
        Data: map[string]interface{}{
            "order_id": "12345",
            "action":   "view_order",
        },
        Metadata: map[string]string{
            "device_token": "fcm-token-here",
        },
    }
    
    // Create
    if err := notificationService.Create(ctx, notification); err != nil {
        log.Fatal(err)
    }
    
    // Send
    if err := notificationService.Send(ctx, notification); err != nil {
        log.Printf("Failed to send: %v", err)
        
        // Will be retried automatically by worker
    }
}
```
