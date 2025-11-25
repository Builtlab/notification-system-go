# Notification System Go - Module

✅ **The notification system has been converted into a reusable Go module/library!**

## What's New

### 📦 Go Module Structure

```
notification-system-go/
├── go.mod                    # Module definition
├── notification.go           # Main library entry point
├── types.go                  # Type definitions
├── errors.go                 # Error definitions
├── service.go                # Business logic
├── repository.go             # Data access layer
├── providers.go              # Provider management
├── fcm.go                    # FCM provider implementation
├── cache.go                  # Redis cache implementation
├── examples/
│   └── basic/
│       └── main.go           # Usage examples
└── README_LIBRARY.md         # Library documentation
```

## Installation

```bash
go get github.com/QuDaMyker/notification-system-go
```

## Quick Usage

```go
package main

import (
    "context"
    "log"
    
    notification "github.com/QuDaMyker/notification-system-go"
)

func main() {
    // Configure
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
            ServiceAccountJSON: serviceAccountJSON,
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
            "device_token": "fcm-token",
        },
    }
    
    if err := system.Send(context.Background(), notif); err != nil {
        log.Fatal(err)
    }
}
```

## Key Features

### ✅ Simple API
- Single `notification.NewSystem()` to initialize
- Methods: `Send()`, `Create()`, `SendBatch()`, `Cancel()`
- Clean error handling with typed errors

### ✅ Database Setup Helper
```go
import "database/sql"

db, _ := sql.Open("postgres", connString)
notification.SetupDatabase(db) // Creates all tables
```

### ✅ Event Subscriptions
```go
system.Subscribe(notification.EventNotificationSent, 
    func(ctx context.Context, event notification.Event) error {
        log.Printf("Sent: %v", event.Payload)
        return nil
    })
```

### ✅ User Preferences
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
system.UpdateUserPreferences(ctx, prefs)
```

### ✅ Template Support
```go
template := &notification.NotificationTemplate{
    Name:    "welcome",
    Subject: "Welcome {{name}}!",
    Body:    "Hello {{name}}, welcome!",
}
system.CreateTemplate(ctx, template)
```

### ✅ Audit Logging
```go
logs, err := system.QueryAuditLogs(ctx, notification.AuditFilter{
    ResourceType: "notification",
    StartTime:    time.Now().AddDate(0, 0, -7),
})
```

## Import in Your Project

```go
import notification "github.com/QuDaMyker/notification-system-go"
```

Or with alias:

```go
import ns "github.com/QuDaMyker/notification-system-go"

system, _ := ns.NewSystem(config)
```

## Available Types

```go
// Notification types
notification.TypePush
notification.TypeEmail
notification.TypeSMS
notification.TypeInApp

// Providers
notification.ProviderFCM
notification.ProviderAPNS

// Priorities
notification.PriorityCritical
notification.PriorityHigh
notification.PriorityNormal
notification.PriorityLow

// Status
notification.StatusPending
notification.StatusSent
notification.StatusFailed

// Events
notification.EventNotificationSent
notification.EventNotificationFailed
notification.EventNotificationCancelled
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
    default:
        // Handle other errors
    }
}
```

## Configuration Options

| Config | Description | Required |
|--------|-------------|----------|
| `Database` | PostgreSQL connection | Yes |
| `Redis` | Redis cache connection | Yes |
| `FCM` | Firebase credentials | For push notifications |
| `Audit` | Audit logging settings | Optional |
| `Worker` | Worker pool settings | For high throughput |
| `Logger` | Logging configuration | Optional |

## Documentation

- **Library Usage**: [README_LIBRARY.md](README_LIBRARY.md)
- **Implementation Details**: See other markdown files
- **Examples**: [examples/basic/main.go](examples/basic/main.go)

## Benefits of Library Approach

✅ **Easy Integration**: Just `go get` and import
✅ **Type Safety**: Full Go type system support
✅ **Clean API**: Intuitive method names
✅ **Configuration**: Struct-based config
✅ **Error Handling**: Typed errors
✅ **Extensible**: Implement interfaces to extend
✅ **Well Documented**: GoDoc compatible
✅ **Production Ready**: Built-in connection pooling, caching, retry logic

## Example Projects Using This Library

```go
// Example: E-commerce app
package main

import notification "github.com/QuDaMyker/notification-system-go"

func main() {
    ns, _ := notification.NewSystem(config)
    
    // Order confirmation
    ns.Send(ctx, &notification.Notification{
        UserID:   order.UserID,
        Type:     notification.TypePush,
        Provider: notification.ProviderFCM,
        Subject:  "Order Confirmed",
        Body:     fmt.Sprintf("Order #%s confirmed!", order.ID),
    })
    
    // Shipping notification
    ns.Send(ctx, &notification.Notification{
        UserID:   order.UserID,
        Type:     notification.TypeEmail,
        Provider: notification.ProviderSES,
        Subject:  "Order Shipped",
        Body:     "Your order has shipped!",
    })
}
```

## Next Steps

1. **Install**: `go get github.com/QuDaMyker/notification-system-go`
2. **Setup Database**: Run `notification.SetupDatabase(db)`
3. **Configure**: Create `notification.Config` struct
4. **Initialize**: Call `notification.NewSystem(config)`
5. **Send**: Use `system.Send(ctx, notif)`

See [README_LIBRARY.md](README_LIBRARY.md) for complete documentation!
