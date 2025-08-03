# Production-Ready API Gateway

A high-performance API Gateway built with Go, featuring authentication, rate limiting, load balancing, circuit breakers, and comprehensive monitoring.

## Features

- **Intelligent Routing**: Regex-based URL pattern matching
- **Load Balancing**: Weighted round-robin with health checks
- **Authentication**: JWT-based authentication with role-based access control
- **Rate Limiting**: Redis-powered rate limiting with multiple strategies
- **Circuit Breaker**: Fault tolerance with automatic recovery
- **Monitoring**: Prometheus metrics with Grafana dashboards
- **Health Checks**: Comprehensive health monitoring for all services
- **Containerization**: Docker and Kubernetes ready
- **Graceful Shutdown**: Proper cleanup and connection draining

## Prerequisites

- Go 1.21 or later
- Docker and Docker Compose
- Kubernetes cluster (for production deployment)
- Redis (for rate limiting)

## Quick Start

### 1. Clone and Setup

```bash
# Create project directory
mkdir api-gateway && cd api-gateway

# Initialize Go module
go mod init api-gateway

# Install dependencies
go get github.com/golang-jwt/jwt/v5
go get github.com/go-redis/redis/v8
go get github.com/google/uuid
go get golang.org/x/crypto/bcrypt
go get github.com/prometheus/client_golang/prometheus
go get github.com/prometheus/client_golang/prometheus/promhttp