package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// NotificationType defines the type of notification
type NotificationType string

const (
	// NotificationTypeInvitation for group invitations
	NotificationTypeInvitation NotificationType = "invitation"
	// NotificationTypeInvitationUpdate for group invitation updates (admin approvals/declines)
	NotificationTypeInvitationUpdate NotificationType = "invitation_update"
)

// Notification represents a notification message
type Notification struct {
	Type        NotificationType `json:"type"`
	UserID      int              `json:"user_id"`
	Content     interface{}      `json:"content"`
	Timestamp   time.Time        `json:"timestamp"`
	IsRead      bool             `json:"is_read"`
	RedirectURL string           `json:"redirect_url,omitempty"`
}

// NotificationClient represents a connected WebSocket client
type NotificationClient struct {
	UserID int
	Conn   *websocket.Conn
	Send   chan []byte
}

var (
	// Map of user ID to notification clients
	notificationClients = make(map[int][]*NotificationClient)
	notificationMu      sync.Mutex

	notificationUpgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			// Allow all origins for development
			return true
		},
	}
)

// BroadcastNotification sends a notification to a specific user
func BroadcastNotification(userID int, notification Notification) {
	notificationMu.Lock()
	clients, exists := notificationClients[userID]
	notificationMu.Unlock()

	if !exists || len(clients) == 0 {
		return // No connected clients for this user
	}

	// Marshal the notification
	data, err := json.Marshal(notification)
	if err != nil {
		log.Printf("Error marshaling notification: %v", err)
		return
	}

	// Send to all of user's connected clients
	notificationMu.Lock()
	for _, client := range clients {
		select {
		case client.Send <- data:
			// Message sent successfully
		default:
			// Client is probably dead, remove it
			// We'll handle disconnections in the writeNotifications function
		}
	}
	notificationMu.Unlock()
}

// HandleNotificationsWebSocket connects a user to the notifications websocket
func HandleNotificationsWebSocket(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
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

	// Upgrade HTTP connection to WebSocket
	conn, err := notificationUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	// Create a new client
	client := &NotificationClient{
		UserID: userID,
		Conn:   conn,
		Send:   make(chan []byte, 256),
	}

	// Register client
	notificationMu.Lock()
	if _, ok := notificationClients[userID]; !ok {
		notificationClients[userID] = make([]*NotificationClient, 0)
	}
	notificationClients[userID] = append(notificationClients[userID], client)
	notificationMu.Unlock()

	log.Printf("Notification WebSocket connected for user %d", userID)

	// Start goroutine for writing messages
	go writeNotifications(client)
	go readNotifications(client)

	// Send initial message
	welcomeNotification := Notification{
		Type:      "connected",
		UserID:    userID,
		Content:   "Connected to notification service",
		Timestamp: time.Now(),
	}
	data, _ := json.Marshal(welcomeNotification)
	client.Send <- data
}

// Write messages to the client
func writeNotifications(client *NotificationClient) {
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
			log.Printf("Error writing notification: %v", err)
			return
		}
	}
}

// Read messages from the client (mostly ping/pong and close events)
func readNotifications(client *NotificationClient) {
	defer func() {
		// Clean up when the client disconnects
		notificationMu.Lock()
		if clients, ok := notificationClients[client.UserID]; ok {
			for i, c := range clients {
				if c == client {
					// Remove this client
					notificationClients[client.UserID] = append(clients[:i], clients[i+1:]...)
					break
				}
			}
			// If this was the last client for this user, clean up
			if len(notificationClients[client.UserID]) == 0 {
				delete(notificationClients, client.UserID)
			}
		}
		notificationMu.Unlock()
		close(client.Send)
		client.Conn.Close()
		log.Printf("Notification WebSocket disconnected for user %d", client.UserID)
	}()

	// Keep reading for close/ping messages
	for {
		_, _, err := client.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("Unexpected close error: %v", err)
			}
			break
		}
	}
}

// SendInvitationNotification sends a notification about a new group invitation
func SendInvitationNotification(userID int, invitation map[string]interface{}) {
	notification := Notification{
		Type:        NotificationTypeInvitation,
		UserID:      userID,
		Content:     invitation,
		Timestamp:   time.Now(),
		IsRead:      false,
		RedirectURL: "/invitations",
	}

	BroadcastNotification(userID, notification)
}

// SendInvitationUpdateNotification sends a notification about invitation updates to group admins
func SendInvitationUpdateNotification(groupID int, adminIDs []int, updateData map[string]interface{}) {
	// Add group ID to the update data
	updateData["group_id"] = groupID

	notification := Notification{
		Type:        NotificationTypeInvitationUpdate,
		Content:     updateData,
		Timestamp:   time.Now(),
		IsRead:      false,
		RedirectURL: "/group/" + strconv.Itoa(groupID),
	}

	// Send to all admins
	for _, adminID := range adminIDs {
		notification.UserID = adminID
		BroadcastNotification(adminID, notification)
	}
}

// InitNotifications initializes notification-related functionality
func InitNotifications() {
	// Start any background routines here if needed
	log.Println("Initializing notification system")
}
