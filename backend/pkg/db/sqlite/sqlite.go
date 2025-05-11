package sqlite

import (
	"fmt"
)

// UnfollowUser removes a follower relationship between two users
func (db *DB) UnfollowUser(followerID, followingID int) error {
	// Check if followers table exists
	var tableName string
	err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='followers'").Scan(&tableName)
	if err != nil {
		return fmt.Errorf("followers table does not exist")
	}

	// Check if the relationship exists
	query := `SELECT follower_id FROM followers WHERE follower_id = ? AND following_id = ?`
	row := db.QueryRow(query, followerID, followingID)
	var id int
	err = row.Scan(&id)
	if err != nil {
		return fmt.Errorf("not following this user")
	}

	// Remove the follow relationship
	query = `DELETE FROM followers WHERE follower_id = ? AND following_id = ?`
	_, err = db.Exec(query, followerID, followingID)
	if err != nil {
		return err
	}

	return nil
}
