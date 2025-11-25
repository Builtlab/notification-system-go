# Notification System Go - Library Usage

Enterprise-grade notification system for Go applications with support for FCM, APNS, SMS, Email, event-driven architecture, audit logging, and horizontal scalability.

## Installation

```bash
go get github.com/QuDaMyker/notification-system-go
```

## Quick Start

```go
package main

import (
    "context"
    "log"
    
    notification "github.com/QuDaMyker/notification-system-go"
)

func main() {
    // Configure the system
    config := notification.Config{
        Database: notification.DatabaseConfig{
            Host:     "localhost",
            Port:     5432,
            Database: "notifications",
            User:     "postgres",
            Password: "postgres",
        },
        Redis: notification.RedisConfig{
            Host: "localhost",
            Port: 6379,
        },
        FCM: notification.FCMConfig{
            ProjectID:          "your-project-id",
            ServiceAccountJSON: []byte("..."),
        },
    }
    
    // Initialize
    system, err := notification.NewSystem(config)
    if err != nil {
        log.Fatal(err)
    }
    defer system.Close()
    
    // Send notification
    notif := &notification.Notification{
        UserID:   "user-123",
        Type:     notification.TypePush,
        Provider: notification.ProviderFCM,
        Subject:  "Hello",
        Body:     "Welcome!",
        Metadata: map[string]string{
            "device_token": "fcm-token-here",
        },
    }
    
    err = system.Send(context.Background(), notif)
    if err != nil {
        log.Fatal(err)
    }
}
```

## Setup Database

```go
import "database/sql"

db, err := sql.Open("postgres", connString)
if err != nil {
    log.Fatal(err)
}

// Create tables
if err := notification.SetupDatabase(db); err != nil {
    log.Fatal(err)
}
```

## Features

### 1. Send Notifications

```go
// Simple notification
notif := &notification.Notification{
    UserID:   "user-123",
    Type:     notification.TypePush,
    Provider: notification.ProviderFCM,
    Subject:  "Order Confirmed",
    Body:     "Your order has been confirmed!",
}

err := system.Send(ctx, notif)
```

### 2. Batch Sending

```go
notifications := []*notification.Notification{
    {UserID: "user-1", Type: notification.TypePush, Body: "Message 1"},
    {UserID: "user-2", Type: notification.TypePush, Body: "Message 2"},
}

err := system.SendBatch(ctx, notifications)
```

### 3. User Preferences

```go
prefs := &notification.UserPreferences{
    UserID:      "user-123",
    EnablePush:  true,
    EnableEmail: false,
    QuietHours: &notification.QuietHours{
        Enabled:   true,
        StartTime: "22:00",
        EndTime:   "07:00",
    },
}

err := system.UpdateUserPreferences(ctx, prefs)
```

### 4. Templates

```go
template := &notification.NotificationTemplate{
    Name:     "welcome",
    Type:     notification.TypeEmail,
    Subject:  "Welcome {{name}}!",
    Body:     "Hello {{name}}, welcome to our app!",
    Variables: []notification.TemplateVariable{
        {Name: "name", Type: "string", Required: true},
    },
}

err := system.CreateTemplate(ctx, template)

// Use template
notif := &notification.Notification{
    UserID:     "user-123",
    TemplateID: template.ID,
    TemplateVars: map[string]interface{}{
        "name": "John",
    },
}
```

### 5. Event Subscriptions

```go
// Subscribe to sent events
system.Subscribe(notification.EventNotificationSent, func(ctx context.Context, event notification.Event) error {
    log.Printf("Notification sent: %v", event.Payload)
    // Send to analytics, etc.
    return nil
})

// Subscribe to failed events
system.Subscribe(notification.EventNotificationFailed, func(ctx context.Context, event notification.Event) error {
    log.Printf("Notification failed: %v", event.Payload)
    // Alert, retry logic, etc.
    return nil
})
```

### 6. Audit Logging

```go
// Query audit logs
logs, err := system.QueryAuditLogs(ctx, notification.AuditFilter{
    ResourceType: "notification",
    ResourceID:   "notif-123",
    StartTime:    time.Now().AddDate(0, 0, -7),
    Limit:        100,
})
```

### 7. Workers (for production)

```go
config := notification.Config{
    Worker: notification.WorkerConfig{
        Enabled:     true,
        NumWorkers:  10,
        Concurrency: 20,
        BatchSize:   100,
    },
    // ... other config
}

system, _ := notification.NewSystem(config)

// Start workers
ctx := context.Background()
go system.StartWorkers(ctx)
```

## Configuration

### Full Configuration Example

```go
config := notification.Config{
    Database: notification.DatabaseConfig{
        Host:            "localhost",
        Port:            5432,
        Database:        "notifications",
        User:            "postgres",
        Password:        "secret",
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
        ProjectID:          "your-project",
        ServiceAccountJSON: serviceAccountJSON,
        MaxConcurrentSends: 100,
        RequestsPerSecond:  1000,
        Timeout:            30 * time.Second,
    },
    Audit: notification.AuditConfig{
        Enabled:         true,
        AsyncMode:       true,
        BufferSize:      1000,
        FlushInterval:   5 * time.Second,
        RetentionDays:   90,
        SensitiveFields: []string{"password", "token"},
    },
    Worker: notification.WorkerConfig{
        Enabled:     true,
        NumWorkers:  10,
        Concurrency: 20,
        BatchSize:   100,
    },
    Logger: notification.LoggerConfig{
        Level:       "info",
        Development: false,
    },
}
```

## API Reference

### System Methods

| Method | Description |
|--------|-------------|
| `Send(ctx, notif)` | Send notification immediately |
| `Create(ctx, notif)` | Create notification (queue for later) |
| `SendBatch(ctx, notifs)` | Send multiple notifications |
| `GetByID(ctx, id)` | Get notification by ID |
| `GetByUserID(ctx, userID, limit)` | Get user's notifications |
| `Cancel(ctx, id)` | Cancel pending notification |
| `UpdateUserPreferences(ctx, prefs)` | Update user preferences |
| `GetUserPreferences(ctx, userID)` | Get user preferences |
| `CreateTemplate(ctx, template)` | Create notification template |
| `GetTemplate(ctx, templateID)` | Get template by ID |
| `Subscribe(eventType, handler)` | Subscribe to events |
| `QueryAuditLogs(ctx, filter)` | Query audit logs |
| `StartWorkers(ctx)` | Start worker pool |
| `Close()` | Gracefully shutdown |

### Types

```go
// Notification types
notification.TypePush
notification.TypeEmail
notification.TypeSMS
notification.TypeInApp

// Providers
notification.ProviderFCM
notification.ProviderAPNS
notification.ProviderSES
notification.ProviderSMTP

// Priorities
notification.PriorityCritical
notification.PriorityHigh
notification.PriorityNormal
notification.PriorityLow

// Status
notification.StatusPending
notification.StatusSent
notification.StatusFailed
notification.StatusCancelled

// Events
notification.EventNotificationCreated
notification.EventNotificationSent
notification.EventNotificationFailed
```

## Error Handling

```go
import "errors"

err := system.Send(ctx, notif)
if err != nil {
    switch {
    case errors.Is(err, notification.ErrInvalidUserID):
        // Handle invalid user
    case errors.Is(err, notification.ErrProviderUnavailable):
        // Handle provider error
    case errors.Is(err, notification.ErrRateLimitExceeded):
        // Handle rate limit
    default:
        // Handle other errors
    }
}
```

## Examples

See [examples/](examples/) directory for complete examples:

- `basic/` - Basic usage
- `advanced/` - Advanced features
- `production/` - Production setup

## Best Practices

1. **Always use context with timeout**
   ```go
   ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
   defer cancel()
   ```

2. **Handle errors appropriately**
   ```go
   if err := system.Send(ctx, notif); err != nil {
       log.Error("failed to send", zap.Error(err))
       // Implement retry logic or alert
   }
   ```

3. **Use templates for consistent messaging**
4. **Enable audit logging in production**
5. **Configure workers for high throughput**
6. **Monitor via Prometheus metrics**
7. **Set up proper database indexes**

## Performance

- Throughput: 10,000+ notifications/second
- Latency: p99 < 100ms
- Batch support for efficiency
- Connection pooling
- Rate limiting built-in

## Security

- Sensitive data redaction in audit logs
- API key management via config
- TLS/SSL for database and Redis
- Rate limiting per user/global
- Input validation

## Requirements

- Go 1.21+
- PostgreSQL 14+
- Redis 7+
- Firebase account (for FCM)

## License

See [LICENSE](LICENSE) file.

## Documentation

Full documentation: [Documentation](docs/)

## Support

- Issues: https://github.com/QuDaMyker/notification-system-go/issues
- Docs: See markdown files in repository
