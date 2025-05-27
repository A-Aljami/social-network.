package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	_ "github.com/mattn/go-sqlite3"
)

// User represents a user in the system
type User struct {
	ID        int    `json:"id"`
	Email     string `json:"email"`
	Password  string `json:"password,omitempty"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Nickname  string `json:"nickname"`
}

// Client represents a connected websocket client
type Client struct {
	ID     int
	Name   string
	Conn   *websocket.Conn
	Send   chan []byte
	UserID int
}

// ChatMessage represents a message received from a client
type ChatMessage struct {
	Type    string `json:"type,omitempty"` // Message type (ping, pong, chat, etc.)
	Content string `json:"content"`
}

// Message represents a chat message with all metadata
type Message struct {
	Content   string    `json:"content"`
	Sender    string    `json:"sender"`
	SenderID  int       `json:"sender_id"`
	Timestamp time.Time `json:"timestamp"`
}

// Global variables
var (
	// WebSocket related globals
	clients        = make(map[*Client]bool)
	broadcast      = make(chan Message)
	messageHistory = []Message{}
	mu             sync.Mutex

	upgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			// Allow all origins for development
			return true
		},
	}
)

// ErrorResponseWriter for JSON errors
type ErrorResponseWriter struct {
	http.ResponseWriter
	errorSent bool
}

// RouteProtectionMiddleware for frontend routes
func RouteProtectionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

// Initialize chat broadcaster
func InitChat() {
	go broadcaster()
}

// Broadcaster routine
func broadcaster() {
	for {
		// Wait for a message to broadcast
		msg := <-broadcast

		// Add message to history
		mu.Lock()
		messageHistory = append(messageHistory, msg)
		// Keep only the last 100 messages
		if len(messageHistory) > 100 {
			messageHistory = messageHistory[len(messageHistory)-100:]
		}
		mu.Unlock()

		// Marshal the message
		data, err := json.Marshal(msg)
		if err != nil {
			log.Printf("Error marshaling message: %v", err)
			continue
		}

		// Send message to all clients
		mu.Lock()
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
		mu.Unlock()
	}
}

// WriteMessages sends messages to the client
func writeMessages(client *Client) {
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

// ReadMessages reads messages from the client
func readMessages(client *Client) {
	defer func() {
		// Clean up when the client disconnects
		mu.Lock()
		delete(clients, client)
		mu.Unlock()
		client.Conn.Close()

		// Broadcast that the user has left
		systemMsg := Message{
			Content:   fmt.Sprintf("%s has left the chat", client.Name),
			Sender:    "System",
			SenderID:  0,
			Timestamp: time.Now(),
		}
		broadcast <- systemMsg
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
		var incomingMsg ChatMessage
		if err := json.Unmarshal(data, &incomingMsg); err != nil {
			log.Printf("Error unmarshaling message: %v", err)
			continue
		}

		// Handle ping message
		if incomingMsg.Type == "ping" {
			// Respond with pong
			pongMsg := map[string]string{"type": "pong"}
			pongData, err := json.Marshal(pongMsg)
			if err == nil {
				client.Send <- pongData
			}
			continue // Don't broadcast ping messages
		}

		// Create a new message with sender info
		msg := Message{
			Content:   incomingMsg.Content,
			Sender:    client.Name,
			SenderID:  client.UserID,
			Timestamp: time.Now(),
		}

		// Broadcast the message
		broadcast <- msg
	}
}

// HandleWebSocket handles WebSocket connections
func HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	// Get session and check authentication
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

	// Get user ID and name
	userID := dbSession["user_id"].(int)

	// Get user info
	user, err := db.GetUserById(userID)
	if err != nil {
		log.Printf("Error getting user info: %v", err)
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	// Use first name as sender name, fallback to nickname or email
	senderName := user["first_name"].(string)
	if senderName == "" {
		if nickname, ok := user["nickname"].(string); ok && nickname != "" {
			senderName = nickname
		} else {
			senderName = user["email"].(string)
		}
	}

	log.Printf("WebSocket connection attempt by user %d (%s)", userID, senderName)

	// Upgrade HTTP connection to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	log.Printf("WebSocket connection established for user %d (%s)", userID, senderName)

	// Create a new client
	client := &Client{
		ID:     len(clients) + 1,
		Name:   senderName,
		Conn:   conn,
		Send:   make(chan []byte, 256),
		UserID: userID,
	}

	// Register client
	mu.Lock()
	clients[client] = true
	mu.Unlock()

	// Send welcome message
	systemMsg := Message{
		Content:   fmt.Sprintf("%s has joined the chat", senderName),
		Sender:    "System",
		SenderID:  0,
		Timestamp: time.Now(),
	}
	broadcast <- systemMsg

	// Send message history
	mu.Lock()
	for _, msg := range messageHistory {
		data, err := json.Marshal(msg)
		if err != nil {
			continue
		}
		client.Send <- data
	}
	mu.Unlock()

	// Start client handlers
	go writeMessages(client)
	go readMessages(client)
}

// GetChatMessages returns chat history
func GetChatMessages(w http.ResponseWriter, r *http.Request) {
	// Check authentication
	session, err := store.Get(r, "session")
	if err != nil {
		log.Printf("Session error: %v", err)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Check if user is authenticated
	_, ok := session.Values["user_id"].(int)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Return message history
	mu.Lock()
	defer mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(messageHistory)
}

// NotFoundHandler handles 404 errors
func NotFoundHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	json.NewEncoder(w).Encode(map[string]string{
		"error":   "Not Found",
		"message": "The requested endpoint does not exist",
	})
}

// GetUserByID retrieves a user by their ID
func GetUserByID(id int) (*User, error) {
	user := &User{}

	query := `SELECT id, email, password, first_name, last_name, nickname FROM users WHERE id = ?`
	err := db.QueryRow(query, id).Scan(
		&user.ID,
		&user.Email,
		&user.Password,
		&user.FirstName,
		&user.LastName,
		&user.Nickname,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("user not found")
		}
		return nil, err
	}

	return user, nil
}
