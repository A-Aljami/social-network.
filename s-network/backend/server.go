package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorilla/sessions"

	"s-network/backend/pkg/db/sqlite"
	"s-network/backend/pkg/handlers"
	"s-network/backend/pkg/logger"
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
		// Get the origin from the request
		origin := r.Header.Get("Origin")

		// Check if the origin is from localhost (any port)
		if strings.HasPrefix(origin, "http://localhost:") ||
			strings.HasPrefix(origin, "https://localhost:") ||
			origin == "http://localhost" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		} else {
			// Default to the Next.js development server
			w.Header().Set("Access-Control-Allow-Origin", "http://localhost:3000")
		}

		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Max-Age", "86400") // 24 hours cache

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

// Error middleware to ensure all errors are proper JSON responses
func errorMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&ErrorResponseWriter{ResponseWriter: w}, r)
	})
}

// Helper function to check if a request method is allowed
func isMethodAllowed(method string, allowedMethods []string) bool {
	for _, m := range allowedMethods {
		if method == m {
			return true
		}
	}
	return false
}

// Helper function to extract path parameters
func extractPathParam(path, pattern string) string {
	patternParts := strings.Split(pattern, "/")
	pathParts := strings.Split(path, "/")
	
	if len(pathParts) != len(patternParts) {
		return ""
	}
	
	for i, part := range patternParts {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			return pathParts[i]
		}
	}
	return ""
}

// Auth middleware function
func authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, err := store.Get(r, "session")
		if err != nil {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// Check if user is authenticated
		userID, ok := session.Values["user_id"]
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// Add user ID to request context
		ctx := context.WithValue(r.Context(), "user_id", userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

func init() {
	startTime := time.Now()
	logger.Println("Starting initialization...")

	// Create database directory if it doesn't exist
	dbDir := "./data"
	if _, err := os.Stat(dbDir); os.IsNotExist(err) {
		os.MkdirAll(dbDir, 0755)
	}

	// Create uploads directory if it doesn't exist
	uploadsDir := "./uploads"
	if _, err := os.Stat(uploadsDir); os.IsNotExist(err) {
		os.MkdirAll(uploadsDir, 0755)
	}
	logger.Printf("Directory setup completed in %v", time.Since(startTime))

	var err error
	dbStartTime := time.Now()
	logger.Println("Connecting to database...")

	// Create the database connection - the database file and tables will be created if they don't exist
	db, err = sqlite.New("./data/social-network.db")
	if err != nil {
		logger.Fatalf("Failed to connect to database: %v", err)
	}
	logger.Printf("Database connection established in %v", time.Since(dbStartTime))

	// Run migrations if needed - checking if any .sql files exist
	migrationStartTime := time.Now()
	wd, err := os.Getwd()
	if err != nil {
		logger.Fatalf("Failed to get working directory: %v", err)
	}

	// Create absolute path and convert to forward slashes for URL
	migrationPath := filepath.Join(wd, "pkg", "db", "migrations", "sqlite")
	migrationPath = filepath.ToSlash(migrationPath)

	// Check if migrations directory exists and has .sql files
	migrationsExist := false
	if _, err := os.Stat(migrationPath); err == nil {
		files, err := os.ReadDir(migrationPath)
		if err == nil {
			for _, file := range files {
				if strings.HasSuffix(file.Name(), ".sql") {
					migrationsExist = true
					break
				}
			}
		}
	}

	// Only run migrations if SQL files exist
	if migrationsExist {
		logger.Printf("Running database migrations from %s", migrationPath)
		if err := db.Migrate(migrationPath); err != nil {
			// Log error but continue - tables may already be created by our initialization
			logger.Printf("Migration warning (not critical): %v", err)
		}
		logger.Printf("Database migrations completed in %v", time.Since(migrationStartTime))
	} else {
		logger.Printf("No migrations found in %s, skipping", migrationPath)
	}

	// Initialize session store
	sessionStartTime := time.Now()
	logger.Println("Setting up session store...")
	store = sessions.NewCookieStore(sessionKey)

	// Configure session store options
	store.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   86400 * 7, // 7 days
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode, // Changed from None to Lax for better security
		Secure:   false, // Set to false for local development
	}
	logger.Printf("Session store setup completed in %v", time.Since(sessionStartTime))

	// Initialize auth handlers
	handlersStartTime := time.Now()
	logger.Println("Setting up handlers...")
	handlers.SetDependencies(db, store)
	logger.Printf("Handlers setup completed in %v", time.Since(handlersStartTime))

	logger.Printf("Total initialization completed in %v", time.Since(startTime))
}

func main() {
	startTime := time.Now()
	logger.Println("Starting server setup...")

	// Create a new ServeMux
	router := http.NewServeMux()

	// Apply middlewares
	handler := corsMiddleware(errorMiddleware(middleware.CookieConfigMiddleware(router)))

	// Serve static files from the uploads directory
	fs := http.FileServer(http.Dir("./uploads"))
	router.Handle("/uploads/", http.StripPrefix("/uploads/", fs))

	// Public routes
	router.HandleFunc("/api/register", func(w http.ResponseWriter, r *http.Request) {
		if !isMethodAllowed(r.Method, []string{"POST", "OPTIONS"}) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handlers.RegisterHandler(w, r)
	})

	router.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		if !isMethodAllowed(r.Method, []string{"POST", "OPTIONS"}) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handlers.LoginHandler(w, r)
	})

	router.HandleFunc("/api/auth/check", func(w http.ResponseWriter, r *http.Request) {
		if !isMethodAllowed(r.Method, []string{"GET", "OPTIONS"}) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handlers.CheckAuth(w, r)
	})

	// User search endpoint
	router.HandleFunc("/api/users/search", func(w http.ResponseWriter, r *http.Request) {
		if !isMethodAllowed(r.Method, []string{"GET", "OPTIONS"}) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handlers.UserSearchHandler(w, r)
	})

	// User profile endpoint
	router.HandleFunc("/api/users/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// Extract user ID from path
		userID := extractPathParam(r.URL.Path, "/api/users/{id}")
		if userID == "" {
			http.Error(w, "Invalid user ID", http.StatusBadRequest)
			return
		}
		// Add user ID to request context
		r = r.WithContext(context.WithValue(r.Context(), "userID", userID))
		handlers.GetUsersProfile(w, r)
	})

	// Private routes (require authentication)
	router.HandleFunc("/api/profile", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if !isMethodAllowed(r.Method, []string{"GET", "OPTIONS"}) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handlers.GetProfile(w, r)
	}))

	router.HandleFunc("/api/profile/update", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if !isMethodAllowed(r.Method, []string{"POST", "OPTIONS"}) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handlers.UpdateProfile(w, r)
	}))

	router.HandleFunc("/api/logout", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if !isMethodAllowed(r.Method, []string{"POST", "OPTIONS"}) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handlers.LogoutHandler(w, r)
	}))

	// Posts routes
	router.HandleFunc("/api/posts", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if !isMethodAllowed(r.Method, []string{"GET", "POST", "OPTIONS"}) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		switch r.Method {
		case "GET":
			handlers.GetPostsHandler(w, r)
		case "POST":
			handlers.CreatePostHandler(w, r)
		}
	}))

	// Combined handler for all /api/posts/ routes
	router.HandleFunc("/api/posts/", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		// Extract the path after /api/posts/
		path := strings.TrimPrefix(r.URL.Path, "/api/posts/")
		parts := strings.Split(path, "/")

		// Handle different subpaths
		switch {
		case len(parts) == 1 && parts[0] != "": // /api/posts/{id}
			if !isMethodAllowed(r.Method, []string{"GET", "DELETE", "OPTIONS"}) {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			postID := parts[0]
			// Add post ID to request context
			r = r.WithContext(context.WithValue(r.Context(), "postID", postID))
			
			switch r.Method {
			case "GET":
				handlers.GetPostHandler(w, r)
			case "DELETE":
				handlers.DeletePostHandler(w, r)
			}

		case len(parts) >= 2 && parts[1] == "comments": // /api/posts/{id}/comments
			if !isMethodAllowed(r.Method, []string{"POST", "DELETE", "OPTIONS"}) {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			postID := parts[0]
			// Add post ID to request context
			r = r.WithContext(context.WithValue(r.Context(), "postID", postID))
			
			if len(parts) > 2 && parts[2] != "" {
				commentID := parts[2]
				r = r.WithContext(context.WithValue(r.Context(), "commentID", commentID))
				handlers.DeleteCommentHandler(w, r)
			} else {
				handlers.AddCommentHandler(w, r)
			}

		case len(parts) >= 2 && parts[1] == "vote": // /api/posts/{id}/vote
			if !isMethodAllowed(r.Method, []string{"POST", "OPTIONS"}) {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			postID := parts[0]
			// Add post ID to request context
			r = r.WithContext(context.WithValue(r.Context(), "postID", postID))
			handlers.VotePostHandler(w, r)
			
		case len(parts) >= 3 && parts[1] == "comments" && parts[3] == "vote": // /api/posts/{id}/comments/{commentId}/vote
			if !isMethodAllowed(r.Method, []string{"POST", "OPTIONS"}) {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			postID := parts[0]
			commentID := parts[2]
			// Add post ID and comment ID to request context
			r = r.WithContext(context.WithValue(r.Context(), "postID", postID))
			r = r.WithContext(context.WithValue(r.Context(), "commentID", commentID))
			handlers.VoteCommentHandler(w, r)

		default:
			http.Error(w, "Not Found", http.StatusNotFound)
		}
	}))

	// Followers routes
	router.HandleFunc("/api/followers", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if !isMethodAllowed(r.Method, []string{"GET", "OPTIONS"}) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handlers.GetUserFollowersHandler(w, r)
	}))

	// User data endpoint
	router.HandleFunc("/api/users/me", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if !isMethodAllowed(r.Method, []string{"GET", "OPTIONS"}) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handlers.GetCurrentUserHandler(w, r)
	}))

	// Follow user endpoint
	router.HandleFunc("/api/follow/", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if !isMethodAllowed(r.Method, []string{"POST", "OPTIONS"}) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// Extract user ID from path
		userID := extractPathParam(r.URL.Path, "/api/follow/{id}")
		if userID == "" {
			http.Error(w, "Invalid user ID", http.StatusBadRequest)
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), "userID", userID))
		handlers.FollowUserHandler(w, r)
	}))

	// 404 Handler for undefined routes
	router.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{
				"error":   "Not Found",
				"message": "The requested endpoint does not exist",
			})
			return
		}
		http.NotFound(w, r)
	})

	logger.Printf("Server setup completed in %v", time.Since(startTime))

	// Start server
	port := 8080
	fmt.Printf("Server running on http://localhost:%d\n", port)
	if err := http.ListenAndServe(fmt.Sprintf(":%d", port), handler); err != nil {
		logger.Fatalf("Failed to start server: %v", err)
	}
}
	