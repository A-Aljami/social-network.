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

// Event represents a group event
type Event struct {
	ID            int       `json:"id"`
	GroupID       int       `json:"group_id"`
	CreatorID     int       `json:"creator_id"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	EventTime     time.Time `json:"event_time"`
	CreatedAt     time.Time `json:"created_at"`
	CreatorName   string    `json:"creator_name,omitempty"`
	GoingCount    int       `json:"going_count,omitempty"`
	NotGoingCount int       `json:"not_going_count,omitempty"`
	UserResponse  string    `json:"user_response,omitempty"` // 'going', 'not_going', or empty if not responded
}

// EventResponse represents a user's response to an event
type EventResponse struct {
	ID        int       `json:"id"`
	EventID   int       `json:"event_id"`
	UserID    int       `json:"user_id"`
	Response  string    `json:"response"` // 'going', 'not_going'
	CreatedAt time.Time `json:"created_at"`
	Username  string    `json:"username,omitempty"`
}

// CreateEventRequest defines the request structure for creating a new event
type CreateEventRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	EventTime   string `json:"event_time"` // Format: "2006-01-02T15:04:05Z"
}

// EventResponseRequest defines the request structure for responding to an event
type EventResponseRequest struct {
	Response string `json:"response"` // 'going', 'not_going'
}

// EventNotification represents a notification for events
type EventNotification struct {
	ID         int       `json:"id"`
	EventID    int       `json:"event_id"`
	UserID     int       `json:"user_id"`
	IsRead     bool      `json:"is_read"`
	CreatedAt  time.Time `json:"created_at"`
	EventTitle string    `json:"event_title,omitempty"`
	GroupID    int       `json:"group_id,omitempty"`
}

// EventsWebSocketMessage defines the structure of WebSocket messages for events
type EventsWebSocketMessage struct {
	Type      string    `json:"type"`
	EventID   int       `json:"event_id,omitempty"`
	GroupID   int       `json:"group_id,omitempty"`
	Event     *Event    `json:"event,omitempty"`
	Response  string    `json:"response,omitempty"`
	UserName  string    `json:"user_name,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

var (
	// Map of group ID -> list of connections for that group
	eventsConnections      = make(map[int]map[*websocket.Conn]bool)
	eventsConnectionsMutex = &sync.Mutex{}
	// Ping interval for WebSocket connections
	pingInterval = 30 * time.Second
)

// InitEvents initializes the events system
func InitEvents() {
	// Start a goroutine to ping all WebSocket connections periodically
	go func() {
		pingTicker := time.NewTicker(pingInterval)
		defer pingTicker.Stop()

		for {
			<-pingTicker.C
			pingAllEventConnections()
		}
	}()

	log.Printf("Events system initialized with ping interval of %v", pingInterval)
}

// pingAllEventConnections sends a ping to all WebSocket connections to keep them alive
func pingAllEventConnections() {
	eventsConnectionsMutex.Lock()
	defer eventsConnectionsMutex.Unlock()

	pingMessage := []byte{}
	totalPings := 0
	failedPings := 0

	for groupID, connections := range eventsConnections {
		for conn := range connections {
			err := conn.WriteControl(websocket.PingMessage, pingMessage, time.Now().Add(5*time.Second))
			if err != nil {
				log.Printf("Failed to ping WebSocket connection for group %d: %v", groupID, err)
				conn.Close()
				delete(connections, conn)
				failedPings++
			} else {
				totalPings++
			}
		}
	}

	if totalPings > 0 || failedPings > 0 {
		log.Printf("Ping status: %d successful, %d failed", totalPings, failedPings)
	}
}

// CreateEvent handles the creation of a new group event
func CreateEvent(w http.ResponseWriter, r *http.Request) {
	// Parse group ID from URL
	vars := mux.Vars(r)
	groupID, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Get user ID from session
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Check if user is a member of the group
	var isMember bool
	err = db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM group_members 
			WHERE group_id = ? AND user_id = ?
		)`, groupID, userID).Scan(&isMember)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	if !isMember {
		http.Error(w, "You must be a member of the group to create events", http.StatusForbidden)
		return
	}

	// Parse request body
	var req CreateEventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate request
	if req.Title == "" || req.Description == "" || req.EventTime == "" {
		http.Error(w, "Title, description, and event time are required", http.StatusBadRequest)
		return
	}

	// Parse event time
	eventTime, err := time.Parse(time.RFC3339, req.EventTime)
	if err != nil {
		http.Error(w, "Invalid event time format. Use ISO 8601 format (YYYY-MM-DDTHH:MM:SSZ)", http.StatusBadRequest)
		return
	}

	// Create event in database
	result, err := db.Exec(`
		INSERT INTO group_events (group_id, creator_id, title, description, event_time)
		VALUES (?, ?, ?, ?, ?)
	`, groupID, userID, req.Title, req.Description, eventTime)
	if err != nil {
		http.Error(w, "Failed to create event", http.StatusInternalServerError)
		return
	}

	// Get the new event ID
	eventID, err := result.LastInsertId()
	if err != nil {
		http.Error(w, "Failed to get event ID", http.StatusInternalServerError)
		return
	}

	// Create notifications for all group members except the creator
	_, err = db.Exec(`
		INSERT INTO group_event_notifications (event_id, user_id)
		SELECT ?, user_id FROM group_members 
		WHERE group_id = ? AND user_id != ?
	`, eventID, groupID, userID)
	if err != nil {
		// Log error but continue since the event was created successfully
		// The notifications are just a bonus feature
		log.Printf("Failed to create event notifications: %v", err)
	}

	// Broadcast notification update to all group members
	// This will increment notification counters for all users in the group
	BroadcastEventUpdate(groupID, EventsWebSocketMessage{
		Type:      "notification_count_update",
		GroupID:   groupID,
		Timestamp: time.Now(),
		Event: &Event{
			ID:        int(eventID),
			Title:     req.Title,
			CreatorID: userID,
		},
	})

	// Also broadcast a global notification for users who might be on other group pages
	BroadcastToAllGroups(EventsWebSocketMessage{
		Type:      "global_notification_update",
		Timestamp: time.Now(),
	})

	// Get creator name for the broadcast
	var firstName, lastName string
	err = db.QueryRow(`SELECT first_name, last_name FROM users WHERE id = ?`, userID).Scan(&firstName, &lastName)
	if err != nil {
		firstName = "A user"
		lastName = ""
	}
	creatorName := firstName
	if lastName != "" {
		creatorName += " " + lastName
	}

	// Create a new event object for the broadcast
	newEvent := &Event{
		ID:          int(eventID),
		GroupID:     groupID,
		CreatorID:   userID,
		Title:       req.Title,
		Description: req.Description,
		EventTime:   eventTime,
		CreatedAt:   time.Now(),
		CreatorName: creatorName,
	}

	// Log the broadcast attempt
	log.Printf("Attempting to broadcast new event (ID: %d) to group %d", eventID, groupID)

	// Broadcast the new event to all connected clients
	BroadcastEventUpdate(groupID, EventsWebSocketMessage{
		Type:      "new_event",
		EventID:   int(eventID),
		GroupID:   groupID,
		Event:     newEvent,
		UserName:  creatorName,
		Timestamp: time.Now(),
	})

	// Return success response
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":      eventID,
		"message": "Event created successfully",
	})
}

// GetGroupEvents returns all events for a specific group
func GetGroupEvents(w http.ResponseWriter, r *http.Request) {
	// Parse group ID from URL
	vars := mux.Vars(r)
	groupID, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Get user ID from session
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Check if user is a member of the group
	var isMember bool
	err = db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM group_members 
			WHERE group_id = ? AND user_id = ?
		)`, groupID, userID).Scan(&isMember)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	if !isMember {
		http.Error(w, "You must be a member of the group to view events", http.StatusForbidden)
		return
	}

	// Get events with additional information
	rows, err := db.Query(`
		SELECT 
			e.id, e.group_id, e.creator_id, e.title, e.description, 
			e.event_time, e.created_at,
			u.first_name || ' ' || u.last_name AS creator_name,
			(SELECT COUNT(*) FROM group_event_responses WHERE event_id = e.id AND response = 'going') AS going_count,
			(SELECT COUNT(*) FROM group_event_responses WHERE event_id = e.id AND response = 'not_going') AS not_going_count,
			(SELECT response FROM group_event_responses WHERE event_id = e.id AND user_id = ?) AS user_response
		FROM group_events e
		JOIN users u ON e.creator_id = u.id
		WHERE e.group_id = ?
		ORDER BY e.event_time DESC
	`, userID, groupID)
	if err != nil {
		http.Error(w, "Failed to retrieve events", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var events []Event
	for rows.Next() {
		var event Event
		var userResponse sql.NullString
		var eventTimeStr string
		var createdAtStr string

		err := rows.Scan(
			&event.ID, &event.GroupID, &event.CreatorID, &event.Title, &event.Description,
			&eventTimeStr, &createdAtStr, &event.CreatorName, &event.GoingCount, &event.NotGoingCount, &userResponse,
		)
		if err != nil {
			http.Error(w, "Error scanning event data", http.StatusInternalServerError)
			return
		}

		event.EventTime, _ = time.Parse(time.RFC3339, eventTimeStr)
		event.CreatedAt, _ = time.Parse(time.RFC3339, createdAtStr)

		if userResponse.Valid {
			event.UserResponse = userResponse.String
		} else {
			event.UserResponse = ""
		}

		events = append(events, event)
	}

	// Mark notifications as read
	_, err = db.Exec(`
		UPDATE group_event_notifications
		SET is_read = 1
		WHERE user_id = ? AND event_id IN (
			SELECT id FROM group_events WHERE group_id = ?
		)
	`, userID, groupID)
	if err != nil {
		// Log error but continue as this is not critical
		// ...
	}

	// Return events
	json.NewEncoder(w).Encode(events)
}

// GetEvent returns details of a specific event
func GetEvent(w http.ResponseWriter, r *http.Request) {
	// Parse event ID from URL
	vars := mux.Vars(r)
	eventID, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid event ID", http.StatusBadRequest)
		return
	}

	// Get user ID from session
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get event with additional information
	var event Event
	var groupID int
	var userResponse sql.NullString
	var eventTimeStr string
	var createdAtStr string

	err = db.QueryRow(`
		SELECT 
			e.id, e.group_id, e.creator_id, e.title, e.description, 
			e.event_time, e.created_at,
			u.first_name || ' ' || u.last_name AS creator_name,
			(SELECT COUNT(*) FROM group_event_responses WHERE event_id = e.id AND response = 'going') AS going_count,
			(SELECT COUNT(*) FROM group_event_responses WHERE event_id = e.id AND response = 'not_going') AS not_going_count,
			(SELECT response FROM group_event_responses WHERE event_id = e.id AND user_id = ?) AS user_response
		FROM group_events e
		JOIN users u ON e.creator_id = u.id
		WHERE e.id = ?
	`, userID, eventID).Scan(
		&event.ID, &groupID, &event.CreatorID, &event.Title, &event.Description,
		&eventTimeStr, &createdAtStr, &event.CreatorName, &event.GoingCount, &event.NotGoingCount, &userResponse,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Event not found", http.StatusNotFound)
		} else {
			http.Error(w, "Database error", http.StatusInternalServerError)
		}
		return
	}

	event.GroupID = groupID
	event.EventTime, _ = time.Parse(time.RFC3339, eventTimeStr)
	event.CreatedAt, _ = time.Parse(time.RFC3339, createdAtStr)

	if userResponse.Valid {
		event.UserResponse = userResponse.String
	} else {
		event.UserResponse = ""
	}

	// Check if user is a member of the group
	var isMember bool
	err = db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM group_members 
			WHERE group_id = ? AND user_id = ?
		)`, groupID, userID).Scan(&isMember)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	if !isMember {
		http.Error(w, "You must be a member of the group to view this event", http.StatusForbidden)
		return
	}

	// Get 'Going' attendees
	goingRows, err := db.Query(`
		SELECT 
			r.id, r.event_id, r.user_id, r.response, r.created_at,
			u.first_name || ' ' || u.last_name AS username
		FROM group_event_responses r
		JOIN users u ON r.user_id = u.id
		WHERE r.event_id = ? AND r.response = 'going'
	`, eventID)
	if err != nil {
		http.Error(w, "Failed to retrieve event attendees", http.StatusInternalServerError)
		return
	}
	defer goingRows.Close()

	var goingAttendees []EventResponse
	for goingRows.Next() {
		var response EventResponse
		var responseCreatedAtStr string

		err := goingRows.Scan(
			&response.ID, &response.EventID, &response.UserID, &response.Response,
			&responseCreatedAtStr, &response.Username,
		)
		if err != nil {
			http.Error(w, "Error scanning response data", http.StatusInternalServerError)
			return
		}

		response.CreatedAt, _ = time.Parse(time.RFC3339, responseCreatedAtStr)
		goingAttendees = append(goingAttendees, response)
	}

	// Get 'Not Going' attendees
	notGoingRows, err := db.Query(`
		SELECT 
			r.id, r.event_id, r.user_id, r.response, r.created_at,
			u.first_name || ' ' || u.last_name AS username
		FROM group_event_responses r
		JOIN users u ON r.user_id = u.id
		WHERE r.event_id = ? AND r.response = 'not_going'
	`, eventID)
	if err != nil {
		http.Error(w, "Failed to retrieve event declines", http.StatusInternalServerError)
		return
	}
	defer notGoingRows.Close()

	var notGoingAttendees []EventResponse
	for notGoingRows.Next() {
		var response EventResponse
		var responseCreatedAtStr string

		err := notGoingRows.Scan(
			&response.ID, &response.EventID, &response.UserID, &response.Response,
			&responseCreatedAtStr, &response.Username,
		)
		if err != nil {
			http.Error(w, "Error scanning response data", http.StatusInternalServerError)
			return
		}

		response.CreatedAt, _ = time.Parse(time.RFC3339, responseCreatedAtStr)
		notGoingAttendees = append(notGoingAttendees, response)
	}

	// Mark notification as read
	_, err = db.Exec(`
		UPDATE group_event_notifications
		SET is_read = 1
		WHERE user_id = ? AND event_id = ?
	`, userID, eventID)
	if err != nil {
		// Log error but continue as this is not critical
		// ...
	}

	// Return event with responses
	json.NewEncoder(w).Encode(map[string]interface{}{
		"event":              event,
		"going_attendees":    goingAttendees,
		"notgoing_attendees": notGoingAttendees,
	})
}

// RespondToEvent handles a user responding to an event (going/not going)
func RespondToEvent(w http.ResponseWriter, r *http.Request) {
	// Parse event ID from URL
	vars := mux.Vars(r)
	eventID, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid event ID", http.StatusBadRequest)
		return
	}

	// Get user ID from session
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Parse request body
	var request EventResponseRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate response value
	if request.Response != "going" && request.Response != "not_going" {
		http.Error(w, "Response must be 'going' or 'not_going'", http.StatusBadRequest)
		return
	}

	// Check if the event exists and get its group ID
	var groupID int
	err = db.QueryRow(`
		SELECT group_id FROM group_events WHERE id = ?
	`, eventID).Scan(&groupID)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Event not found", http.StatusNotFound)
		} else {
			http.Error(w, "Database error", http.StatusInternalServerError)
		}
		return
	}

	// Check if user is a member of the group
	var isMember bool
	err = db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM group_members 
			WHERE group_id = ? AND user_id = ?
		)`, groupID, userID).Scan(&isMember)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	if !isMember {
		http.Error(w, "You must be a member of the group to respond to this event", http.StatusForbidden)
		return
	}

	// Insert or update response
	_, err = db.Exec(`
		INSERT INTO group_event_responses (event_id, user_id, response)
		VALUES (?, ?, ?)
		ON CONFLICT(event_id, user_id) DO UPDATE SET response = excluded.response
	`, eventID, userID, request.Response)
	if err != nil {
		http.Error(w, "Failed to save response", http.StatusInternalServerError)
		return
	}

	// Get user name for notification
	var firstName, lastName string
	err = db.QueryRow(`
		SELECT first_name, last_name FROM users WHERE id = ?
	`, userID).Scan(&firstName, &lastName)
	if err != nil {
		// Continue even if there's an error here
		firstName = "A user"
		lastName = ""
	}

	fullName := firstName
	if lastName != "" {
		fullName += " " + lastName
	}

	// Get event title for notification
	var eventTitle string
	err = db.QueryRow(`
		SELECT title FROM group_events WHERE id = ?
	`, eventID).Scan(&eventTitle)
	if err != nil {
		eventTitle = "an event"
	}

	// Get event creator ID for notification
	var creatorID int
	err = db.QueryRow(`
		SELECT creator_id FROM group_events WHERE id = ?
	`, eventID).Scan(&creatorID)
	if err == nil && creatorID != userID {
		// Send notification message to the group chat as a system message
		message := fmt.Sprintf("%s is %s to \"%s\"", fullName, request.Response, eventTitle)

		// Insert as system message in group chat (assuming there's a group message system)
		_, err = db.Exec(`
			INSERT INTO group_messages (group_id, sender_id, content, message_type)
			VALUES (?, ?, ?, 'system')
		`, groupID, userID, message)
		// Ignore errors for this notification feature
	}

	// Get updated counts for the event
	var goingCount, notGoingCount int
	err = db.QueryRow(`
		SELECT 
			(SELECT COUNT(*) FROM group_event_responses WHERE event_id = ? AND response = 'going'),
			(SELECT COUNT(*) FROM group_event_responses WHERE event_id = ? AND response = 'not_going')
	`, eventID, eventID).Scan(&goingCount, &notGoingCount)
	if err != nil {
		log.Printf("Failed to get updated response counts: %v", err)
	}

	// Broadcast the response to all connected clients
	BroadcastEventUpdate(groupID, EventsWebSocketMessage{
		Type:      "event_response",
		EventID:   eventID,
		GroupID:   groupID,
		Response:  request.Response,
		UserName:  fullName,
		Timestamp: time.Now(),
		Event: &Event{
			ID:            eventID,
			GoingCount:    goingCount,
			NotGoingCount: notGoingCount,
			Title:         eventTitle,
		},
	})

	// Return success response
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Response saved successfully",
	})
}

// GetEventNotifications returns the count of unread event notifications for a user
func GetEventNotifications(w http.ResponseWriter, r *http.Request) {
	// Get user ID from session
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Count unread notifications
	var count int
	err = db.QueryRow(`
		SELECT COUNT(*) FROM group_event_notifications
		WHERE user_id = ? AND is_read = 0
	`, userID).Scan(&count)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	// Get group-specific notification counts
	rows, err := db.Query(`
		SELECT g.id, g.name, COUNT(n.id) as notification_count
		FROM groups g
		JOIN group_members gm ON g.id = gm.group_id
		JOIN group_events e ON g.id = e.group_id
		JOIN group_event_notifications n ON e.id = n.event_id
		WHERE gm.user_id = ? AND n.user_id = ? AND n.is_read = 0
		GROUP BY g.id
	`, userID, userID)

	if err != nil {
		// Log error but continue with just the total count
		log.Printf("Failed to get group notification counts: %v", err)
		json.NewEncoder(w).Encode(map[string]int{
			"count": count,
		})
		return
	}
	defer rows.Close()

	groupCounts := make(map[string]int)
	for rows.Next() {
		var groupID int
		var groupName string
		var groupCount int
		if err := rows.Scan(&groupID, &groupName, &groupCount); err != nil {
			continue
		}
		groupCounts[fmt.Sprintf("%d", groupID)] = groupCount
	}

	// Return count and group-specific counts
	json.NewEncoder(w).Encode(map[string]interface{}{
		"count":        count,
		"group_counts": groupCounts,
	})
}

// DeleteEvent deletes an event
func DeleteEvent(w http.ResponseWriter, r *http.Request) {
	// Parse event ID from URL
	vars := mux.Vars(r)
	eventID, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid event ID", http.StatusBadRequest)
		return
	}

	// Get user ID from session
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Check if the event exists and get its group ID and creator ID
	var groupID int
	var creatorID int
	var eventTitle string
	err = db.QueryRow(`
		SELECT group_id, creator_id, title FROM group_events WHERE id = ?
	`, eventID).Scan(&groupID, &creatorID, &eventTitle)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Event not found", http.StatusNotFound)
		} else {
			http.Error(w, "Database error", http.StatusInternalServerError)
		}
		return
	}

	// Check if user is the creator or an admin
	var isCreatorOrAdmin bool
	err = db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM group_members 
			WHERE group_id = ? AND user_id = ? AND (user_id = ? OR is_admin = 1)
		)
	`, groupID, userID, creatorID).Scan(&isCreatorOrAdmin)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	if !isCreatorOrAdmin {
		http.Error(w, "Only the event creator or group admin can delete this event", http.StatusForbidden)
		return
	}

	// Get user name for notification
	var firstName, lastName string
	err = db.QueryRow(`
		SELECT first_name, last_name FROM users WHERE id = ?
	`, userID).Scan(&firstName, &lastName)
	if err != nil {
		firstName = "A user"
		lastName = ""
	}
	fullName := firstName
	if lastName != "" {
		fullName += " " + lastName
	}

	// Delete the event (cascading will delete responses and notifications)
	_, err = db.Exec(`DELETE FROM group_events WHERE id = ?`, eventID)
	if err != nil {
		http.Error(w, "Failed to delete event", http.StatusInternalServerError)
		return
	}

	// Broadcast the event deletion to all connected clients
	BroadcastEventUpdate(groupID, EventsWebSocketMessage{
		Type:      "event_deleted",
		EventID:   eventID,
		GroupID:   groupID,
		UserName:  fullName,
		Timestamp: time.Now(),
		Event: &Event{
			ID:        eventID,
			Title:     eventTitle,
			CreatorID: userID,
		},
	})

	// Also broadcast a notification update so users can refresh their notification count
	// This is needed because we deleted notifications along with the event
	BroadcastEventUpdate(groupID, EventsWebSocketMessage{
		Type:      "notification_count_refresh",
		GroupID:   groupID,
		Timestamp: time.Now(),
	})

	// Return success response
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Event deleted successfully",
	})
}

// HandleEventsWebSocket handles WebSocket connections for real-time event updates
func HandleEventsWebSocket(w http.ResponseWriter, r *http.Request) {
	// Parse group ID from URL
	vars := mux.Vars(r)
	groupID, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Get user ID from session
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Check if user is a member of the group
	var isMember bool
	err = db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM group_members 
			WHERE group_id = ? AND user_id = ?
		)`, groupID, userID).Scan(&isMember)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	if !isMember {
		http.Error(w, "You must be a member of the group to access event updates", http.StatusForbidden)
		return
	}

	// Upgrade HTTP connection to WebSocket
	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return true
		},
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
	}

	log.Printf("Upgrading connection to WebSocket for group %d, user %d", groupID, userID)
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Failed to upgrade connection to WebSocket: %v", err)
		return
	}

	log.Printf("WebSocket connection established for group %d, user %d", groupID, userID)

	// Set ping/pong handlers to keep connection alive
	conn.SetPingHandler(func(string) error {
		log.Printf("Received ping from client, sending pong")
		return conn.WriteControl(websocket.PongMessage, []byte{}, time.Now().Add(10*time.Second))
	})

	conn.SetPongHandler(func(string) error {
		log.Printf("Received pong from client")
		return nil
	})

	// Register connection for this group
	eventsConnectionsMutex.Lock()
	if _, exists := eventsConnections[groupID]; !exists {
		eventsConnections[groupID] = make(map[*websocket.Conn]bool)
	}
	eventsConnections[groupID][conn] = true
	connectionCount := len(eventsConnections[groupID])
	eventsConnectionsMutex.Unlock()

	log.Printf("Added connection for group %d. Total connections for this group: %d", groupID, connectionCount)

	// Clean up connection when done
	defer func() {
		eventsConnectionsMutex.Lock()
		delete(eventsConnections[groupID], conn)
		if len(eventsConnections[groupID]) == 0 {
			delete(eventsConnections, groupID)
			log.Printf("Removed last connection for group %d", groupID)
		} else {
			log.Printf("Removed connection for group %d. Remaining connections: %d",
				groupID, len(eventsConnections[groupID]))
		}
		eventsConnectionsMutex.Unlock()
		conn.Close()
		log.Printf("WebSocket connection closed for group %d, user %d", groupID, userID)
	}()

	// Send initial notification count
	var count int
	err = db.QueryRow(`
		SELECT COUNT(*) FROM group_event_notifications
		WHERE user_id = ? AND is_read = 0 AND event_id IN (
			SELECT id FROM group_events WHERE group_id = ?
		)
	`, userID, groupID).Scan(&count)
	if err == nil && count > 0 {
		log.Printf("Sending initial notification count %d to user %d in group %d", count, userID, groupID)
		conn.WriteJSON(map[string]interface{}{
			"type":      "notification_count",
			"count":     count,
			"group_id":  groupID,
			"timestamp": time.Now(),
		})
	}

	// Send a test message to confirm connection is working
	conn.WriteJSON(map[string]interface{}{
		"type":      "connection_established",
		"message":   "WebSocket connection established successfully",
		"group_id":  groupID,
		"timestamp": time.Now(),
	})

	// Keep the connection alive and handle incoming messages
	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}
		// We don't expect any incoming messages, this is just to keep the connection alive
	}
}

// BroadcastEventUpdate sends a WebSocket message to all connected clients for a group
func BroadcastEventUpdate(groupID int, message EventsWebSocketMessage) {
	eventsConnectionsMutex.Lock()
	defer eventsConnectionsMutex.Unlock()

	log.Printf("Broadcasting event update to group %d: %+v", groupID, message)

	if connections, exists := eventsConnections[groupID]; exists {
		log.Printf("Found %d connections for group %d", len(connections), groupID)
		for conn := range connections {
			err := conn.WriteJSON(message)
			if err != nil {
				log.Printf("Error broadcasting to client: %v", err)
				conn.Close()
				delete(connections, conn)
			} else {
				log.Printf("Successfully sent message to client")
			}
		}
	} else {
		log.Printf("No active connections found for group %d", groupID)
	}
}

// BroadcastToAllGroups sends a notification to all connected WebSocket clients
func BroadcastToAllGroups(message EventsWebSocketMessage) {
	eventsConnectionsMutex.Lock()
	defer eventsConnectionsMutex.Unlock()

	log.Printf("Broadcasting message to all groups: %+v", message)
	connectionCount := 0

	// Iterate through all group connections
	for groupID, connections := range eventsConnections {
		for conn := range connections {
			err := conn.WriteJSON(message)
			if err != nil {
				log.Printf("Error broadcasting to client in group %d: %v", groupID, err)
				conn.Close()
				delete(connections, conn)
			} else {
				connectionCount++
			}
		}
	}

	log.Printf("Successfully sent message to %d connections across all groups", connectionCount)
}
