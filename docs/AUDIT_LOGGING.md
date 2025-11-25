# Audit Logging System

## Overview

Comprehensive audit logging for compliance, security, and troubleshooting with async processing and efficient storage.

## Implementation

### 1. Audit Logger

```go
package audit

import (
    "context"
    "encoding/json"
    "fmt"
    "time"
    
    "github.com/google/uuid"
    "github.com/your-org/notification-system/internal/domain"
    "github.com/your-org/notification-system/pkg/queue"
    "go.uber.org/zap"
)

type AuditLogger struct {
    repo    AuditRepository
    queue   queue.MessageQueue
    logger  *zap.Logger
    buffer  *BatchBuffer
    config  AuditConfig
}

type AuditConfig struct {
    AsyncMode      bool
    BufferSize     int
    FlushInterval  time.Duration
    RetentionDays  int
    SensitiveFields []string // Fields to redact
}

func NewAuditLogger(repo AuditRepository, queue queue.MessageQueue, logger *zap.Logger, config AuditConfig) *AuditLogger {
    al := &AuditLogger{
        repo:   repo,
        queue:  queue,
        logger: logger,
        config: config,
    }
    
    if config.AsyncMode {
        al.buffer = NewBatchBuffer(config.BufferSize, config.FlushInterval)
        go al.startWorker(context.Background())
    }
    
    return al
}

// Log logs an audit event
func (a *AuditLogger) Log(ctx context.Context, log *domain.AuditLog) error {
    // Set defaults
    if log.ID == "" {
        log.ID = uuid.New().String()
    }
    if log.Timestamp.IsZero() {
        log.Timestamp = time.Now().UTC()
    }
    
    // Extract metadata from context
    log.RequestID = getRequestID(ctx)
    log.TraceID = getTraceID(ctx)
    log.IPAddress = getIPAddress(ctx)
    log.UserAgent = getUserAgent(ctx)
    
    // Redact sensitive information
    a.redactSensitiveData(log)
    
    if a.config.AsyncMode {
        return a.logAsync(ctx, log)
    }
    
    return a.logSync(ctx, log)
}

// LogNotificationEvent logs notification-specific events
func (a *AuditLogger) LogNotificationEvent(ctx context.Context, action domain.AuditAction, notification *domain.Notification, status domain.AuditStatus, details map[string]interface{}) error {
    log := &domain.AuditLog{
        Action:       action,
        ActorType:    "system",
        ResourceType: "notification",
        ResourceID:   notification.ID,
        Status:       status,
        Details:      details,
    }
    
    // Add notification-specific details
    if log.Details == nil {
        log.Details = make(map[string]interface{})
    }
    log.Details["user_id"] = notification.UserID
    log.Details["type"] = notification.Type
    log.Details["provider"] = notification.Provider
    log.Details["priority"] = notification.Priority
    
    return a.Log(ctx, log)
}

// LogWithChanges logs an event with before/after state
func (a *AuditLogger) LogWithChanges(ctx context.Context, action domain.AuditAction, resourceType, resourceID string, before, after map[string]interface{}) error {
    log := &domain.AuditLog{
        Action:       action,
        ActorType:    "user",
        ActorID:      getUserID(ctx),
        ResourceType: resourceType,
        ResourceID:   resourceID,
        Status:       domain.AuditStatusSuccess,
        Changes: &domain.AuditChanges{
            Before: before,
            After:  after,
        },
    }
    
    return a.Log(ctx, log)
}

// LogError logs an error event
func (a *AuditLogger) LogError(ctx context.Context, action domain.AuditAction, resourceType, resourceID string, err error) error {
    log := &domain.AuditLog{
        Action:       action,
        ActorType:    "system",
        ResourceType: resourceType,
        ResourceID:   resourceID,
        Status:       domain.AuditStatusFailure,
        Details: map[string]interface{}{
            "error": err.Error(),
        },
    }
    
    return a.Log(ctx, log)
}

// logAsync publishes audit log to message queue
func (a *AuditLogger) logAsync(ctx context.Context, log *domain.AuditLog) error {
    data, err := json.Marshal(log)
    if err != nil {
        a.logger.Error("failed to marshal audit log", zap.Error(err))
        // Fallback to synchronous write
        return a.logSync(ctx, log)
    }
    
    // Add to buffer for batch processing
    if err := a.buffer.Add(log); err != nil {
        // Buffer full, flush and retry
        a.flush(ctx)
        return a.buffer.Add(log)
    }
    
    // Also publish to queue for real-time processing
    if err := a.queue.Publish(ctx, "audit.log", data); err != nil {
        a.logger.Warn("failed to publish audit log to queue", zap.Error(err))
        // Continue anyway, buffer will handle it
    }
    
    return nil
}

// logSync writes audit log directly to database
func (a *AuditLogger) logSync(ctx context.Context, log *domain.AuditLog) error {
    return a.repo.Create(ctx, log)
}

// startWorker processes audit logs from queue and buffer
func (a *AuditLogger) startWorker(ctx context.Context) {
    // Flush buffer periodically
    ticker := time.NewTicker(a.config.FlushInterval)
    defer ticker.Stop()
    
    for {
        select {
        case <-ctx.Done():
            // Final flush before shutdown
            a.flush(ctx)
            return
            
        case <-ticker.C:
            a.flush(ctx)
        }
    }
}

// flush writes buffered logs to database
func (a *AuditLogger) flush(ctx context.Context) {
    logs := a.buffer.Flush()
    if len(logs) == 0 {
        return
    }
    
    start := time.Now()
    if err := a.repo.CreateBatch(ctx, logs); err != nil {
        a.logger.Error("failed to flush audit logs",
            zap.Int("count", len(logs)),
            zap.Error(err),
        )
        // Re-add to buffer for retry
        for _, log := range logs {
            _ = a.buffer.Add(log)
        }
        return
    }
    
    a.logger.Info("flushed audit logs",
        zap.Int("count", len(logs)),
        zap.Duration("duration", time.Since(start)),
    )
}

// redactSensitiveData removes sensitive information
func (a *AuditLogger) redactSensitiveData(log *domain.AuditLog) {
    if log.Details == nil {
        return
    }
    
    for _, field := range a.config.SensitiveFields {
        if _, exists := log.Details[field]; exists {
            log.Details[field] = "[REDACTED]"
        }
    }
    
    // Redact in changes as well
    if log.Changes != nil {
        for _, field := range a.config.SensitiveFields {
            if _, exists := log.Changes.Before[field]; exists {
                log.Changes.Before[field] = "[REDACTED]"
            }
            if _, exists := log.Changes.After[field]; exists {
                log.Changes.After[field] = "[REDACTED]"
            }
        }
    }
}

// Query queries audit logs with filters
func (a *AuditLogger) Query(ctx context.Context, filter AuditFilter) ([]*domain.AuditLog, error) {
    return a.repo.Query(ctx, filter)
}

// Cleanup removes old audit logs based on retention policy
func (a *AuditLogger) Cleanup(ctx context.Context) error {
    cutoff := time.Now().AddDate(0, 0, -a.config.RetentionDays)
    
    deleted, err := a.repo.DeleteBefore(ctx, cutoff)
    if err != nil {
        return err
    }
    
    a.logger.Info("cleaned up audit logs",
        zap.Int64("deleted", deleted),
        zap.Time("cutoff", cutoff),
    )
    
    return nil
}

// Close gracefully shuts down the audit logger
func (a *AuditLogger) Close() error {
    if a.config.AsyncMode {
        // Final flush
        a.flush(context.Background())
    }
    return nil
}
```

### 2. Batch Buffer

```go
package audit

import (
    "sync"
    "time"
    
    "github.com/your-org/notification-system/internal/domain"
)

type BatchBuffer struct {
    logs     []*domain.AuditLog
    mu       sync.Mutex
    maxSize  int
    lastFlush time.Time
}

func NewBatchBuffer(maxSize int, flushInterval time.Duration) *BatchBuffer {
    return &BatchBuffer{
        logs:     make([]*domain.AuditLog, 0, maxSize),
        maxSize:  maxSize,
        lastFlush: time.Now(),
    }
}

func (b *BatchBuffer) Add(log *domain.AuditLog) error {
    b.mu.Lock()
    defer b.mu.Unlock()
    
    if len(b.logs) >= b.maxSize {
        return fmt.Errorf("buffer full")
    }
    
    b.logs = append(b.logs, log)
    return nil
}

func (b *BatchBuffer) Flush() []*domain.AuditLog {
    b.mu.Lock()
    defer b.mu.Unlock()
    
    if len(b.logs) == 0 {
        return nil
    }
    
    logs := b.logs
    b.logs = make([]*domain.AuditLog, 0, b.maxSize)
    b.lastFlush = time.Now()
    
    return logs
}

func (b *BatchBuffer) Size() int {
    b.mu.Lock()
    defer b.mu.Unlock()
    return len(b.logs)
}
```

### 3. Audit Repository

```go
package audit

import (
    "context"
    "database/sql"
    "encoding/json"
    "fmt"
    "time"
    
    "github.com/jmoiron/sqlx"
    "github.com/your-org/notification-system/internal/domain"
)

type AuditRepository interface {
    Create(ctx context.Context, log *domain.AuditLog) error
    CreateBatch(ctx context.Context, logs []*domain.AuditLog) error
    Query(ctx context.Context, filter AuditFilter) ([]*domain.AuditLog, error)
    GetByID(ctx context.Context, id string) (*domain.AuditLog, error)
    DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

type auditRepository struct {
    db *sqlx.DB
}

func NewAuditRepository(db *sqlx.DB) AuditRepository {
    return &auditRepository{db: db}
}

func (r *auditRepository) Create(ctx context.Context, log *domain.AuditLog) error {
    query := `
        INSERT INTO audit_logs (
            id, timestamp, action, actor_id, actor_type,
            resource_type, resource_id, status, details, changes,
            ip_address, user_agent, request_id, trace_id, duration_ms
        ) VALUES (
            $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
        )
    `
    
    details, _ := json.Marshal(log.Details)
    changes, _ := json.Marshal(log.Changes)
    
    _, err := r.db.ExecContext(ctx, query,
        log.ID,
        log.Timestamp,
        log.Action,
        log.ActorID,
        log.ActorType,
        log.ResourceType,
        log.ResourceID,
        log.Status,
        details,
        changes,
        log.IPAddress,
        log.UserAgent,
        log.RequestID,
        log.TraceID,
        log.Duration,
    )
    
    return err
}

func (r *auditRepository) CreateBatch(ctx context.Context, logs []*domain.AuditLog) error {
    if len(logs) == 0 {
        return nil
    }
    
    tx, err := r.db.BeginTxx(ctx, nil)
    if err != nil {
        return err
    }
    defer tx.Rollback()
    
    stmt, err := tx.PrepareContext(ctx, `
        INSERT INTO audit_logs (
            id, timestamp, action, actor_id, actor_type,
            resource_type, resource_id, status, details, changes,
            ip_address, user_agent, request_id, trace_id, duration_ms
        ) VALUES (
            $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
        )
    `)
    if err != nil {
        return err
    }
    defer stmt.Close()
    
    for _, log := range logs {
        details, _ := json.Marshal(log.Details)
        changes, _ := json.Marshal(log.Changes)
        
        _, err = stmt.ExecContext(ctx,
            log.ID,
            log.Timestamp,
            log.Action,
            log.ActorID,
            log.ActorType,
            log.ResourceType,
            log.ResourceID,
            log.Status,
            details,
            changes,
            log.IPAddress,
            log.UserAgent,
            log.RequestID,
            log.TraceID,
            log.Duration,
        )
        
        if err != nil {
            return err
        }
    }
    
    return tx.Commit()
}

func (r *auditRepository) Query(ctx context.Context, filter AuditFilter) ([]*domain.AuditLog, error) {
    query := `
        SELECT id, timestamp, action, actor_id, actor_type,
               resource_type, resource_id, status, details, changes,
               ip_address, user_agent, request_id, trace_id, duration_ms
        FROM audit_logs
        WHERE 1=1
    `
    
    args := []interface{}{}
    argCount := 1
    
    if filter.ActorID != "" {
        query += fmt.Sprintf(" AND actor_id = $%d", argCount)
        args = append(args, filter.ActorID)
        argCount++
    }
    
    if filter.ResourceType != "" {
        query += fmt.Sprintf(" AND resource_type = $%d", argCount)
        args = append(args, filter.ResourceType)
        argCount++
    }
    
    if filter.ResourceID != "" {
        query += fmt.Sprintf(" AND resource_id = $%d", argCount)
        args = append(args, filter.ResourceID)
        argCount++
    }
    
    if filter.Action != "" {
        query += fmt.Sprintf(" AND action = $%d", argCount)
        args = append(args, filter.Action)
        argCount++
    }
    
    if !filter.StartTime.IsZero() {
        query += fmt.Sprintf(" AND timestamp >= $%d", argCount)
        args = append(args, filter.StartTime)
        argCount++
    }
    
    if !filter.EndTime.IsZero() {
        query += fmt.Sprintf(" AND timestamp <= $%d", argCount)
        args = append(args, filter.EndTime)
        argCount++
    }
    
    query += " ORDER BY timestamp DESC"
    
    if filter.Limit > 0 {
        query += fmt.Sprintf(" LIMIT $%d", argCount)
        args = append(args, filter.Limit)
        argCount++
    }
    
    if filter.Offset > 0 {
        query += fmt.Sprintf(" OFFSET $%d", argCount)
        args = append(args, filter.Offset)
    }
    
    rows, err := r.db.QueryxContext(ctx, query, args...)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    
    var logs []*domain.AuditLog
    for rows.Next() {
        var log domain.AuditLog
        var details, changes []byte
        
        err := rows.Scan(
            &log.ID,
            &log.Timestamp,
            &log.Action,
            &log.ActorID,
            &log.ActorType,
            &log.ResourceType,
            &log.ResourceID,
            &log.Status,
            &details,
            &changes,
            &log.IPAddress,
            &log.UserAgent,
            &log.RequestID,
            &log.TraceID,
            &log.Duration,
        )
        if err != nil {
            return nil, err
        }
        
        if len(details) > 0 {
            _ = json.Unmarshal(details, &log.Details)
        }
        if len(changes) > 0 {
            _ = json.Unmarshal(changes, &log.Changes)
        }
        
        logs = append(logs, &log)
    }
    
    return logs, rows.Err()
}

func (r *auditRepository) GetByID(ctx context.Context, id string) (*domain.AuditLog, error) {
    query := `
        SELECT id, timestamp, action, actor_id, actor_type,
               resource_type, resource_id, status, details, changes,
               ip_address, user_agent, request_id, trace_id, duration_ms
        FROM audit_logs
        WHERE id = $1
    `
    
    var log domain.AuditLog
    var details, changes []byte
    
    err := r.db.QueryRowContext(ctx, query, id).Scan(
        &log.ID,
        &log.Timestamp,
        &log.Action,
        &log.ActorID,
        &log.ActorType,
        &log.ResourceType,
        &log.ResourceID,
        &log.Status,
        &details,
        &changes,
        &log.IPAddress,
        &log.UserAgent,
        &log.RequestID,
        &log.TraceID,
        &log.Duration,
    )
    
    if err == sql.ErrNoRows {
        return nil, fmt.Errorf("audit log not found")
    }
    if err != nil {
        return nil, err
    }
    
    if len(details) > 0 {
        _ = json.Unmarshal(details, &log.Details)
    }
    if len(changes) > 0 {
        _ = json.Unmarshal(changes, &log.Changes)
    }
    
    return &log, nil
}

func (r *auditRepository) DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error) {
    query := `DELETE FROM audit_logs WHERE timestamp < $1`
    
    result, err := r.db.ExecContext(ctx, query, cutoff)
    if err != nil {
        return 0, err
    }
    
    return result.RowsAffected()
}

type AuditFilter struct {
    ActorID      string
    ResourceType string
    ResourceID   string
    Action       domain.AuditAction
    StartTime    time.Time
    EndTime      time.Time
    Limit        int
    Offset       int
}
```

### 4. Context Helpers

```go
package audit

import (
    "context"
)

type contextKey string

const (
    requestIDKey contextKey = "request_id"
    traceIDKey   contextKey = "trace_id"
    userIDKey    contextKey = "user_id"
    ipAddressKey contextKey = "ip_address"
    userAgentKey contextKey = "user_agent"
)

func WithRequestID(ctx context.Context, requestID string) context.Context {
    return context.WithValue(ctx, requestIDKey, requestID)
}

func getRequestID(ctx context.Context) string {
    if v := ctx.Value(requestIDKey); v != nil {
        return v.(string)
    }
    return ""
}

func WithTraceID(ctx context.Context, traceID string) context.Context {
    return context.WithValue(ctx, traceIDKey, traceID)
}

func getTraceID(ctx context.Context) string {
    if v := ctx.Value(traceIDKey); v != nil {
        return v.(string)
    }
    return ""
}

func WithUserID(ctx context.Context, userID string) context.Context {
    return context.WithValue(ctx, userIDKey, userID)
}

func getUserID(ctx context.Context) string {
    if v := ctx.Value(userIDKey); v != nil {
        return v.(string)
    }
    return ""
}

func WithIPAddress(ctx context.Context, ip string) context.Context {
    return context.WithValue(ctx, ipAddressKey, ip)
}

func getIPAddress(ctx context.Context) string {
    if v := ctx.Value(ipAddressKey); v != nil {
        return v.(string)
    }
    return ""
}

func WithUserAgent(ctx context.Context, ua string) context.Context {
    return context.WithValue(ctx, userAgentKey, ua)
}

func getUserAgent(ctx context.Context) string {
    if v := ctx.Value(userAgentKey); v != nil {
        return v.(string)
    }
    return ""
}
```

## Usage Examples

### 1. Basic Logging

```go
// Log notification sent
err := auditLogger.LogNotificationEvent(ctx,
    domain.ActionSend,
    notification,
    domain.AuditStatusSuccess,
    map[string]interface{}{
        "device_token": "abc123",
        "message_id":   "msg-456",
    },
)

// Log user preference update
err := auditLogger.LogWithChanges(ctx,
    domain.ActionUpdate,
    "user_preferences",
    userID,
    map[string]interface{}{
        "enable_push": false,
    },
    map[string]interface{}{
        "enable_push": true,
    },
)

// Log error
err := auditLogger.LogError(ctx,
    domain.ActionSend,
    "notification",
    notificationID,
    errors.New("FCM error: invalid token"),
)
```

### 2. Query Audit Logs

```go
// Query logs for a specific user
logs, err := auditLogger.Query(ctx, audit.AuditFilter{
    ActorID:   "user-123",
    StartTime: time.Now().AddDate(0, 0, -7), // Last 7 days
    Limit:     100,
})

// Query logs for a resource
logs, err := auditLogger.Query(ctx, audit.AuditFilter{
    ResourceType: "notification",
    ResourceID:   "notif-456",
})
```

### 3. Cleanup Old Logs

```go
// Run periodically (e.g., daily cron job)
func cleanupAuditLogs(auditLogger *audit.AuditLogger) {
    ctx := context.Background()
    if err := auditLogger.Cleanup(ctx); err != nil {
        log.Printf("Failed to cleanup audit logs: %v", err)
    }
}
```

## Performance Considerations

1. **Async Mode**: Enable for high-throughput systems
2. **Batch Writes**: Use batch inserts to reduce DB load
3. **Partitioning**: Partition table by timestamp
4. **Indexing**: Create indexes on frequently queried columns
5. **Archival**: Move old logs to cold storage
6. **Compression**: Use JSONB compression in PostgreSQL
7. **Buffer Size**: Tune based on write volume
8. **Flush Interval**: Balance latency vs. throughput
