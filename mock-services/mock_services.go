package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
)

// MockService represents a simple mock backend service
func MockService(port int, serviceName string) {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "Response from %s (port %d): %s %s\n", serviceName, port, r.Method, r.URL.Path)
	})
	
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "%s is healthy", serviceName)
	})
	
	portStr := ":" + strconv.Itoa(port)
	log.Printf("%s starting on port %d", serviceName, port)
	log.Fatal(http.ListenAndServe(portStr, nil))
}

func main() {
	if len(os.Args) < 3 {
		log.Fatal("Usage: go run mock_services.go <port> <service_name>")
	}
	
	port, err := strconv.Atoi(os.Args[1])
	if err != nil {
		log.Fatalf("Invalid port: %v", err)
	}
	
	serviceName := os.Args[2]
	MockService(port, serviceName)
}