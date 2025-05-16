package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"
)

// Group represents a group entity

type Group struct {
	ID                   int       `json:"id"`
	Title                string    `json:"title"`
	Description          string    `json:"description"`
	CreatorID            int       `json:"creator_id"`
	CreatedAt            time.Time `json:"created_at"`
	MemberCount          int       `json:"member_count"`
	RequireAdminApproval bool      `json:"require_admin_approval,omitempty"`
}

// GroupMember represents a group member
type GroupMember struct {
	ID       int       `json:"id"`
	GroupID  int       `json:"group_id"`
	UserID   int       `json:"user_id"`
	IsAdmin  bool      `json:"is_admin"`
	JoinedAt time.Time `json:"joined_at"`
	Username string    `json:"username,omitempty"`
}

// GroupInvitation represents an invitation to join a group
type GroupInvitation struct {
	ID          int       `json:"id"`
	GroupID     int       `json:"group_id"`
	UserID      int       `json:"user_id"`
	InviterID   int       `json:"inviter_id"`
	InvitedAt   time.Time `json:"invited_at"`
	Status      string    `json:"status"`
	GroupName   string    `json:"group_name,omitempty"`
	InviterName string    `json:"inviter_name,omitempty"`
}

// GroupJoinRequest represents a request to join a group
type GroupJoinRequest struct {
	ID          int       `json:"id"`
	GroupID     int       `json:"group_id"`
	UserID      int       `json:"user_id"`
	RequestedAt time.Time `json:"requested_at"`
	Status      string    `json:"status"`
	GroupName   string    `json:"group_name,omitempty"`
	Username    string    `json:"username,omitempty"`
}

// CreateGroupRequest is the request body for creating a group
type CreateGroupRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// InviteToGroupRequest is the request body for inviting a user to a group
type InviteToGroupRequest struct {
	UserID int `json:"user_id"`
}

// CreateGroup handles the creation of a new group
func CreateGroup(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Parse request body
	var req CreateGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate request
	if req.Title == "" {
		http.Error(w, "Group title is required", http.StatusBadRequest)
		return
	}

	// Create group in database
	result, err := db.Exec(
		"INSERT INTO groups (title, description, creator_id, require_admin_approval) VALUES (?, ?, ?, ?)",
		req.Title, req.Description, userID, true,
	)
	if err != nil {
		log.Printf("Failed to create group: %v", err)
		http.Error(w, "Failed to create group", http.StatusInternalServerError)
		return
	}

	// Get the ID of the inserted group
	groupID, err := result.LastInsertId()
	if err != nil {
		log.Printf("Failed to get last insert ID: %v", err)
		http.Error(w, "Failed to create group", http.StatusInternalServerError)
		return
	}

	// Add creator as an admin member
	_, err = db.Exec(
		"INSERT INTO group_members (group_id, user_id, is_admin) VALUES (?, ?, ?)",
		groupID, userID, true,
	)
	if err != nil {
		log.Printf("Failed to add creator as member: %v", err)
		http.Error(w, "Failed to create group", http.StatusInternalServerError)
		return
	}

	// Return the created group
	group := Group{
		ID:          int(groupID),
		Title:       req.Title,
		Description: req.Description,
		CreatorID:   userID,
		CreatedAt:   time.Now(),
		MemberCount: 1,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(group)
}

// GetGroups returns all groups
func GetGroups(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	_, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get groups from database with member count
	rows, err := db.Query(`
		SELECT g.id, g.title, g.description, g.creator_id, g.created_at, 
		       COUNT(gm.id) as member_count
		FROM groups g
		LEFT JOIN group_members gm ON g.id = gm.group_id
		GROUP BY g.id
		ORDER BY g.created_at DESC
	`)
	if err != nil {
		log.Printf("Failed to get groups: %v", err)
		// Return empty array instead of error
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]Group{})
		return
	}
	defer rows.Close()

	var groups []Group
	for rows.Next() {
		var group Group
		var createdAt string
		if err := rows.Scan(&group.ID, &group.Title, &group.Description,
			&group.CreatorID, &createdAt, &group.MemberCount); err != nil {
			log.Printf("Failed to scan group row: %v", err)
			continue
		}

		// Parse created_at
		t, err := time.Parse("2006-01-02 15:04:05", createdAt)
		if err != nil {
			log.Printf("Failed to parse timestamp: %v", err)
			t = time.Now()
		}
		group.CreatedAt = t

		groups = append(groups, group)
	}

	// If groups is nil, initialize it as an empty slice
	if groups == nil {
		groups = []Group{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(groups)
}

// GetGroup returns details of a specific group
func GetGroup(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get group ID from URL parameters
	vars := mux.Vars(r)
	groupIDStr := vars["id"]
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Get group from database
	var group Group
	var createdAt string
	var requireAdminApproval bool
	err = db.QueryRow(`
		SELECT g.id, g.title, g.description, g.creator_id, g.created_at, 
		       COUNT(gm.id) as member_count, g.require_admin_approval
		FROM groups g
		LEFT JOIN group_members gm ON g.id = gm.group_id
		WHERE g.id = ?
		GROUP BY g.id
	`, groupID).Scan(&group.ID, &group.Title, &group.Description,
		&group.CreatorID, &createdAt, &group.MemberCount, &requireAdminApproval)

	if err != nil {
		log.Printf("Failed to get group: %v", err)
		http.Error(w, "Group not found", http.StatusNotFound)
		return
	}

	// Parse created_at
	t, err := time.Parse("2006-01-02 15:04:05", createdAt)
	if err != nil {
		log.Printf("Failed to parse timestamp: %v", err)
		t = time.Now()
	}
	group.CreatedAt = t
	group.RequireAdminApproval = requireAdminApproval

	// Get creator username
	var creatorUsername string
	var creatorFirstName, creatorLastName string
	var creatorNickname sql.NullString
	err = db.QueryRow(`
		SELECT first_name, last_name, nickname
		FROM users
		WHERE id = ?
	`, group.CreatorID).Scan(&creatorFirstName, &creatorLastName, &creatorNickname)

	if err != nil {
		log.Printf("Failed to get creator info: %v", err)
		creatorUsername = "Unknown"
	} else {
		if creatorNickname.Valid && creatorNickname.String != "" {
			creatorUsername = creatorNickname.String
		} else {
			creatorUsername = creatorFirstName + " " + creatorLastName
		}
	}

	// Check if the user is a member of the group
	var isMember bool
	var isAdmin bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ?),
		       EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ? AND is_admin = TRUE)
	`, groupID, userID, groupID, userID).Scan(&isMember, &isAdmin)

	if err != nil {
		log.Printf("Failed to check membership: %v", err)
		http.Error(w, "Failed to get group details", http.StatusInternalServerError)
		return
	}

	// Prepare response
	response := struct {
		Group           Group  `json:"group"`
		CreatorUsername string `json:"creator_username"`
		IsMember        bool   `json:"is_member"`
		IsAdmin         bool   `json:"is_admin"`
	}{
		Group:           group,
		CreatorUsername: creatorUsername,
		IsMember:        isMember,
		IsAdmin:         isAdmin,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// InviteToGroup handles inviting a user to a group
func InviteToGroup(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	inviterID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get group ID from URL parameters
	vars := mux.Vars(r)
	groupIDStr := vars["id"]
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Parse request body
	var req InviteToGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Check if the inviter is a member of the group
	var isMember bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ?)
	`, groupID, inviterID).Scan(&isMember)

	if err != nil || !isMember {
		http.Error(w, "You are not authorized to invite users to this group", http.StatusForbidden)
		return
	}

	// Check if the inviter is an admin
	var isAdmin bool
	err = db.QueryRow(`
		SELECT is_admin FROM group_members WHERE group_id = ? AND user_id = ?
	`, groupID, inviterID).Scan(&isAdmin)

	if err != nil {
		log.Printf("Failed to check admin status: %v", err)
		http.Error(w, "Failed to invite user", http.StatusInternalServerError)
		return
	}

	// Check if the group requires admin approval for invitations
	var requireAdminApproval bool
	err = db.QueryRow(`
		SELECT require_admin_approval FROM groups WHERE id = ?
	`, groupID).Scan(&requireAdminApproval)

	if err != nil {
		log.Printf("Failed to check group settings: %v", err)
		http.Error(w, "Failed to invite user", http.StatusInternalServerError)
		return
	}

	// Check if the user is already a member of the group
	var isMemberAlready bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ?)
	`, groupID, req.UserID).Scan(&isMemberAlready)

	if err != nil {
		log.Printf("Failed to check membership: %v", err)
		http.Error(w, "Failed to invite user", http.StatusInternalServerError)
		return
	}

	if isMemberAlready {
		http.Error(w, "User is already a member of this group", http.StatusBadRequest)
		return
	}

	// Check if the user already has a pending invitation
	var invitationExists bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_invitations WHERE group_id = ? AND user_id = ? AND status = 'pending')
	`, groupID, req.UserID).Scan(&invitationExists)

	if err != nil {
		log.Printf("Failed to check invitation: %v", err)
		http.Error(w, "Failed to invite user", http.StatusInternalServerError)
		return
	}

	if invitationExists {
		http.Error(w, "User has already been invited to this group", http.StatusBadRequest)
		return
	}

	// Determine if the invitation is pre-approved
	// If the inviter is an admin, set status to 'pending'
	// Otherwise, set status to 'pending_admin_approval' regardless of requireAdminApproval setting
	var invitationStatus string
	if isAdmin {
		invitationStatus = "pending" // Admin invitations are auto-approved
	} else {
		invitationStatus = "pending_admin_approval" // Regular member invitations need admin approval
	}

	// Create invitation
	_, err = db.Exec(
		"INSERT INTO group_invitations (group_id, user_id, inviter_id, status) VALUES (?, ?, ?, ?)",
		groupID, req.UserID, inviterID, invitationStatus,
	)
	if err != nil {
		log.Printf("Failed to create invitation: %v", err)
		http.Error(w, "Failed to invite user", http.StatusInternalServerError)
		return
	}

	// Send a notification if the invitation status is 'pending'
	if invitationStatus == "pending" {
		// Get the group and inviter info to include in notification
		var groupName string
		var inviterName string

		// Get group name
		err = db.QueryRow("SELECT title FROM groups WHERE id = ?", groupID).Scan(&groupName)
		if err != nil {
			log.Printf("Failed to get group title: %v", err)
			groupName = "Unknown Group"
		}

		// Get inviter name
		var firstName, lastName string
		var nickname sql.NullString
		err = db.QueryRow("SELECT first_name, last_name, nickname FROM users WHERE id = ?", inviterID).Scan(&firstName, &lastName, &nickname)
		if err != nil {
			log.Printf("Failed to get inviter name: %v", err)
			inviterName = "Unknown User"
		} else {
			if nickname.Valid && nickname.String != "" {
				inviterName = nickname.String
			} else {
				inviterName = firstName + " " + lastName
			}
		}

		// Create invitation notification content
		invitationData := map[string]interface{}{
			"group_id":     groupID,
			"group_name":   groupName,
			"inviter_id":   inviterID,
			"inviter_name": inviterName,
			"invited_at":   time.Now(),
		}

		// Send the notification
		SendInvitationNotification(req.UserID, invitationData)
	} else if invitationStatus == "pending_admin_approval" {
		// If the invitation needs admin approval, notify admins
		// Get all admin IDs for this group
		rows, err := db.Query(`
			SELECT user_id FROM group_members 
			WHERE group_id = ? AND is_admin = TRUE
		`, groupID)

		if err != nil {
			log.Printf("Failed to get group admins: %v", err)
		} else {
			defer rows.Close()

			var adminIDs []int
			for rows.Next() {
				var adminID int
				if err := rows.Scan(&adminID); err == nil {
					adminIDs = append(adminIDs, adminID)
				}
			}

			if len(adminIDs) > 0 {
				// Get invited user info
				var invitedFirstName, invitedLastName string
				var invitedNickname sql.NullString

				err = db.QueryRow(`
					SELECT first_name, last_name, nickname FROM users WHERE id = ?
				`, req.UserID).Scan(&invitedFirstName, &invitedLastName, &invitedNickname)

				var invitedName string
				if err != nil {
					invitedName = "Unknown User"
				} else {
					if invitedNickname.Valid && invitedNickname.String != "" {
						invitedName = invitedNickname.String
					} else {
						invitedName = invitedFirstName + " " + invitedLastName
					}
				}

				// Get inviter name
				var inviterFirstName, inviterLastName string
				var inviterNickname sql.NullString

				err = db.QueryRow(`
					SELECT first_name, last_name, nickname FROM users WHERE id = ?
				`, inviterID).Scan(&inviterFirstName, &inviterLastName, &inviterNickname)

				var inviterName string
				if err != nil {
					inviterName = "Unknown User"
				} else {
					if inviterNickname.Valid && inviterNickname.String != "" {
						inviterName = inviterNickname.String
					} else {
						inviterName = inviterFirstName + " " + inviterLastName
					}
				}

				// Create update data
				updateData := map[string]interface{}{
					"action":            "new_invitation",
					"invited_user_id":   req.UserID,
					"invited_user_name": invitedName,
					"inviter_id":        inviterID,
					"inviter_name":      inviterName,
				}

				// Send notification to all admins
				SendInvitationUpdateNotification(groupID, adminIDs, updateData)
			}
		}
	}

	// Prepare response message
	responseMsg := "Invitation sent successfully"
	if invitationStatus == "pending_admin_approval" {
		responseMsg = "Invitation sent and awaiting admin approval"
	}

	w.WriteHeader(http.StatusCreated)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": responseMsg})
}

// RespondToInvitation handles accepting or declining a group invitation
func RespondToInvitation(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get invitation ID from URL parameters
	vars := mux.Vars(r)
	invitationIDStr := vars["id"]
	invitationID, err := strconv.Atoi(invitationIDStr)
	if err != nil {
		http.Error(w, "Invalid invitation ID", http.StatusBadRequest)
		return
	}

	statusStr := vars["status"]
	if statusStr != "accept" && statusStr != "decline" {
		http.Error(w, "Invalid status. Must be 'accept' or 'decline'", http.StatusBadRequest)
		return
	}

	// Verify invitation belongs to the user
	var invitation GroupInvitation
	var groupID int
	var invitedAt string
	err = db.QueryRow(`
		SELECT id, group_id, user_id, inviter_id, invited_at, status
		FROM group_invitations 
		WHERE id = ? AND user_id = ?
	`, invitationID, userID).Scan(
		&invitation.ID, &groupID, &invitation.UserID,
		&invitation.InviterID, &invitedAt, &invitation.Status,
	)

	if err != nil {
		http.Error(w, "Invitation not found or not authorized", http.StatusNotFound)
		return
	}

	// Check if invitation is in a valid state to be acted upon
	if invitation.Status != "pending" {
		if invitation.Status == "pending_admin_approval" {
			http.Error(w, "This invitation is awaiting admin approval", http.StatusBadRequest)
		} else if invitation.Status == "declined_by_admin" {
			http.Error(w, "This invitation was declined by an admin", http.StatusBadRequest)
		} else {
			http.Error(w, "Invitation has already been processed", http.StatusBadRequest)
		}
		return
	}

	// Update invitation status
	newStatus := "accepted"
	if statusStr == "decline" {
		newStatus = "declined"
	}

	_, err = db.Exec(
		"UPDATE group_invitations SET status = ? WHERE id = ?",
		newStatus, invitationID,
	)
	if err != nil {
		log.Printf("Failed to update invitation: %v", err)
		http.Error(w, "Failed to process invitation", http.StatusInternalServerError)
		return
	}

	// If accepted, add user to group
	if statusStr == "accept" {
		_, err = db.Exec(
			"INSERT INTO group_members (group_id, user_id, is_admin) VALUES (?, ?, FALSE)",
			groupID, userID,
		)
		if err != nil {
			log.Printf("Failed to add user to group: %v", err)
			http.Error(w, "Failed to join group", http.StatusInternalServerError)
			return
		}
	}

	// Get user info for notification
	var userFirstName, userLastName string
	var userNickname sql.NullString

	err = db.QueryRow(`
		SELECT first_name, last_name, nickname FROM users WHERE id = ?
	`, userID).Scan(&userFirstName, &userLastName, &userNickname)

	var userName string
	if err != nil {
		userName = "Unknown User"
	} else {
		if userNickname.Valid && userNickname.String != "" {
			userName = userNickname.String
		} else {
			userName = userFirstName + " " + userLastName
		}
	}

	// Get group name
	var groupName string
	err = db.QueryRow("SELECT title FROM groups WHERE id = ?", groupID).Scan(&groupName)
	if err != nil {
		groupName = "Unknown Group"
	}

	// Get all admin IDs for this group
	rows, err := db.Query(`
		SELECT user_id FROM group_members 
		WHERE group_id = ? AND is_admin = TRUE
	`, groupID)

	if err == nil {
		defer rows.Close()

		var adminIDs []int
		for rows.Next() {
			var adminID int
			if err := rows.Scan(&adminID); err == nil {
				adminIDs = append(adminIDs, adminID)
			}
		}

		if len(adminIDs) > 0 {
			// Create update data
			updateData := map[string]interface{}{
				"action":        statusStr + "ed",
				"invitation_id": invitationID,
				"user_id":       userID,
				"user_name":     userName,
				"message":       userName + " has " + statusStr + "ed the invitation to join " + groupName,
			}

			// Send notification to all admins
			SendInvitationUpdateNotification(groupID, adminIDs, updateData)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Invitation " + newStatus + " successfully"})
}

// GetGroupMembers returns all members of a group
func GetGroupMembers(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get group ID from URL parameters
	vars := mux.Vars(r)
	groupIDStr := vars["id"]
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Check if the user is a member of the group
	var isMember bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ?)
	`, groupID, userID).Scan(&isMember)

	if err != nil {
		log.Printf("Failed to check membership: %v", err)
		// Return empty array instead of error
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]GroupMember{})
		return
	}

	if !isMember {
		http.Error(w, "You are not a member of this group", http.StatusForbidden)
		return
	}

	// Get the group creator ID
	var creatorID int
	err = db.QueryRow(`
		SELECT creator_id FROM groups WHERE id = ?
	`, groupID).Scan(&creatorID)

	if err != nil {
		log.Printf("Failed to get group creator: %v", err)
		// Continue without creator info
		creatorID = 0
	}

	// Define a response type that includes member information
	type MemberResponse struct {
		GroupMember
		Role      string `json:"role"` // "creator", "admin", or "member"
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	}

	// Get members from database
	rows, err := db.Query(`
		SELECT gm.id, gm.group_id, gm.user_id, gm.is_admin, gm.joined_at,
		       COALESCE(u.nickname, u.first_name || ' ' || u.last_name) as username,
		       u.first_name, u.last_name
		FROM group_members gm
		JOIN users u ON gm.user_id = u.id
		WHERE gm.group_id = ?
		ORDER BY gm.is_admin DESC, gm.joined_at ASC
	`, groupID)
	if err != nil {
		log.Printf("Failed to get group members: %v", err)
		// Return empty array instead of error
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]GroupMember{})
		return
	}
	defer rows.Close()

	var members []MemberResponse
	for rows.Next() {
		var member GroupMember
		var joinedAt string
		var firstName, lastName string
		if err := rows.Scan(
			&member.ID, &member.GroupID, &member.UserID,
			&member.IsAdmin, &joinedAt, &member.Username,
			&firstName, &lastName,
		); err != nil {
			log.Printf("Failed to scan member row: %v", err)
			continue
		}

		// Parse joined_at
		t, err := time.Parse("2006-01-02 15:04:05", joinedAt)
		if err != nil {
			log.Printf("Failed to parse timestamp: %v", err)
			t = time.Now()
		}
		member.JoinedAt = t

		// Determine role
		role := "member"
		if member.UserID == creatorID {
			role = "creator"
		} else if member.IsAdmin {
			role = "admin"
		}

		members = append(members, MemberResponse{
			GroupMember: member,
			Role:        role,
			FirstName:   firstName,
			LastName:    lastName,
		})
	}

	// If members is nil, initialize it as an empty slice
	if members == nil {
		members = []MemberResponse{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(members)
}

// GetUserInvitations returns all pending invitations for the current user
func GetUserInvitations(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get invitations from database - only show invitations that are "pending" (ready for user to accept)
	// Don't show invitations that are pending_admin_approval
	rows, err := db.Query(`
		SELECT gi.id, gi.group_id, gi.user_id, gi.inviter_id, gi.invited_at, gi.status,
		       g.title as group_name,
		       COALESCE(u.nickname, u.first_name || ' ' || u.last_name) as inviter_name
		FROM group_invitations gi
		JOIN groups g ON gi.group_id = g.id
		JOIN users u ON gi.inviter_id = u.id
		WHERE gi.user_id = ? AND gi.status = 'pending'
		ORDER BY gi.invited_at DESC
	`, userID)
	if err != nil {
		log.Printf("Failed to get invitations: %v", err)
		// Return empty array instead of error
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]GroupInvitation{})
		return
	}
	defer rows.Close()

	var invitations []GroupInvitation
	for rows.Next() {
		var invitation GroupInvitation
		var invitedAt string
		if err := rows.Scan(
			&invitation.ID, &invitation.GroupID, &invitation.UserID,
			&invitation.InviterID, &invitedAt, &invitation.Status,
			&invitation.GroupName, &invitation.InviterName,
		); err != nil {
			log.Printf("Failed to scan invitation row: %v", err)
			continue
		}

		// Parse invited_at
		t, err := time.Parse("2006-01-02 15:04:05", invitedAt)
		if err != nil {
			log.Printf("Failed to parse timestamp: %v", err)
			t = time.Now()
		}
		invitation.InvitedAt = t

		invitations = append(invitations, invitation)
	}

	// If invitations is nil, initialize it as an empty slice
	if invitations == nil {
		invitations = []GroupInvitation{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(invitations)
}

// LeaveGroup handles a user leaving a group
func LeaveGroup(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get group ID from URL parameters
	vars := mux.Vars(r)
	groupIDStr := vars["id"]
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Check if the user is a member of the group
	var isMember bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ?)
	`, groupID, userID).Scan(&isMember)

	if err != nil {
		log.Printf("Failed to check membership: %v", err)
		http.Error(w, "Failed to leave group", http.StatusInternalServerError)
		return
	}

	if !isMember {
		http.Error(w, "You are not a member of this group", http.StatusBadRequest)
		return
	}

	// Check if the user is the only admin
	var isOnlyAdmin bool
	err = db.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM group_members 
			WHERE group_id = ? AND user_id = ? AND is_admin = TRUE
		) AND (
			SELECT COUNT(*) FROM group_members 
			WHERE group_id = ? AND is_admin = TRUE
		) = 1
	`, groupID, userID, groupID).Scan(&isOnlyAdmin)

	if err != nil {
		log.Printf("Failed to check admin status: %v", err)
		http.Error(w, "Failed to leave group", http.StatusInternalServerError)
		return
	}

	if isOnlyAdmin {
		http.Error(w, "You are the only admin of this group. Please promote another member to admin first", http.StatusBadRequest)
		return
	}

	// Remove user from group
	_, err = db.Exec(
		"DELETE FROM group_members WHERE group_id = ? AND user_id = ?",
		groupID, userID,
	)
	if err != nil {
		log.Printf("Failed to remove user from group: %v", err)
		http.Error(w, "Failed to leave group", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Successfully left the group"})
}

// GetAvailableUsers returns users that can be invited to a group
func GetAvailableUsers(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get group ID from URL parameters
	vars := mux.Vars(r)
	groupIDStr := vars["id"]
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Verify the user is a member of the group (not just admin)
	var isMember bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ?)
	`, groupID, userID).Scan(&isMember)

	if err != nil || !isMember {
		http.Error(w, "You are not authorized to invite members to this group", http.StatusForbidden)
		return
	}

	// Get users that are not members of the group and not already invited
	rows, err := db.Query(`
		SELECT u.id, u.email, u.first_name, u.last_name, u.nickname
		FROM users u
		WHERE u.id NOT IN (
			SELECT user_id FROM group_members WHERE group_id = ?
		) AND u.id NOT IN (
			SELECT user_id FROM group_invitations WHERE group_id = ? AND status = 'pending'
		) AND u.id != ?
		ORDER BY u.first_name, u.last_name
	`, groupID, groupID, userID)
	if err != nil {
		log.Printf("Failed to get available users: %v", err)
		// Return empty array instead of error
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]map[string]interface{}{})
		return
	}
	defer rows.Close()

	var users []map[string]interface{}
	for rows.Next() {
		var id int
		var email, firstName, lastName string
		var nickname sql.NullString
		if err := rows.Scan(&id, &email, &firstName, &lastName, &nickname); err != nil {
			log.Printf("Failed to scan user row: %v", err)
			continue
		}

		user := map[string]interface{}{
			"id":         id,
			"email":      email,
			"first_name": firstName,
			"last_name":  lastName,
		}

		if nickname.Valid {
			user["nickname"] = nickname.String
		}

		users = append(users, user)
	}

	// If users is nil, initialize it as an empty slice
	if users == nil {
		users = []map[string]interface{}{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(users)
}

// GetGroupPendingAdminInvitations returns all invitations for a group that need admin approval
func GetGroupPendingAdminInvitations(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get group ID from URL parameters
	vars := mux.Vars(r)
	groupIDStr := vars["id"]
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Verify the user is an admin of the group
	var isAdmin bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ? AND is_admin = TRUE)
	`, groupID, userID).Scan(&isAdmin)

	if err != nil || !isAdmin {
		http.Error(w, "You are not authorized to view pending admin invitations for this group", http.StatusForbidden)
		return
	}

	// Get invitations that need admin approval from database
	rows, err := db.Query(`
		SELECT gi.id, gi.group_id, gi.user_id, gi.inviter_id, gi.invited_at, gi.status,
		       COALESCE(u_invited.nickname, u_invited.first_name || ' ' || u_invited.last_name) as invited_username,
		       COALESCE(u_inviter.nickname, u_inviter.first_name || ' ' || u_inviter.last_name) as inviter_name,
		       u_invited.first_name as invited_first_name, u_invited.last_name as invited_last_name,
		       u_inviter.first_name as inviter_first_name, u_inviter.last_name as inviter_last_name
		FROM group_invitations gi
		JOIN users u_invited ON gi.user_id = u_invited.id
		JOIN users u_inviter ON gi.inviter_id = u_inviter.id
		WHERE gi.group_id = ? AND gi.status = 'pending_admin_approval'
		ORDER BY gi.invited_at DESC
	`, groupID)
	if err != nil {
		log.Printf("Failed to get admin pending invitations: %v", err)
		// Return empty array instead of error
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]map[string]interface{}{})
		return
	}
	defer rows.Close()

	var invitations []map[string]interface{}
	for rows.Next() {
		var invitation GroupInvitation
		var invitedAt string
		var invitedUsername, inviterName string
		var invitedFirstName, invitedLastName, inviterFirstName, inviterLastName string

		if err := rows.Scan(
			&invitation.ID, &invitation.GroupID, &invitation.UserID,
			&invitation.InviterID, &invitedAt, &invitation.Status,
			&invitedUsername, &inviterName,
			&invitedFirstName, &invitedLastName,
			&inviterFirstName, &inviterLastName,
		); err != nil {
			log.Printf("Failed to scan invitation row: %v", err)
			continue
		}

		// Parse invited_at
		t, err := time.Parse("2006-01-02 15:04:05", invitedAt)
		if err != nil {
			log.Printf("Failed to parse timestamp: %v", err)
			t = time.Now()
		}
		invitation.InvitedAt = t

		// Create a map with all the data
		invitationData := map[string]interface{}{
			"id":                 invitation.ID,
			"group_id":           invitation.GroupID,
			"user_id":            invitation.UserID,
			"invited_username":   invitedUsername,
			"invited_first_name": invitedFirstName,
			"invited_last_name":  invitedLastName,
			"inviter_id":         invitation.InviterID,
			"inviter_name":       inviterName,
			"inviter_first_name": inviterFirstName,
			"inviter_last_name":  inviterLastName,
			"invited_at":         invitation.InvitedAt,
			"status":             invitation.Status,
		}

		invitations = append(invitations, invitationData)
	}

	// If invitations is nil, initialize it as an empty slice
	if invitations == nil {
		invitations = []map[string]interface{}{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(invitations)
}

// RespondToJoinRequest handles accepting or declining a join request
func RespondToJoinRequest(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get request ID and status from URL parameters
	vars := mux.Vars(r)
	requestIDStr := vars["id"]
	requestID, err := strconv.Atoi(requestIDStr)
	if err != nil {
		http.Error(w, "Invalid request ID", http.StatusBadRequest)
		return
	}

	statusStr := vars["status"]
	if statusStr != "accept" && statusStr != "decline" {
		http.Error(w, "Invalid status. Must be 'accept' or 'decline'", http.StatusBadRequest)
		return
	}

	// Get the join request details
	var request GroupJoinRequest
	var groupID int
	var requestedAt string
	err = db.QueryRow(`
		SELECT id, group_id, user_id, requested_at, status
		FROM group_join_requests
		WHERE id = ?
	`, requestID).Scan(
		&request.ID, &groupID, &request.UserID, &requestedAt, &request.Status,
	)

	if err != nil {
		log.Printf("Failed to get join request: %v", err)
		http.Error(w, "Join request not found", http.StatusNotFound)
		return
	}

	if request.Status != "pending" {
		http.Error(w, "This request has already been processed", http.StatusBadRequest)
		return
	}

	// Verify the user is an admin of the group
	var isAdmin bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ? AND is_admin = TRUE)
	`, groupID, userID).Scan(&isAdmin)

	if err != nil || !isAdmin {
		http.Error(w, "You are not authorized to respond to join requests for this group", http.StatusForbidden)
		return
	}

	// Update the join request status
	newStatus := "accepted"
	if statusStr == "decline" {
		newStatus = "declined"
	}

	_, err = db.Exec(
		"UPDATE group_join_requests SET status = ? WHERE id = ?",
		newStatus, requestID,
	)
	if err != nil {
		log.Printf("Failed to update join request: %v", err)
		http.Error(w, "Failed to process join request", http.StatusInternalServerError)
		return
	}

	// If accepted, add the user to the group
	if statusStr == "accept" {
		_, err = db.Exec(
			"INSERT INTO group_members (group_id, user_id, is_admin) VALUES (?, ?, FALSE)",
			groupID, request.UserID,
		)
		if err != nil {
			log.Printf("Failed to add user to group: %v", err)
			http.Error(w, "Failed to add user to group", http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Join request " + newStatus + " successfully"})
}

// GetUserJoinRequests returns all pending join requests made by the current user
func GetUserJoinRequests(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get join requests from database
	rows, err := db.Query(`
		SELECT jr.id, jr.group_id, jr.user_id, jr.requested_at, jr.status,
		       g.title as group_name
		FROM group_join_requests jr
		JOIN groups g ON jr.group_id = g.id
		WHERE jr.user_id = ? AND jr.status = 'pending'
		ORDER BY jr.requested_at DESC
	`, userID)
	if err != nil {
		log.Printf("Failed to get user join requests: %v", err)
		// Return empty array instead of error
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]GroupJoinRequest{})
		return
	}
	defer rows.Close()

	var requests []GroupJoinRequest
	for rows.Next() {
		var request GroupJoinRequest
		var requestedAt string
		if err := rows.Scan(
			&request.ID, &request.GroupID, &request.UserID,
			&requestedAt, &request.Status, &request.GroupName,
		); err != nil {
			log.Printf("Failed to scan join request row: %v", err)
			continue
		}

		// Parse requested_at
		t, err := time.Parse("2006-01-02 15:04:05", requestedAt)
		if err != nil {
			log.Printf("Failed to parse timestamp: %v", err)
			t = time.Now()
		}
		request.RequestedAt = t

		requests = append(requests, request)
	}

	// If requests is nil, initialize it as an empty slice
	if requests == nil {
		requests = []GroupJoinRequest{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(requests)
}

// authenticateRequest is a helper function to authenticate a request
func authenticateRequest(r *http.Request) (int, error) {
	session, err := store.Get(r, "session")
	if err != nil {
		return 0, err
	}

	sessionID, ok := session.Values["session_id"].(string)
	if !ok {
		return 0, err
	}

	// Verify session in database
	dbSession, err := db.GetSession(sessionID)
	if err != nil {
		return 0, err
	}

	// Get user ID from session
	userID := dbSession["user_id"].(int)
	return userID, nil
}

// GetGroupRequests returns all pending join requests for a group
func GetGroupRequests(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get group ID from URL parameters
	vars := mux.Vars(r)
	groupIDStr := vars["id"]
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Verify the user is an admin of the group
	var isAdmin bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ? AND is_admin = TRUE)
	`, groupID, userID).Scan(&isAdmin)

	if err != nil || !isAdmin {
		http.Error(w, "You are not authorized to view join requests for this group", http.StatusForbidden)
		return
	}

	// Get join requests from database
	rows, err := db.Query(`
		SELECT jr.id, jr.group_id, jr.user_id, jr.requested_at, jr.status,
		       g.title as group_name,
		       COALESCE(u.nickname, u.first_name || ' ' || u.last_name) as username,
		       u.first_name, u.last_name
		FROM group_join_requests jr
		JOIN groups g ON jr.group_id = g.id
		JOIN users u ON jr.user_id = u.id
		WHERE jr.group_id = ? AND jr.status = 'pending'
		ORDER BY jr.requested_at DESC
	`, groupID)
	if err != nil {
		log.Printf("Failed to get join requests: %v", err)
		// Return empty array instead of error
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]map[string]interface{}{})
		return
	}
	defer rows.Close()

	// Define a response type that includes user information
	type JoinRequestResponse struct {
		GroupJoinRequest
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	}

	var requests []JoinRequestResponse
	for rows.Next() {
		var request GroupJoinRequest
		var requestedAt string
		var firstName, lastName string
		if err := rows.Scan(
			&request.ID, &request.GroupID, &request.UserID,
			&requestedAt, &request.Status,
			&request.GroupName, &request.Username,
			&firstName, &lastName,
		); err != nil {
			log.Printf("Failed to scan join request row: %v", err)
			continue
		}

		// Parse requested_at
		t, err := time.Parse("2006-01-02 15:04:05", requestedAt)
		if err != nil {
			log.Printf("Failed to parse timestamp: %v", err)
			t = time.Now()
		}
		request.RequestedAt = t

		// Add to the response list
		requests = append(requests, JoinRequestResponse{
			GroupJoinRequest: request,
			FirstName:        firstName,
			LastName:         lastName,
		})
	}

	// If requests is nil, initialize it as an empty slice
	if requests == nil {
		requests = []JoinRequestResponse{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(requests)
}

// GetAllPublicGroups returns all groups for browsing
func GetAllPublicGroups(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get all groups with member count and the user's membership status
	rows, err := db.Query(`
		SELECT g.id, g.title, g.description, g.creator_id, g.created_at, 
		       COUNT(DISTINCT gm.id) as member_count,
		       EXISTS(SELECT 1 FROM group_members WHERE group_id = g.id AND user_id = ?) as is_member,
		       EXISTS(SELECT 1 FROM group_join_requests WHERE group_id = g.id AND user_id = ? AND status = 'pending') as has_pending_request,
		       EXISTS(SELECT 1 FROM group_invitations WHERE group_id = g.id AND user_id = ? AND status = 'pending') as has_pending_invitation
		FROM groups g
		LEFT JOIN group_members gm ON g.id = gm.group_id
		GROUP BY g.id
		ORDER BY g.created_at DESC
	`, userID, userID, userID)
	if err != nil {
		log.Printf("Failed to get all groups: %v", err)
		// Return empty array instead of error
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]map[string]interface{}{})
		return
	}
	defer rows.Close()

	var groups []map[string]interface{}
	for rows.Next() {
		var group Group
		var createdAt string
		var isMember, hasPendingRequest, hasPendingInvitation bool
		if err := rows.Scan(
			&group.ID, &group.Title, &group.Description, &group.CreatorID,
			&createdAt, &group.MemberCount, &isMember, &hasPendingRequest, &hasPendingInvitation,
		); err != nil {
			log.Printf("Failed to scan group row: %v", err)
			continue
		}

		// Parse created_at
		t, err := time.Parse("2006-01-02 15:04:05", createdAt)
		if err != nil {
			log.Printf("Failed to parse timestamp: %v", err)
			t = time.Now()
		}
		group.CreatedAt = t

		// Create the response object
		groupData := map[string]interface{}{
			"id":                     group.ID,
			"title":                  group.Title,
			"description":            group.Description,
			"creator_id":             group.CreatorID,
			"created_at":             group.CreatedAt,
			"member_count":           group.MemberCount,
			"is_member":              isMember,
			"has_pending_request":    hasPendingRequest,
			"has_pending_invitation": hasPendingInvitation,
		}

		groups = append(groups, groupData)
	}

	// If groups is nil, initialize it as an empty slice
	if groups == nil {
		groups = []map[string]interface{}{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(groups)
}

// UpdateInvitationRequireAdminApproval handles updating invitation settings
func UpdateInvitationRequireAdminApproval(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get group ID from URL parameters
	vars := mux.Vars(r)
	groupIDStr := vars["id"]
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Parse request body
	var req struct {
		RequireAdminApproval bool `json:"require_admin_approval"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Verify the user is an admin of the group
	var isAdmin bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ? AND is_admin = TRUE)
	`, groupID, userID).Scan(&isAdmin)

	if err != nil || !isAdmin {
		http.Error(w, "You are not authorized to update settings for this group", http.StatusForbidden)
		return
	}

	// Update the setting
	// Here you would add a setting to the group table or a group_settings table
	// For simplicity, let's assume we're adding a require_admin_approval column to the groups table
	_, err = db.Exec(
		"ALTER TABLE groups ADD COLUMN require_admin_approval BOOLEAN DEFAULT FALSE",
	)
	if err != nil {
		// Ignore the error if column already exists
		log.Printf("Column may already exist: %v", err)
	}

	_, err = db.Exec(
		"UPDATE groups SET require_admin_approval = ? WHERE id = ?",
		req.RequireAdminApproval, groupID,
	)
	if err != nil {
		log.Printf("Failed to update group settings: %v", err)
		http.Error(w, "Failed to update group settings", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Group settings updated successfully"})
}

// RequestToJoinGroup handles a user requesting to join a group
func RequestToJoinGroup(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	userID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get group ID from URL parameters
	vars := mux.Vars(r)
	groupIDStr := vars["id"]
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		http.Error(w, "Invalid group ID", http.StatusBadRequest)
		return
	}

	// Check if the group exists
	var exists bool
	err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM groups WHERE id = ?)", groupID).Scan(&exists)
	if err != nil {
		log.Printf("Failed to check if group exists: %v", err)
		http.Error(w, "Failed to request to join group", http.StatusInternalServerError)
		return
	}

	if !exists {
		http.Error(w, "Group not found", http.StatusNotFound)
		return
	}

	// Check if the user is already a member
	var isMember bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ?)
	`, groupID, userID).Scan(&isMember)

	if err != nil {
		log.Printf("Failed to check membership: %v", err)
		http.Error(w, "Failed to request to join group", http.StatusInternalServerError)
		return
	}

	if isMember {
		http.Error(w, "You are already a member of this group", http.StatusBadRequest)
		return
	}

	// Check if there's already a pending join request
	var hasPendingRequest bool
	err = db.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM group_join_requests 
			WHERE group_id = ? AND user_id = ? AND status = 'pending'
		)
	`, groupID, userID).Scan(&hasPendingRequest)

	if err != nil {
		log.Printf("Failed to check pending requests: %v", err)
		http.Error(w, "Failed to request to join group", http.StatusInternalServerError)
		return
	}

	if hasPendingRequest {
		http.Error(w, "You already have a pending request to join this group", http.StatusBadRequest)
		return
	}

	// Check if there's already a pending invitation
	var hasPendingInvitation bool
	err = db.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM group_invitations 
			WHERE group_id = ? AND user_id = ? AND status = 'pending'
		)
	`, groupID, userID).Scan(&hasPendingInvitation)

	if err != nil {
		log.Printf("Failed to check pending invitations: %v", err)
		http.Error(w, "Failed to request to join group", http.StatusInternalServerError)
		return
	}

	if hasPendingInvitation {
		http.Error(w, "You already have a pending invitation to this group", http.StatusBadRequest)
		return
	}

	// Create join request
	_, err = db.Exec(
		"INSERT INTO group_join_requests (group_id, user_id, status) VALUES (?, ?, 'pending')",
		groupID, userID,
	)
	if err != nil {
		log.Printf("Failed to create join request: %v", err)
		http.Error(w, "Failed to request to join group", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Join request sent successfully"})
}

// RespondToAdminInvitation handles approving or declining invitations by other members
func RespondToAdminInvitation(w http.ResponseWriter, r *http.Request) {
	// Authenticate user
	adminID, err := authenticateRequest(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Get invitation ID and decision from URL parameters
	vars := mux.Vars(r)
	invitationIDStr := vars["id"]
	invitationID, err := strconv.Atoi(invitationIDStr)
	if err != nil {
		http.Error(w, "Invalid invitation ID", http.StatusBadRequest)
		return
	}

	decision := vars["decision"]
	if decision != "approve" && decision != "decline" {
		http.Error(w, "Invalid decision. Must be 'approve' or 'decline'", http.StatusBadRequest)
		return
	}

	// Get invitation details
	var invitation GroupInvitation
	var groupID int
	var invitedAt string
	err = db.QueryRow(`
		SELECT id, group_id, user_id, inviter_id, invited_at, status
		FROM group_invitations 
		WHERE id = ? AND status = 'pending_admin_approval'
	`, invitationID).Scan(
		&invitation.ID, &groupID, &invitation.UserID,
		&invitation.InviterID, &invitedAt, &invitation.Status,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "Invitation not found or not awaiting admin approval", http.StatusNotFound)
		} else {
			log.Printf("Failed to get invitation: %v", err)
			http.Error(w, "Failed to retrieve invitation", http.StatusInternalServerError)
		}
		return
	}

	// Verify the admin is an admin of the group
	var isAdmin bool
	err = db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ? AND is_admin = TRUE)
	`, groupID, adminID).Scan(&isAdmin)

	if err != nil || !isAdmin {
		http.Error(w, "You are not authorized to approve invitations for this group", http.StatusForbidden)
		return
	}

	// Update the invitation status based on admin decision
	var newStatus string
	if decision == "approve" {
		newStatus = "pending" // Approved by admin, now waiting for user to accept
	} else {
		newStatus = "declined_by_admin" // Declined by admin
	}

	_, err = db.Exec(
		"UPDATE group_invitations SET status = ? WHERE id = ?",
		newStatus, invitationID,
	)
	if err != nil {
		log.Printf("Failed to update invitation: %v", err)
		http.Error(w, "Failed to process invitation", http.StatusInternalServerError)
		return
	}

	// Send notification if invitation was approved
	if decision == "approve" {
		// Get the group and inviter info to include in notification
		var groupName string
		var inviterName string

		// Get group name
		err = db.QueryRow("SELECT title FROM groups WHERE id = ?", groupID).Scan(&groupName)
		if err != nil {
			log.Printf("Failed to get group title: %v", err)
			groupName = "Unknown Group"
		}

		// Get admin name
		var firstName, lastName string
		var nickname sql.NullString
		err = db.QueryRow("SELECT first_name, last_name, nickname FROM users WHERE id = ?", adminID).Scan(&firstName, &lastName, &nickname)
		if err != nil {
			log.Printf("Failed to get admin name: %v", err)
			inviterName = "Unknown User"
		} else {
			if nickname.Valid && nickname.String != "" {
				inviterName = nickname.String
			} else {
				inviterName = firstName + " " + lastName
			}
		}

		// Create invitation notification content
		invitationData := map[string]interface{}{
			"group_id":     groupID,
			"group_name":   groupName,
			"inviter_id":   invitation.InviterID,
			"inviter_name": inviterName,
			"invited_at":   time.Now(),
			"message":      "Your group invitation has been approved by an admin",
		}

		// Send the notification
		SendInvitationNotification(invitation.UserID, invitationData)
	}

	// Get invited user info for admin notification
	var invitedFirstName, invitedLastName string
	var invitedNickname sql.NullString

	err = db.QueryRow(`
		SELECT first_name, last_name, nickname FROM users WHERE id = ?
	`, invitation.UserID).Scan(&invitedFirstName, &invitedLastName, &invitedNickname)

	var invitedName string
	if err != nil {
		invitedName = "Unknown User"
	} else {
		if invitedNickname.Valid && invitedNickname.String != "" {
			invitedName = invitedNickname.String
		} else {
			invitedName = invitedFirstName + " " + invitedLastName
		}
	}

	// Get admin name
	var adminFirstName, adminLastName string
	var adminNickname sql.NullString

	err = db.QueryRow(`
		SELECT first_name, last_name, nickname FROM users WHERE id = ?
	`, adminID).Scan(&adminFirstName, &adminLastName, &adminNickname)

	var adminName string
	if err != nil {
		adminName = "Unknown Admin"
	} else {
		if adminNickname.Valid && adminNickname.String != "" {
			adminName = adminNickname.String
		} else {
			adminName = adminFirstName + " " + adminLastName
		}
	}

	// Get all admin IDs for this group
	rows, err := db.Query(`
		SELECT user_id FROM group_members 
		WHERE group_id = ? AND is_admin = TRUE AND user_id != ?
	`, groupID, adminID) // Exclude the admin who made the decision

	if err == nil {
		defer rows.Close()

		var adminIDs []int
		for rows.Next() {
			var otherAdminID int
			if err := rows.Scan(&otherAdminID); err == nil {
				adminIDs = append(adminIDs, otherAdminID)
			}
		}

		if len(adminIDs) > 0 {
			// Create update data
			updateData := map[string]interface{}{
				"action":            decision + "d",
				"invitation_id":     invitationID,
				"invited_user_id":   invitation.UserID,
				"invited_user_name": invitedName,
				"admin_id":          adminID,
				"admin_name":        adminName,
				"message":           adminName + " has " + decision + "d the invitation for " + invitedName,
			}

			// Send notification to all other admins
			SendInvitationUpdateNotification(groupID, adminIDs, updateData)
		}
	}

	message := "Invitation approved. The user can now accept it."
	if decision == "decline" {
		message = "Invitation declined."
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": message})
}
