package main

import (
	"context"
	"log"
	"os"
	"time"

	notification "github.com/QuDaMyker/notification-system-go"
)

func main() {
	// Read FCM service account
	serviceAccountJSON, err := os.ReadFile("service-account.json")
	if err != nil {
		log.Fatal("Failed to read service account:", err)
	}

	// Configure the notification system
	config := notification.Config{
		Database: notification.DatabaseConfig{
			Host:            "localhost",
			Port:            5432,
			Database:        "notifications",
			User:            "postgres",
			Password:        "postgres",
			MaxOpenConns:    100,
			MaxIdleConns:    25,
			ConnMaxLifetime: 5 * time.Minute,
		},
		Redis: notification.RedisConfig{
			Host:     "localhost",
			Port:     6379,
			Password: "",
			DB:       0,
			PoolSize: 100,
		},
		FCM: notification.FCMConfig{
			ProjectID:          "your-project-id",
			ServiceAccountJSON: serviceAccountJSON,
			MaxConcurrentSends: 100,
			RequestsPerSecond:  1000,
			Timeout:            30 * time.Second,
		},
		Audit: notification.AuditConfig{
			Enabled:       true,
			AsyncMode:     true,
			BufferSize:    1000,
			FlushInterval: 5 * time.Second,
			RetentionDays: 90,
		},
		Worker: notification.WorkerConfig{
			Enabled:     false, // Set to true for production
			NumWorkers:  5,
			Concurrency: 10,
			BatchSize:   100,
		},
		Logger: notification.LoggerConfig{
			Level:       "info",
			Development: true,
		},
	}

	// Initialize the notification system
	system, err := notification.NewSystem(config)
	if err != nil {
		log.Fatal("Failed to initialize system:", err)
	}
	defer system.Close()

	ctx := context.Background()

	// Example 1: Send a simple push notification
	notif := &notification.Notification{
		UserID:   "user-123",
		Type:     notification.TypePush,
		Provider: notification.ProviderFCM,
		Category: "order",
		Priority: notification.PriorityHigh,
		Subject:  "Order Confirmed",
		Body:     "Your order #12345 has been confirmed!",
		Data: map[string]interface{}{
			"order_id": "12345",
			"action":   "view_order",
		},
		Metadata: map[string]string{
			"device_token": "fcm-device-token-here",
		},
	}

	if err := system.Send(ctx, notif); err != nil {
		log.Printf("Failed to send notification: %v", err)
	} else {
		log.Println("Notification sent successfully!")
	}

	// Example 2: Create notification without sending (queue for later)
	scheduledNotif := &notification.Notification{
		UserID:   "user-456",
		Type:     notification.TypePush,
		Provider: notification.ProviderFCM,
		Subject:  "Reminder",
		Body:     "Don't forget to complete your profile!",
		Priority: notification.PriorityNormal,
		Metadata: map[string]string{
			"device_token": "fcm-device-token-here",
		},
	}

	if err := system.Create(ctx, scheduledNotif); err != nil {
		log.Printf("Failed to create notification: %v", err)
	} else {
		log.Printf("Notification created with ID: %s", scheduledNotif.ID)
	}

	// Example 3: Update user preferences
	prefs := &notification.UserPreferences{
		UserID:      "user-123",
		EnablePush:  true,
		EnableEmail: true,
		EnableSMS:   false,
		QuietHours: &notification.QuietHours{
			Enabled:   true,
			StartTime: "22:00",
			EndTime:   "07:00",
		},
		Language: "en",
		Timezone: "UTC",
	}

	if err := system.UpdateUserPreferences(ctx, prefs); err != nil {
		log.Printf("Failed to update preferences: %v", err)
	} else {
		log.Println("User preferences updated!")
	}

	// Example 4: Create a template
	template := &notification.NotificationTemplate{
		Name:        "welcome-email",
		Description: "Welcome email for new users",
		Type:        notification.TypeEmail,
		Category:    "onboarding",
		Subject:     "Welcome to {{app_name}}!",
		Body:        "Hi {{user_name}}, welcome to our app!",
		Variables: []notification.TemplateVariable{
			{Name: "app_name", Type: "string", Required: true},
			{Name: "user_name", Type: "string", Required: true},
		},
		Active: true,
	}

	if err := system.CreateTemplate(ctx, template); err != nil {
		log.Printf("Failed to create template: %v", err)
	} else {
		log.Println("Template created successfully!")
	}

	// Example 5: Subscribe to events
	err = system.Subscribe(notification.EventNotificationSent, func(ctx context.Context, event notification.Event) error {
		log.Printf("Notification sent: %v", event.Payload)
		return nil
	})

	if err != nil {
		log.Printf("Failed to subscribe to events: %v", err)
	}

	// Example 6: Query audit logs
	logs, err := system.QueryAuditLogs(ctx, notification.AuditFilter{
		ResourceType: "notification",
		StartTime:    time.Now().AddDate(0, 0, -7), // Last 7 days
		Limit:        100,
	})

	if err != nil {
		log.Printf("Failed to query audit logs: %v", err)
	} else {
		log.Printf("Found %d audit log entries", len(logs))
	}
}
