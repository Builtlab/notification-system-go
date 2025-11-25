package notification

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"go.uber.org/zap"
	"golang.org/x/oauth2/google"
)

// FCMProvider implements Firebase Cloud Messaging provider
type FCMProvider struct {
	projectID string
	client    *http.Client
	logger    *zap.Logger
	timeout   time.Duration
}

// FCMMessage represents an FCM message
type FCMMessage struct {
	Token        string                 `json:"token,omitempty"`
	Notification *FCMNotification       `json:"notification,omitempty"`
	Data         map[string]string      `json:"data,omitempty"`
	Android      *FCMAndroidConfig      `json:"android,omitempty"`
	APNS         *FCMApnsConfig         `json:"apns,omitempty"`
}

// FCMNotification represents FCM notification payload
type FCMNotification struct {
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty"`
}

// FCMAndroidConfig represents Android-specific configuration
type FCMAndroidConfig struct {
	Priority string `json:"priority,omitempty"`
}

// FCMApnsConfig represents APNS-specific configuration
type FCMApnsConfig struct {
	Headers map[string]string `json:"headers,omitempty"`
	Payload map[string]interface{} `json:"payload,omitempty"`
}

// NewFCMProvider creates a new FCM provider
func NewFCMProvider(config FCMConfig, logger *zap.Logger) (*FCMProvider, error) {
	if len(config.ServiceAccountJSON) == 0 {
		return &FCMProvider{
			projectID: config.ProjectID,
			client:    &http.Client{Timeout: config.Timeout},
			logger:    logger,
			timeout:   config.Timeout,
		}, nil
	}

	creds, err := google.CredentialsFromJSON(
		context.Background(),
		config.ServiceAccountJSON,
		"https://www.googleapis.com/auth/firebase.messaging",
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create credentials: %w", err)
	}

	client := &http.Client{
		Transport: &oauth2Transport{
			source: creds.TokenSource,
		},
		Timeout: config.Timeout,
	}

	return &FCMProvider{
		projectID: config.ProjectID,
		client:    client,
		logger:    logger,
		timeout:   config.Timeout,
	}, nil
}

// Send sends a push notification via FCM
func (f *FCMProvider) Send(ctx context.Context, notification *Notification) error {
	if notification.Metadata == nil || notification.Metadata["device_token"] == "" {
		return fmt.Errorf("device_token not found in metadata")
	}

	deviceToken := notification.Metadata["device_token"]

	message := FCMMessage{
		Token: deviceToken,
		Notification: &FCMNotification{
			Title: notification.Subject,
			Body:  notification.Body,
		},
	}

	// Add custom data
	if notification.Data != nil {
		message.Data = make(map[string]string)
		for k, v := range notification.Data {
			message.Data[k] = fmt.Sprintf("%v", v)
		}
	}

	// Set priority
	if notification.Priority == PriorityHigh || notification.Priority == PriorityCritical {
		message.Android = &FCMAndroidConfig{Priority: "high"}
	}

	payload := map[string]interface{}{
		"message": message,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	url := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", f.projectID)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := f.client.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		f.logger.Info("notification sent via FCM",
			zap.String("notification_id", notification.ID),
			zap.String("user_id", notification.UserID),
		)
		return nil
	}

	var errorResp struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&errorResp); err != nil {
		return fmt.Errorf("FCM error %d", resp.StatusCode)
	}

	return fmt.Errorf("FCM error %d: %s", errorResp.Error.Code, errorResp.Error.Message)
}

// oauth2Transport is a simple transport that adds OAuth2 token
type oauth2Transport struct {
	source interface{ Token() (interface{}, error) }
}

func (t *oauth2Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	token, err := t.source.Token()
	if err != nil {
		return nil, err
	}

	// Type assert to get the AccessToken
	type tokenWithAccess interface {
		GetAccessToken() string
	}

	if tok, ok := token.(tokenWithAccess); ok {
		req.Header.Set("Authorization", "Bearer "+tok.GetAccessToken())
	}

	return http.DefaultTransport.RoundTrip(req)
}
