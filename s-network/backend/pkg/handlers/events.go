package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"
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
		// ...
	}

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
	eventID, err := strconv.Atoi(vars["event_id"])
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

// RespondToEvent handles user responses to events (going/not going)
func RespondToEvent(w http.ResponseWriter, r *http.Request) {
	// Parse event ID from URL
	vars := mux.Vars(r)
	eventID, err := strconv.Atoi(vars["event_id"])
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
	var req EventResponseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate response
	if req.Response != "going" && req.Response != "not_going" {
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
	`, eventID, userID, req.Response)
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
		message := fmt.Sprintf("%s is %s to \"%s\"", fullName, req.Response, eventTitle)

		// Insert as system message in group chat (assuming there's a group message system)
		_, err = db.Exec(`
			INSERT INTO group_messages (group_id, sender_id, content, message_type)
			VALUES (?, ?, ?, 'system')
		`, groupID, userID, message)
		// Ignore errors for this notification feature
	}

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

	// Return count
	json.NewEncoder(w).Encode(map[string]int{
		"count": count,
	})
}

// DeleteEvent allows the creator or an admin to delete an event
func DeleteEvent(w http.ResponseWriter, r *http.Request) {
	// Parse event ID from URL
	vars := mux.Vars(r)
	eventID, err := strconv.Atoi(vars["event_id"])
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
	err = db.QueryRow(`
		SELECT group_id, creator_id FROM group_events WHERE id = ?
	`, eventID).Scan(&groupID, &creatorID)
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

	// Delete the event (cascading will delete responses and notifications)
	_, err = db.Exec(`DELETE FROM group_events WHERE id = ?`, eventID)
	if err != nil {
		http.Error(w, "Failed to delete event", http.StatusInternalServerError)
		return
	}

	// Return success response
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Event deleted successfully",
	})
}
