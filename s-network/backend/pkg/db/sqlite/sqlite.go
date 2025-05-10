package sqlite

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite3"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/mattn/go-sqlite3"
)

// DB represents the database connection
type DB struct {
	*sql.DB
}

// New creates a new database connection
func New(dbPath string) (*DB, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		return nil, err
	}

	return &DB{db}, nil
}

// Migrate runs the database migrations
func (db *DB) Migrate(migrationPath string) error {
	driver, err := sqlite3.WithInstance(db.DB, &sqlite3.Config{})
	if err != nil {
		return fmt.Errorf("could not create migration driver: %w", err)
	}

	// Ensure path format is correct for file:// URL
	sourceURL := fmt.Sprintf("file://%s", migrationPath)
	fmt.Printf("Using migration path: %s\n", sourceURL)

	m, err := migrate.NewWithDatabaseInstance(sourceURL, "sqlite3", driver)
	if err != nil {
		return fmt.Errorf("could not create migration instance: %w", err)
	}

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return fmt.Errorf("could not run migration up: %w", err)
	}

	return nil
}

// CreateUser adds a new user to the database
func (db *DB) CreateUser(email, password, firstName, lastName, dob, avatar, nickname, aboutMe string) (int64, error) {
	query := `INSERT INTO users (email, password, first_name, last_name, date_of_birth, avatar, nickname, about_me) 
			  VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

	result, err := db.Exec(query, email, password, firstName, lastName, dob, avatar, nickname, aboutMe)
	if err != nil {
		return 0, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}

	return id, nil
}

// GetUserByEmail retrieves a user by email
func (db *DB) GetUserByEmail(email string) (map[string]interface{}, error) {
	query := `SELECT id, email, password, first_name, last_name, date_of_birth, avatar, nickname, about_me, is_public 
			  FROM users WHERE email = ?`

	row := db.QueryRow(query, email)

	var id int
	var password, firstName, lastName, dob string
	var avatar, nickname, aboutMe sql.NullString
	var isPublic bool

	err := row.Scan(&id, &email, &password, &firstName, &lastName, &dob, &avatar, &nickname, &aboutMe, &isPublic)
	if err != nil {
		return nil, err
	}

	user := map[string]interface{}{
		"id":            id,
		"email":         email,
		"password":      password,
		"first_name":    firstName,
		"last_name":     lastName,
		"date_of_birth": dob,
		"is_public":     isPublic,
	}

	if avatar.Valid {
		user["avatar"] = avatar.String
	}
	if nickname.Valid {
		user["nickname"] = nickname.String
	}
	if aboutMe.Valid {
		user["about_me"] = aboutMe.String
	}

	return user, nil
}

// GetUserById retrieves a user by ID
func (db *DB) GetUserById(id int) (map[string]interface{}, error) {
	query := `SELECT id, email, password, first_name, last_name, date_of_birth, avatar, nickname, about_me, is_public 
			  FROM users WHERE id = ?`

	row := db.QueryRow(query, id)

	var email, password, firstName, lastName, dob string
	var avatar, nickname, aboutMe sql.NullString
	var isPublic bool

	err := row.Scan(&id, &email, &password, &firstName, &lastName, &dob, &avatar, &nickname, &aboutMe, &isPublic)
	if err != nil {
		return nil, err
	}

	user := map[string]interface{}{
		"id":            id,
		"email":         email,
		"password":      password,
		"first_name":    firstName,
		"last_name":     lastName,
		"date_of_birth": dob,
		"is_public":     isPublic,
	}

	if avatar.Valid {
		user["avatar"] = avatar.String
	}
	if nickname.Valid {
		user["nickname"] = nickname.String
	}
	if aboutMe.Valid {
		user["about_me"] = aboutMe.String
	}

	return user, nil
}

// SaveSession creates a new session for a user
func (db *DB) SaveSession(sessionID string, userID int, data string, expiresAt string) error {
	query := `INSERT INTO sessions (id, user_id, data, expires_at) 
			  VALUES (?, ?, ?, ?)`

	_, err := db.Exec(query, sessionID, userID, data, expiresAt)
	return err
}

// GetSession retrieves a session by ID
func (db *DB) GetSession(sessionID string) (map[string]interface{}, error) {
	query := `SELECT id, user_id, data, created_at, expires_at 
			  FROM sessions WHERE id = ? AND expires_at > datetime('now')`

	row := db.QueryRow(query, sessionID)

	var id string
	var userID int
	var data, createdAt, expiresAt string

	err := row.Scan(&id, &userID, &data, &createdAt, &expiresAt)
	if err != nil {
		return nil, err
	}

	session := map[string]interface{}{
		"id":         id,
		"user_id":    userID,
		"data":       data,
		"created_at": createdAt,
		"expires_at": expiresAt,
	}

	return session, nil
}

// DeleteSession removes a session
func (db *DB) DeleteSession(sessionID string) error {
	query := `DELETE FROM sessions WHERE id = ?`

	_, err := db.Exec(query, sessionID)
	return err
}

// CreateAuthToken creates a token for password reset or email verification
func (db *DB) CreateAuthToken(tokenID string, userID int, tokenType string, expiresAt string) error {
	query := `INSERT INTO auth_tokens (id, user_id, token_type, expires_at) 
			  VALUES (?, ?, ?, ?)`

	_, err := db.Exec(query, tokenID, userID, tokenType, expiresAt)
	return err
}

// GetAuthToken retrieves a token by ID
func (db *DB) GetAuthToken(tokenID string) (map[string]interface{}, error) {
	query := `SELECT id, user_id, token_type, created_at, expires_at 
			  FROM auth_tokens WHERE id = ? AND expires_at > datetime('now')`

	row := db.QueryRow(query, tokenID)

	var id, tokenType, createdAt, expiresAt string
	var userID int

	err := row.Scan(&id, &userID, &tokenType, &createdAt, &expiresAt)
	if err != nil {
		return nil, err
	}

	token := map[string]interface{}{
		"id":         id,
		"user_id":    userID,
		"token_type": tokenType,
		"created_at": createdAt,
		"expires_at": expiresAt,
	}

	return token, nil
}

// DeleteAuthToken removes a token
func (db *DB) DeleteAuthToken(tokenID string) error {
	query := `DELETE FROM auth_tokens WHERE id = ?`

	_, err := db.Exec(query, tokenID)
	return err
}

// UpdateUser updates user information in the database
func (db *DB) UpdateUser(userID int, data map[string]interface{}) error {
	// Start building query
	query := "UPDATE users SET "

	// Prepare query parts and arguments
	var parts []string
	var args []interface{}

	// Add each field to be updated
	if firstName, ok := data["first_name"]; ok {
		parts = append(parts, "first_name = ?")
		args = append(args, firstName)
	}

	if lastName, ok := data["last_name"]; ok {
		parts = append(parts, "last_name = ?")
		args = append(args, lastName)
	}

	if nickname, ok := data["nickname"]; ok {
		parts = append(parts, "nickname = ?")
		args = append(args, nickname)
	}

	if aboutMe, ok := data["about_me"]; ok {
		parts = append(parts, "about_me = ?")
		args = append(args, aboutMe)
	}

	if avatar, ok := data["avatar"]; ok {
		parts = append(parts, "avatar = ?")
		args = append(args, avatar)
	}

	if isPublic, ok := data["is_public"]; ok {
		parts = append(parts, "is_public = ?")
		args = append(args, isPublic)
	}

	// If no fields to update, return
	if len(parts) == 0 {
		return nil
	}

	// Complete the query
	query += fmt.Sprintf("%s WHERE id = ?", strings.Join(parts, ", "))
	args = append(args, userID)

	// Execute the query
	_, err := db.Exec(query, args...)
	return err
}

// GetUserConversations retrieves all conversations for a specific user
func (db *DB) GetUserConversations(userID int) ([]map[string]interface{}, error) {
	query := `
		SELECT c.id, c.name, c.created_at, c.updated_at, c.is_public 
		FROM chat_conversations c
		JOIN chat_participants p ON c.id = p.conversation_id
		WHERE p.user_id = ?
		OR c.is_public = 1
		ORDER BY c.updated_at DESC
	`

	rows, err := db.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var conversations []map[string]interface{}
	for rows.Next() {
		var id int64
		var name, createdAt, updatedAt string
		var isPublic bool

		if err := rows.Scan(&id, &name, &createdAt, &updatedAt, &isPublic); err != nil {
			return nil, err
		}

		conversation := map[string]interface{}{
			"id":         id,
			"name":       name,
			"created_at": createdAt,
			"updated_at": updatedAt,
			"is_public":  isPublic,
		}
		conversations = append(conversations, conversation)
	}

	return conversations, nil
}

// GetChatMessages retrieves all messages for a specific conversation
func (db *DB) GetChatMessages(conversationID int64) ([]map[string]interface{}, error) {
	query := `
		SELECT m.id, m.content, m.created_at, m.sender_id, u.first_name, u.email
		FROM chat_messages m
		JOIN users u ON m.sender_id = u.id
		WHERE m.conversation_id = ?
		ORDER BY m.created_at ASC
	`

	rows, err := db.Query(query, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []map[string]interface{}
	for rows.Next() {
		var id int64
		var content, createdAt, firstName, email string
		var senderID int

		if err := rows.Scan(&id, &content, &createdAt, &senderID, &firstName, &email); err != nil {
			return nil, err
		}

		message := map[string]interface{}{
			"id":         id,
			"content":    content,
			"created_at": createdAt,
			"sender_id":  senderID,
			"first_name": firstName,
			"email":      email,
		}
		messages = append(messages, message)
	}

	return messages, nil
}

// GetOrCreateConversation gets an existing conversation between two users or creates a new one
func (db *DB) GetOrCreateConversation(user1ID, user2ID int) (int64, error) {
	// First try to find existing conversation
	query := `
		SELECT c.id 
		FROM chat_conversations c
		JOIN chat_participants p1 ON c.id = p1.conversation_id
		JOIN chat_participants p2 ON c.id = p2.conversation_id
		WHERE p1.user_id = ? AND p2.user_id = ? AND c.is_public = 0
		LIMIT 1
	`

	var conversationID int64
	err := db.QueryRow(query, user1ID, user2ID).Scan(&conversationID)
	if err == nil {
		// Found existing conversation
		return conversationID, nil
	} else if err != sql.ErrNoRows {
		// Database error
		return 0, err
	}

	// No existing conversation found, create a new one
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}

	// Insert new conversation
	createQuery := `INSERT INTO chat_conversations (name, updated_at) VALUES (?, datetime('now'))`
	result, err := tx.Exec(createQuery, fmt.Sprintf("Chat between %d and %d", user1ID, user2ID))
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	newConversationID, err := result.LastInsertId()
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	// Add participants
	_, err = tx.Exec(`INSERT INTO chat_participants (conversation_id, user_id) VALUES (?, ?)`, newConversationID, user1ID)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	_, err = tx.Exec(`INSERT INTO chat_participants (conversation_id, user_id) VALUES (?, ?)`, newConversationID, user2ID)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return newConversationID, nil
}

// SaveChatMessage saves a message to the database
func (db *DB) SaveChatMessage(conversationID int64, senderID int, content string) error {
	query := `
		INSERT INTO chat_messages (conversation_id, sender_id, content)
		VALUES (?, ?, ?)
	`

	_, err := db.Exec(query, conversationID, senderID, content)
	if err != nil {
		return err
	}

	// Update conversation's last updated time
	_, err = db.Exec(`UPDATE chat_conversations SET updated_at = datetime('now') WHERE id = ?`, conversationID)
	return err
}
