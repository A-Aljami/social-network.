package handlers

import (
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var (
	upgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			return true
		},
	}

	// Track all active connections with user information
	clients            = make(map[*websocket.Conn]*Client)
	clientsMutex       = sync.RWMutex{}
	broadcast          = make(chan BroadcastMessage, 100)
	broadcasterRunning = false
	broadcasterMutex   = sync.Mutex{}

	// Track chat participants
	chatParticipants = make(map[int64]map[*websocket.Conn]bool)
	chatMutex        = sync.RWMutex{}
)

type Client struct {
	Conn     *websocket.Conn
	UserID   int64
	Username string
	ChatID   int64
	mu       sync.Mutex
}

type Message struct {
	ID        string      `json:"id,omitempty"`
	Type      string      `json:"type"`
	Message   string      `json:"message,omitempty"`
	Data      interface{} `json:"data,omitempty"`
	Sender    string      `json:"sender,omitempty"`
	SenderID  int64       `json:"senderId,omitempty"`
	ChatID    int64       `json:"chatId,omitempty"`
	Timestamp time.Time   `json:"time"`
}

type BroadcastMessage struct {
	Message  *Message
	ChatID   int64
	SkipConn *websocket.Conn
}

func init() {
	// Start the broadcaster when the package initializes
	startBroadcaster()
}

// HandleWebSocket handles WebSocket connections
func HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	// Get session from request
	session, err := store.Get(r, "session")
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get session ID
	sessionID, ok := session.Values["session_id"].(string)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get session from database
	dbSession, err := db.GetSession(sessionID)
	if err != nil {
		http.Error(w, "Session invalid", http.StatusUnauthorized)
		return
	}

	// Get user info
	userID := dbSession["user_id"].(int)
	user, err := db.GetUserById(userID)
	if err != nil {
		http.Error(w, "User not found", http.StatusUnauthorized)
		return
	}

	// Upgrade connection
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Error upgrading to WebSocket: %v", err)
		return
	}

	// Get or create public chat
	publicChatID, err := db.GetPublicChat()
	if err != nil {
		log.Printf("Error getting public chat: %v", err)
		conn.Close()
		return
	}

	// Create client
	username := user["first_name"].(string) + " " + user["last_name"].(string)
	if nickname, ok := user["nickname"].(string); ok && nickname != "" {
		username = nickname
	}

	client := &Client{
		Conn:     conn,
		UserID:   int64(userID),
		Username: username,
		ChatID:   publicChatID,
	}

	// Add client to public chat
	chatMutex.Lock()
	if chatParticipants[publicChatID] == nil {
		chatParticipants[publicChatID] = make(map[*websocket.Conn]bool)
	}
	chatParticipants[publicChatID][conn] = true
	chatMutex.Unlock()

	// Add to global clients
	clientsMutex.Lock()
	clients[conn] = client
	clientsMutex.Unlock()

	// Add user to chat participants in database
	err = db.AddChatParticipant(publicChatID, int64(userID))
	if err != nil {
		log.Printf("Error adding chat participant: %v", err)
	}

	// Send welcome message
	welcomeMsg := Message{
		Type:      "welcome",
		Message:   "Welcome to the public chat!",
		ChatID:    publicChatID,
		Timestamp: time.Now(),
	}
	client.mu.Lock()
	err = conn.WriteJSON(welcomeMsg)
	client.mu.Unlock()
	if err != nil {
		log.Printf("Error sending welcome message: %v", err)
	}

	// Notify others
	joinMsg := Message{
		Type:      "join",
		Message:   username + " has joined the chat",
		ChatID:    publicChatID,
		Sender:    username,
		SenderID:  int64(userID),
		Timestamp: time.Now(),
	}
	broadcast <- BroadcastMessage{
		Message:  &joinMsg,
		ChatID:   publicChatID,
		SkipConn: conn,
	}

	// Load recent messages
	messages, err := db.GetChatMessages(publicChatID, 50, 0)
	if err == nil {
		historyMsg := Message{
			Type:      "history",
			Data:      messages,
			ChatID:    publicChatID,
			Timestamp: time.Now(),
		}
		client.mu.Lock()
		err = conn.WriteJSON(historyMsg)
		client.mu.Unlock()
		if err != nil {
			log.Printf("Error sending chat history: %v", err)
		}
	} else {
		log.Printf("Error loading chat history: %v", err)
	}

	// Cleanup on disconnect
	defer func() {
		chatMutex.Lock()
		delete(chatParticipants[client.ChatID], conn)
		chatMutex.Unlock()

		clientsMutex.Lock()
		delete(clients, conn)
		clientsMutex.Unlock()

		conn.Close()

		// Notify others of departure
		leaveMsg := Message{
			Type:      "leave",
			Message:   client.Username + " has left the chat",
			ChatID:    client.ChatID,
			Timestamp: time.Now(),
		}
		broadcast <- BroadcastMessage{
			Message: &leaveMsg,
			ChatID:  client.ChatID,
		}
	}()

	// Message handler
	for {
		var msg Message
		err := conn.ReadJSON(&msg)
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("Error: %v", err)
			}
			break
		}

		msg.Sender = client.Username
		msg.SenderID = client.UserID
		msg.ChatID = client.ChatID
		msg.Timestamp = time.Now()

		switch msg.Type {
		case "message":
			// Save message to database
			messageID, err := db.SaveChatMessage(client.ChatID, client.UserID, msg.Message)
			if err != nil {
				log.Printf("Error saving message: %v", err)
				continue
			}
			msg.ID = fmt.Sprintf("%d", messageID)

			// Broadcast message
			broadcast <- BroadcastMessage{
				Message: &msg,
				ChatID:  client.ChatID,
			}

		case "typing":
			// Broadcast typing status
			broadcast <- BroadcastMessage{
				Message:  &msg,
				ChatID:   client.ChatID,
				SkipConn: conn,
			}

		case "heartbeat":
			// Send heartbeat response
			client.mu.Lock()
			err = conn.WriteJSON(Message{
				Type:      "heartbeat",
				Timestamp: time.Now(),
			})
			client.mu.Unlock()
			if err != nil {
				log.Printf("Error sending heartbeat response: %v", err)
			}
		}
	}
}

// startBroadcaster starts the message broadcasting goroutine
func startBroadcaster() {
	broadcasterMutex.Lock()
	defer broadcasterMutex.Unlock()

	if !broadcasterRunning {
		broadcasterRunning = true
		go broadcaster()
	}
}

// broadcaster handles broadcasting messages to chat participants
func broadcaster() {
	for {
		msg := <-broadcast
		chatMutex.RLock()
		participants := chatParticipants[msg.ChatID]
		chatMutex.RUnlock()

		for conn := range participants {
			if conn != msg.SkipConn {
				conn.WriteJSON(msg.Message)
			}
		}
	}
}
