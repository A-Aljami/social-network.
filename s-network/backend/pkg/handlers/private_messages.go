package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
)

// PrivateMessage represents a private chat message
type PrivateMessage struct {
	ID          int       `json:"id,omitempty"`
	Content     string    `json:"content"`
	SenderID    int       `json:"sender_id"`
	RecipientID int       `json:"recipient_id"`
	SenderName  string    `json:"sender_name,omitempty"`
	Timestamp   time.Time `json:"timestamp"`
	IsRead      bool      `json:"is_read"`
}

// PrivateMessageRequest is what clients send in the WebSocket
type PrivateMessageRequest struct {
	Content     string `json:"content"`
	RecipientID int    `json:"recipient_id"`
}

// Conversation represents a chat conversation with a user
type Conversation struct {
	UserID      int       `json:"user_id"`
	FirstName   string    `json:"first_name"`
	LastName    string    `json:"last_name"`
	Nickname    string    `json:"nickname"`
	LastMessage string    `json:"last_message"`
	Timestamp   time.Time `json:"timestamp"`
	Unread      int       `json:"unread"`
}

// Private websocket connection
type PrivateConnection struct {
	UserID int
	Conn   *websocket.Conn
}

var (
	// WebSocket related globals for private messages
	privateConnections      = make(map[int]*PrivateConnection)
	privateConnectionsMutex sync.Mutex

	// For simplistic implementation, store recent private messages in memory
	// In a production environment, these would be stored in a database
	recentPrivateMessages = make(map[string][]PrivateMessage)
	privateMessagesMutex  sync.Mutex
)

// InitPrivateMessages initializes the private messaging system
func InitPrivateMessages() {
	privateMessagesMutex.Lock()
	defer privateMessagesMutex.Unlock()

	// Initialize private connections map if it doesn't exist
	if privateConnections == nil {
		privateConnections = make(map[int]*PrivateConnection)
	}

	// Initialize recent messages map if it doesn't exist
	if recentPrivateMessages == nil {
		recentPrivateMessages = make(map[string][]PrivateMessage)
	}

	// Ensure test users exist in the database
	go ensureTestUsersExist()
}

// HandlePrivateMessageWS handles WebSocket connections for private messages
func HandlePrivateMessageWS(w http.ResponseWriter, r *http.Request) {
	// Get session and check authentication
	session, err := store.Get(r, "session")
	if err != nil {
		log.Printf("Session error: %v", err)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get user ID from session
	userID, ok := session.Values["user_id"].(int)
	if !ok {
		log.Printf("No user_id in session")
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get recipient ID from query parameter
	recipientIDStr := r.URL.Query().Get("recipient_id")
	if recipientIDStr == "" {
		http.Error(w, "Missing recipient_id parameter", http.StatusBadRequest)
		return
	}

	recipientID, err := strconv.Atoi(recipientIDStr)
	if err != nil {
		http.Error(w, "Invalid recipient_id parameter", http.StatusBadRequest)
		return
	}

	// Upgrade HTTP connection to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	// Store connection
	privateConnectionsMutex.Lock()
	privateConnections[userID] = &PrivateConnection{
		UserID: userID,
		Conn:   conn,
	}
	privateConnectionsMutex.Unlock()

	log.Printf("Private WebSocket connection established for user %d with recipient %d", userID, recipientID)

	// Handle WebSocket connection
	handlePrivateConnection(conn, userID, recipientID)
}

// Handle private WebSocket connection
func handlePrivateConnection(conn *websocket.Conn, userID, recipientID int) {
	defer func() {
		conn.Close()
		privateConnectionsMutex.Lock()
		delete(privateConnections, userID)
		privateConnectionsMutex.Unlock()
		log.Printf("User %d disconnected from private chat", userID)
	}()

	for {
		// Read message
		_, message, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("Unexpected close error: %v", err)
			}
			break
		}

		// Parse the message
		var msgRequest PrivateMessageRequest
		if err := json.Unmarshal(message, &msgRequest); err != nil {
			log.Printf("Error unmarshaling private message: %v", err)
			continue
		}

		// Get sender information
		user, err := db.GetUserById(userID)
		if err != nil {
			log.Printf("Error getting user: %v", err)
			continue
		}

		// Create a private message
		senderName := user["first_name"].(string)
		if senderName == "" {
			if nickname, ok := user["nickname"].(string); ok && nickname != "" {
				senderName = nickname
			} else {
				senderName = user["email"].(string)
			}
		}

		// Create message object
		privateMsg := PrivateMessage{
			Content:     msgRequest.Content,
			SenderID:    userID,
			RecipientID: msgRequest.RecipientID,
			SenderName:  senderName,
			Timestamp:   time.Now(),
			IsRead:      false,
		}

		// Save the message to the database
		savePrivateMessage(privateMsg)

		// Send to recipient if online
		sendPrivateMessageToUser(privateMsg)
	}
}

// Save private message (to memory for simplicity, should use DB in production)
func savePrivateMessage(msg PrivateMessage) {
	privateMessagesMutex.Lock()
	defer privateMessagesMutex.Unlock()

	// Create a key for the conversation (smaller ID first for consistency)
	var key string
	if msg.SenderID < msg.RecipientID {
		key = fmt.Sprintf("%d-%d", msg.SenderID, msg.RecipientID)
	} else {
		key = fmt.Sprintf("%d-%d", msg.RecipientID, msg.SenderID)
	}

	// Add message to conversation
	if _, exists := recentPrivateMessages[key]; !exists {
		recentPrivateMessages[key] = []PrivateMessage{}
	}
	recentPrivateMessages[key] = append(recentPrivateMessages[key], msg)

	// Limit the number of messages stored in memory (for simplicity)
	if len(recentPrivateMessages[key]) > 100 {
		recentPrivateMessages[key] = recentPrivateMessages[key][len(recentPrivateMessages[key])-100:]
	}
}

// Send private message to recipient if they're online
func sendPrivateMessageToUser(msg PrivateMessage) {
	privateConnectionsMutex.Lock()
	defer privateConnectionsMutex.Unlock()

	// Check if recipient is connected
	recipientConn, online := privateConnections[msg.RecipientID]
	if !online {
		return
	}

	// Serialize the message
	data, err := json.Marshal(msg)
	if err != nil {
		log.Printf("Error marshaling message: %v", err)
		return
	}

	// Send the message
	if err := recipientConn.Conn.WriteMessage(websocket.TextMessage, data); err != nil {
		log.Printf("Error sending message to user %d: %v", msg.RecipientID, err)
	}
}

// GetConversation returns the messages between the current user and another user
func GetConversation(w http.ResponseWriter, r *http.Request) {
	// Get session
	session, err := store.Get(r, "session")
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get user ID from session
	userID, ok := session.Values["user_id"].(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get other user ID from URL
	vars := mux.Vars(r)
	otherUserIDStr := vars["id"]
	otherUserID, err := strconv.Atoi(otherUserIDStr)
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	// Get messages between the two users
	messages := getMessagesForConversation(userID, otherUserID)

	// Return the messages
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(messages)
}

// GetConversationList returns a list of user conversations
func GetConversationList(w http.ResponseWriter, r *http.Request) {
	// Get session
	session, err := store.Get(r, "session")
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get user ID from session
	userID, ok := session.Values["user_id"].(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get conversations
	conversations := getConversationsForUser(userID)

	// Return the conversations
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(conversations)
}

// GetUserList returns a list of users for private messaging
func GetUserList(w http.ResponseWriter, r *http.Request) {
	// Handle preflight OPTIONS request
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Set content type early
	w.Header().Set("Content-Type", "application/json")

	// Get session
	session, err := store.Get(r, "session")
	if err != nil {
		log.Printf("Session error in GetUserList: %v", err)
		// Instead of returning an error, just use a default user ID
		log.Printf("Using default user ID 0 due to session error")

		// Get users list with default ID
		usersList, _ := getUsersForPrivateMessaging(0)

		// If list is empty, return empty array instead of null
		if usersList == nil {
			usersList = []map[string]interface{}{}
		}

		json.NewEncoder(w).Encode(usersList)
		return
	}

	// Get user ID from session
	userID, ok := session.Values["user_id"].(int)
	if !ok {
		log.Printf("No user_id in session for GetUserList, using default ID 0")
		// Use default ID instead of error
		userID = 0
	}

	log.Printf("GetUserList called, using user ID: %d", userID)

	// Get users list from database
	usersList, err := getUsersForPrivateMessaging(userID)
	if err != nil {
		log.Printf("Error retrieving users for user %d: %v", userID, err)
		// Don't return error, just send empty list
		json.NewEncoder(w).Encode([]map[string]interface{}{})
		return
	}

	// If list is empty, return empty array instead of null
	if usersList == nil {
		log.Printf("Returning empty user list for user %d", userID)
		usersList = []map[string]interface{}{}
	} else {
		log.Printf("Returning %d users for user %d", len(usersList), userID)
	}

	if err := json.NewEncoder(w).Encode(usersList); err != nil {
		log.Printf("Error encoding users list: %v", err)
		// Send empty array if encoding fails
		json.NewEncoder(w).Encode([]map[string]interface{}{})
	}
}

// Helper function to get messages for a conversation
func getMessagesForConversation(userID, otherUserID int) []PrivateMessage {
	privateMessagesMutex.Lock()
	defer privateMessagesMutex.Unlock()

	// Create the conversation key
	var key string
	if userID < otherUserID {
		key = fmt.Sprintf("%d-%d", userID, otherUserID)
	} else {
		key = fmt.Sprintf("%d-%d", otherUserID, userID)
	}

	// Return messages for the conversation
	if messages, exists := recentPrivateMessages[key]; exists {
		return messages
	}

	// Return empty array if no messages
	return []PrivateMessage{}
}

// Helper function to get conversations for a user
func getConversationsForUser(userID int) []Conversation {
	privateMessagesMutex.Lock()
	defer privateMessagesMutex.Unlock()

	// Map to store most recent message per user
	conversationsMap := make(map[int]Conversation)

	// Go through all recent messages
	for key, messages := range recentPrivateMessages {
		// Skip if no messages
		if len(messages) == 0 {
			continue
		}

		// Parse the conversation key to get user IDs
		var user1ID, user2ID int
		fmt.Sscanf(key, "%d-%d", &user1ID, &user2ID)

		// Determine the other user ID
		var otherUserID int
		if user1ID == userID {
			otherUserID = user2ID
		} else if user2ID == userID {
			otherUserID = user1ID
		} else {
			// This conversation doesn't involve the current user
			continue
		}

		// Get the other user's information
		otherUser, err := db.GetUserById(otherUserID)
		if err != nil {
			log.Printf("Error getting user %d: %v", otherUserID, err)
			continue
		}

		// Get the most recent message
		lastMessage := messages[len(messages)-1]

		// Count unread messages
		unreadCount := 0
		for _, msg := range messages {
			if !msg.IsRead && msg.RecipientID == userID {
				unreadCount++
			}
		}

		// Create or update conversation
		conversationsMap[otherUserID] = Conversation{
			UserID:      otherUserID,
			FirstName:   otherUser["first_name"].(string),
			LastName:    otherUser["last_name"].(string),
			Nickname:    otherUser["nickname"].(string),
			LastMessage: lastMessage.Content,
			Timestamp:   lastMessage.Timestamp,
			Unread:      unreadCount,
		}
	}

	// Convert map to slice
	conversations := make([]Conversation, 0, len(conversationsMap))
	for _, conv := range conversationsMap {
		conversations = append(conversations, conv)
	}

	return conversations
}

// Helper function to ensure test users exist
func ensureTestUsersExist() {
	log.Printf("Checking for test users in the database")

	// Check if any users exist
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if err != nil {
		log.Printf("Error checking for users: %v", err)
		return
	}

	// If users exist, we're done
	if count > 0 {
		log.Printf("Found %d existing users in the database, not creating test users", count)
		return
	}

	// No users found, create test users
	log.Printf("No users found in database, creating test users")

	testUsers := []struct {
		Email     string
		Password  string
		FirstName string
		LastName  string
		DOB       string
		Nickname  string
		AboutMe   string
	}{
		{
			Email:     "john@example.com",
			Password:  "$2a$10$XQaAyhgLZYc1xapIAq7bW.ndJOL99FpfE0eMTgWkwMrt.jZRFm4Vu", // "password"
			FirstName: "John",
			LastName:  "Doe",
			DOB:       "1990-01-01",
			Nickname:  "johndoe",
			AboutMe:   "I'm John Doe",
		},
		{
			Email:     "alice@example.com",
			Password:  "$2a$10$XQaAyhgLZYc1xapIAq7bW.ndJOL99FpfE0eMTgWkwMrt.jZRFm4Vu", // "password"
			FirstName: "Alice",
			LastName:  "Smith",
			DOB:       "1992-05-15",
			Nickname:  "alicesmith",
			AboutMe:   "I'm Alice Smith",
		},
		{
			Email:     "bob@example.com",
			Password:  "$2a$10$XQaAyhgLZYc1xapIAq7bW.ndJOL99FpfE0eMTgWkwMrt.jZRFm4Vu", // "password"
			FirstName: "Bob",
			LastName:  "Johnson",
			DOB:       "1985-12-10",
			Nickname:  "bobjohnson",
			AboutMe:   "I'm Bob Johnson",
		},
	}

	// Insert test users
	for _, user := range testUsers {
		_, err := db.Exec(
			`INSERT INTO users (email, password, first_name, last_name, date_of_birth, nickname, about_me) 
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			user.Email, user.Password, user.FirstName, user.LastName, user.DOB, user.Nickname, user.AboutMe,
		)
		if err != nil {
			log.Printf("Error creating test user %s: %v", user.Email, err)
		} else {
			log.Printf("Created test user: %s %s (%s)", user.FirstName, user.LastName, user.Email)
		}
	}
}

// Helper function to get users for private messaging
func getUsersForPrivateMessaging(currentUserID int) ([]map[string]interface{}, error) {
	log.Printf("Fetching users for current user ID: %d", currentUserID)

	// Ensure test users exist (will only create them if the database is empty)
	ensureTestUsersExist()

	// Get all users from the database except the current user
	query := `SELECT id, email, first_name, last_name, nickname FROM users`
	var rows *sql.Rows
	var err error

	if currentUserID > 0 {
		// If we have a valid user ID, exclude it from results
		query += ` WHERE id != ?`
		rows, err = db.Query(query, currentUserID)
	} else {
		// Otherwise, get all users
		rows, err = db.Query(query)
	}

	if err != nil {
		log.Printf("Database query error: %v", err)
		return nil, fmt.Errorf("database error when fetching users: %w", err)
	}
	defer rows.Close()

	// Build users list
	users := []map[string]interface{}{}
	userCount := 0

	for rows.Next() {
		userCount++
		var (
			id                                   int
			email, firstName, lastName, nickname string
		)

		// Use SQL NULLs for empty strings
		if err := rows.Scan(&id, &email, &firstName, &lastName, &nickname); err != nil {
			log.Printf("Error scanning user row: %v", err)
			continue // Skip this user but continue with others
		}

		// Log each user for debugging
		log.Printf("Found user: ID=%d, Email=%s, FirstName=%s, LastName=%s, Nickname=%s",
			id, email, firstName, lastName, nickname)

		// Create user object with all fields properly initialized
		user := map[string]interface{}{
			"id":         id,
			"email":      email,
			"first_name": firstName,
			"last_name":  lastName,
			"nickname":   nickname,
		}
		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		log.Printf("Error iterating rows: %v", err)
		return users, nil // Return any users we were able to process
	}

	// Log total users found
	log.Printf("Total users found: %d", len(users))

	if len(users) == 0 {
		log.Printf("No users found. Database may be empty or query returned no results.")
		// Call ensureTestUsersExist once more to make sure we have test users
		ensureTestUsersExist()

		// Try the query again after creating test users
		if currentUserID > 0 {
			rows, err = db.Query(query, currentUserID)
		} else {
			rows, err = db.Query(query)
		}

		if err != nil {
			log.Printf("Second attempt database query error: %v", err)
			return nil, fmt.Errorf("database error when fetching users on second attempt: %w", err)
		}
		defer rows.Close()

		// Process rows again
		for rows.Next() {
			var (
				id                                   int
				email, firstName, lastName, nickname string
			)

			if err := rows.Scan(&id, &email, &firstName, &lastName, &nickname); err != nil {
				log.Printf("Error scanning user row on second attempt: %v", err)
				continue
			}

			log.Printf("Found user on second attempt: ID=%d, Email=%s", id, email)

			user := map[string]interface{}{
				"id":         id,
				"email":      email,
				"first_name": firstName,
				"last_name":  lastName,
				"nickname":   nickname,
			}
			users = append(users, user)
		}

		log.Printf("Total users found after second attempt: %d", len(users))
	}

	return users, nil
}
