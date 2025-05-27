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

// GroupChatMessage represents a message in a group chat
type GroupChatMessage struct {
	ID        int       `json:"id"`
	Content   string    `json:"content"`
	SenderID  int       `json:"sender_id"`
	Username  string    `json:"username"`
	GroupID   int       `json:"group_id"`
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type,omitempty"` // For system messages
}

// ClientMessage represents the raw message received from a client
type ClientMessage struct {
	Type    string `json:"type"`    // "chat" or "system"
	Content string `json:"content"` // Message content
	GroupID int    `json:"group_id"`
}

// GroupClient represents a connected WebSocket client for group chat
type GroupClient struct {
	GroupID  int
	UserID   int
	Username string
	Conn     *websocket.Conn
	Send     chan []byte
}

// Global variables for group chat
var (
	// Maps group ID to a map of clients
	groupClients = make(map[int]map[*GroupClient]bool)
	// Maps group ID to a list of message history
	groupMessages = make(map[int][]GroupChatMessage)
	// Mutex for thread safety
	groupMu sync.Mutex

	groupUpgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			// Allow all origins for development
			return true
		},
	}
)

// HandleGroupChat handles WebSocket connections for group chat
func HandleGroupChat(w http.ResponseWriter, r *http.Request) {
	// Get group ID from URL
	vars := mux.Vars(r)
	groupIDStr := vars["id"]
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Check session and user authentication
	session, err := store.Get(r, "session")
	if err != nil {
		log.Printf("Session error: %v", err)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get session ID from cookie
	sessionID, ok := session.Values["session_id"].(string)
	if !ok {
		log.Printf("No session_id in session")
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Verify session in database
	dbSession, err := db.GetSession(sessionID)
	if err != nil {
		log.Printf("Invalid session: %v", err)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get user ID
	userID := dbSession["user_id"].(int)

	// Check if user is a member of the group
	isMember, err := isGroupMember(groupID, userID)
	if err != nil {
		log.Printf("Error checking group membership: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	if !isMember {
		http.Error(w, "You are not a member of this group", http.StatusForbidden)
		return
	}

	// Get user info for display name
	user, err := db.GetUserById(userID)
	if err != nil {
		log.Printf("Error getting user info: %v", err)
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	// Use first name as username, fallback to nickname or email
	username := user["first_name"].(string)
	if username == "" {
		if nickname, ok := user["nickname"].(string); ok && nickname != "" {
			username = nickname
		} else {
			username = user["email"].(string)
		}
	}

	// log.Printf("Group chat WebSocket connection attempt by user %d (%s) for group %d", userID, username, groupID)

	// Upgrade HTTP connection to WebSocket
	conn, err := groupUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	// log.Printf("Group chat WebSocket connection established for user %d (%s) in group %d", userID, username, groupID)

	// Create a new client
	client := &GroupClient{
		GroupID:  groupID,
		UserID:   userID,
		Username: username,
		Conn:     conn,
		Send:     make(chan []byte, 256),
	}

	// Initialize group clients map if needed
	groupMu.Lock()
	if _, ok := groupClients[groupID]; !ok {
		groupClients[groupID] = make(map[*GroupClient]bool)
	}
	// Register client in the appropriate group
	groupClients[groupID][client] = true
	groupMu.Unlock()

	// Send system message that user has joined
	joinMsg := GroupChatMessage{
		Content:   fmt.Sprintf("%s has joined the chat", username),
		SenderID:  0, // 0 indicates system message
		Username:  "System",
		GroupID:   groupID,
		Timestamp: time.Now(),
		Type:      "system",
	}

	// Add to message history and broadcast
	broadcastToGroup(groupID, joinMsg)

	// Send message history to new client (from DB)
	messages, err := loadGroupMessagesFromDB(groupID, 100)
	if err == nil {
		log.Printf("Loaded messages for group ", groupID, messages)
		for _, msg := range messages {
			data, err := json.Marshal(msg)
			if err != nil {
				continue
			}
			client.Send <- data
		}
	}

	// Start client handlers
	go writeGroupMessages(client)
	go readGroupMessages(client)
}

// GetGroupMessages returns chat history for a specific group
func GetGroupMessages(w http.ResponseWriter, r *http.Request) {
	// Get group ID from URL
	vars := mux.Vars(r)
	groupIDStr := vars["id"]
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Check authentication
	session, err := store.Get(r, "session")
	if err != nil {
		log.Printf("Session error: %v", err)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get user ID
	userID, ok := session.Values["user_id"].(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Check if user is a member of the group
	isMember, err := isGroupMember(groupID, userID)
	if err != nil {
		log.Printf("Error checking group membership: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	if !isMember {
		http.Error(w, "You are not a member of this group", http.StatusForbidden)
		return
	}

	// Return message history for the group
	messages, err := loadGroupMessagesFromDB(groupID, 100)
	if err != nil {
		http.Error(w, "Failed to load messages", http.StatusInternalServerError)
		return
	}
	log.Printf("Loaded messages for group ", groupID, messages)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(messages)
}

// Helper function to check if a user is a member of a group
func isGroupMember(groupID, userID int) (bool, error) {
	query := `
		SELECT COUNT(*) FROM group_members
		WHERE group_id = ? AND user_id = ?
	`
	var count int
	err := db.QueryRow(query, groupID, userID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// Write messages to group client
func writeGroupMessages(client *GroupClient) {
	defer func() {
		client.Conn.Close()
	}()

	for {
		message, ok := <-client.Send
		if !ok {
			// Channel closed
			client.Conn.WriteMessage(websocket.CloseMessage, []byte{})
			return
		}

		// Write the message to the WebSocket
		err := client.Conn.WriteMessage(websocket.TextMessage, message)
		if err != nil {
			log.Printf("Error writing message: %v", err)
			return
		}
	}
}

// Read messages from group client
func readGroupMessages(client *GroupClient) {
	defer func() {
		// Clean up when the client disconnects
		groupMu.Lock()
		if clients, ok := groupClients[client.GroupID]; ok {
			delete(clients, client)
			// If this was the last client, clean up the group
			if len(clients) == 0 {
				delete(groupClients, client.GroupID)
			}
		}
		groupMu.Unlock()
		client.Conn.Close()

		// Broadcast that the user has left
		leaveMsg := GroupChatMessage{
			Content:   fmt.Sprintf("%s has left the chat", client.Username),
			SenderID:  0, // 0 indicates system message
			Username:  "System",
			GroupID:   client.GroupID,
			Timestamp: time.Now(),
			Type:      "system",
		}
		broadcastToGroup(client.GroupID, leaveMsg)
	}()

	for {
		// Read message from WebSocket
		_, data, err := client.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("Unexpected close error: %v", err)
			}
			break
		}

		// Parse the incoming message
		var clientMsg ClientMessage
		if err := json.Unmarshal(data, &clientMsg); err != nil {
			log.Printf("Error unmarshaling message: %v", err)
			continue
		}

		// Validate message type
		if clientMsg.Type != "chat" && clientMsg.Type != "system" {
			clientMsg.Type = "chat" // Default to chat if not specified
		}

		// Ensure the group ID matches the client's group
		if clientMsg.GroupID != client.GroupID {
			log.Printf("Group ID mismatch: message=%d, client=%d", clientMsg.GroupID, client.GroupID)
			continue
		}

		// Create a new message
		msg := GroupChatMessage{
			Content:   clientMsg.Content,
			SenderID:  client.UserID,
			Username:  client.Username,
			GroupID:   client.GroupID,
			Timestamp: time.Now(),
			Type:      clientMsg.Type,
		}

		// Broadcast the message to the group
		broadcastToGroup(client.GroupID, msg)

		// Save to DB
		if err := saveGroupMessageToDB(msg); err != nil {
			log.Printf("Error saving group message to DB: %v", err)
		}
	}
}

// Broadcast a message to all clients in a group
func broadcastToGroup(groupID int, msg GroupChatMessage) {
	// Add message to history
	groupMu.Lock()
	if _, ok := groupMessages[groupID]; !ok {
		groupMessages[groupID] = []GroupChatMessage{}
	}
	groupMessages[groupID] = append(groupMessages[groupID], msg)
	// Keep only the last 100 messages per group
	if len(groupMessages[groupID]) > 100 {
		groupMessages[groupID] = groupMessages[groupID][len(groupMessages[groupID])-100:]
	}

	// Marshal the message
	data, err := json.Marshal(msg)
	if err != nil {
		log.Printf("Error marshaling message: %v", err)
		groupMu.Unlock()
		return
	}

	// Send to all clients in the group
	clients := groupClients[groupID]
	for client := range clients {
		select {
		case client.Send <- data:
			// Message sent successfully
		default:
			// Client is probably dead, remove it
			close(client.Send)
			delete(clients, client)
		}
	}
	groupMu.Unlock()
}

// Save a group chat message to the database
func saveGroupMessageToDB(msg GroupChatMessage) error {
	_, err := db.Exec(`
		INSERT INTO group_messages (content, sender_id, group_id, sent_at)
		VALUES (?, ?, ?, ?)
	`, msg.Content, msg.SenderID, msg.GroupID, msg.Timestamp)
	return err
}

// Load last N messages from the database for a group
func loadGroupMessagesFromDB(groupID int, limit int) ([]GroupChatMessage, error) {
	rows, err := db.Query(`
		SELECT id, content, sender_id, group_id, sent_at
		FROM group_messages
		WHERE group_id = ?
		ORDER BY sent_at DESC
		LIMIT ?
	`, groupID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []GroupChatMessage
	for rows.Next() {
		var msg GroupChatMessage
		var ts string
		if err := rows.Scan(&msg.ID, &msg.Content, &msg.SenderID, &msg.GroupID, &ts); err != nil {
			return nil, err
		}
		msg.Timestamp, err = time.Parse("2006-01-02 15:04:05", ts)
		if err != nil {
			msg.Timestamp, _ = time.Parse(time.RFC3339Nano, ts)
		}
		messages = append(messages, msg)
	}
	// Reverse to chronological order
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return messages, nil
}
