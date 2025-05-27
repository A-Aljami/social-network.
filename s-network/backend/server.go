package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gorilla/mux"
	"github.com/gorilla/sessions"
	"github.com/gorilla/websocket"

	"s-network/backend/pkg/db/sqlite"
	"s-network/backend/pkg/handlers"
	"s-network/backend/pkg/middleware"
)

var (
	db         *sqlite.DB
	store      *sessions.CookieStore
	sessionKey = []byte("social-network-secret-key")
)

// CORS middleware function with proper error handling
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Get the Origin header
		origin := r.Header.Get("Origin")

		// List of allowed origins
		allowedOrigins := []string{
			"http://localhost:3000",
			"http://127.0.0.1:3000",
			// Add any additional origins here as needed
		}

		// Check if the origin is allowed
		originAllowed := false
		for _, allowedOrigin := range allowedOrigins {
			if origin == allowedOrigin {
				originAllowed = true
				break
			}
		}

		// Set CORS headers
		if originAllowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		} else if origin != "" {
			// If we have an origin but it's not in our allowed list,
			// just allow localhost:3000 as a fallback
			w.Header().Set("Access-Control-Allow-Origin", "http://localhost:3000")
		}

		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, Cache-Control, Pragma")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		// Add max age header to reduce preflight requests
		w.Header().Set("Access-Control-Max-Age", "86400") // 24 hours

		// Handle preflight OPTIONS requests
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		// Call the next handler
		next.ServeHTTP(w, r)
	})
}

// ErrorResponseWriter wraps a http.ResponseWriter to ensure it always sends proper JSON errors
type ErrorResponseWriter struct {
	http.ResponseWriter
	errorSent bool
}

// WriteHeader overrides the original method to always send proper JSON error responses
func (e *ErrorResponseWriter) WriteHeader(statusCode int) {
	if statusCode >= 400 && !e.errorSent {
		e.errorSent = true
		e.ResponseWriter.Header().Set("Content-Type", "application/json")
		e.ResponseWriter.WriteHeader(statusCode)
		errorMsg := "Internal Server Error"
		if statusCode == http.StatusBadRequest {
			errorMsg = "Bad Request"
		} else if statusCode == http.StatusUnauthorized {
			errorMsg = "Unauthorized"
		} else if statusCode == http.StatusNotFound {
			errorMsg = "Not Found"
		}
		json.NewEncoder(e.ResponseWriter).Encode(map[string]string{
			"error": errorMsg,
		})
	} else {
		e.ResponseWriter.WriteHeader(statusCode)
	}
}

// Implement http.Hijacker interface for WebSocket support
func (e *ErrorResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hijacker, ok := e.ResponseWriter.(http.Hijacker); ok {
		return hijacker.Hijack()
	}
	return nil, nil, fmt.Errorf("underlying ResponseWriter does not implement http.Hijacker")
}

// Error middleware to ensure all errors are proper JSON responses
func errorMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check if this is a WebSocket upgrade request
		if websocket.IsWebSocketUpgrade(r) {
			// Pass WebSocket requests through without wrapping
			next.ServeHTTP(w, r)
			return
		}

		// For regular requests, use our custom error wrapper
		next.ServeHTTP(&ErrorResponseWriter{ResponseWriter: w}, r)
	})
}

func init() {
	// Create database directory if it doesn't exist
	dbDir := "./data"
	if _, err := os.Stat(dbDir); os.IsNotExist(err) {
		err = os.MkdirAll(dbDir, 0755)
		if err != nil {
			log.Printf("Failed to create database directory: %v", err)
		}
		log.Printf("Created database directory: %s", dbDir)
	}

	// Create uploads directory if it doesn't exist
	uploadsDir := "./uploads"
	if _, err := os.Stat(uploadsDir); os.IsNotExist(err) {
		os.MkdirAll(uploadsDir, 0755)
	}

	var err error
	dbPath := "./data/social-network.db"
	log.Printf("Using database at path: %s", dbPath)

	// Check if database already exists
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		log.Printf("Database file doesn't exist, will create a new one")
	} else {
		log.Printf("Database file already exists")
	}

	// Connect to the database
	db, err = sqlite.New(dbPath)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// Run migrations with absolute path
	// Get the current working directory
	wd, err := os.Getwd()
	if err != nil {
		log.Fatalf("Failed to get working directory: %v", err)
	}

	// Create absolute path and convert to forward slashes for URL
	migrationPath := filepath.Join(wd, "pkg", "db", "migrations", "sqlite")
	migrationPath = filepath.ToSlash(migrationPath)

	log.Printf("Running migrations from path: %s", migrationPath)
	if err := db.Migrate(migrationPath); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}
	log.Printf("Database migrations completed successfully")

	// Initialize session store
	store = sessions.NewCookieStore(sessionKey)
	store.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   86400 * 7, // 7 days
		HttpOnly: true,
	}

	// Initialize auth handlers
	handlers.SetDependencies(db, store)

	// Initialize chat system
	handlers.InitChat()

	// Initialize notification system
	handlers.InitNotifications()

	// Initialize private messaging system
	handlers.InitPrivateMessages()

	// Initialize events system
	handlers.InitEvents()

	// Log the initialization completion
	log.Printf("Server initialization completed successfully")
}

func main() {
	r := mux.NewRouter()

	// Initialize subsystems
	// Initialize chat broadcaster
	handlers.InitChat()
	// Initialize notification system
	handlers.InitNotifications()
	// Initialize private messaging system
	// handlers.InitPrivateMessages() // Remove this duplicate call

	// Apply middlewares globally - order matters!
	// CORS middleware first
	r.Use(corsMiddleware)
	// Error handling middleware next
	r.Use(errorMiddleware)
	// Apply route protection middleware for frontend routes
	r.Use(middleware.RouteProtectionMiddleware)

	// Serve static files from the uploads directory
	fs := http.FileServer(http.Dir("./uploads"))
	r.PathPrefix("/uploads/").Handler(http.StripPrefix("/uploads/", fs))

	// Public routes
	r.HandleFunc("/api/auth/register", handlers.RegisterHandler).Methods("POST", "OPTIONS")
	r.HandleFunc("/api/auth/login", handlers.LoginHandler).Methods("POST", "OPTIONS")
	r.HandleFunc("/api/auth/check", handlers.CheckAuth).Methods("GET", "OPTIONS")

	// Debug endpoints
	r.HandleFunc("/api/debug/cookies", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		session, err := handlers.GetStore().Get(r, "session")

		response := map[string]interface{}{
			"cookies": make([]string, 0),
			"session": map[string]interface{}{
				"values": session.Values,
				"error":  "",
			},
		}

		// Log all cookies for debugging
		for _, cookie := range r.Cookies() {
			log.Printf("Cookie: %s=%s", cookie.Name, cookie.Value)
			response["cookies"] = append(response["cookies"].([]string),
				fmt.Sprintf("%s=%s", cookie.Name, cookie.Value))
		}

		if err != nil {
			response["session"].(map[string]interface{})["error"] = err.Error()
		}

		json.NewEncoder(w).Encode(response)
	}).Methods("GET", "OPTIONS")

	// Test users creation (temporary endpoint for development)

	// WebSocket endpoints - no authentication middleware here because it's handled inside the handlers
	r.HandleFunc("/api/ws", handlers.HandleWebSocket)
	r.HandleFunc("/api/notifications/ws", handlers.HandleNotificationsWebSocket)
	r.HandleFunc("/api/chat/private-messages/ws", handlers.HandlePrivateMessageWS)
	// r.HandleFunc("/api/group/ws", handlers.HandleGroupUpdatesWebSocket)

	// WebSocket endpoint for private messages
	r.HandleFunc("/api/private-messages/ws", handlers.HandlePrivateMessageWS)
	// REST endpoints
	r.HandleFunc("/api/private-messages/user/{id}", handlers.GetConversation).Methods("GET")
	r.HandleFunc("/api/private-messages/conversation/{id}", handlers.GetConversation).Methods("GET") // Add this alias
	r.HandleFunc("/api/private-messages/users", handlers.GetUserList).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/private-messages/conversations", handlers.GetConversationList).Methods("GET")

	// Chat messages endpoint
	r.HandleFunc("/api/chat/messages", handlers.GetChatMessages).Methods("GET", "OPTIONS")

	// Private routes (require authentication)
	authRouter := r.PathPrefix("/api").Subrouter()
	authRouter.Use(handlers.AuthMiddleware)

	authRouter.HandleFunc("/profile", handlers.GetProfile).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/profile/update", handlers.UpdateProfile).Methods("POST", "OPTIONS")
	authRouter.HandleFunc("/logout", handlers.LogoutHandler).Methods("POST", "OPTIONS")

	// User invitations
	authRouter.HandleFunc("/user/invitations", handlers.GetUserInvitations).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/invitations/{id:[0-9]+}/{status:accept|decline}", handlers.RespondToInvitation).Methods("POST", "OPTIONS")

	// Private messaging routes
	authRouter.HandleFunc("/chat/private-messages/conversations", handlers.GetConversationList).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/chat/private-messages/user/{id:[0-9]+}", handlers.GetConversation).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/chat/private-messages/users", handlers.GetUserList).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/private-messages/users", handlers.GetUserList).Methods("GET", "OPTIONS") // Legacy route for compatibility

	// Group routes
	authRouter.HandleFunc("/group", handlers.GetGroups).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/group", handlers.CreateGroup).Methods("POST", "OPTIONS")
	authRouter.HandleFunc("/group/{id:[0-9]+}", handlers.GetGroup).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/group/{id:[0-9]+}/members", handlers.GetGroupMembers).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/group/{id:[0-9]+}/invite", handlers.InviteToGroup).Methods("POST", "OPTIONS")
	authRouter.HandleFunc("/group/{id:[0-9]+}/leave", handlers.LeaveGroup).Methods("POST", "OPTIONS")
	authRouter.HandleFunc("/group/{id:[0-9]+}/available-users", handlers.GetAvailableUsers).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/group/{id:[0-9]+}/requests", handlers.GetGroupRequests).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/group/{id:[0-9]+}/join", handlers.RequestToJoinGroup).Methods("POST", "OPTIONS")
	authRouter.HandleFunc("/group/{id:[0-9]+}/settings", handlers.UpdateInvitationRequireAdminApproval).Methods("POST", "OPTIONS")
	authRouter.HandleFunc("/group/{id:[0-9]+}/pending-invitations", handlers.GetGroupPendingAdminInvitations).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/group-admin-invitations/{id:[0-9]+}/{decision:approve|decline}", handlers.RespondToAdminInvitation).Methods("POST", "OPTIONS")
	authRouter.HandleFunc("/browse/group", handlers.GetAllPublicGroups).Methods("GET", "OPTIONS")

	// Group events routes
	authRouter.HandleFunc("/group/{id:[0-9]+}/events", handlers.GetGroupEvents).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/group/{id:[0-9]+}/events", handlers.CreateEvent).Methods("POST", "OPTIONS")
	authRouter.HandleFunc("/group/events/{id:[0-9]+}", handlers.GetEvent).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/group/events/{id:[0-9]+}", handlers.DeleteEvent).Methods("DELETE", "OPTIONS")
	authRouter.HandleFunc("/group/events/{id:[0-9]+}/respond", handlers.RespondToEvent).Methods("POST", "OPTIONS")
	authRouter.HandleFunc("/event-notifications", handlers.GetEventNotifications).Methods("GET", "OPTIONS")
	// WebSocket endpoint for real-time event updates
	authRouter.HandleFunc("/group/{id:[0-9]+}/events/ws", handlers.HandleEventsWebSocket)

	// Group chat routes
	authRouter.HandleFunc("/group/{id:[0-9]+}/chat", handlers.HandleGroupChat)
	authRouter.HandleFunc("/group/{id:[0-9]+}/messages", handlers.GetGroupMessages).Methods("GET", "OPTIONS")

	// 404 Handler for undefined routes - ensure it also handles CORS properly
	r.NotFoundHandler = create404Handler()

	// Start server
	port := 8080
	fmt.Printf("Server running on http://localhost:%d\n", port)
	if err := http.ListenAndServe(fmt.Sprintf(":%d", port), r); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

// create404Handler returns a handler for 404 errors that properly handles CORS
func create404Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Make sure CORS headers are set here too
		origin := r.Header.Get("Origin")
		if origin == "http://localhost:3000" || origin == "http://127.0.0.1:3000" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		} else {
			w.Header().Set("Access-Control-Allow-Origin", "http://localhost:3000")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, Cache-Control, Pragma")
		w.Header().Set("Access-Control-Allow-Credentials", "true")

		// Handle preflight requests
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		// Normal 404 response for non-OPTIONS requests
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{
			"error":   "Not Found",
			"message": "The requested endpoint does not exist",
			"path":    r.URL.Path,
		})
	})
}
