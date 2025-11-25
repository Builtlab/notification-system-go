package notification

import "time"

// NotificationType defines the type of notification
type NotificationType string

const (
	TypePush  NotificationType = "push"
	TypeEmail NotificationType = "email"
	TypeSMS   NotificationType = "sms"
	TypeInApp NotificationType = "in_app"
)

// ProviderType defines the provider to use
type ProviderType string

const (
	ProviderFCM    ProviderType = "fcm"
	ProviderAPNS   ProviderType = "apns"
	ProviderSES    ProviderType = "ses"
	ProviderSMTP   ProviderType = "smtp"
	ProviderTwilio ProviderType = "twilio"
	ProviderSNS    ProviderType = "sns"
)

// Priority defines notification priority
type Priority string

const (
	PriorityCritical Priority = "critical"
	PriorityHigh     Priority = "high"
	PriorityNormal   Priority = "normal"
	PriorityLow      Priority = "low"
)

// NotificationStatus represents the current state
type NotificationStatus string

const (
	StatusPending   NotificationStatus = "pending"
	StatusQueued    NotificationStatus = "queued"
	StatusSending   NotificationStatus = "sending"
	StatusSent      NotificationStatus = "sent"
	StatusFailed    NotificationStatus = "failed"
	StatusCancelled NotificationStatus = "cancelled"
)

// EventType represents event types
type EventType string

const (
	EventNotificationCreated        EventType = "notification.created"
	EventNotificationScheduled      EventType = "notification.scheduled"
	EventNotificationQueued         EventType = "notification.queued"
	EventNotificationSent           EventType = "notification.sent"
	EventNotificationFailed         EventType = "notification.failed"
	EventNotificationCancelled      EventType = "notification.cancelled"
	EventUserPreferencesUpdated     EventType = "user.preferences.updated"
	EventDeviceTokenRegistered      EventType = "device.token.registered"
)

// Notification represents a notification to be sent
type Notification struct {
	ID            string                 `json:"id"`
	UserID        string                 `json:"user_id"`
	Type          NotificationType       `json:"type"`
	Provider      ProviderType           `json:"provider"`
	Category      string                 `json:"category"`
	Priority      Priority               `json:"priority"`
	Subject       string                 `json:"subject"`
	Body          string                 `json:"body"`
	Data          map[string]interface{} `json:"data,omitempty"`
	Status        NotificationStatus     `json:"status"`
	ScheduledAt   *time.Time             `json:"scheduled_at,omitempty"`
	SentAt        *time.Time             `json:"sent_at,omitempty"`
	FailedAt      *time.Time             `json:"failed_at,omitempty"`
	ErrorMessage  string                 `json:"error_message,omitempty"`
	RetryCount    int                    `json:"retry_count"`
	MaxRetries    int                    `json:"max_retries"`
	TemplateID    string                 `json:"template_id,omitempty"`
	TemplateVars  map[string]interface{} `json:"template_vars,omitempty"`
	Metadata      map[string]string      `json:"metadata,omitempty"`
	CreatedAt     time.Time              `json:"created_at"`
	UpdatedAt     time.Time              `json:"updated_at"`
}

// UserPreferences stores user notification preferences
type UserPreferences struct {
	UserID              string            `json:"user_id"`
	EnablePush          bool              `json:"enable_push"`
	EnableEmail         bool              `json:"enable_email"`
	EnableSMS           bool              `json:"enable_sms"`
	EnableInApp         bool              `json:"enable_in_app"`
	QuietHours          *QuietHours       `json:"quiet_hours,omitempty"`
	CategoryPreferences map[string]bool   `json:"category_preferences"`
	DeviceTokens        []DeviceToken     `json:"device_tokens"`
	Language            string            `json:"language"`
	Timezone            string            `json:"timezone"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

// QuietHours defines quiet hours settings
type QuietHours struct {
	Enabled   bool   `json:"enabled"`
	StartTime string `json:"start_time"` // HH:MM format
	EndTime   string `json:"end_time"`   // HH:MM format
	Days      []int  `json:"days"`       // 0-6, Sunday = 0
}

// DeviceToken represents a device token
type DeviceToken struct {
	Token      string    `json:"token"`
	Platform   string    `json:"platform"` // ios, android, web
	AppVersion string    `json:"app_version,omitempty"`
	DeviceID   string    `json:"device_id,omitempty"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
}

// NotificationTemplate represents a reusable notification template
type NotificationTemplate struct {
	ID           string                       `json:"id"`
	Name         string                       `json:"name"`
	Description  string                       `json:"description"`
	Type         NotificationType             `json:"type"`
	Category     string                       `json:"category"`
	Subject      string                       `json:"subject"`
	Body         string                       `json:"body"`
	Variables    []TemplateVariable           `json:"variables"`
	Localization map[string]LocalizedTemplate `json:"localization"`
	Metadata     map[string]string            `json:"metadata"`
	Active       bool                         `json:"active"`
	Version      int                          `json:"version"`
	CreatedBy    string                       `json:"created_by"`
	CreatedAt    time.Time                    `json:"created_at"`
	UpdatedAt    time.Time                    `json:"updated_at"`
}

// TemplateVariable defines a template variable
type TemplateVariable struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // string, number, boolean, date
	Required    bool   `json:"required"`
	Default     string `json:"default,omitempty"`
	Description string `json:"description,omitempty"`
}

// LocalizedTemplate represents a localized version of a template
type LocalizedTemplate struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// AuditLog represents an audit trail entry
type AuditLog struct {
	ID           string                 `json:"id"`
	Timestamp    time.Time              `json:"timestamp"`
	Action       string                 `json:"action"`
	ActorID      string                 `json:"actor_id"`
	ActorType    string                 `json:"actor_type"`
	ResourceType string                 `json:"resource_type"`
	ResourceID   string                 `json:"resource_id"`
	Status       string                 `json:"status"`
	Details      map[string]interface{} `json:"details"`
	Changes      *AuditChanges          `json:"changes,omitempty"`
	IPAddress    string                 `json:"ip_address,omitempty"`
	UserAgent    string                 `json:"user_agent,omitempty"`
	RequestID    string                 `json:"request_id,omitempty"`
	TraceID      string                 `json:"trace_id,omitempty"`
	Duration     int64                  `json:"duration_ms,omitempty"`
}

// AuditChanges represents before/after state
type AuditChanges struct {
	Before map[string]interface{} `json:"before,omitempty"`
	After  map[string]interface{} `json:"after,omitempty"`
}

// AuditFilter for querying audit logs
type AuditFilter struct {
	ActorID      string
	ResourceType string
	ResourceID   string
	Action       string
	StartTime    time.Time
	EndTime      time.Time
	Limit        int
	Offset       int
}

// Event represents a domain event
type Event struct {
	ID        string                 `json:"id"`
	Type      EventType              `json:"type"`
	Timestamp time.Time              `json:"timestamp"`
	Source    string                 `json:"source"`
	Payload   map[string]interface{} `json:"payload"`
	Metadata  EventMetadata          `json:"metadata"`
	Version   string                 `json:"version"`
}

// EventMetadata holds event metadata
type EventMetadata struct {
	CorrelationID string            `json:"correlation_id"`
	CausationID   string            `json:"causation_id"`
	UserID        string            `json:"user_id,omitempty"`
	RequestID     string            `json:"request_id,omitempty"`
	Environment   string            `json:"environment,omitempty"`
	Tags          map[string]string `json:"tags,omitempty"`
}

// Validate validates the notification
func (n *Notification) Validate() error {
	if n.UserID == "" {
		return ErrInvalidUserID
	}
	if n.Type == "" {
		return ErrInvalidType
	}
	if n.Body == "" && n.TemplateID == "" {
		return ErrEmptyBody
	}
	return nil
}

// IsRetryable checks if notification can be retried
func (n *Notification) IsRetryable() bool {
	return n.RetryCount < n.MaxRetries && n.Status == StatusFailed
}
