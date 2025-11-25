package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
)

// RedisCache implements Cache using Redis
type RedisCache struct {
	client *redis.Client
	ttl    time.Duration
}

// NewRedisCache creates a new Redis cache
func NewRedisCache(client *redis.Client, ttl time.Duration) Cache {
	return &RedisCache{
		client: client,
		ttl:    ttl,
	}
}

// GetUserPreferences retrieves cached user preferences
func (c *RedisCache) GetUserPreferences(ctx context.Context, userID string) (*UserPreferences, error) {
	key := fmt.Sprintf("prefs:%s", userID)
	
	data, err := c.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, nil // Cache miss
	}
	if err != nil {
		return nil, err
	}
	
	var prefs UserPreferences
	if err := json.Unmarshal(data, &prefs); err != nil {
		return nil, err
	}
	
	return &prefs, nil
}

// CacheUserPreferences caches user preferences
func (c *RedisCache) CacheUserPreferences(ctx context.Context, userID string, prefs *UserPreferences) error {
	key := fmt.Sprintf("prefs:%s", userID)
	
	data, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	
	return c.client.Set(ctx, key, data, c.ttl).Err()
}

// GetTemplate retrieves cached template
func (c *RedisCache) GetTemplate(ctx context.Context, templateID string) (*NotificationTemplate, error) {
	key := fmt.Sprintf("template:%s", templateID)
	
	data, err := c.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, nil // Cache miss
	}
	if err != nil {
		return nil, err
	}
	
	var template NotificationTemplate
	if err := json.Unmarshal(data, &template); err != nil {
		return nil, err
	}
	
	return &template, nil
}

// CacheTemplate caches a notification template
func (c *RedisCache) CacheTemplate(ctx context.Context, template *NotificationTemplate) error {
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
