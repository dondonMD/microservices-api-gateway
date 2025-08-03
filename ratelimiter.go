package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/go-redis/redis/v8"
)

// RateLimitConfig defines rate limiting configuration
type RateLimitConfig struct {
	Requests int           `json:"requests"` // Number of requests allowed
	Window   time.Duration `json:"window"`   // Time window
	KeyFunc  func(*http.Request) string      // Function to generate rate limit key
}

// RateLimiter implements rate limiting using Redis
type RateLimiter struct {
	client *redis.Client
	config RateLimitConfig
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(redisAddr, redisPassword string, redisDB int, config RateLimitConfig) *RateLimiter {
	// Create Redis client
	rdb := redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: redisPassword,
		DB:       redisDB,
	})

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := rdb.Ping(ctx).Result()
	if err != nil {
		log.Printf("Warning: Could not connect to Redis: %v", err)
		log.Printf("Rate limiting will be disabled")
		return &RateLimiter{client: nil, config: config}
	}

	log.Printf("Connected to Redis at %s", redisAddr)
	return &RateLimiter{client: rdb, config: config}
}

// IsAllowed checks if a request is allowed based on rate limiting rules
func (rl *RateLimiter) IsAllowed(r *http.Request) (bool, int, error) {
	// If Redis is not available, allow all requests
	if rl.client == nil {
		return true, rl.config.Requests, nil
	}

	// Generate rate limit key
	key := rl.config.KeyFunc(r)
	if key == "" {
		return true, rl.config.Requests, nil
	}

	ctx := context.Background()

	// Use Redis sliding window log algorithm
	now := time.Now()
	windowStart := now.Add(-rl.config.Window)

	// Redis pipeline for atomic operations
	pipe := rl.client.Pipeline()

	// Remove expired entries
	pipe.ZRemRangeByScore(ctx, key, "0", fmt.Sprintf("%d", windowStart.UnixNano()))

	// Count current requests in window
	countCmd := pipe.ZCard(ctx, key)

	// Add current request
	pipe.ZAdd(ctx, key, &redis.Z{
		Score:  float64(now.UnixNano()),
		Member: fmt.Sprintf("%d", now.UnixNano()),
	})

	// Set expiration for the key
	pipe.Expire(ctx, key, rl.config.Window+time.Minute)

	// Execute pipeline
	_, err := pipe.Exec(ctx)
	if err != nil {
		return false, 0, fmt.Errorf("redis error: %v", err)
	}

	// Get current count
	currentCount := int(countCmd.Val())

	// Check if limit exceeded
	allowed := currentCount < rl.config.Requests
	remaining := rl.config.Requests - currentCount - 1
	if remaining < 0 {
		remaining = 0
	}

	return allowed, remaining, nil
}

// RateLimitMiddleware creates a rate limiting middleware
func (rl *RateLimiter) RateLimitMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowed, remaining, err := rl.IsAllowed(r)
			if err != nil {
				log.Printf("Rate limiter error: %v", err)
				// On error, allow the request to proceed
				next.ServeHTTP(w, r)
				return
			}

			// Add rate limit headers
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(rl.config.Requests))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			w.Header().Set("X-RateLimit-Window", rl.config.Window.String())

			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int(rl.config.Window.Seconds())))
				http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// DefaultKeyFunc generates a rate limit key based on IP address
func DefaultKeyFunc(r *http.Request) string {
	// Try to get real IP from headers (for proxied requests)
	ip := r.Header.Get("X-Forwarded-For")
	if ip == "" {
		ip = r.Header.Get("X-Real-IP")
	}
	if ip == "" {
		ip = r.RemoteAddr
	}
	return fmt.Sprintf("rate_limit:ip:%s", ip)
}

// UserKeyFunc generates a rate limit key based on authenticated user
func UserKeyFunc(r *http.Request) string {
	claims, ok := GetClaimsFromContext(r)
	if ok {
		return fmt.Sprintf("rate_limit:user:%s", claims.UserID)
	}
	// Fallback to IP-based rate limiting
	return DefaultKeyFunc(r)
}

// APIKeyFunc generates a rate limit key based on API key
func APIKeyFunc(r *http.Request) string {
	apiKey := r.Header.Get("X-API-Key")
	if apiKey != "" {
		return fmt.Sprintf("rate_limit:api_key:%s", apiKey)
	}
	// Fallback to IP-based rate limiting
	return DefaultKeyFunc(r)
}

// CreateRateLimitConfigs creates different rate limit configurations
func CreateRateLimitConfigs() map[string]RateLimitConfig {
	return map[string]RateLimitConfig{
		"default": {
			Requests: 100,
			Window:   time.Hour,
			KeyFunc:  DefaultKeyFunc,
		},
		"authenticated": {
			Requests: 1000,
			Window:   time.Hour,
			KeyFunc:  UserKeyFunc,
		},
		"api": {
			Requests: 5000,
			Window:   time.Hour,
			KeyFunc:  APIKeyFunc,
		},
		"strict": {
			Requests: 10,
			Window:   time.Minute,
			KeyFunc:  DefaultKeyFunc,
		},
	}
}