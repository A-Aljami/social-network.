package handlers

import (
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

// PrivateConnection represents a WebSocket connection for private messaging
type ImprovedPrivateConnection struct {
	UserID   int
	Username string
	Conn     *websocket.Conn
}

// PrivateMessage represents a private chat message with additional metadata
type ImprovedPrivateMessage struct {
	ID          int       `json:"id,omitempty"`
	Content     string    `json:"content"`
	SenderID    int       `json:"sender_id"`
	SenderName  string    `json:"sender_name"`
	RecipientID int       `json:"recipient_id"`
	Timestamp   time.Time `json:"timestamp"`
	IsRead      bool      `json:"is_read"`
	Type        string    `json:"type,omitempty"` // For typing notifications, etc.
}

// Storage for private connections and mutex for thread safety
var (
	improvedPrivateConnections = make(map[int]*ImprovedPrivateConnection)
	improvedPrivateConnMutex   sync.RWMutex
)

// StorePrivateMessage saves a private message to the database
func StorePrivateMessage(msg ImprovedPrivateMessage) (int, error) {
	// Insert message into database
	query := `INSERT INTO private_messages 
              (content, sender_id, recipient_id, created_at, is_read) 
              VALUES (?, ?, ?, ?, ?)`

	result, err := db.Exec(query,
		msg.Content,
		msg.SenderID,
		msg.RecipientID,
		msg.Timestamp.Format(time.RFC3339),
		false) // New messages are unread by default

	if err != nil {
		return 0, err
	}

	// Get the inserted message ID
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}

	return int(id), nil
}

// GetPrivateMessages retrieves private messages between two users
func GetPrivateMessages(userID, otherID int) ([]ImprovedPrivateMessage, error) {
	log.Printf("GetPrivateMessages: Retrieving messages between users %d and %d", userID, otherID)

	// First check if table exists
	var tableExists bool
	checkTableQuery := `SELECT name FROM sqlite_master WHERE type='table' AND name='private_messages'`
	err := db.QueryRow(checkTableQuery).Scan(&tableExists)
	if err != nil {
		log.Printf("Error checking if private_messages table exists: %v", err)
		// Continue anyway, as QueryRow returns sql.ErrNoRows if table doesn't exist
	}

	if !tableExists {
		log.Printf("Private messages table does not exist! Creating it now.")
		// Create table if it doesn't exist
		_, err := db.Exec(`
			CREATE TABLE IF NOT EXISTS private_messages (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				content TEXT NOT NULL,
				sender_id INTEGER NOT NULL,
				recipient_id INTEGER NOT NULL,
				created_at TEXT NOT NULL,
				is_read BOOLEAN NOT NULL DEFAULT 0,
				FOREIGN KEY (sender_id) REFERENCES users(id),
				FOREIGN KEY (recipient_id) REFERENCES users(id)
			)
		`)
		if err != nil {
			log.Printf("Error creating private_messages table: %v", err)
			return []ImprovedPrivateMessage{}, fmt.Errorf("database error: %w", err)
		}
		log.Printf("Successfully created private_messages table")
		// Return empty array since no messages exist yet
		return []ImprovedPrivateMessage{}, nil
	}

	query := `SELECT id, content, sender_id, recipient_id, created_at, is_read
              FROM private_messages 
              WHERE (sender_id = ? AND recipient_id = ?) 
                 OR (sender_id = ? AND recipient_id = ?)
              ORDER BY created_at ASC`

	// Execute the query
	log.Printf("Executing query: %s with params [%d, %d, %d, %d]",
		query, userID, otherID, otherID, userID)

	rows, err := db.Query(query, userID, otherID, otherID, userID)
	if err != nil {
		log.Printf("Database query error: %v", err)
		return nil, fmt.Errorf("database error: %w", err)
	}
	defer rows.Close()

	var messages []ImprovedPrivateMessage
	messageCount := 0

	for rows.Next() {
		messageCount++
		var msg ImprovedPrivateMessage
		var timestamp string

		if err := rows.Scan(
			&msg.ID,
			&msg.Content,
			&msg.SenderID,
			&msg.RecipientID,
			&timestamp,
			&msg.IsRead); err != nil {
			log.Printf("Error scanning row: %v", err)
			continue // Skip this row but continue processing others
		}

		// Parse timestamp
		parsedTime, timeErr := time.Parse(time.RFC3339, timestamp)
		if timeErr != nil {
			log.Printf("Error parsing timestamp '%s': %v", timestamp, timeErr)
			// Try an alternative format (SQLite might store it differently)
			parsedTime, timeErr = time.Parse("2006-01-02 15:04:05", timestamp)
			if timeErr != nil {
				// Use current time as fallback
				msg.Timestamp = time.Now()
			} else {
				msg.Timestamp = parsedTime
			}
		} else {
			msg.Timestamp = parsedTime
		}

		// Get sender name
		user, err := db.GetUserById(msg.SenderID)
		if err != nil {
			log.Printf("Error getting user %d: %v", msg.SenderID, err)
			msg.SenderName = fmt.Sprintf("User %d", msg.SenderID) // Fallback name
		} else {
			firstName, firstNameOk := user["first_name"].(string)
			if firstNameOk && firstName != "" {
				msg.SenderName = firstName
			} else if nickname, nicknameOk := user["nickname"].(string); nicknameOk && nickname != "" {
				msg.SenderName = nickname
			} else if email, emailOk := user["email"].(string); emailOk {
				msg.SenderName = email
			} else {
				msg.SenderName = fmt.Sprintf("User %d", msg.SenderID)
			}
		}

		log.Printf("Retrieved message: ID=%d, Content=%s, Sender=%d, Recipient=%d",
			msg.ID, msg.Content, msg.SenderID, msg.RecipientID)
		messages = append(messages, msg)
	}

	// Check for errors during iteration
	if err := rows.Err(); err != nil {
		log.Printf("Error during row iteration: %v", err)
		// Continue anyway, return what we have
	}

	log.Printf("GetPrivateMessages: Retrieved %d messages total", messageCount)

	// Return empty array rather than nil if no messages found
	if messages == nil {
		messages = []ImprovedPrivateMessage{}
	}

	return messages, nil
}

// MarkMessagesAsRead marks messages from a sender to a recipient as read
func MarkMessagesAsRead(senderID, recipientID int) error {
	query := `UPDATE private_messages 
              SET is_read = true 
              WHERE sender_id = ? AND recipient_id = ? AND is_read = false`

	_, err := db.Exec(query, senderID, recipientID)
	return err
}

// HandleImprovedPrivateMessageWS handles WebSocket connections for improved private messaging
func HandleImprovedPrivateMessageWS(w http.ResponseWriter, r *http.Request) {
	var userID int
	var authenticated bool

	log.Printf("Received WebSocket connection request from: %s", r.RemoteAddr)

	// Try to get user_id from query parameters first (fallback method)
	userIDStr := r.URL.Query().Get("user_id")
	log.Printf("WebSocket query params: user_id=%s", userIDStr)

	if userIDStr != "" {
		var err error
		userID, err = strconv.Atoi(userIDStr)
		if err == nil && userID > 0 {
			// Verify user exists
			user, err := db.GetUserById(userID)
			if err == nil && user != nil {
				authenticated = true
				log.Printf("WebSocket authenticated via query param: user_id=%d", userID)
			} else {
				log.Printf("WebSocket user_id authentication failed: %v", err)
			}
		} else {
			log.Printf("WebSocket invalid user_id parameter: %v", err)
		}
	} else {
		log.Printf("WebSocket missing user_id parameter")
	}

	// If not authenticated via query param, try session
	if !authenticated {
		log.Printf("Attempting to authenticate WebSocket via session cookie")
		// Get session and check authentication
		session, err := store.Get(r, "session")
		if err != nil {
			log.Printf("WebSocket session error: %v", err)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// Get user ID from session
		var ok bool
		userID, ok = session.Values["user_id"].(int)
		if !ok {
			sessionID, _ := session.Values["session_id"].(string)
			if sessionID != "" {
				// Try to get user from session in database
				dbSession, err := db.GetSession(sessionID)
				if err == nil && dbSession != nil {
					if dbUserID, ok := dbSession["user_id"].(int); ok && dbUserID > 0 {
						userID = dbUserID
						authenticated = true
						log.Printf("WebSocket authenticated via database session: user_id=%d", userID)
					}
				}
			}

			if !authenticated {
				log.Printf("WebSocket no user_id in session")
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
		} else {
			authenticated = true
			log.Printf("WebSocket authenticated via session: user_id=%d", userID)
		}
	}

	if !authenticated || userID <= 0 {
		log.Printf("WebSocket authentication failed completely")
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get user info
	user, err := db.GetUserById(userID)
	if err != nil {
		log.Printf("Error getting user info: %v", err)
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	// Get username
	username := ""
	if firstName, ok := user["first_name"].(string); ok && firstName != "" {
		username = firstName
	} else if nickname, ok := user["nickname"].(string); ok && nickname != "" {
		username = nickname
	} else if email, ok := user["email"].(string); ok {
		username = email
	} else {
		username = fmt.Sprintf("User %d", userID)
	}

	// Upgrade HTTP connection to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	log.Printf("WebSocket connection established for user %d (%s)", userID, username)

	// Check if there's already a connection for this user and close it
	improvedPrivateConnMutex.Lock()
	if existingConn, exists := improvedPrivateConnections[userID]; exists {
		log.Printf("Found existing connection for user %d, closing it", userID)
		existingConn.Conn.Close()
	}

	// Create new private connection
	privateConn := &ImprovedPrivateConnection{
		UserID:   userID,
		Username: username,
		Conn:     conn,
	}

	// Register connection
	improvedPrivateConnections[userID] = privateConn
	improvedPrivateConnMutex.Unlock()

	// Debug: dump all current connections
	improvedPrivateConnMutex.RLock()
	log.Printf("Active connections after adding user %d (%d total):", userID, len(improvedPrivateConnections))
	for uid, conn := range improvedPrivateConnections {
		log.Printf("  User %d (%s) is connected", uid, conn.Username)
	}
	improvedPrivateConnMutex.RUnlock()

	// Handle disconnection
	defer func() {
		conn.Close()
		improvedPrivateConnMutex.Lock()
		// Only delete if this is still the same connection (not a new one for same user)
		if existingConn, exists := improvedPrivateConnections[userID]; exists && existingConn == privateConn {
			delete(improvedPrivateConnections, userID)
			log.Printf("User %d disconnected from private chat", userID)
		}
		improvedPrivateConnMutex.Unlock()
	}()

	// Send a test message to confirm connection
	testMsg := struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		UserID  int    `json:"user_id"`
	}{
		Type:    "connection_confirmed",
		Message: "You are now connected to the chat server",
		UserID:  userID,
	}
	if err := conn.WriteJSON(testMsg); err != nil {
		log.Printf("Error sending test message to user %d: %v", userID, err)
	} else {
		log.Printf("Test message sent to user %d", userID)
	}

	// Handle incoming messages
	for {
		_, msgData, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error for user %d: %v", userID, err)
			}
			break
		}

		log.Printf("Received WebSocket message from user %d: %s", userID, string(msgData))

		// Parse the message
		var msg struct {
			Type        string `json:"type"`
			Content     string `json:"content"`
			RecipientID int    `json:"recipient_id"`
		}
		if err := json.Unmarshal(msgData, &msg); err != nil {
			log.Printf("Error parsing message from user %d: %v", userID, err)
			continue
		}

		log.Printf("Parsed message from user %d: type=%s content=%s recipient_id=%d",
			userID, msg.Type, msg.Content, msg.RecipientID)

		// Handle typing notifications
		if msg.Type == "typing" {
			log.Printf("Sending typing notification: user %d is typing to user %d", userID, msg.RecipientID)
			sendTypingNotification(userID, username, msg.RecipientID)
			continue
		}

		// Handle regular messages
		if msg.Content != "" {
			log.Printf("Sending message from user %d to user %d: %s", userID, msg.RecipientID, msg.Content)
			sendPrivateMessage(userID, username, msg.RecipientID, msg.Content)
		} else {
			log.Printf("Ignoring empty message from user %d", userID)
		}
	}
}

// sendTypingNotification sends a typing notification to a recipient
func sendTypingNotification(senderID int, senderName string, recipientID int) {
	improvedPrivateConnMutex.RLock()
	defer improvedPrivateConnMutex.RUnlock()

	// Find recipient's connection
	if recipient, ok := improvedPrivateConnections[recipientID]; ok {
		notification := struct {
			Type       string `json:"type"`
			SenderID   int    `json:"sender_id"`
			SenderName string `json:"sender_name"`
		}{
			Type:       "typing",
			SenderID:   senderID,
			SenderName: senderName,
		}

		if err := recipient.Conn.WriteJSON(notification); err != nil {
			log.Printf("Error sending typing notification: %v", err)
		}
	}
}

// sendPrivateMessage sends a message to a recipient and stores it in the database
func sendPrivateMessage(senderID int, senderName string, recipientID int, content string) {
	log.Printf("Sending private message: From user %d (%s) to user %d: %s",
		senderID, senderName, recipientID, content)

	// Debug: dump all active connections
	improvedPrivateConnMutex.RLock()
	connCount := len(improvedPrivateConnections)
	log.Printf("Currently active connections (%d total):", connCount)
	for uid, conn := range improvedPrivateConnections {
		log.Printf("  User %d (%s) is connected", uid, conn.Username)
	}
	improvedPrivateConnMutex.RUnlock()

	// Create message
	msg := ImprovedPrivateMessage{
		Content:     content,
		SenderID:    senderID,
		SenderName:  senderName,
		RecipientID: recipientID,
		Timestamp:   time.Now(),
		IsRead:      false,
	}

	// Always store message in database first, regardless of recipient's online status
	id, err := StorePrivateMessage(msg)
	if err != nil {
		log.Printf("Error storing private message: %v", err)
		return
	}
	msg.ID = id
	log.Printf("Message stored in database with ID: %d", id)

	// Send to recipient only if they're online
	improvedPrivateConnMutex.RLock()
	recipientOnline := false
	var recipientConn *ImprovedPrivateConnection
	var ok bool

	if recipientConn, ok = improvedPrivateConnections[recipientID]; ok {
		recipientOnline = true
		log.Printf("Recipient %d is online, attempting to send message", recipientID)
	} else {
		log.Printf("Recipient %d is not connected", recipientID)
	}
	improvedPrivateConnMutex.RUnlock()

	// If recipient is online, try to send the message
	if recipientOnline && recipientConn != nil {
		log.Printf("Sending message to recipient %d", recipientID)

		// We need to take a new lock here to ensure the connection isn't closed while we're using it
		improvedPrivateConnMutex.RLock()
		if conn, stillConnected := improvedPrivateConnections[recipientID]; stillConnected && conn == recipientConn {
			err := conn.Conn.WriteJSON(msg)
			if err != nil {
				log.Printf("Error sending message to recipient %d: %v", recipientID, err)
				// Connection might be stale but still registered - mark as offline
				recipientOnline = false
			} else {
				log.Printf("Successfully sent message to recipient %d", recipientID)
			}
		} else {
			log.Printf("Recipient %d connection changed during send, message not delivered", recipientID)
			recipientOnline = false
		}
		improvedPrivateConnMutex.RUnlock()
	}

	// Always send confirmation to sender if they're online
	improvedPrivateConnMutex.RLock()
	if sender, ok := improvedPrivateConnections[senderID]; ok {
		log.Printf("Sending confirmation to sender %d", senderID)
		confirmation := struct {
			Type            string    `json:"type"`
			MessageID       int       `json:"message_id"`
			Timestamp       time.Time `json:"timestamp"`
			RecipientOnline bool      `json:"recipient_online"`
			RecipientID     int       `json:"recipient_id"`
			Content         string    `json:"content"`
		}{
			Type:            "message_sent",
			MessageID:       id,
			Timestamp:       msg.Timestamp,
			RecipientOnline: recipientOnline,
			RecipientID:     recipientID,
			Content:         content,
		}

		if err := sender.Conn.WriteJSON(confirmation); err != nil {
			log.Printf("Error sending confirmation to sender %d: %v", senderID, err)
		} else {
			log.Printf("Successfully sent confirmation to sender %d", senderID)
		}
	} else {
		log.Printf("Sender %d is no longer connected", senderID)
	}
	improvedPrivateConnMutex.RUnlock()
}

// HandleGetImprovedPrivateMessages handles requests to get private messages between two users
func HandleGetImprovedPrivateMessages(w http.ResponseWriter, r *http.Request) {
	log.Printf("Received request to get improved private messages from: %s", r.RemoteAddr)
	log.Printf("Request URL: %s", r.URL.String())

	// Log all headers for debugging
	log.Println("Request headers:")
	for name, values := range r.Header {
		for _, value := range values {
			log.Printf("  %s: %s", name, value)
		}
	}

	// Log all cookies
	log.Println("Request cookies:")
	for _, cookie := range r.Cookies() {
		log.Printf("  %s: %s", cookie.Name, cookie.Value)
	}

	var userID int
	var authenticated bool

	// Get user ID from session
	session, err := store.Get(r, "session")
	if err != nil {
		log.Printf("Session error in GetImprovedPrivateMessages: %v", err)

		// Don't return error immediately, try to get user ID from query parameters
		userIDStr := r.URL.Query().Get("from_user_id")
		if userIDStr != "" {
			var parseErr error
			userID, parseErr = strconv.Atoi(userIDStr)
			if parseErr == nil && userID > 0 {
				authenticated = true
				log.Printf("Using user_id from query parameter: %d", userID)
			}
		}

		// If we couldn't get a user ID, return unauthorized
		if !authenticated {
			http.Error(w, "Unauthorized - Session error", http.StatusUnauthorized)
			return
		}
	} else {
		// Try to get user ID from session
		var ok bool
		userID, ok = session.Values["user_id"].(int)
		if !ok {
			log.Printf("No user_id in session for GetImprovedPrivateMessages: %v", session.Values)

			// Try to get user ID from query parameters
			userIDStr := r.URL.Query().Get("from_user_id")
			if userIDStr != "" {
				var parseErr error
				userID, parseErr = strconv.Atoi(userIDStr)
				if parseErr == nil && userID > 0 {
					authenticated = true
					log.Printf("Using user_id from query parameter: %d", userID)
				}
			}

			// If we couldn't get a user ID, return unauthorized
			if !authenticated {
				http.Error(w, "Unauthorized - No user ID in session", http.StatusUnauthorized)
				return
			}
		} else {
			authenticated = true
			log.Printf("Got user ID from session: %d", userID)
		}
	}

	log.Printf("Authenticated user ID: %d", userID)

	// Get other user ID from URL parameters
	otherIDStr := r.URL.Query().Get("user_id")
	if otherIDStr == "" {
		log.Printf("Missing user_id parameter in request")
		http.Error(w, "Missing user_id parameter", http.StatusBadRequest)
		return
	}

	otherID, err := strconv.Atoi(otherIDStr)
	if err != nil {
		log.Printf("Invalid user_id parameter: %s", otherIDStr)
		http.Error(w, "Invalid user_id parameter", http.StatusBadRequest)
		return
	}

	log.Printf("Fetching messages between users %d and %d", userID, otherID)

	// Get messages
	messages, err := GetPrivateMessages(userID, otherID)
	if err != nil {
		log.Printf("Error getting private messages: %v", err)
		http.Error(w, "Error retrieving messages", http.StatusInternalServerError)
		return
	}

	log.Printf("Retrieved %d messages between users %d and %d", len(messages), userID, otherID)

	// Mark messages from other user as read
	err = MarkMessagesAsRead(otherID, userID)
	if err != nil {
		log.Printf("Error marking messages as read: %v", err)
		// Continue anyway, this is not critical
	}

	// Return messages
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(messages)
	log.Printf("Successfully sent %d messages to client", len(messages))
}

// InitImprovedPrivateMessages initializes the improved private messaging system
func InitImprovedPrivateMessages() {
	log.Printf("Initializing improved private messaging system")

	// Fix any schema inconsistencies first
	FixMessageTableSchema()

	// Create private_messages table if it doesn't exist
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS private_messages (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			content TEXT NOT NULL,
			sender_id INTEGER NOT NULL,
			recipient_id INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			is_read BOOLEAN NOT NULL DEFAULT 0,
			FOREIGN KEY (sender_id) REFERENCES users(id),
			FOREIGN KEY (recipient_id) REFERENCES users(id)
		)
	`)
	if err != nil {
		log.Printf("Error creating private_messages table: %v", err)
	} else {
		log.Printf("Private messages table created or already exists")

		// Check if table is empty and add test messages if needed
		var count int
		err := db.QueryRow("SELECT COUNT(*) FROM private_messages").Scan(&count)
		if err != nil {
			log.Printf("Error checking private_messages count: %v", err)
		} else if count == 0 {
			log.Printf("Private messages table is empty, adding test message")

			// Make sure we have at least 2 users in the system
			var userCount int
			err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&userCount)
			if err != nil {
				log.Printf("Error checking user count: %v", err)
			} else if userCount >= 2 {
				// Add a test message between users 1 and 2
				_, err := db.Exec(
					"INSERT INTO private_messages (content, sender_id, recipient_id, created_at, is_read) VALUES (?, ?, ?, ?, ?)",
					"This is a test message from the system", 1, 2, time.Now().Format(time.RFC3339), false)
				if err != nil {
					log.Printf("Error adding test message: %v", err)
				} else {
					log.Printf("Added test message between users 1 and 2")
				}
			} else {
				log.Printf("Not enough users to add test messages (found %d, need at least 2)", userCount)
			}
		} else {
			log.Printf("Private messages table already has %d messages", count)
		}
	}

	// Initialize connections map
	improvedPrivateConnections = make(map[int]*ImprovedPrivateConnection)
	log.Printf("Improved private messaging system initialized")
}

// HandleSendImprovedPrivateMessage handles sending a private message via REST API
func HandleSendImprovedPrivateMessage(w http.ResponseWriter, r *http.Request) {
	// Get user ID from session
	session, err := store.Get(r, "session")
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	userID, ok := session.Values["user_id"].(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get user info
	user, err := db.GetUserById(userID)
	if err != nil {
		log.Printf("Error getting user info: %v", err)
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	// Get username
	username := user["first_name"].(string)
	if username == "" {
		if nickname, ok := user["nickname"].(string); ok && nickname != "" {
			username = nickname
		} else {
			username = user["email"].(string)
		}
	}

	// Parse request body
	var msg struct {
		Content     string `json:"content"`
		RecipientID int    `json:"recipient_id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate message
	if msg.Content == "" {
		http.Error(w, "Message content cannot be empty", http.StatusBadRequest)
		return
	}

	if msg.RecipientID <= 0 {
		http.Error(w, "Invalid recipient ID", http.StatusBadRequest)
		return
	}

	// Send the message
	privateMsg := ImprovedPrivateMessage{
		Content:     msg.Content,
		SenderID:    userID,
		SenderName:  username,
		RecipientID: msg.RecipientID,
		Timestamp:   time.Now(),
		IsRead:      false,
	}

	// Store in database
	id, err := StorePrivateMessage(privateMsg)
	if err != nil {
		log.Printf("Error storing private message: %v", err)
		http.Error(w, "Failed to send message", http.StatusInternalServerError)
		return
	}

	privateMsg.ID = id

	// Check if recipient is online
	recipientOnline := false
	improvedPrivateConnMutex.RLock()
	recipient, ok := improvedPrivateConnections[msg.RecipientID]
	if ok {
		recipientOnline = true
		// Send message to recipient if online
		if err := recipient.Conn.WriteJSON(privateMsg); err != nil {
			log.Printf("Error sending message to recipient: %v", err)
			recipientOnline = false
		}
	}
	improvedPrivateConnMutex.RUnlock()

	// Return response
	response := struct {
		ID              int       `json:"id"`
		Timestamp       time.Time `json:"timestamp"`
		RecipientOnline bool      `json:"recipient_online"`
	}{
		ID:              id,
		Timestamp:       privateMsg.Timestamp,
		RecipientOnline: recipientOnline,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// HandleMarkMessageRead marks a message as read
func HandleMarkMessageRead(w http.ResponseWriter, r *http.Request) {
	// Get user ID from session
	session, err := store.Get(r, "session")
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	userID, ok := session.Values["user_id"].(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get message ID from URL
	vars := mux.Vars(r)
	messageIDStr := vars["id"]
	messageID, err := strconv.Atoi(messageIDStr)
	if err != nil {
		http.Error(w, "Invalid message ID", http.StatusBadRequest)
		return
	}

	// Update message in database
	query := `UPDATE private_messages SET is_read = true WHERE id = ? AND recipient_id = ?`
	_, err = db.Exec(query, messageID, userID)
	if err != nil {
		log.Printf("Error marking message as read: %v", err)
		http.Error(w, "Failed to mark message as read", http.StatusInternalServerError)
		return
	}

	// Find the sender to notify them if they're online
	var senderID int
	query = `SELECT sender_id FROM private_messages WHERE id = ?`
	err = db.QueryRow(query, messageID).Scan(&senderID)
	if err != nil {
		log.Printf("Error getting sender ID: %v", err)
		// Don't return an error, we still marked the message as read
	} else {
		// Send read receipt to sender if they're online
		improvedPrivateConnMutex.RLock()
		if sender, ok := improvedPrivateConnections[senderID]; ok {
			notification := struct {
				Type      string `json:"type"`
				MessageID int    `json:"message_id"`
			}{
				Type:      "message_read",
				MessageID: messageID,
			}
			sender.Conn.WriteJSON(notification)
		}
		improvedPrivateConnMutex.RUnlock()
	}

	// Return success
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

// FixMessageTableSchema checks for schema inconsistencies and fixes them
func FixMessageTableSchema() {
	log.Printf("Checking private_messages table schema")

	// Check if table exists
	var tableExists bool
	checkTableQuery := `SELECT name FROM sqlite_master WHERE type='table' AND name='private_messages'`
	err := db.QueryRow(checkTableQuery).Scan(&tableExists)
	if err != nil {
		log.Printf("Error checking if private_messages table exists: %v", err)
		return
	}

	if !tableExists {
		log.Printf("Private messages table does not exist, will be created on first use")
		return
	}

	// Check specifically for timestamp vs created_at
	var hasTimestamp, hasCreatedAt bool
	rows, err := db.Query(`PRAGMA table_info(private_messages)`)
	if err != nil {
		log.Printf("Error getting table columns: %v", err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name string
		var dataType string
		var notNull bool
		var dfltValue interface{}
		var pk int

		if err := rows.Scan(&cid, &name, &dataType, &notNull, &dfltValue, &pk); err != nil {
			log.Printf("Error scanning table info: %v", err)
			continue
		}

		if name == "timestamp" {
			hasTimestamp = true
		}
		if name == "created_at" {
			hasCreatedAt = true
		}
	}

	// If we have timestamp but not created_at, we need to migrate
	if hasTimestamp && !hasCreatedAt {
		log.Printf("Found old schema with 'timestamp' column, migrating to 'created_at'")

		// Create a backup of the data
		_, err := db.Exec(`ALTER TABLE private_messages RENAME TO private_messages_backup`)
		if err != nil {
			log.Printf("Error creating backup table: %v", err)
			return
		}

		// Create new table with correct schema
		_, err = db.Exec(`
			CREATE TABLE private_messages (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				content TEXT NOT NULL,
				sender_id INTEGER NOT NULL,
				recipient_id INTEGER NOT NULL,
				created_at TEXT NOT NULL,
				is_read BOOLEAN NOT NULL DEFAULT 0,
				FOREIGN KEY (sender_id) REFERENCES users(id),
				FOREIGN KEY (recipient_id) REFERENCES users(id)
			)
		`)
		if err != nil {
			log.Printf("Error creating fixed schema table: %v", err)
			return
		}

		// Copy data from backup table to new table
		_, err = db.Exec(`
			INSERT INTO private_messages (id, content, sender_id, recipient_id, created_at, is_read)
			SELECT id, content, sender_id, recipient_id, timestamp, is_read
			FROM private_messages_backup
		`)
		if err != nil {
			log.Printf("Error copying data to new schema: %v", err)
			return
		}

		// Success - drop backup table
		_, err = db.Exec(`DROP TABLE private_messages_backup`)
		if err != nil {
			log.Printf("Error dropping backup table: %v", err)
		} else {
			log.Printf("Successfully migrated private_messages table schema")
		}
	} else if hasCreatedAt {
		log.Printf("Private messages table has correct schema with 'created_at' column")
	} else {
		log.Printf("WARNING: Private messages table exists but has neither 'timestamp' nor 'created_at' columns")
	}
}
