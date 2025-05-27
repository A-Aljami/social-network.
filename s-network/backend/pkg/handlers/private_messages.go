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

// Private message types
const (
	MessageTypeText    = "text"
	MessageTypeRead    = "read"
	MessageTypeTyping  = "typing"
	MessageTypeHistory = "history"
)

// PrivateMessage represents a message between two users
type PrivateMessage struct {
	ID          int64     `json:"id,omitempty"`
	SenderID    int64     `json:"sender_id"`
	RecipientID int64     `json:"recipient_id"`
	Content     string    `json:"content"`
	Timestamp   time.Time `json:"timestamp"`
	IsRead      bool      `json:"is_read"`
	Type        string    `json:"type,omitempty"` // text, read, typing
}

// WebSocketPrivateMessage is the message format for WebSocket communication
type WebSocketPrivateMessage struct {
	Type        string           `json:"type"`
	Message     *PrivateMessage  `json:"message,omitempty"`
	Messages    []PrivateMessage `json:"messages,omitempty"`
	RecipientID int64            `json:"recipient_id,omitempty"`
}

// Private messaging connection manager
type privateMessageHub struct {
	// Registered clients mapped by user ID
	clients map[int64]*websocket.Conn
	// Mutex to protect the clients map
	mu sync.Mutex
}

// Global private message hub
var privateHub *privateMessageHub

// WebSocket upgrader
var privateUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for now
	},
}

// getUserIDFromSession retrieves the user ID from the session
func getUserIDFromSession(r *http.Request) (int64, error) {
	session, err := store.Get(r, "session")
	if err != nil {
		return 0, err
	}

	// Get session ID from cookie
	sessionID, ok := session.Values["session_id"].(string)
	if !ok {
		return 0, fmt.Errorf("session ID not found")
	}

	// Get session from database
	dbSession, err := db.GetSession(sessionID)
	if err != nil {
		return 0, err
	}

	// Get user ID from session
	userIDValue, ok := dbSession["user_id"]
	if !ok {
		return 0, fmt.Errorf("user not authenticated")
	}

	// Convert user ID to int64
	var userID int64
	switch v := userIDValue.(type) {
	case int:
		userID = int64(v)
	case int64:
		userID = v
	case float64:
		userID = int64(v)
	default:
		return 0, fmt.Errorf("invalid user ID type")
	}

	return userID, nil
}

// InitPrivateMessages initializes the private messaging system
func InitPrivateMessages() {
	privateHub = &privateMessageHub{
		clients: make(map[int64]*websocket.Conn),
	}
	log.Println("Private messaging system initialized")
}

// HandlePrivateMessageWS handles WebSocket connections for private messaging
func HandlePrivateMessageWS(w http.ResponseWriter, r *http.Request) {
	// Get user ID from session
	userID, err := getUserIDFromSession(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get recipient ID from query parameter
	recipientIDStr := r.URL.Query().Get("recipient_id")
	var recipientID int64
	if recipientIDStr != "" {
		recipientID, err = strconv.ParseInt(recipientIDStr, 10, 64)
		if err != nil {
			log.Printf("Invalid recipient_id: %v", err)
			http.Error(w, "Invalid recipient ID", http.StatusBadRequest)
			return
		}
		log.Printf("Private chat connection established from user %d to recipient %d", userID, recipientID)
	}

	// Upgrade HTTP connection to WebSocket
	conn, err := privateUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Failed to upgrade connection: %v", err)
		return
	}

	// Register the client
	privateHub.mu.Lock()
	privateHub.clients[userID] = conn
	privateHub.mu.Unlock()

	log.Printf("User %d connected to private messaging", userID)

	// Clean up when the connection closes
	defer func() {
		privateHub.mu.Lock()
		delete(privateHub.clients, userID)
		privateHub.mu.Unlock()
		conn.Close()
		log.Printf("User %d disconnected from private messaging", userID)
	}()

	// If we have a recipient ID, send the conversation history
	if recipientID > 0 {
		// Get conversation history
		messages, err := getConversationHistory(userID, recipientID)
		if err != nil {
			log.Printf("Error getting conversation history: %v", err)
		} else {
			// Send history to the user
			historyMsg := WebSocketPrivateMessage{
				Type:     MessageTypeHistory,
				Messages: messages,
			}

			data, err := json.Marshal(historyMsg)
			if err != nil {
				log.Printf("Error marshaling history message: %v", err)
			} else {
				if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
					log.Printf("Error sending history to user %d: %v", userID, err)
				}
			}

			// Mark messages as read
			for _, msg := range messages {
				if msg.RecipientID == userID && !msg.IsRead {
					err := markMessageAsRead(msg.ID)
					if err != nil {
						log.Printf("Error marking message as read: %v", err)
					}
				}
			}
		}
	}

	// Handle incoming messages
	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}

		// Parse the message
		var wsMsg WebSocketPrivateMessage
		if err := json.Unmarshal(msg, &wsMsg); err != nil {
			log.Printf("Error unmarshaling message: %v", err)
			continue
		}

		// Handle different message types
		switch wsMsg.Type {
		case MessageTypeText:
			// Handle text message
			if wsMsg.Message == nil {
				continue
			}
			wsMsg.Message.SenderID = userID
			wsMsg.Message.Timestamp = time.Now()
			wsMsg.Message.IsRead = false
			wsMsg.Message.Type = MessageTypeText

			// Save message to database
			id, err := savePrivateMessage(wsMsg.Message)
			if err != nil {
				log.Printf("Error saving message: %v", err)
				continue
			}
			wsMsg.Message.ID = id

			// Send to recipient if online
			sendToUser(wsMsg.Message.RecipientID, WebSocketPrivateMessage{
				Type:    MessageTypeText,
				Message: wsMsg.Message,
			})

			// Send confirmation back to sender
			sendToUser(userID, WebSocketPrivateMessage{
				Type:    MessageTypeText,
				Message: wsMsg.Message,
			})

		case MessageTypeRead:
			// Handle read receipt
			if wsMsg.Message == nil || wsMsg.Message.ID == 0 {
				continue
			}

			// Mark message as read in database
			err := markMessageAsRead(wsMsg.Message.ID)
			if err != nil {
				log.Printf("Error marking message as read: %v", err)
				continue
			}

			// Notify the sender that their message was read
			sendToUser(wsMsg.Message.SenderID, WebSocketPrivateMessage{
				Type:    MessageTypeRead,
				Message: wsMsg.Message,
			})

		case "read_all":
			// Handle read all messages from a specific sender
			if wsMsg.Message == nil {
				continue
			}

			senderID := wsMsg.Message.SenderID
			recipientID := wsMsg.Message.RecipientID

			// Verify that the recipient is the current user
			if recipientID != userID {
				log.Printf("Invalid read_all request: recipient ID %d does not match user ID %d", recipientID, userID)
				continue
			}

			// Mark all messages from sender to recipient as read
			err := markAllMessagesAsRead(senderID, recipientID)
			if err != nil {
				log.Printf("Error marking all messages as read: %v", err)
				continue
			}

			log.Printf("Marked all messages from user %d to user %d as read", senderID, recipientID)

		case MessageTypeTyping:
			// Handle typing indicator
			if wsMsg.Message == nil {
				continue
			}
			wsMsg.Message.SenderID = userID
			wsMsg.Message.Type = MessageTypeTyping

			// Forward typing indicator to recipient
			sendToUser(wsMsg.Message.RecipientID, WebSocketPrivateMessage{
				Type:    MessageTypeTyping,
				Message: wsMsg.Message,
			})
		}
	}
}

// GetConversation retrieves the conversation history between two users
func GetConversation(w http.ResponseWriter, r *http.Request) {
	// Get current user ID from session
	userID, err := getUserIDFromSession(r)
	if err != nil {
		log.Printf("Error getting user ID from session: %v", err)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get other user ID from URL
	vars := mux.Vars(r)
	otherUserIDStr := vars["id"]
	otherUserID, err := strconv.ParseInt(otherUserIDStr, 10, 64)
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	// Get conversation history
	messages, err := getConversationHistory(userID, otherUserID)
	if err != nil {
		log.Printf("Error getting conversation history: %v", err)
		http.Error(w, "Failed to get conversation history", http.StatusInternalServerError)
		return
	}

	// Mark unread messages as read
	for _, msg := range messages {
		if msg.RecipientID == userID && !msg.IsRead {
			err := markMessageAsRead(msg.ID)
			if err != nil {
				log.Printf("Error marking message as read: %v", err)
			}
		}
	}

	// Return the messages
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(messages)
}

// GetUserList returns a list of users for private messaging
func GetUserList(w http.ResponseWriter, r *http.Request) {
	// Get current user ID from session
	userID, err := getUserIDFromSession(r)
	if err != nil {
		log.Printf("Error getting user ID from session: %v", err)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	log.Printf("GetUserList called by user ID: %d", userID)

	// Get list of users
	users, err := getAllUsers(userID)
	if err != nil {
		log.Printf("Error getting user list: %v", err)
		http.Error(w, "Failed to get user list", http.StatusInternalServerError)
		return
	}

	log.Printf("Found %d users for user ID %d", len(users), userID)

	// Return the users
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(users)
}

// GetConversationList returns a list of conversations for the current user
func GetConversationList(w http.ResponseWriter, r *http.Request) {
	// Get current user ID from session
	userID, err := getUserIDFromSession(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get list of conversations
	conversations, err := getUserConversations(userID)
	if err != nil {
		log.Printf("Error getting conversation list: %v", err)
		http.Error(w, "Failed to get conversation list", http.StatusInternalServerError)
		return
	}

	// Return the conversations
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(conversations)
}

// Helper function to send a message to a specific user
func sendToUser(userID int64, msg WebSocketPrivateMessage) {
	privateHub.mu.Lock()
	conn, ok := privateHub.clients[userID]
	privateHub.mu.Unlock()

	if ok {
		data, err := json.Marshal(msg)
		if err != nil {
			log.Printf("Error marshaling message: %v", err)
			return
		}

		if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
			log.Printf("Error sending message to user %d: %v", userID, err)
			return
		}
	}
}

// Database functions

// savePrivateMessage saves a private message to the database
func savePrivateMessage(msg *PrivateMessage) (int64, error) {
	query := `
		INSERT INTO private_messages (sender_id, recipient_id, content, created_at, is_read)
		VALUES (?, ?, ?, ?, ?)
	`
	result, err := db.Exec(query, msg.SenderID, msg.RecipientID, msg.Content, msg.Timestamp, msg.IsRead)
	if err != nil {
		log.Printf("Database error in savePrivateMessage: %v", err)
		return 0, err
	}

	return result.LastInsertId()
}

// markMessageAsRead marks a message as read in the database
func markMessageAsRead(messageID int64) error {
	query := `UPDATE private_messages SET is_read = 1 WHERE id = ?`
	_, err := db.Exec(query, messageID)
	return err
}

// getConversationHistory retrieves the conversation history between two users
func getConversationHistory(userID, otherUserID int64) ([]PrivateMessage, error) {
	query := `
		SELECT id, sender_id, recipient_id, content, created_at, is_read
		FROM private_messages
		WHERE (sender_id = ? AND recipient_id = ?) OR (sender_id = ? AND recipient_id = ?)
		ORDER BY created_at ASC
	`
	rows, err := db.Query(query, userID, otherUserID, otherUserID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []PrivateMessage
	for rows.Next() {
		var msg PrivateMessage
		var timestamp string
		err := rows.Scan(&msg.ID, &msg.SenderID, &msg.RecipientID, &msg.Content, &timestamp, &msg.IsRead)
		if err != nil {
			return nil, err
		}

		// Parse timestamp
		msg.Timestamp, err = time.Parse("2006-01-02 15:04:05", timestamp)
		if err != nil {
			// log.Printf("Error parsing timestamp: %v", err)
			msg.Timestamp = time.Now() // Fallback
		}

		messages = append(messages, msg)
	}

	return messages, nil
}

// getAllUsers returns all users except the current user
func getAllUsers(currentUserID int64) ([]map[string]interface{}, error) {
	log.Printf("getAllUsers called for user ID: %d", currentUserID)

	query := `
		SELECT 
			u.id, 
			u.email, 
			u.first_name, 
			u.last_name, 
			u.nickname, 
			u.avatar,
			(SELECT COUNT(*) FROM private_messages WHERE recipient_id = ? AND sender_id = u.id AND is_read = 0) as unread_count,
			(SELECT MAX(created_at) FROM private_messages 
			 WHERE (sender_id = ? AND recipient_id = u.id) OR (sender_id = u.id AND recipient_id = ?)) as last_message_time,
			(SELECT COUNT(*) FROM private_messages 
			 WHERE (sender_id = ? AND recipient_id = u.id) OR (sender_id = u.id AND recipient_id = ?)) as has_messages
		FROM users u
		WHERE u.id != ?
		ORDER BY has_messages DESC, last_message_time DESC, first_name ASC
	`
	log.Printf("Executing query: %s with ID: %d", query, currentUserID)

	rows, err := db.Query(query, currentUserID, currentUserID, currentUserID, currentUserID, currentUserID, currentUserID)
	if err != nil {
		log.Printf("Database error in getAllUsers: %v", err)
		return nil, err
	}
	defer rows.Close()

	var users []map[string]interface{}
	for rows.Next() {
		user := make(map[string]interface{})
		var id int64
		var email, firstName, lastName, nickname, avatar string
		var unreadCount, hasMessages int
		var lastMessageTime sql.NullString

		err := rows.Scan(&id, &email, &firstName, &lastName, &nickname, &avatar, &unreadCount, &lastMessageTime, &hasMessages)
		if err != nil {
			log.Printf("Error scanning row in getAllUsers: %v", err)
			return nil, err
		}

		user["id"] = id
		user["email"] = email
		user["first_name"] = firstName
		user["last_name"] = lastName
		user["nickname"] = nickname
		user["avatar"] = avatar
		user["unread_count"] = unreadCount
		user["has_messages"] = hasMessages > 0

		if lastMessageTime.Valid {
			user["last_message_time"] = lastMessageTime.String
		} else {
			user["last_message_time"] = ""
		}

		users = append(users, user)
		log.Printf("Found user: %d, %s %s, unread: %d, has_messages: %v",
			id, firstName, lastName, unreadCount, hasMessages > 0)
	}

	log.Printf("getAllUsers returning %d users", len(users))
	return users, nil
}

// getUserConversations returns all conversations for a user
func getUserConversations(userID int64) ([]map[string]interface{}, error) {
	query := `
		SELECT DISTINCT
			u.id,
			u.first_name,
			u.last_name,
			u.nickname,
			u.avatar,
			(SELECT COUNT(*) FROM private_messages WHERE recipient_id = ? AND sender_id = u.id AND is_read = 0) as unread_count,
			(SELECT created_at FROM private_messages 
			 WHERE (sender_id = ? AND recipient_id = u.id) OR (sender_id = u.id AND recipient_id = ?)
			 ORDER BY created_at DESC LIMIT 1) as last_message_time
		FROM users u
		JOIN private_messages pm ON (pm.sender_id = u.id AND pm.recipient_id = ?) OR (pm.sender_id = ? AND pm.recipient_id = u.id)
		WHERE u.id != ?
		GROUP BY u.id
		ORDER BY last_message_time DESC
	`
	rows, err := db.Query(query, userID, userID, userID, userID, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var conversations []map[string]interface{}
	for rows.Next() {
		conv := make(map[string]interface{})
		var id int64
		var firstName, lastName, nickname, avatar, lastMessageTime string
		var unreadCount int
		err := rows.Scan(&id, &firstName, &lastName, &nickname, &avatar, &unreadCount, &lastMessageTime)
		if err != nil {
			return nil, err
		}

		conv["user_id"] = id
		conv["first_name"] = firstName
		conv["last_name"] = lastName
		conv["nickname"] = nickname
		conv["avatar"] = avatar
		conv["unread_count"] = unreadCount
		conv["last_message_time"] = lastMessageTime

		conversations = append(conversations, conv)
	}

	return conversations, nil
}

// markAllMessagesAsRead marks all messages from a sender to a recipient as read
func markAllMessagesAsRead(senderID, recipientID int64) error {
	query := `UPDATE private_messages SET is_read = 1 WHERE sender_id = ? AND recipient_id = ? AND is_read = 0`
	_, err := db.Exec(query, senderID, recipientID)
	return err
}
