package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/gorilla/sessions"

	"s-network/backend/pkg/db/sqlite"
)

var (
	db    *sqlite.DB
	store *sessions.CookieStore
)

// SetDB sets the database instance for the handlers
func SetDB(database *sqlite.DB) {
	db = database
}

// SetStore sets the session store for the handlers
func SetStore(sessionStore *sessions.CookieStore) {
	store = sessionStore
}

// UnfollowUserHandler allows a user to unfollow another user
func UnfollowUserHandler(w http.ResponseWriter, r *http.Request) {
	// Get user ID from session
	session, err := store.Get(r, "session")
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	followerID, ok := session.Values["user_id"].(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get user ID to unfollow from request
	vars := mux.Vars(r)
	userIDStr, ok := vars["userId"]
	if !ok {
		http.Error(w, "User ID is required", http.StatusBadRequest)
		return
	}

	followingID, err := strconv.Atoi(userIDStr)
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	// Can't unfollow yourself
	if followerID == followingID {
		http.Error(w, "You cannot unfollow yourself", http.StatusBadRequest)
		return
	}

	// Remove follow relationship in the database
	err = db.UnfollowUser(followerID, followingID)
	if err != nil {
		http.Error(w, "Failed to unfollow user: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Return success response
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Successfully unfollowed user",
	})
}
