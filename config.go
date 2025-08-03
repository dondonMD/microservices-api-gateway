package main

import (
	// "net/url"
	"regexp"
)

// ServiceConfig represents the configuration for a backend service
type ServiceConfig struct {
	Name      string   `json:"name"`      // Human-readable name of the service
	Pattern   string   `json:"pattern"`   // URL pattern to match (regex)
	Backends  []string `json:"backends"`  // List of backend service URLs
	Method    string   `json:"method"`    // HTTP method (GET, POST, etc.) or "*" for all
	StripPath bool     `json:"stripPath"` // Whether to strip the matched path before forwarding
	regex     *regexp.Regexp // Compiled regex pattern (not exported)
}

// GatewayConfig holds the overall configuration for the API Gateway
type GatewayConfig struct {
	Services []ServiceConfig `json:"services"`
	Port     string          `json:"port"`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              
}

// CompilePatterns compiles the regex patterns for all services
func (gc *GatewayConfig) CompilePatterns() error {
	for i := range gc.Services {
		regex, err := regexp.Compile(gc.Services[i].Pattern)
		if err != nil {
			return err
		}
		gc.Services[i].regex = regex
	}
	return nil
}

// FindMatchingService finds the first service that matches the given request
func (gc *GatewayConfig) FindMatchingService(path, method string) *ServiceConfig {
	for i := range gc.Services {
		service := &gc.Services[i]
		// Check if the method matches (or if service accepts all methods)
		if service.Method != "*" && service.Method != method {
			continue
		}
		// Check if the path matches the regex pattern
		if service.regex.MatchString(path) {
			return service
		}
	}
	return nil
}

// GetDefaultConfig returns a default configuration for testing
func GetDefaultConfig() *GatewayConfig {
	return &GatewayConfig{
		Port: ":8080",
		Services: []ServiceConfig{
			{
				Name:      "User Service",
				Pattern:   "^/users(/.*)?$",
				Backends:  []string{"http://localhost:8081", "http://localhost:8082"},
				Method:    "*",
				StripPath: false,
			},
			{
				Name:      "Order Service", 
				Pattern:   "^/orders(/.*)?$",
				Backends:  []string{"http://localhost:8083", "http://localhost:8084"},
				Method:    "*",
				StripPath: false,
			},
			{
				Name:      "Product Service",
				Pattern:   "^/products(/.*)?$",
				Backends:  []string{"http://localhost:8085"},
				Method:    "*",
				StripPath: false,
			},
		},
	}
}