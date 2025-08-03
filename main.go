package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Enhanced Gateway with all features
type EnhancedGateway struct {
	config                *GatewayConfig
	loadBalancers         map[string]*LoadBalancer
	authService           *AuthService
	rateLimiters          map[string]*RateLimiter
	circuitBreakerManager *CircuitBreakerManager
	metrics               *Metrics
}

// NewEnhancedGateway creates a new enhanced API Gateway
func NewEnhancedGateway(config *GatewayConfig) *EnhancedGateway {
	gateway := &EnhancedGateway{
		config:        config,
		loadBalancers: make(map[string]*LoadBalancer),
		rateLimiters:  make(map[string]*RateLimiter),
	}

	// Initialize authentication service
	gateway.authService = NewAuthService()

	// Initialize metrics
	gateway.metrics = NewMetrics()

	// Initialize circuit breaker manager
	cbConfig := CircuitBreakerConfig{
		FailureThreshold: 5,
		SuccessThreshold: 3,
		Timeout:          30 * time.Second,
		MaxRequests:      10,
	}
	gateway.circuitBreakerManager = NewCircuitBreakerManager(cbConfig)

	// Create load balancers and rate limiters for each service
	rateLimitConfigs := CreateRateLimitConfigs()
	for _, service := range config.Services {
		// Create load balancer
		lb := NewLoadBalancer(service.Backends)
		gateway.loadBalancers[service.Name] = lb

		// Start health checking
		lb.StartHealthChecking(30 * time.Second)

		// Create rate limiter (use 'default' config for all services)
		rl := NewRateLimiter("localhost:6379", "", 0, rateLimitConfigs["default"])
		gateway.rateLimiters[service.Name] = rl
	}

	return gateway
}

// ServeHTTP implements the http.Handler interface with all features
func (g *EnhancedGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Find matching service
	service := g.config.FindMatchingService(r.URL.Path, r.Method)
	if service == nil {
		http.Error(w, "Service not found", http.StatusNotFound)
		return
	}

	// Get circuit breaker for this service
	cb := g.circuitBreakerManager.GetCircuitBreaker(service.Name)

	// Execute request with circuit breaker protection
	err := cb.Call(func() error {
		return g.handleServiceRequest(w, r, service)
	})

	if err != nil {
		log.Printf("Circuit breaker error for service %s: %v", service.Name, err)
		http.Error(w, "Service temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
}

// handleServiceRequest handles the actual service request
func (g *EnhancedGateway) handleServiceRequest(w http.ResponseWriter, r *http.Request, service *ServiceConfig) error {
	// Get load balancer
	lb := g.loadBalancers[service.Name]
	if lb == nil {
		return fmt.Errorf("load balancer not found for service %s", service.Name)
	}

	// Get next backend
	backend := lb.NextBackend()
	if backend == nil {
		return fmt.Errorf("no healthy backends available for service %s", service.Name)
	}

	// Update metrics
	g.metrics.UpdateActiveConnections(backend.URL.String(), backend.GetConnections())

	// Increment connection count
	backend.IncrementConnections()
	defer backend.DecrementConnections()

	// Forward request
	return g.forwardRequest(w, r, backend, service)
}

// forwardRequest forwards the request to backend (same as before but with error return)
func (g *EnhancedGateway) forwardRequest(w http.ResponseWriter, r *http.Request, backend *Backend, service *ServiceConfig) error {
	// Create target URL
	targetURL := &url.URL{
		Scheme: backend.URL.Scheme,
		Host:   backend.URL.Host,
		Path:   r.URL.Path,
	}

	// Strip path if configured
	if service.StripPath && service.regex != nil {
		newPath := service.regex.ReplaceAllString(r.URL.Path, "")
		if newPath == "" {
			newPath = "/"
		}
		targetURL.Path = newPath
	}

	targetURL.RawQuery = r.URL.RawQuery

	// Create proxy request
	proxyReq, err := http.NewRequest(r.Method, targetURL.String(), r.Body)
	if err != nil {
		return fmt.Errorf("error creating proxy request: %v", err)
	}

	// Copy headers
	for header, values := range r.Header {
		for _, value := range values {
			proxyReq.Header.Add(header, value)
		}
	}

	// Add forwarding headers
	proxyReq.Header.Set("X-Forwarded-For", r.RemoteAddr)
	proxyReq.Header.Set("X-Forwarded-Proto", "http")
	proxyReq.Header.Set("X-Forwarded-Host", r.Host)

	// Create client with timeout
	client := &http.Client{Timeout: 30 * time.Second}

	// Execute request
	resp, err := client.Do(proxyReq)
	if err != nil {
		return fmt.Errorf("error forwarding request: %v", err)
	}
	defer resp.Body.Close()

	// Copy response headers
	for header, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(header, value)
		}
	}

	w.WriteHeader(resp.StatusCode)

	// Copy response body
	_, err = io.Copy(w, resp.Body)
	if err != nil {
		return fmt.Errorf("error copying response body: %v", err)
	}

	log.Printf("Forwarded %s %s to %s (status: %d)", r.Method, r.URL.Path, targetURL.String(), resp.StatusCode)
	return nil
}

// setupRoutes sets up all the gateway routes
func (g *EnhancedGateway) setupRoutes() *http.ServeMux {
	mux := http.NewServeMux()

	// Authentication endpoints
	mux.HandleFunc("/auth/login", g.authService.HandleLogin)

	// Gateway management endpoints
	mux.HandleFunc("/gateway/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "Gateway is healthy")
	})

	mux.HandleFunc("/gateway/status", g.handleStatus)
	mux.HandleFunc("/gateway/metrics", func(w http.ResponseWriter, r *http.Request) {
		MetricsHandler().ServeHTTP(w, r)
	})

	// Protected admin endpoints
	adminHandler := g.authService.AuthMiddleware("admin")(http.HandlerFunc(g.handleAdmin))
	mux.Handle("/gateway/admin", adminHandler)

	// Rate limited endpoints
	rateLimiter := g.rateLimiters[g.config.Services[0].Name] // Use first service's rate limiter as default
	if rateLimiter != nil {
		rateLimitedHandler := rateLimiter.RateLimitMiddleware()(g)
		mux.Handle("/", rateLimitedHandler)
	} else {
		mux.Handle("/", g)
	}

	return mux
}

// handleStatus provides detailed gateway status
func (g *EnhancedGateway) handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	status := map[string]interface{}{
		"timestamp": time.Now().UTC(),
		"services":  make([]interface{}, 0),
		"circuitBreakers": g.circuitBreakerManager.GetAllStats(),
	}

	for _, service := range g.config.Services {
		lb := g.loadBalancers[service.Name]
		backends := make([]interface{}, 0)

		for _, backend := range lb.GetBackends() {
			backends = append(backends, map[string]interface{}{
				"url":         backend.URL.String(),
				"alive":       backend.IsAlive(),
				"connections": backend.GetConnections(),
			})
		}

		serviceStatus := map[string]interface{}{
			"name":     service.Name,
			"pattern":  service.Pattern,
			"backends": backends,
		}

		status["services"] = append(status["services"].([]interface{}), serviceStatus)
	}

	json.NewEncoder(w).Encode(status)
}

// handleAdmin provides admin functionality
func (g *EnhancedGateway) handleAdmin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	claims, _ := GetClaimsFromContext(r)
	adminInfo := map[string]interface{}{
		"message": "Admin endpoint - you have admin access!",
		"user":    claims,
		"time":    time.Now().UTC(),
	}

	json.NewEncoder(w).Encode(adminInfo)
}

func main() {
	// Load configuration
	config := GetDefaultConfig()

	// Compile regex patterns
	if err := config.CompilePatterns(); err != nil {
		log.Fatalf("Error compiling patterns: %v", err)
	}

	// Create enhanced gateway
	gateway := NewEnhancedGateway(config)

	// Setup routes with middleware
	mux := gateway.setupRoutes()

	// Add metrics middleware to all routes
	handler := gateway.metrics.MetricsMiddleware()(mux)

	// Create HTTP server
	server := &http.Server{
		Addr:         config.Port,
		Handler:      handler,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Start server in a goroutine
	go func() {
		log.Printf("Enhanced API Gateway starting on port %s", config.Port)
		log.Printf("Endpoints:")
		log.Printf("  Health: http://localhost%s/gateway/health", config.Port)
		log.Printf("  Status: http://localhost%s/gateway/status", config.Port)
		log.Printf("  Metrics: http://localhost%s/gateway/metrics", config.Port)
		log.Printf("  Login: http://localhost%s/auth/login", config.Port)
		log.Printf("  Admin: http://localhost%s/gateway/admin", config.Port)

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed to start: %v", err)
		}
	}()

	// Wait for interrupt signal to gracefully shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")

	// Create a deadline for shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Shutdown server
	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited")
}