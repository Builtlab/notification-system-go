package notification

import "errors"

var (
	// Validation errors
	ErrInvalidUserID = errors.New("invalid user ID")
	ErrInvalidType   = errors.New("invalid notification type")
	ErrEmptyBody     = errors.New("notification body is empty")
	ErrInvalidTemplate = errors.New("invalid template")
	
	// Business logic errors
	ErrNotificationNotFound    = errors.New("notification not found")
	ErrTemplateNotFound        = errors.New("template not found")
	ErrPreferencesNotFound     = errors.New("user preferences not found")
	ErrDeviceTokenNotFound     = errors.New("device token not found")
	ErrMaxRetriesExceeded      = errors.New("max retries exceeded")
	ErrNotificationCancelled   = errors.New("notification cancelled")
	ErrQuietHours              = errors.New("notification blocked by quiet hours")
	ErrUserOptedOut            = errors.New("user opted out of notifications")
	
	// Provider errors
	ErrProviderUnavailable     = errors.New("provider unavailable")
	ErrInvalidToken            = errors.New("invalid device token")
	ErrInvalidCredentials      = errors.New("invalid provider credentials")
	ErrRateLimitExceeded       = errors.New("rate limit exceeded")
	
	// System errors
	ErrQueueFull               = errors.New("queue is full")
	ErrDatabaseConnection      = errors.New("database connection failed")
	ErrCircuitBreakerOpen      = errors.New("circuit breaker is open")
)
