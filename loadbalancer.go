package main

import (
	"net/url"
	"net/http"
	"sync"
	"time"
	
)

// Backend represents a single backend server
type Backend struct {
	URL          *url.URL  `json:"url"`
	Alive        bool      `json:"alive"`
	Weight       int       `json:"weight"`       // Weight for weighted round-robin
	CurrentConns int       `json:"currentConns"` // Current number of connections
	mutex        sync.RWMutex
}

// SetAlive updates the alive status of the backend
func (b *Backend) SetAlive(alive bool) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	b.Alive = alive
}

// IsAlive returns the alive status of the backend
func (b *Backend) IsAlive() bool {
	b.mutex.RLock()
	defer b.mutex.RUnlock()
	return b.Alive
}

// IncrementConnections increments the current connection count
func (b *Backend) IncrementConnections() {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	b.CurrentConns++
}

// DecrementConnections decrements the current connection count
func (b *Backend) DecrementConnections() {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if b.CurrentConns > 0 {
		b.CurrentConns--
	}
}

// GetConnections returns the current connection count
func (b *Backend) GetConnections() int {
	b.mutex.RLock()
	defer b.mutex.RUnlock()
	return b.CurrentConns
}

// LoadBalancer manages a pool of backend servers
type LoadBalancer struct {
	backends []*Backend
	current  int
	mutex    sync.RWMutex
}

// NewLoadBalancer creates a new load balancer with the given backend URLs
func NewLoadBalancer(backendURLs []string) *LoadBalancer {
	backends := make([]*Backend, len(backendURLs))
	for i, backendURL := range backendURLs {
		url, err := url.Parse(backendURL)
		if err != nil {
			// In a production system, you'd want to handle this error more gracefully
			continue
		}
		backends[i] = &Backend{
			URL:    url,
			Alive:  true, // Assume alive initially
			Weight: 1,    // Equal weight for all backends initially
		}
	}
	return &LoadBalancer{
		backends: backends,
		current:  0,
	}
}

// NextBackend returns the next backend using weighted round-robin algorithm
func (lb *LoadBalancer) NextBackend() *Backend {
	lb.mutex.Lock()
	defer lb.mutex.Unlock()

	// Filter out dead backends
	aliveBackends := make([]*Backend, 0)
	for _, backend := range lb.backends {
		if backend.IsAlive() {
			aliveBackends = append(aliveBackends, backend)
		}
	}

	if len(aliveBackends) == 0 {
		return nil // No alive backends
	}

	// Simple round-robin for now (can be enhanced to weighted round-robin)
	backend := aliveBackends[lb.current%len(aliveBackends)]
	lb.current++
	
	return backend
}

// GetBackends returns all backends
func (lb *LoadBalancer) GetBackends() []*Backend {
	lb.mutex.RLock()
	defer lb.mutex.RUnlock()
	return lb.backends
}

// HealthCheck performs health checks on all backends
func (lb *LoadBalancer) HealthCheck() {
	for _, backend := range lb.backends {
		go lb.checkBackendHealth(backend)
	}
}

// checkBackendHealth checks the health of a single backend
func (lb *LoadBalancer) checkBackendHealth(backend *Backend) {
	// Create a simple HTTP client with timeout
	client := &http.Client{
		Timeout: 5 * time.Second,
	}
	
	// Perform a HEAD request to check if the backend is alive
	resp, err := client.Head(backend.URL.String() + "/health")
	if err != nil {
		backend.SetAlive(false)
		return
	}
	defer resp.Body.Close()
	
	// Consider the backend alive if it responds with 2xx status
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		backend.SetAlive(true)
	} else {
		backend.SetAlive(false)
	}
}

// StartHealthChecking starts periodic health checking
func (lb *LoadBalancer) StartHealthChecking(interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		for range ticker.C {
			lb.HealthCheck()
		}
	}()
}