package notification

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Service handles the business logic for notifications
type Service struct {
	notifRepo       NotificationRepository
	prefsRepo       UserPreferencesRepository
	templateRepo    TemplateRepository
	providerFactory *ProviderFactory
	eventPublisher  *EventPublisher
	auditLogger     *AuditLogger
	cache           Cache
	logger          *zap.Logger
}

// NewService creates a new notification service
func NewService(
	notifRepo NotificationRepository,
	prefsRepo UserPreferencesRepository,
	templateRepo TemplateRepository,
	providerFactory *ProviderFactory,
	eventPublisher *EventPublisher,
	auditLogger *AuditLogger,
	cache Cache,
	logger *zap.Logger,
) *Service {
	return &Service{
		notifRepo:       notifRepo,
		prefsRepo:       prefsRepo,
		templateRepo:    templateRepo,
		providerFactory: providerFactory,
		eventPublisher:  eventPublisher,
		auditLogger:     auditLogger,
		cache:           cache,
		logger:          logger,
	}
}

// Send sends a notification immediately
func (s *Service) Send(ctx context.Context, notif *Notification) error {
	// Set defaults
	if notif.ID == "" {
		notif.ID = uuid.New().String()
	}
	if notif.Status == "" {
		notif.Status = StatusPending
	}
	if notif.MaxRetries == 0 {
		notif.MaxRetries = 3
	}
	
	// Validate
	if err := notif.Validate(); err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}
	
	// Check preferences
	shouldSend, err := s.shouldSendNotification(ctx, notif)
	if err != nil {
		return fmt.Errorf("check preferences: %w", err)
	}
	if !shouldSend {
		notif.Status = StatusCancelled
		return ErrUserOptedOut
	}
	
	// Get provider
	provider, err := s.providerFactory.GetProvider(notif.Provider)
	if err != nil {
		return err
	}
	
	// Send
	notif.Status = StatusSending
	err = provider.Send(ctx, notif)
	
	if err != nil {
		notif.Status = StatusFailed
		now := time.Now()
		notif.FailedAt = &now
		notif.ErrorMessage = err.Error()
		return err
	}
	
	notif.Status = StatusSent
	now := time.Now()
	notif.SentAt = &now
	
	// Save to database
	if s.notifRepo != nil {
		_ = s.notifRepo.Update(ctx, notif)
	}
	
	return nil
}

// Create creates a notification without sending
func (s *Service) Create(ctx context.Context, notif *Notification) error {
	if notif.ID == "" {
		notif.ID = uuid.New().String()
	}
	if notif.Status == "" {
		notif.Status = StatusPending
	}
	notif.CreatedAt = time.Now()
	notif.UpdatedAt = time.Now()
	
	if err := notif.Validate(); err != nil {
		return err
	}
	
	if s.notifRepo != nil {
		return s.notifRepo.Create(ctx, notif)
	}
	
	return nil
}

// SendBatch sends multiple notifications
func (s *Service) SendBatch(ctx context.Context, notifications []*Notification) error {
	for _, notif := range notifications {
		if err := s.Send(ctx, notif); err != nil {
			s.logger.Error("failed to send notification in batch",
				zap.String("notification_id", notif.ID),
				zap.Error(err),
			)
		}
	}
	return nil
}

// GetByID retrieves a notification by ID
func (s *Service) GetByID(ctx context.Context, id string) (*Notification, error) {
	if s.notifRepo == nil {
		return nil, fmt.Errorf("repository not initialized")
	}
	return s.notifRepo.GetByID(ctx, id)
}

// GetByUserID retrieves notifications for a user
func (s *Service) GetByUserID(ctx context.Context, userID string, limit int) ([]*Notification, error) {
	if s.notifRepo == nil {
		return nil, fmt.Errorf("repository not initialized")
	}
	return s.notifRepo.GetByUserID(ctx, userID, limit)
}

// Cancel cancels a pending notification
func (s *Service) Cancel(ctx context.Context, notificationID string) error {
	if s.notifRepo == nil {
		return fmt.Errorf("repository not initialized")
	}
	
	notif, err := s.notifRepo.GetByID(ctx, notificationID)
	if err != nil {
		return err
	}
	
	if notif.Status != StatusPending && notif.Status != StatusQueued {
		return fmt.Errorf("cannot cancel notification with status %s", notif.Status)
	}
	
	notif.Status = StatusCancelled
	notif.UpdatedAt = time.Now()
	
	return s.notifRepo.Update(ctx, notif)
}

// shouldSendNotification checks if notification should be sent
func (s *Service) shouldSendNotification(ctx context.Context, notif *Notification) (bool, error) {
	if s.prefsRepo == nil {
		return true, nil
	}
	
	prefs, err := s.prefsRepo.GetByUserID(ctx, notif.UserID)
	if err != nil {
		if err == ErrPreferencesNotFound {
			return true, nil
		}
		return false, err
	}
	
	// Check notification type
	switch notif.Type {
	case TypePush:
		if !prefs.EnablePush {
			return false, nil
		}
	case TypeEmail:
		if !prefs.EnableEmail {
			return false, nil
		}
	case TypeSMS:
		if !prefs.EnableSMS {
			return false, nil
		}
	}
	
	// Check category
	if enabled, ok := prefs.CategoryPreferences[notif.Category]; ok && !enabled {
		return false, nil
	}
	
	return true, nil
}

// renderString renders template variables
func (s *Service) renderString(template string, vars map[string]interface{}) string {
	result := template
	for key, value := range vars {
		placeholder := fmt.Sprintf("{{%s}}", key)
		result = strings.ReplaceAll(result, placeholder, fmt.Sprintf("%v", value))
	}
	return result
}
