package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gorilla/mux"

	"s-network/backend/pkg/handlers"
	"s-network/backend/pkg/logger"
	"s-network/backend/pkg/middleware"
)

func main() {
	startTime := time.Now()
	logger.Println("Starting server setup...")

	r := mux.NewRouter()

	// Apply middlewares globally - order matters!
	// CORS middleware first
	r.Use(corsMiddleware)
	// Error handling middleware next
	r.Use(errorMiddleware)
	// Apply cookie configuration middleware
	r.Use(middleware.CookieConfigMiddleware)

	// Private routes (require authentication)
	authRouter := r.PathPrefix("/api").Subrouter()
	authRouter.Use(handlers.AuthMiddleware)

	// ... existing auth routes ...

	// Follow user endpoint
	authRouter.HandleFunc("/follow/{userId}", handlers.FollowUserHandler).Methods("POST", "OPTIONS")
	// Unfollow user endpoint
	authRouter.HandleFunc("/unfollow/{userId}", handlers.UnfollowUserHandler).Methods("POST", "OPTIONS")

	// 404 Handler for undefined routes
	r.NotFoundHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{
			"error":   "Not Found",
			"message": "The requested endpoint does not exist",
		})
	})

	logger.Printf("Server setup completed in %v", time.Since(startTime))

	// Start server
	port := 8080
	fmt.Printf("Server running on http://localhost:%d\n", port)
	if err := http.ListenAndServe(fmt.Sprintf(":%d", port), r); err != nil {
		logger.Fatalf("Failed to start server: %v", err)
	}
}
