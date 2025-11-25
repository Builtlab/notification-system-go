# Scalability Guide

## Overview

Comprehensive strategies for scaling notification systems to handle millions of notifications per day with high availability and low latency.

## Architecture Patterns

### 1. Horizontal Scaling

```
┌──────────────────────────────────────────────────────┐
│                    Load Balancer                      │
└────────────────────┬─────────────────────────────────┘
                     │
        ┌────────────┼────────────┬────────────┐
        │            │            │            │
        ▼            ▼            ▼            ▼
    ┌───────┐   ┌───────┐   ┌───────┐   ┌───────┐
    │ API 1 │   │ API 2 │   │ API 3 │   │ API N │
    └───┬───┘   └───┬───┘   └───┬───┘   └───┬───┘
        │           │           │           │
        └───────────┴───────────┴───────────┘
                     │
                     ▼
            ┌─────────────────┐
            │  Message Queue  │
            │  (Partitioned)  │
            └────────┬────────┘
                     │
        ┌────────────┼────────────┬────────────┐
        │            │            │            │
        ▼            ▼            ▼            ▼
    ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌──────────┐
    │ Worker 1 │ │ Worker 2 │ │ Worker 3 │ │ Worker N │
    └────┬─────┘ └────┬─────┘ └────┬─────┘ └────┬─────┘
         │            │            │            │
         └────────────┴────────────┴────────────┘
                      │
                      ▼
              ┌─────────────┐
              │  Providers  │
              │ (FCM, APNS) │
              └─────────────┘
```

### 2. Worker Implementation

```go
package worker

import (
    "context"
    "fmt"
    "runtime"
    "sync"
    "time"
    
    "github.com/your-org/notification-system/internal/domain"
    "github.com/your-org/notification-system/internal/service"
    "go.uber.org/zap"
)

type Worker struct {
    id              int
    service         *service.NotificationService
    queue           MessageQueue
    logger          *zap.Logger
    concurrency     int
    batchSize       int
    shutdownChan    chan struct{}
    wg              sync.WaitGroup
}

type WorkerConfig struct {
    Concurrency     int           // Number of goroutines per worker
    BatchSize       int           // Messages to fetch per batch
    PollInterval    time.Duration
    ShutdownTimeout time.Duration
}

func NewWorker(id int, service *service.NotificationService, queue MessageQueue, logger *zap.Logger, config WorkerConfig) *Worker {
    return &Worker{
        id:           id,
        service:      service,
        queue:        queue,
        logger:       logger.With(zap.Int("worker_id", id)),
        concurrency:  config.Concurrency,
        batchSize:    config.BatchSize,
        shutdownChan: make(chan struct{}),
    }
}

// Start starts the worker
func (w *Worker) Start(ctx context.Context) error {
    w.logger.Info("starting worker",
        zap.Int("concurrency", w.concurrency),
        zap.Int("batch_size", w.batchSize),
    )
    
    // Create worker pool
    sem := make(chan struct{}, w.concurrency)
    
    for {
        select {
        case <-ctx.Done():
            w.logger.Info("shutting down worker")
            return w.Shutdown()
            
        case <-w.shutdownChan:
            return nil
            
        default:
            // Fetch batch of messages
            messages, err := w.queue.FetchBatch(ctx, w.batchSize)
            if err != nil {
                w.logger.Error("failed to fetch messages", zap.Error(err))
                time.Sleep(time.Second)
                continue
            }
            
            if len(messages) == 0 {
                time.Sleep(100 * time.Millisecond)
                continue
            }
            
            // Process messages concurrently
            for _, msg := range messages {
                w.wg.Add(1)
                
                // Acquire semaphore
                sem <- struct{}{}
                
                go func(msg Message) {
                    defer w.wg.Done()
                    defer func() { <-sem }() // Release semaphore
                    
                    w.processMessage(ctx, msg)
                }(msg)
            }
        }
    }
}

// processMessage processes a single notification message
func (w *Worker) processMessage(ctx context.Context, msg Message) {
    start := time.Now()
    
    // Parse notification
    var notification domain.Notification
    if err := json.Unmarshal(msg.Data, &notification); err != nil {
        w.logger.Error("failed to unmarshal notification",
            zap.Error(err),
            zap.String("message_id", msg.ID),
        )
        w.queue.Nack(ctx, msg.ID)
        return
    }
    
    // Process with timeout
    processCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
    defer cancel()
    
    // Send notification
    err := w.service.Send(processCtx, &notification)
    
    duration := time.Since(start)
    
    if err != nil {
        w.logger.Error("failed to send notification",
            zap.String("notification_id", notification.ID),
            zap.String("user_id", notification.UserID),
            zap.Error(err),
            zap.Duration("duration", duration),
        )
        
        // Check if should retry
        if notification.IsRetryable() {
            // Re-queue with backoff
            w.queue.Requeue(ctx, msg.ID, calculateBackoff(notification.RetryCount))
        } else {
            // Dead letter queue
            w.queue.MoveToDeadLetter(ctx, msg.ID)
        }
        
        return
    }
    
    // Acknowledge message
    w.queue.Ack(ctx, msg.ID)
    
    w.logger.Info("notification sent successfully",
        zap.String("notification_id", notification.ID),
        zap.String("user_id", notification.UserID),
        zap.Duration("duration", duration),
    )
}

// Shutdown gracefully shuts down the worker
func (w *Worker) Shutdown() error {
    w.logger.Info("shutting down worker")
    close(w.shutdownChan)
    
    // Wait for all goroutines to finish
    done := make(chan struct{})
    go func() {
        w.wg.Wait()
        close(done)
    }()
    
    select {
    case <-done:
        w.logger.Info("worker shut down gracefully")
        return nil
    case <-time.After(30 * time.Second):
        w.logger.Warn("worker shutdown timeout")
        return fmt.Errorf("shutdown timeout")
    }
}

func calculateBackoff(retryCount int) time.Duration {
    // Exponential backoff: 2^retryCount seconds
    backoff := time.Duration(1<<uint(retryCount)) * time.Second
    if backoff > 5*time.Minute {
        backoff = 5 * time.Minute
    }
    return backoff
}
```

### 3. Message Queue with Kafka

```go
package queue

import (
    "context"
    "encoding/json"
    "fmt"
    "time"
    
    "github.com/segmentio/kafka-go"
    "go.uber.org/zap"
)

type KafkaQueue struct {
    writer  *kafka.Writer
    reader  *kafka.Reader
    logger  *zap.Logger
    topic   string
}

type KafkaConfig struct {
    Brokers          []string
    Topic            string
    Partition        int
    GroupID          string
    MinBytes         int
    MaxBytes         int
    CommitInterval   time.Duration
    RebalanceTimeout time.Duration
}

func NewKafkaQueue(config KafkaConfig, logger *zap.Logger) *KafkaQueue {
    writer := &kafka.Writer{
        Addr:         kafka.TCP(config.Brokers...),
        Topic:        config.Topic,
        Balancer:     &kafka.Hash{}, // Hash by user ID for ordering
        MaxAttempts:  3,
        BatchSize:    100,
        BatchTimeout: 10 * time.Millisecond,
        Compression:  kafka.Snappy,
        Async:        true,
    }
    
    reader := kafka.NewReader(kafka.ReaderConfig{
        Brokers:          config.Brokers,
        Topic:            config.Topic,
        GroupID:          config.GroupID,
        MinBytes:         config.MinBytes,
        MaxBytes:         config.MaxBytes,
        CommitInterval:   config.CommitInterval,
        RebalanceTimeout: config.RebalanceTimeout,
        StartOffset:      kafka.LastOffset,
    })
    
    return &KafkaQueue{
        writer: writer,
        reader: reader,
        logger: logger,
        topic:  config.Topic,
    }
}

// Publish publishes a message to Kafka
func (k *KafkaQueue) Publish(ctx context.Context, key string, data []byte) error {
    msg := kafka.Message{
        Key:   []byte(key),
        Value: data,
        Time:  time.Now(),
    }
    
    return k.writer.WriteMessages(ctx, msg)
}

// PublishBatch publishes multiple messages
func (k *KafkaQueue) PublishBatch(ctx context.Context, messages []Message) error {
    kafkaMessages := make([]kafka.Message, len(messages))
    
    for i, msg := range messages {
        kafkaMessages[i] = kafka.Message{
            Key:   []byte(msg.Key),
            Value: msg.Data,
            Time:  time.Now(),
        }
    }
    
    return k.writer.WriteMessages(ctx, kafkaMessages...)
}

// FetchBatch fetches a batch of messages
func (k *KafkaQueue) FetchBatch(ctx context.Context, batchSize int) ([]Message, error) {
    messages := make([]Message, 0, batchSize)
    
    fetchCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
    defer cancel()
    
    for i := 0; i < batchSize; i++ {
        msg, err := k.reader.FetchMessage(fetchCtx)
        if err != nil {
            if err == context.DeadlineExceeded {
                break
            }
            return nil, err
        }
        
        messages = append(messages, Message{
            ID:   fmt.Sprintf("%d-%d", msg.Partition, msg.Offset),
            Key:  string(msg.Key),
            Data: msg.Value,
        })
    }
    
    return messages, nil
}

// Ack acknowledges a message
func (k *KafkaQueue) Ack(ctx context.Context, messageID string) error {
    return k.reader.CommitMessages(ctx, kafka.Message{})
}

// Close closes the queue
func (k *KafkaQueue) Close() error {
    if err := k.writer.Close(); err != nil {
        return err
    }
    return k.reader.Close()
}
```

### 4. Database Sharding

```go
package repository

import (
    "context"
    "fmt"
    "hash/fnv"
    
    "github.com/jmoiron/sqlx"
    "github.com/your-org/notification-system/internal/domain"
)

type ShardedRepository struct {
    shards       []*sqlx.DB
    numShards    int
    localRepo    NotificationRepository
}

func NewShardedRepository(shards []*sqlx.DB) *ShardedRepository {
    return &ShardedRepository{
        shards:    shards,
        numShards: len(shards),
    }
}

// getShardForUser determines which shard to use for a user
func (r *ShardedRepository) getShardForUser(userID string) *sqlx.DB {
    h := fnv.New32a()
    h.Write([]byte(userID))
    shardIndex := h.Sum32() % uint32(r.numShards)
    return r.shards[shardIndex]
}

// Create creates a notification in the appropriate shard
func (r *ShardedRepository) Create(ctx context.Context, notification *domain.Notification) error {
    shard := r.getShardForUser(notification.UserID)
    repo := NewNotificationRepository(shard)
    return repo.Create(ctx, notification)
}

// GetByUserID retrieves notifications for a user from their shard
func (r *ShardedRepository) GetByUserID(ctx context.Context, userID string, limit int) ([]*domain.Notification, error) {
    shard := r.getShardForUser(userID)
    repo := NewNotificationRepository(shard)
    return repo.GetByUserID(ctx, userID, limit)
}

// GetByID requires querying all shards (expensive!)
func (r *ShardedRepository) GetByID(ctx context.Context, id string) (*domain.Notification, error) {
    // Try all shards in parallel
    type result struct {
        notif *domain.Notification
        err   error
    }
    
    results := make(chan result, r.numShards)
    
    for _, shard := range r.shards {
        go func(db *sqlx.DB) {
            repo := NewNotificationRepository(db)
            notif, err := repo.GetByID(ctx, id)
            results <- result{notif, err}
        }(shard)
    }
    
    // Return first successful result
    for i := 0; i < r.numShards; i++ {
        res := <-results
        if res.err == nil && res.notif != nil {
            return res.notif, nil
        }
    }
    
    return nil, domain.ErrNotificationNotFound
}
```

### 5. Caching Strategy

```go
package cache

import (
    "context"
    "encoding/json"
    "fmt"
    "time"
    
    "github.com/go-redis/redis/v8"
    "github.com/your-org/notification-system/internal/domain"
)

type RedisCache struct {
    client *redis.Client
    ttl    time.Duration
}

func NewRedisCache(client *redis.Client, ttl time.Duration) *RedisCache {
    return &RedisCache{
        client: client,
        ttl:    ttl,
    }
}

// CacheUserPreferences caches user preferences
func (c *RedisCache) CacheUserPreferences(ctx context.Context, userID string, prefs *domain.UserPreferences) error {
    key := fmt.Sprintf("prefs:%s", userID)
    data, err := json.Marshal(prefs)
    if err != nil {
        return err
    }
    
    return c.client.Set(ctx, key, data, c.ttl).Err()
}

// GetUserPreferences retrieves cached preferences
func (c *RedisCache) GetUserPreferences(ctx context.Context, userID string) (*domain.UserPreferences, error) {
    key := fmt.Sprintf("prefs:%s", userID)
    
    data, err := c.client.Get(ctx, key).Bytes()
    if err == redis.Nil {
        return nil, nil // Cache miss
    }
    if err != nil {
        return nil, err
    }
    
    var prefs domain.UserPreferences
    if err := json.Unmarshal(data, &prefs); err != nil {
        return nil, err
    }
    
    return &prefs, nil
}

// CacheTemplate caches notification template
func (c *RedisCache) CacheTemplate(ctx context.Context, template *domain.NotificationTemplate) error {
    key := fmt.Sprintf("template:%s", template.ID)
    data, err := json.Marshal(template)
    if err != nil {
        return err
    }
    
    return c.client.Set(ctx, key, data, c.ttl).Err()
}

// InvalidateUserCache invalidates user-related caches
func (c *RedisCache) InvalidateUserCache(ctx context.Context, userID string) error {
    pattern := fmt.Sprintf("*:%s*", userID)
    
    iter := c.client.Scan(ctx, 0, pattern, 100).Iterator()
    for iter.Next(ctx) {
        if err := c.client.Del(ctx, iter.Val()).Err(); err != nil {
            return err
        }
    }
    
    return iter.Err()
}
```

## Performance Optimization

### 1. Connection Pooling

```go
// PostgreSQL connection pool
db, err := sqlx.Connect("postgres", connString)
db.SetMaxOpenConns(100)
db.SetMaxIdleConns(25)
db.SetConnMaxLifetime(5 * time.Minute)
db.SetConnMaxIdleTime(1 * time.Minute)

// Redis connection pool
redisClient := redis.NewClient(&redis.Options{
    Addr:         "localhost:6379",
    PoolSize:     100,
    MinIdleConns: 10,
    MaxRetries:   3,
})
```

### 2. Batch Processing

```go
// Batch database inserts
func (s *NotificationService) CreateBatch(ctx context.Context, notifications []*domain.Notification) error {
    const batchSize = 1000
    
    for i := 0; i < len(notifications); i += batchSize {
        end := i + batchSize
        if end > len(notifications) {
            end = len(notifications)
        }
        
        batch := notifications[i:end]
        if err := s.repo.CreateBatch(ctx, batch); err != nil {
            return err
        }
    }
    
    return nil
}
```

### 3. Rate Limiting (Distributed)

```go
package ratelimit

import (
    "context"
    "time"
    
    "github.com/go-redis/redis/v8"
)

type RedisRateLimiter struct {
    client *redis.Client
}

// Allow checks if request is allowed using sliding window
func (r *RedisRateLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
    now := time.Now().UnixNano()
    windowStart := now - window.Nanoseconds()
    
    pipe := r.client.Pipeline()
    
    // Remove old entries
    pipe.ZRemRangeByScore(ctx, key, "0", fmt.Sprintf("%d", windowStart))
    
    // Count entries in window
    count := pipe.ZCount(ctx, key, fmt.Sprintf("%d", windowStart), fmt.Sprintf("%d", now))
    
    // Add current request
    pipe.ZAdd(ctx, key, &redis.Z{
        Score:  float64(now),
        Member: now,
    })
    
    // Set expiry
    pipe.Expire(ctx, key, window)
    
    _, err := pipe.Exec(ctx)
    if err != nil {
        return false, err
    }
    
    return count.Val() < int64(limit), nil
}
```

## Monitoring & Metrics

### Prometheus Metrics

```go
var (
    notificationsTotal = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "notifications_total",
            Help: "Total notifications processed",
        },
        []string{"type", "provider", "status"},
    )
    
    notificationDuration = prometheus.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "notification_duration_seconds",
            Help:    "Notification processing duration",
            Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1},
        },
        []string{"type", "provider"},
    )
    
    queueSize = prometheus.NewGauge(
        prometheus.GaugeOpts{
            Name: "queue_size",
            Help: "Current queue size",
        },
    )
    
    workerUtilization = prometheus.NewGaugeVec(
        prometheus.GaugeOpts{
            Name: "worker_utilization",
            Help: "Worker utilization percentage",
        },
        []string{"worker_id"},
    )
)
```

## Deployment Strategy

### Kubernetes Deployment

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: notification-worker
spec:
  replicas: 5
  selector:
    matchLabels:
      app: notification-worker
  template:
    metadata:
      labels:
        app: notification-worker
    spec:
      containers:
      - name: worker
        image: notification-worker:v1.0.0
        resources:
          requests:
            memory: "256Mi"
            cpu: "500m"
          limits:
            memory: "512Mi"
            cpu: "1000m"
        env:
        - name: CONCURRENCY
          value: "10"
        - name: BATCH_SIZE
          value: "100"
        livenessProbe:
          httpGet:
            path: /health
            port: 8080
          initialDelaySeconds: 30
          periodSeconds: 10
        readinessProbe:
          httpGet:
            path: /ready
            port: 8080
          initialDelaySeconds: 5
          periodSeconds: 5
---
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: notification-worker-hpa
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: notification-worker
  minReplicas: 3
  maxReplicas: 20
  metrics:
  - type: Resource
    resource:
      name: cpu
      target:
        type: Utilization
        averageUtilization: 70
  - type: Resource
    resource:
      name: memory
      target:
        type: Utilization
        averageUtilization: 80
```

## Performance Targets

- **Throughput**: 10,000+ notifications/second
- **Latency**: p99 < 100ms (queue to send)
- **Availability**: 99.99% uptime
- **Success Rate**: > 99.9%
- **Queue Lag**: < 1 second
- **Worker Utilization**: 60-80%
