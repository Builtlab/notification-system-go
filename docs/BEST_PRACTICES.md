# Enterprise Notification System - Best Practices

## 🎯 Core Principles

### 1. Event-Driven Architecture

**DO:**
```go
// Use events for decoupling services
type NotificationEvent struct {
    ID          string                 `json:"id"`
    EventType   string                 `json:"event_type"`
    Timestamp   time.Time              `json:"timestamp"`
    Source      string                 `json:"source"`
    Payload     map[string]interface{} `json:"payload"`
    Metadata    EventMetadata          `json:"metadata"`
}

// Publish events asynchronously
func (s *NotificationService) PublishEvent(ctx context.Context, event NotificationEvent) error {
    data, err := json.Marshal(event)
    if err != nil {
        return fmt.Errorf("marshal event: %w", err)
    }
    
    return s.eventQueue.Publish(ctx, event.EventType, data)
}
```

**DON'T:**
```go
// ❌ Don't make synchronous calls to multiple services
func (s *Service) NotifyUser(userID string) error {
    s.emailService.Send(userID)      // Blocking
    s.pushService.Send(userID)       // Blocking
    s.smsService.Send(userID)        // Blocking - slow!
    return nil
}
```

### 2. Idempotency

**DO:**
```go
type NotificationRepository interface {
    // Use idempotency key to prevent duplicates
    CreateWithIdempotencyKey(ctx context.Context, notif *Notification, key string) error
}

func (r *NotificationRepo) CreateWithIdempotencyKey(ctx context.Context, notif *Notification, key string) error {
    query := `
        INSERT INTO notifications (id, user_id, message, idempotency_key, created_at)
        VALUES ($1, $2, $3, $4, $5)
        ON CONFLICT (idempotency_key) DO NOTHING
        RETURNING id
    `
    
    err := r.db.QueryRowContext(ctx, query,
        notif.ID, notif.UserID, notif.Message, key, time.Now(),
    ).Scan(&notif.ID)
    
    if err == sql.ErrNoRows {
        // Already exists, fetch existing
        return r.GetByIdempotencyKey(ctx, key)
    }
    
    return err
}
```

### 3. Retry Strategy

**DO:**
```go
type RetryConfig struct {
    MaxRetries     int
    InitialBackoff time.Duration
    MaxBackoff     time.Duration
    Multiplier     float64
}

func (s *NotificationService) SendWithRetry(ctx context.Context, notif *Notification) error {
    config := RetryConfig{
        MaxRetries:     5,
        InitialBackoff: 100 * time.Millisecond,
        MaxBackoff:     30 * time.Second,
        Multiplier:     2.0,
    }
    
    var lastErr error
    backoff := config.InitialBackoff
    
    for attempt := 0; attempt <= config.MaxRetries; attempt++ {
        if attempt > 0 {
            select {
            case <-ctx.Done():
                return ctx.Err()
            case <-time.After(backoff):
                // Calculate next backoff with jitter
                backoff = time.Duration(float64(backoff) * config.Multiplier)
                if backoff > config.MaxBackoff {
                    backoff = config.MaxBackoff
                }
                // Add jitter: ±20%
                jitter := time.Duration(rand.Float64() * 0.4 * float64(backoff))
                backoff = backoff - time.Duration(float64(backoff)*0.2) + jitter
            }
        }
        
        err := s.provider.Send(ctx, notif)
        if err == nil {
            return nil
        }
        
        // Check if error is retryable
        if !s.isRetryableError(err) {
            return err
        }
        
        lastErr = err
        s.logger.Warn("retry attempt",
            zap.Int("attempt", attempt+1),
            zap.Error(err),
        )
    }
    
    return fmt.Errorf("max retries exceeded: %w", lastErr)
}

func (s *NotificationService) isRetryableError(err error) bool {
    // Network errors, timeouts, 5xx responses are retryable
    var netErr net.Error
    if errors.As(err, &netErr) && netErr.Timeout() {
        return true
    }
    
    // Check for specific error codes
    if strings.Contains(err.Error(), "503") || 
       strings.Contains(err.Error(), "429") {
        return true
    }
    
    return false
}
```

### 4. Circuit Breaker Pattern

**DO:**
```go
import "github.com/sony/gobreaker"

type CircuitBreakerProvider struct {
    provider NotificationProvider
    breaker  *gobreaker.CircuitBreaker
}

func NewCircuitBreakerProvider(provider NotificationProvider) *CircuitBreakerProvider {
    settings := gobreaker.Settings{
        Name:        "notification-provider",
        MaxRequests: 3,
        Interval:    10 * time.Second,
        Timeout:     30 * time.Second,
        ReadyToTrip: func(counts gobreaker.Counts) bool {
            failureRatio := float64(counts.TotalFailures) / float64(counts.Requests)
            return counts.Requests >= 3 && failureRatio >= 0.6
        },
        OnStateChange: func(name string, from gobreaker.State, to gobreaker.State) {
            log.Printf("Circuit breaker '%s' changed from '%s' to '%s'", name, from, to)
        },
    }
    
    return &CircuitBreakerProvider{
        provider: provider,
        breaker:  gobreaker.NewCircuitBreaker(settings),
    }
}

func (cb *CircuitBreakerProvider) Send(ctx context.Context, notif *Notification) error {
    _, err := cb.breaker.Execute(func() (interface{}, error) {
        return nil, cb.provider.Send(ctx, notif)
    })
    return err
}
```

### 5. Rate Limiting

**DO:**
```go
import "golang.org/x/time/rate"

type RateLimitedProvider struct {
    provider NotificationProvider
    limiter  *rate.Limiter
}

func NewRateLimitedProvider(provider NotificationProvider, rps int) *RateLimitedProvider {
    return &RateLimitedProvider{
        provider: provider,
        limiter:  rate.NewLimiter(rate.Limit(rps), rps*2), // burst = 2x
    }
}

func (rl *RateLimitedProvider) Send(ctx context.Context, notif *Notification) error {
    // Wait for rate limiter
    if err := rl.limiter.Wait(ctx); err != nil {
        return fmt.Errorf("rate limit wait: %w", err)
    }
    
    return rl.provider.Send(ctx, notif)
}

// For distributed rate limiting, use Redis
type RedisRateLimiter struct {
    client *redis.Client
    key    string
    limit  int
    window time.Duration
}

func (r *RedisRateLimiter) Allow(ctx context.Context, identifier string) (bool, error) {
    key := fmt.Sprintf("ratelimit:%s:%s", r.key, identifier)
    
    pipe := r.client.Pipeline()
    incr := pipe.Incr(ctx, key)
    pipe.Expire(ctx, key, r.window)
    
    _, err := pipe.Exec(ctx)
    if err != nil {
        return false, err
    }
    
    return incr.Val() <= int64(r.limit), nil
}
```

### 6. Audit Logging

**DO:**
```go
type AuditLogger struct {
    repo   AuditRepository
    queue  MessageQueue
    logger *zap.Logger
}

type AuditLog struct {
    ID            string                 `json:"id"`
    Timestamp     time.Time              `json:"timestamp"`
    Action        string                 `json:"action"`
    ActorID       string                 `json:"actor_id"`
    ResourceType  string                 `json:"resource_type"`
    ResourceID    string                 `json:"resource_id"`
    Status        string                 `json:"status"`
    Details       map[string]interface{} `json:"details"`
    IPAddress     string                 `json:"ip_address"`
    UserAgent     string                 `json:"user_agent"`
    RequestID     string                 `json:"request_id"`
}

func (a *AuditLogger) Log(ctx context.Context, log AuditLog) error {
    log.ID = uuid.New().String()
    log.Timestamp = time.Now().UTC()
    log.RequestID = getRequestID(ctx)
    
    // Async write to queue (fast)
    if err := a.queue.Publish(ctx, "audit.log", log); err != nil {
        a.logger.Error("failed to publish audit log", zap.Error(err))
        // Fallback to direct write
        return a.repo.Create(ctx, &log)
    }
    
    return nil
}

// Worker consumes audit logs from queue
func (a *AuditLogger) StartWorker(ctx context.Context) error {
    return a.queue.Subscribe(ctx, "audit.log", func(msg []byte) error {
        var log AuditLog
        if err := json.Unmarshal(msg, &log); err != nil {
            return err
        }
        
        // Batch insert for performance
        return a.repo.Create(ctx, &log)
    })
}
```

### 7. Template Management

**DO:**
```go
type TemplateManager struct {
    cache      cache.Cache
    repository TemplateRepository
}

type NotificationTemplate struct {
    ID           string            `json:"id"`
    Name         string            `json:"name"`
    Type         string            `json:"type"` // push, email, sms
    Subject      string            `json:"subject"`
    Body         string            `json:"body"`
    Variables    []string          `json:"variables"`
    Localization map[string]string `json:"localization"` // lang -> template
    CreatedAt    time.Time         `json:"created_at"`
    UpdatedAt    time.Time         `json:"updated_at"`
}

func (tm *TemplateManager) Render(ctx context.Context, templateID string, vars map[string]interface{}, lang string) (string, error) {
    // Try cache first
    cacheKey := fmt.Sprintf("template:%s:%s", templateID, lang)
    var template NotificationTemplate
    
    if err := tm.cache.Get(ctx, cacheKey, &template); err != nil {
        // Cache miss, load from DB
        tpl, err := tm.repository.GetByID(ctx, templateID)
        if err != nil {
            return "", err
        }
        template = *tpl
        
        // Cache for 5 minutes
        _ = tm.cache.Set(ctx, cacheKey, template, 5*time.Minute)
    }
    
    // Get localized version
    body := template.Body
    if localizedBody, ok := template.Localization[lang]; ok {
        body = localizedBody
    }
    
    // Render with template engine
    tmpl, err := template.New("notification").Parse(body)
    if err != nil {
        return "", err
    }
    
    var buf bytes.Buffer
    if err := tmpl.Execute(&buf, vars); err != nil {
        return "", err
    }
    
    return buf.String(), nil
}
```

### 8. User Preferences

**DO:**
```go
type UserPreferences struct {
    UserID              string                    `json:"user_id"`
    EnablePush          bool                      `json:"enable_push"`
    EnableEmail         bool                      `json:"enable_email"`
    EnableSMS           bool                      `json:"enable_sms"`
    QuietHours          *QuietHours               `json:"quiet_hours"`
    CategoryPreferences map[string]bool           `json:"category_preferences"`
    DeviceTokens        []DeviceToken             `json:"device_tokens"`
    Timezone            string                    `json:"timezone"`
}

type QuietHours struct {
    Enabled   bool   `json:"enabled"`
    StartTime string `json:"start_time"` // "22:00"
    EndTime   string `json:"end_time"`   // "07:00"
}

func (s *NotificationService) ShouldSend(ctx context.Context, userID string, notif *Notification) (bool, error) {
    prefs, err := s.prefsRepo.GetByUserID(ctx, userID)
    if err != nil {
        return false, err
    }
    
    // Check if notification type is enabled
    switch notif.Type {
    case "push":
        if !prefs.EnablePush {
            return false, nil
        }
    case "email":
        if !prefs.EnableEmail {
            return false, nil
        }
    case "sms":
        if !prefs.EnableSMS {
            return false, nil
        }
    }
    
    // Check category preferences
    if enabled, ok := prefs.CategoryPreferences[notif.Category]; ok && !enabled {
        return false, nil
    }
    
    // Check quiet hours
    if prefs.QuietHours != nil && prefs.QuietHours.Enabled {
        if s.isQuietHours(prefs.QuietHours, prefs.Timezone) {
            // Skip unless it's critical
            return notif.Priority == "critical", nil
        }
    }
    
    return true, nil
}
```

### 9. Monitoring & Observability

**DO:**
```go
import (
    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promauto"
)

type Metrics struct {
    notificationsSent    *prometheus.CounterVec
    notificationsFailed  *prometheus.CounterVec
    notificationDuration *prometheus.HistogramVec
    queueSize            prometheus.Gauge
}

func NewMetrics() *Metrics {
    return &Metrics{
        notificationsSent: promauto.NewCounterVec(
            prometheus.CounterOpts{
                Name: "notifications_sent_total",
                Help: "Total number of notifications sent",
            },
            []string{"type", "provider", "status"},
        ),
        notificationsFailed: promauto.NewCounterVec(
            prometheus.CounterOpts{
                Name: "notifications_failed_total",
                Help: "Total number of failed notifications",
            },
            []string{"type", "provider", "error_type"},
        ),
        notificationDuration: promauto.NewHistogramVec(
            prometheus.HistogramOpts{
                Name:    "notification_duration_seconds",
                Help:    "Duration of notification processing",
                Buckets: prometheus.DefBuckets,
            },
            []string{"type", "provider"},
        ),
        queueSize: promauto.NewGauge(
            prometheus.GaugeOpts{
                Name: "notification_queue_size",
                Help: "Current size of notification queue",
            },
        ),
    }
}

func (s *NotificationService) SendWithMetrics(ctx context.Context, notif *Notification) error {
    start := time.Now()
    
    err := s.Send(ctx, notif)
    
    duration := time.Since(start).Seconds()
    s.metrics.notificationDuration.WithLabelValues(
        notif.Type,
        notif.Provider,
    ).Observe(duration)
    
    if err != nil {
        s.metrics.notificationsFailed.WithLabelValues(
            notif.Type,
            notif.Provider,
            classifyError(err),
        ).Inc()
        return err
    }
    
    s.metrics.notificationsSent.WithLabelValues(
        notif.Type,
        notif.Provider,
        "success",
    ).Inc()
    
    return nil
}
```

### 10. Database Optimization

**DO:**
```go
// Use proper indexes
CREATE INDEX idx_notifications_user_created ON notifications(user_id, created_at DESC);
CREATE INDEX idx_notifications_status ON notifications(status) WHERE status IN ('pending', 'failed');
CREATE INDEX idx_audit_logs_timestamp ON audit_logs(timestamp DESC);
CREATE INDEX idx_audit_logs_resource ON audit_logs(resource_type, resource_id);

// Use partitioning for large tables
CREATE TABLE audit_logs (
    id UUID PRIMARY KEY,
    timestamp TIMESTAMPTZ NOT NULL,
    action VARCHAR(50) NOT NULL,
    -- other columns
) PARTITION BY RANGE (timestamp);

CREATE TABLE audit_logs_2024_01 PARTITION OF audit_logs
    FOR VALUES FROM ('2024-01-01') TO ('2024-02-01');

// Use prepared statements
func (r *NotificationRepo) GetByUserID(ctx context.Context, userID string) ([]*Notification, error) {
    stmt, err := r.db.PrepareContext(ctx, `
        SELECT id, user_id, message, status, created_at
        FROM notifications
        WHERE user_id = $1
        ORDER BY created_at DESC
        LIMIT 100
    `)
    if err != nil {
        return nil, err
    }
    defer stmt.Close()
    
    rows, err := stmt.QueryContext(ctx, userID)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    
    var notifications []*Notification
    for rows.Next() {
        var n Notification
        if err := rows.Scan(&n.ID, &n.UserID, &n.Message, &n.Status, &n.CreatedAt); err != nil {
            return nil, err
        }
        notifications = append(notifications, &n)
    }
    
    return notifications, rows.Err()
}
```

## 🚫 Common Anti-Patterns

### 1. DON'T: Synchronous Processing
```go
// ❌ BAD: Blocks request until notification sent
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
    order := parseOrder(r)
    db.Save(order)
    
    // This blocks the HTTP request!
    notificationService.Send(order.UserID, "Order created")
    
    json.NewEncoder(w).Encode(order)
}

// ✅ GOOD: Async event
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
    order := parseOrder(r)
    db.Save(order)
    
    // Fire and forget
    go eventQueue.Publish("order.created", order)
    
    json.NewEncoder(w).Encode(order)
}
```

### 2. DON'T: Missing Context Propagation
```go
// ❌ BAD: Lost tracing and cancellation
func (s *Service) Process(notif *Notification) {
    ctx := context.Background() // New context, no parent!
    s.Send(ctx, notif)
}

// ✅ GOOD: Propagate context
func (s *Service) Process(ctx context.Context, notif *Notification) {
    s.Send(ctx, notif)
}
```

### 3. DON'T: Ignoring Errors
```go
// ❌ BAD: Silent failures
func (s *Service) Send(notif *Notification) {
    _ = s.provider.Send(notif) // Error ignored!
}

// ✅ GOOD: Log and handle errors
func (s *Service) Send(ctx context.Context, notif *Notification) error {
    if err := s.provider.Send(ctx, notif); err != nil {
        s.logger.Error("failed to send notification",
            zap.String("notification_id", notif.ID),
            zap.Error(err),
        )
        
        // Update status
        _ = s.repo.UpdateStatus(ctx, notif.ID, "failed")
        
        return err
    }
    return nil
}
```

## 📋 Checklist for Production

- [ ] Implement idempotency for all operations
- [ ] Add comprehensive audit logging
- [ ] Set up monitoring and alerting
- [ ] Implement rate limiting
- [ ] Add circuit breakers for external services
- [ ] Configure retry logic with exponential backoff
- [ ] Set up distributed tracing
- [ ] Implement graceful shutdown
- [ ] Add health check endpoints
- [ ] Configure connection pooling
- [ ] Set up database indexes
- [ ] Implement caching strategy
- [ ] Configure log rotation
- [ ] Set up backup and disaster recovery
- [ ] Implement user preference management
- [ ] Add template management system
- [ ] Configure dead letter queues
- [ ] Set up load testing
- [ ] Document API endpoints
- [ ] Implement authentication and authorization
- [ ] Configure TLS/SSL

## 🔍 Code Review Guidelines

### Security
- [ ] Sensitive data encrypted at rest and in transit
- [ ] API keys stored in secrets manager
- [ ] Input validation on all endpoints
- [ ] SQL injection prevention (use parameterized queries)
- [ ] Rate limiting configured
- [ ] Authentication required for admin operations

### Performance
- [ ] Database queries optimized with indexes
- [ ] Connection pooling configured
- [ ] Caching implemented where appropriate
- [ ] Batch operations used for bulk processing
- [ ] Goroutine leaks prevented

### Reliability
- [ ] All errors handled and logged
- [ ] Context cancellation respected
- [ ] Retries implemented with backoff
- [ ] Circuit breakers for external dependencies
- [ ] Graceful degradation on failures

### Observability
- [ ] Structured logging implemented
- [ ] Metrics exported to Prometheus
- [ ] Distributed tracing configured
- [ ] Health checks implemented
- [ ] Alerts configured for critical paths
