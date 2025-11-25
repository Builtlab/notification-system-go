# Domain Models

## Core Domain Entities

### 1. Notification Model

```go
package domain

import (
    "time"
)

// Notification represents a notification to be sent
type Notification struct {
    ID            string                 `json:"id" db:"id"`
    UserID        string                 `json:"user_id" db:"user_id"`
    Type          NotificationType       `json:"type" db:"type"`
    Provider      ProviderType           `json:"provider" db:"provider"`
    Category      string                 `json:"category" db:"category"`
    Priority      Priority               `json:"priority" db:"priority"`
    Subject       string                 `json:"subject" db:"subject"`
    Body          string                 `json:"body" db:"body"`
    Data          map[string]interface{} `json:"data" db:"data"`
    Status        NotificationStatus     `json:"status" db:"status"`
    ScheduledAt   *time.Time             `json:"scheduled_at,omitempty" db:"scheduled_at"`
    SentAt        *time.Time             `json:"sent_at,omitempty" db:"sent_at"`
    FailedAt      *time.Time             `json:"failed_at,omitempty" db:"failed_at"`
    ErrorMessage  string                 `json:"error_message,omitempty" db:"error_message"`
    RetryCount    int                    `json:"retry_count" db:"retry_count"`
    MaxRetries    int                    `json:"max_retries" db:"max_retries"`
    TemplateID    string                 `json:"template_id,omitempty" db:"template_id"`
    TemplateVars  map[string]interface{} `json:"template_vars,omitempty" db:"template_vars"`
    Metadata      map[string]string      `json:"metadata,omitempty" db:"metadata"`
    CreatedAt     time.Time              `json:"created_at" db:"created_at"`
    UpdatedAt     time.Time              `json:"updated_at" db:"updated_at"`
}

// NotificationType defines the type of notification
type NotificationType string

const (
    NotificationTypePush  NotificationType = "push"
    NotificationTypeEmail NotificationType = "email"
    NotificationTypeSMS   NotificationType = "sms"
    NotificationTypeInApp NotificationType = "in_app"
)

// ProviderType defines the provider to use
type ProviderType string

const (
    ProviderFCM   ProviderType = "fcm"
    ProviderAPNS  ProviderType = "apns"
    ProviderSES   ProviderType = "ses"
    ProviderSMTP  ProviderType = "smtp"
    ProviderTwilio ProviderType = "twilio"
    ProviderSNS   ProviderType = "sns"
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
```

### 2. Push Notification Model

```go
package domain

// PushNotification represents a push notification payload
type PushNotification struct {
    Notification
    DeviceTokens []string               `json:"device_tokens"`
    Title        string                 `json:"title"`
    Sound        string                 `json:"sound,omitempty"`
    Badge        *int                   `json:"badge,omitempty"`
    ClickAction  string                 `json:"click_action,omitempty"`
    ImageURL     string                 `json:"image_url,omitempty"`
    CustomData   map[string]interface{} `json:"custom_data,omitempty"`
    TimeToLive   int                    `json:"ttl,omitempty"` // seconds
}

// FCMPayload represents Firebase Cloud Messaging payload
type FCMPayload struct {
    Message FCMMessage `json:"message"`
}

type FCMMessage struct {
    Token        string                 `json:"token,omitempty"`
    Tokens       []string               `json:"tokens,omitempty"`
    Topic        string                 `json:"topic,omitempty"`
    Condition    string                 `json:"condition,omitempty"`
    Notification FCMNotification        `json:"notification,omitempty"`
    Data         map[string]string      `json:"data,omitempty"`
    Android      *FCMAndroidConfig      `json:"android,omitempty"`
    APNS         *FCMApnsConfig         `json:"apns,omitempty"`
    WebPush      *FCMWebPushConfig      `json:"webpush,omitempty"`
}

type FCMNotification struct {
    Title    string `json:"title,omitempty"`
    Body     string `json:"body,omitempty"`
    ImageURL string `json:"image,omitempty"`
}

type FCMAndroidConfig struct {
    Priority     string                 `json:"priority,omitempty"` // normal, high
    TTL          string                 `json:"ttl,omitempty"`
    Notification FCMAndroidNotification `json:"notification,omitempty"`
}

type FCMAndroidNotification struct {
    Title       string `json:"title,omitempty"`
    Body        string `json:"body,omitempty"`
    Icon        string `json:"icon,omitempty"`
    Color       string `json:"color,omitempty"`
    Sound       string `json:"sound,omitempty"`
    Tag         string `json:"tag,omitempty"`
    ClickAction string `json:"click_action,omitempty"`
}

type FCMApnsConfig struct {
    Headers map[string]string `json:"headers,omitempty"`
    Payload FCMApnsPayload    `json:"payload,omitempty"`
}

type FCMApnsPayload struct {
    Aps FCMAps `json:"aps,omitempty"`
}

type FCMAps struct {
    Alert            interface{} `json:"alert,omitempty"`
    Badge            *int        `json:"badge,omitempty"`
    Sound            string      `json:"sound,omitempty"`
    ContentAvailable int         `json:"content-available,omitempty"`
    Category         string      `json:"category,omitempty"`
    ThreadID         string      `json:"thread-id,omitempty"`
}

type FCMWebPushConfig struct {
    Headers      map[string]string      `json:"headers,omitempty"`
    Data         map[string]string      `json:"data,omitempty"`
    Notification map[string]interface{} `json:"notification,omitempty"`
}
```

### 3. Audit Log Model

```go
package domain

// AuditLog represents an audit trail entry
type AuditLog struct {
    ID           string                 `json:"id" db:"id"`
    Timestamp    time.Time              `json:"timestamp" db:"timestamp"`
    Action       AuditAction            `json:"action" db:"action"`
    ActorID      string                 `json:"actor_id" db:"actor_id"`
    ActorType    string                 `json:"actor_type" db:"actor_type"` // user, system, service
    ResourceType string                 `json:"resource_type" db:"resource_type"`
    ResourceID   string                 `json:"resource_id" db:"resource_id"`
    Status       AuditStatus            `json:"status" db:"status"`
    Details      map[string]interface{} `json:"details" db:"details"`
    Changes      *AuditChanges          `json:"changes,omitempty" db:"changes"`
    IPAddress    string                 `json:"ip_address,omitempty" db:"ip_address"`
    UserAgent    string                 `json:"user_agent,omitempty" db:"user_agent"`
    RequestID    string                 `json:"request_id,omitempty" db:"request_id"`
    TraceID      string                 `json:"trace_id,omitempty" db:"trace_id"`
    Duration     int64                  `json:"duration_ms,omitempty" db:"duration_ms"`
}

type AuditAction string

const (
    ActionCreate AuditAction = "create"
    ActionRead   AuditAction = "read"
    ActionUpdate AuditAction = "update"
    ActionDelete AuditAction = "delete"
    ActionSend   AuditAction = "send"
    ActionRetry  AuditAction = "retry"
    ActionCancel AuditAction = "cancel"
)

type AuditStatus string

const (
    AuditStatusSuccess AuditStatus = "success"
    AuditStatusFailure AuditStatus = "failure"
    AuditStatusPartial AuditStatus = "partial"
)

type AuditChanges struct {
    Before map[string]interface{} `json:"before,omitempty"`
    After  map[string]interface{} `json:"after,omitempty"`
}
```

### 4. Event Model

```go
package domain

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

type EventType string

const (
    EventNotificationCreated   EventType = "notification.created"
    EventNotificationScheduled EventType = "notification.scheduled"
    EventNotificationQueued    EventType = "notification.queued"
    EventNotificationSent      EventType = "notification.sent"
    EventNotificationFailed    EventType = "notification.failed"
    EventNotificationCancelled EventType = "notification.cancelled"
    EventUserPreferencesUpdated EventType = "user.preferences.updated"
    EventDeviceTokenRegistered EventType = "device.token.registered"
)

type EventMetadata struct {
    CorrelationID string            `json:"correlation_id"`
    CausationID   string            `json:"causation_id"`
    UserID        string            `json:"user_id,omitempty"`
    RequestID     string            `json:"request_id,omitempty"`
    Environment   string            `json:"environment,omitempty"`
    Tags          map[string]string `json:"tags,omitempty"`
}
```

### 5. User Preferences Model

```go
package domain

// UserPreferences stores user notification preferences
type UserPreferences struct {
    UserID              string                    `json:"user_id" db:"user_id"`
    EnablePush          bool                      `json:"enable_push" db:"enable_push"`
    EnableEmail         bool                      `json:"enable_email" db:"enable_email"`
    EnableSMS           bool                      `json:"enable_sms" db:"enable_sms"`
    EnableInApp         bool                      `json:"enable_in_app" db:"enable_in_app"`
    QuietHours          *QuietHours               `json:"quiet_hours,omitempty" db:"quiet_hours"`
    CategoryPreferences map[string]bool           `json:"category_preferences" db:"category_preferences"`
    DeviceTokens        []DeviceToken             `json:"device_tokens" db:"device_tokens"`
    Language            string                    `json:"language" db:"language"`
    Timezone            string                    `json:"timezone" db:"timezone"`
    CreatedAt           time.Time                 `json:"created_at" db:"created_at"`
    UpdatedAt           time.Time                 `json:"updated_at" db:"updated_at"`
}

type QuietHours struct {
    Enabled   bool   `json:"enabled"`
    StartTime string `json:"start_time"` // HH:MM format
    EndTime   string `json:"end_time"`   // HH:MM format
    Days      []int  `json:"days"`       // 0-6, Sunday = 0
}

type DeviceToken struct {
    Token      string       `json:"token"`
    Platform   Platform     `json:"platform"`
    AppVersion string       `json:"app_version,omitempty"`
    DeviceID   string       `json:"device_id,omitempty"`
    Active     bool         `json:"active"`
    CreatedAt  time.Time    `json:"created_at"`
    LastUsedAt time.Time    `json:"last_used_at"`
}

type Platform string

const (
    PlatformIOS     Platform = "ios"
    PlatformAndroid Platform = "android"
    PlatformWeb     Platform = "web"
)
```

### 6. Template Model

```go
package domain

// NotificationTemplate represents a reusable notification template
type NotificationTemplate struct {
    ID           string                       `json:"id" db:"id"`
    Name         string                       `json:"name" db:"name"`
    Description  string                       `json:"description" db:"description"`
    Type         NotificationType             `json:"type" db:"type"`
    Category     string                       `json:"category" db:"category"`
    Subject      string                       `json:"subject" db:"subject"`
    Body         string                       `json:"body" db:"body"`
    Variables    []TemplateVariable           `json:"variables" db:"variables"`
    Localization map[string]LocalizedTemplate `json:"localization" db:"localization"`
    Metadata     map[string]string            `json:"metadata" db:"metadata"`
    Active       bool                         `json:"active" db:"active"`
    Version      int                          `json:"version" db:"version"`
    CreatedBy    string                       `json:"created_by" db:"created_by"`
    CreatedAt    time.Time                    `json:"created_at" db:"created_at"`
    UpdatedAt    time.Time                    `json:"updated_at" db:"updated_at"`
}

type TemplateVariable struct {
    Name        string `json:"name"`
    Type        string `json:"type"` // string, number, boolean, date
    Required    bool   `json:"required"`
    Default     string `json:"default,omitempty"`
    Description string `json:"description,omitempty"`
}

type LocalizedTemplate struct {
    Subject string `json:"subject"`
    Body    string `json:"body"`
}
```

### 7. Error Types

```go
package domain

import "errors"

var (
    // Validation errors
    ErrInvalidUserID      = errors.New("invalid user ID")
    ErrInvalidType        = errors.New("invalid notification type")
    ErrEmptyBody          = errors.New("notification body is empty")
    ErrInvalidTemplate    = errors.New("invalid template")
    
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
```

## Database Schema

### SQL Schema

```sql
-- Notifications table
CREATE TABLE notifications (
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

CREATE INDEX idx_notifications_user_id ON notifications(user_id);
CREATE INDEX idx_notifications_status ON notifications(status) WHERE status IN ('pending', 'failed');
CREATE INDEX idx_notifications_scheduled ON notifications(scheduled_at) WHERE scheduled_at IS NOT NULL;
CREATE INDEX idx_notifications_created ON notifications(created_at DESC);

-- Audit logs table (partitioned)
CREATE TABLE audit_logs (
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
) PARTITION BY RANGE (timestamp);

CREATE INDEX idx_audit_logs_timestamp ON audit_logs(timestamp DESC);
CREATE INDEX idx_audit_logs_resource ON audit_logs(resource_type, resource_id);
CREATE INDEX idx_audit_logs_actor ON audit_logs(actor_id);

-- User preferences table
CREATE TABLE user_preferences (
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
CREATE TABLE notification_templates (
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

CREATE INDEX idx_templates_name ON notification_templates(name);
CREATE INDEX idx_templates_type ON notification_templates(type);
CREATE INDEX idx_templates_active ON notification_templates(active);

-- Device tokens table
CREATE TABLE device_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id VARCHAR(255) NOT NULL,
    token TEXT NOT NULL UNIQUE,
    platform VARCHAR(20) NOT NULL,
    app_version VARCHAR(50),
    device_id VARCHAR(255),
    active BOOLEAN DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_device_tokens_user_id ON device_tokens(user_id);
CREATE INDEX idx_device_tokens_token ON device_tokens(token);
CREATE INDEX idx_device_tokens_active ON device_tokens(active) WHERE active = true;
```
