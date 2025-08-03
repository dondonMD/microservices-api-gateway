package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	// "log"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// User represents a user in our system
type User struct {
	ID       string   `json:"id"`
	Username string   `json:"username"`
	Email    string   `json:"email"`
	Password string   `json:"password,omitempty"` // Omit from JSON responses
	Roles    []string `json:"roles"`
	Active   bool     `json:"active"`
}

// Claims represents the JWT claims
type Claims struct {
	UserID   string   `json:"user_id"`
	Username string   `json:"username"`
	Email    string   `json:"email"`
	Roles    []string `json:"roles"`
	jwt.RegisteredClaims
}

// AuthService handles authentication operations
type AuthService struct {
	jwtSecret     []byte
	tokenDuration time.Duration
	users         map[string]*User // In-memory user store for demo
}

// NewAuthService creates a new authentication service
func NewAuthService() *AuthService {
	// Generate a random JWT secret (in production, use a fixed secret from config)
	secret := make([]byte, 32)
	rand.Read(secret)

	service := &AuthService{
		jwtSecret:     secret,
		tokenDuration: 24 * time.Hour, // 24 hours
		users:         make(map[string]*User),
	}

	// Add some demo users
	service.createDemoUsers()
	return service
}

// createDemoUsers creates some demo users for testing
func (as *AuthService) createDemoUsers() {
	users := []struct {
		username, email, password string
		roles                     []string
	}{
		{"admin", "admin@example.com", "admin123", []string{"admin", "user"}},
		{"user1", "user1@example.com", "user123", []string{"user"}},
		{"api_client", "api@example.com", "api123", []string{"api", "user"}},
	}

	for _, u := range users {
		hashedPassword, _ := bcrypt.GenerateFromPassword([]byte(u.password), bcrypt.DefaultCost)
		user := &User{
			ID:       uuid.New().String(),
			Username: u.username,
			Email:    u.email,
			Password: string(hashedPassword),
			Roles:    u.roles,
			Active:   true,
		}
		as.users[u.username] = user
	}
}

// Login authenticates a user and returns a JWT token
func (as *AuthService) Login(username, password string) (string, error) {
	user, exists := as.users[username]
	if !exists || !user.Active {
		return "", fmt.Errorf("invalid credentials")
	}

	// Check password
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return "", fmt.Errorf("invalid credentials")
	}

	// Create JWT claims
	claims := &Claims{
		UserID:   user.ID,
		Username: user.Username,
		Email:    user.Email,
		Roles:    user.Roles,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(as.tokenDuration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Issuer:    "api-gateway",
			Subject:   user.ID,
			ID:        uuid.New().String(),
		},
	}

	// Create token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(as.jwtSecret)
	if err != nil {
		return "", fmt.Errorf("error creating token: %v", err)
	}

	return tokenString, nil
}

// ValidateToken validates a JWT token and returns the claims
func (as *AuthService) ValidateToken(tokenString string) (*Claims, error) {
	// Parse the token
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		// Validate the signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return as.jwtSecret, nil
	})

	if err != nil {
		return nil, fmt.Errorf("error parsing token: %v", err)
	}

	// Check if token is valid
	if !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	// Extract claims
	claims, ok := token.Claims.(*Claims)
	if !ok {
		return nil, fmt.Errorf("error extracting claims")
	}

	return claims, nil
}

// ExtractTokenFromRequest extracts JWT token from HTTP request
func (as *AuthService) ExtractTokenFromRequest(r *http.Request) string {
	// Check Authorization header
	authHeader := r.Header.Get("Authorization")
	if authHeader != "" {
		// Expected format: "Bearer <token>"
		parts := strings.Split(authHeader, " ")
		if len(parts) == 2 && parts[0] == "Bearer" {
			return parts[1]
		}
	}

	// Check query parameter as fallback
	return r.URL.Query().Get("token")
}

// HasRole checks if the user has a specific role
func (c *Claims) HasRole(role string) bool {
	for _, r := range c.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// LoginRequest represents a login request
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginResponse represents a login response
type LoginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	User      User      `json:"user"`
}

// HandleLogin handles the login endpoint
func (as *AuthService) HandleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var loginReq LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&loginReq); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Authenticate user
	token, err := as.Login(loginReq.Username, loginReq.Password)
	if err != nil {
		http.Error(w, "Authentication failed", http.StatusUnauthorized)
		return
	}

	// Get user info (without password)
	user := *as.users[loginReq.Username]
	user.Password = "" // Don't send password in response

	// Create response
	response := LoginResponse{
		Token:     token,
		ExpiresAt: time.Now().Add(as.tokenDuration),
		User:      user,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// AuthMiddleware creates an authentication middleware
func (as *AuthService) AuthMiddleware(requiredRoles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Extract token from request
			tokenString := as.ExtractTokenFromRequest(r)
			if tokenString == "" {
				http.Error(w, "Missing authentication token", http.StatusUnauthorized)
				return
			}

			// Validate token
			claims, err := as.ValidateToken(tokenString)
			if err != nil {
				http.Error(w, "Invalid token", http.StatusUnauthorized)
				return
			}

			// Check required roles
			if len(requiredRoles) > 0 {
				hasRequiredRole := false
				for _, role := range requiredRoles {
					if claims.HasRole(role) {
						hasRequiredRole = true
						break
					}
				}
				if !hasRequiredRole {
					http.Error(w, "Insufficient permissions", http.StatusForbidden)
					return
				}
			}
			// contextKey is a custom type for context keys to avoid collisions
type contextKey string

const claimsContextKey contextKey = "claims"

			// Add claims to request context
			ctx := context.WithValue(r.Context(),claimsContextKey, claims)
			r = r.WithContext(ctx)

			// Call next handler
			next.ServeHTTP(w, r)
		})
	}
}

// GetClaimsFromContext extracts claims from request context
func GetClaimsFromContext(r *http.Request) (*Claims, bool) {
	claims, ok := r.Context().Value("claims").(*Claims)
	return claims, ok
}