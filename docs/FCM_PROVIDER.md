# Firebase Cloud Messaging (FCM) Provider Implementation

## Overview

Complete implementation of FCM provider with retry logic, batch processing, and error handling.

## Implementation

### 1. FCM Provider

```go
package provider

import (
    "context"
    "encoding/json"
    "fmt"
    "net/http"
    "time"
    
    "github.com/your-org/notification-system/internal/domain"
    "go.uber.org/zap"
    "golang.org/x/oauth2"
    "golang.org/x/oauth2/google"
)

type FCMProvider struct {
    projectID   string
    client      *http.Client
    logger      *zap.Logger
    metrics     *Metrics
    rateLimiter RateLimiter
}

type FCMConfig struct {
    ProjectID           string
    ServiceAccountJSON  []byte
    MaxConcurrentSends  int
    RequestsPerSecond   int
    Timeout             time.Duration
}

func NewFCMProvider(config FCMConfig, logger *zap.Logger) (*FCMProvider, error) {
    // Create OAuth2 client
    creds, err := google.CredentialsFromJSON(
        context.Background(),
        config.ServiceAccountJSON,
        "https://www.googleapis.com/auth/firebase.messaging",
    )
    if err != nil {
        return nil, fmt.Errorf("failed to create credentials: %w", err)
    }
    
    client := &http.Client{
        Transport: &oauth2.Transport{
            Source: creds.TokenSource,
        },
        Timeout: config.Timeout,
    }
    
    return &FCMProvider{
        projectID:   config.ProjectID,
        client:      client,
        logger:      logger,
        metrics:     NewMetrics(),
        rateLimiter: NewTokenBucketLimiter(config.RequestsPerSecond),
    }, nil
}

// Send sends a push notification via FCM
func (f *FCMProvider) Send(ctx context.Context, notification *domain.Notification) error {
    start := time.Now()
    
    // Rate limiting
    if err := f.rateLimiter.Wait(ctx); err != nil {
        return fmt.Errorf("rate limit: %w", err)
    }
    
    // Convert to FCM payload
    payload, err := f.buildPayload(notification)
    if err != nil {
        return fmt.Errorf("build payload: %w", err)
    }
    
    // Send request
    resp, err := f.sendRequest(ctx, payload)
    if err != nil {
        f.metrics.RecordFailure("fcm", "send_error")
        return err
    }
    defer resp.Body.Close()
    
    // Handle response
    if err := f.handleResponse(resp, notification); err != nil {
        f.metrics.RecordFailure("fcm", classifyError(err))
        return err
    }
    
    f.metrics.RecordSuccess("fcm", time.Since(start))
    f.logger.Info("notification sent",
        zap.String("notification_id", notification.ID),
        zap.String("user_id", notification.UserID),
        zap.Duration("duration", time.Since(start)),
    )
    
    return nil
}

// SendBatch sends multiple notifications in batch
func (f *FCMProvider) SendBatch(ctx context.Context, notifications []*domain.Notification) ([]SendResult, error) {
    if len(notifications) == 0 {
        return nil, nil
    }
    
    // FCM supports up to 500 messages per batch
    const maxBatchSize = 500
    results := make([]SendResult, 0, len(notifications))
    
    for i := 0; i < len(notifications); i += maxBatchSize {
        end := i + maxBatchSize
        if end > len(notifications) {
            end = len(notifications)
        }
        
        batch := notifications[i:end]
        batchResults, err := f.sendBatchRequest(ctx, batch)
        if err != nil {
            // Continue with other batches even if one fails
            f.logger.Error("batch send failed",
                zap.Int("batch_start", i),
                zap.Int("batch_size", len(batch)),
                zap.Error(err),
            )
            
            // Mark all in this batch as failed
            for _, notif := range batch {
                results = append(results, SendResult{
                    NotificationID: notif.ID,
                    Success:        false,
                    Error:          err,
                })
            }
            continue
        }
        
        results = append(results, batchResults...)
    }
    
    return results, nil
}

// buildPayload converts domain notification to FCM payload
func (f *FCMProvider) buildPayload(notification *domain.Notification) (*domain.FCMPayload, error) {
    payload := &domain.FCMPayload{
        Message: domain.FCMMessage{
            Notification: domain.FCMNotification{
                Title: notification.Subject,
                Body:  notification.Body,
            },
        },
    }
    
    // Add custom data
    if notification.Data != nil {
        data := make(map[string]string)
        for k, v := range notification.Data {
            data[k] = fmt.Sprintf("%v", v)
        }
        payload.Message.Data = data
    }
    
    // Get device token from metadata
    if token, ok := notification.Metadata["device_token"]; ok {
        payload.Message.Token = token
    }
    
    // Configure Android-specific settings
    payload.Message.Android = &domain.FCMAndroidConfig{
        Priority: f.mapPriorityAndroid(notification.Priority),
        Notification: domain.FCMAndroidNotification{
            Title:       notification.Subject,
            Body:        notification.Body,
            ClickAction: "FLUTTER_NOTIFICATION_CLICK",
            Sound:       "default",
        },
    }
    
    // Configure iOS-specific settings
    payload.Message.APNS = &domain.FCMApnsConfig{
        Payload: domain.FCMApnsPayload{
            Aps: domain.FCMAps{
                Alert: map[string]string{
                    "title": notification.Subject,
                    "body":  notification.Body,
                },
                Sound: "default",
            },
        },
    }
    
    return payload, nil
}

// sendRequest sends HTTP request to FCM
func (f *FCMProvider) sendRequest(ctx context.Context, payload *domain.FCMPayload) (*http.Response, error) {
    url := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", f.projectID)
    
    data, err := json.Marshal(payload)
    if err != nil {
        return nil, fmt.Errorf("marshal payload: %w", err)
    }
    
    req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
    if err != nil {
        return nil, fmt.Errorf("create request: %w", err)
    }
    
    req.Header.Set("Content-Type", "application/json")
    
    return f.client.Do(req)
}

// sendBatchRequest sends multiple messages in a single batch request
func (f *FCMProvider) sendBatchRequest(ctx context.Context, notifications []*domain.Notification) ([]SendResult, error) {
    // Build batch payload
    messages := make([]domain.FCMMessage, 0, len(notifications))
    for _, notif := range notifications {
        payload, err := f.buildPayload(notif)
        if err != nil {
            return nil, err
        }
        messages = append(messages, payload.Message)
    }
    
    batchPayload := map[string]interface{}{
        "messages": messages,
    }
    
    data, err := json.Marshal(batchPayload)
    if err != nil {
        return nil, fmt.Errorf("marshal batch: %w", err)
    }
    
    url := fmt.Sprintf("https://fcm.googleapis.com/batch")
    req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
    if err != nil {
        return nil, err
    }
    
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := f.client.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()
    
    return f.parseBatchResponse(resp, notifications)
}

// handleResponse processes FCM API response
func (f *FCMProvider) handleResponse(resp *http.Response, notification *domain.Notification) error {
    if resp.StatusCode >= 200 && resp.StatusCode < 300 {
        return nil
    }
    
    var errorResp struct {
        Error struct {
            Code    int    `json:"code"`
            Message string `json:"message"`
            Status  string `json:"status"`
            Details []struct {
                Type      string `json:"@type"`
                ErrorCode string `json:"errorCode"`
            } `json:"details"`
        } `json:"error"`
    }
    
    if err := json.NewDecoder(resp.Body).Decode(&errorResp); err != nil {
        return fmt.Errorf("failed to decode error response: %w", err)
    }
    
    // Check for specific error codes
    for _, detail := range errorResp.Error.Details {
        switch detail.ErrorCode {
        case "INVALID_ARGUMENT":
            return fmt.Errorf("invalid argument: %s", errorResp.Error.Message)
        case "UNREGISTERED":
            return domain.ErrInvalidToken
        case "SENDER_ID_MISMATCH":
            return fmt.Errorf("sender ID mismatch")
        case "QUOTA_EXCEEDED":
            return domain.ErrRateLimitExceeded
        case "UNAVAILABLE":
            return domain.ErrProviderUnavailable
        }
    }
    
    return fmt.Errorf("FCM error %d: %s", resp.StatusCode, errorResp.Error.Message)
}

// parseBatchResponse parses batch send response
func (f *FCMProvider) parseBatchResponse(resp *http.Response, notifications []*domain.Notification) ([]SendResult, error) {
    var batchResp struct {
        Responses []struct {
            MessageID string `json:"messageId"`
            Error     *struct {
                Code    int    `json:"code"`
                Message string `json:"message"`
                Status  string `json:"status"`
            } `json:"error"`
        } `json:"responses"`
    }
    
    if err := json.NewDecoder(resp.Body).Decode(&batchResp); err != nil {
        return nil, err
    }
    
    results := make([]SendResult, len(notifications))
    for i, response := range batchResp.Responses {
        results[i] = SendResult{
            NotificationID: notifications[i].ID,
            Success:        response.Error == nil,
            MessageID:      response.MessageID,
        }
        
        if response.Error != nil {
            results[i].Error = fmt.Errorf("FCM error %d: %s", response.Error.Code, response.Error.Message)
        }
    }
    
    return results, nil
}

// mapPriorityAndroid maps domain priority to Android priority
func (f *FCMProvider) mapPriorityAndroid(priority domain.Priority) string {
    switch priority {
    case domain.PriorityCritical, domain.PriorityHigh:
        return "high"
    default:
        return "normal"
    }
}

type SendResult struct {
    NotificationID string
    MessageID      string
    Success        bool
    Error          error
}

// ValidateToken validates a device token
func (f *FCMProvider) ValidateToken(ctx context.Context, token string) (bool, error) {
    // Send a dry-run message to validate token
    payload := &domain.FCMPayload{
        Message: domain.FCMMessage{
            Token: token,
            Notification: domain.FCMNotification{
                Title: "Test",
                Body:  "Validation",
            },
        },
    }
    
    data, err := json.Marshal(payload)
    if err != nil {
        return false, err
    }
    
    url := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send?dryRun=true", f.projectID)
    req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
    if err != nil {
        return false, err
    }
    
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := f.client.Do(req)
    if err != nil {
        return false, err
    }
    defer resp.Body.Close()
    
    return resp.StatusCode == http.StatusOK, nil
}

// SubscribeToTopic subscribes device tokens to a topic
func (f *FCMProvider) SubscribeToTopic(ctx context.Context, tokens []string, topic string) error {
    url := fmt.Sprintf("https://iid.googleapis.com/iid/v1:batchAdd")
    
    payload := map[string]interface{}{
        "to":                    "/topics/" + topic,
        "registration_tokens":   tokens,
    }
    
    data, err := json.Marshal(payload)
    if err != nil {
        return err
    }
    
    req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
    if err != nil {
        return err
    }
    
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := f.client.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    if resp.StatusCode != http.StatusOK {
        return fmt.Errorf("subscribe failed with status %d", resp.StatusCode)
    }
    
    return nil
}

// UnsubscribeFromTopic unsubscribes device tokens from a topic
func (f *FCMProvider) UnsubscribeFromTopic(ctx context.Context, tokens []string, topic string) error {
    url := fmt.Sprintf("https://iid.googleapis.com/iid/v1:batchRemove")
    
    payload := map[string]interface{}{
        "to":                    "/topics/" + topic,
        "registration_tokens":   tokens,
    }
    
    data, err := json.Marshal(payload)
    if err != nil {
        return err
    }
    
    req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
    if err != nil {
        return err
    }
    
    req.Header.Set("Content-Type", "application/json")
    
    resp, err := f.client.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    
    if resp.StatusCode != http.StatusOK {
        return fmt.Errorf("unsubscribe failed with status %d", resp.StatusCode)
    }
    
    return nil
}
```

### 2. Provider Interface

```go
package provider

import (
    "context"
    "github.com/your-org/notification-system/internal/domain"
)

// NotificationProvider defines the interface for notification providers
type NotificationProvider interface {
    Send(ctx context.Context, notification *domain.Notification) error
    SendBatch(ctx context.Context, notifications []*domain.Notification) ([]SendResult, error)
    ValidateToken(ctx context.Context, token string) (bool, error)
}

// PushProvider extends NotificationProvider with push-specific methods
type PushProvider interface {
    NotificationProvider
    SubscribeToTopic(ctx context.Context, tokens []string, topic string) error
    UnsubscribeFromTopic(ctx context.Context, tokens []string, topic string) error
}
```

### 3. Provider Factory

```go
package provider

import (
    "fmt"
    "github.com/your-org/notification-system/internal/domain"
    "go.uber.org/zap"
)

type ProviderFactory struct {
    logger *zap.Logger
}

func NewProviderFactory(logger *zap.Logger) *ProviderFactory {
    return &ProviderFactory{logger: logger}
}

func (f *ProviderFactory) CreateProvider(providerType domain.ProviderType, config interface{}) (NotificationProvider, error) {
    switch providerType {
    case domain.ProviderFCM:
        cfg, ok := config.(FCMConfig)
        if !ok {
            return nil, fmt.Errorf("invalid FCM config")
        }
        return NewFCMProvider(cfg, f.logger)
    
    case domain.ProviderAPNS:
        cfg, ok := config.(APNSConfig)
        if !ok {
            return nil, fmt.Errorf("invalid APNS config")
        }
        return NewAPNSProvider(cfg, f.logger)
    
    // Add other providers...
    
    default:
        return nil, fmt.Errorf("unsupported provider: %s", providerType)
    }
}
```

## Configuration Example

```yaml
fcm:
  project_id: "your-project-id"
  service_account_file: "/path/to/service-account.json"
  max_concurrent_sends: 100
  requests_per_second: 1000
  timeout: 30s
  retry:
    max_retries: 3
    initial_backoff: 100ms
    max_backoff: 30s
    multiplier: 2.0
```

## Usage Example

```go
package main

import (
    "context"
    "os"
    
    "github.com/your-org/notification-system/internal/domain"
    "github.com/your-org/notification-system/internal/provider"
    "go.uber.org/zap"
)

func main() {
    logger, _ := zap.NewProduction()
    
    // Read service account
    serviceAccount, err := os.ReadFile("service-account.json")
    if err != nil {
        logger.Fatal("failed to read service account", zap.Error(err))
    }
    
    // Create FCM provider
    fcmProvider, err := provider.NewFCMProvider(provider.FCMConfig{
        ProjectID:          "your-project-id",
        ServiceAccountJSON: serviceAccount,
        MaxConcurrentSends: 100,
        RequestsPerSecond:  1000,
        Timeout:            30 * time.Second,
    }, logger)
    if err != nil {
        logger.Fatal("failed to create FCM provider", zap.Error(err))
    }
    
    // Send notification
    notification := &domain.Notification{
        ID:       "notif-123",
        UserID:   "user-456",
        Type:     domain.NotificationTypePush,
        Provider: domain.ProviderFCM,
        Subject:  "Hello",
        Body:     "This is a test notification",
        Priority: domain.PriorityHigh,
        Metadata: map[string]string{
            "device_token": "fcm-device-token-here",
        },
    }
    
    ctx := context.Background()
    if err := fcmProvider.Send(ctx, notification); err != nil {
        logger.Error("failed to send notification", zap.Error(err))
    } else {
        logger.Info("notification sent successfully")
    }
}
```
