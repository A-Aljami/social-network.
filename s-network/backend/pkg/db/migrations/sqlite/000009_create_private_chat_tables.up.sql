-- Create the private_messages table
CREATE TABLE IF NOT EXISTS private_messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    sender_id INTEGER NOT NULL,
    recipient_id INTEGER NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    is_read BOOLEAN NOT NULL DEFAULT 0,
    FOREIGN KEY (sender_id) REFERENCES users(id),
    FOREIGN KEY (recipient_id) REFERENCES users(id)
);

-- Create the typing_status table for tracking typing indicators
CREATE TABLE IF NOT EXISTS typing_status (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    recipient_id INTEGER NOT NULL,
    is_typing BOOLEAN NOT NULL DEFAULT 0,
    last_updated TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users(id),
    FOREIGN KEY (recipient_id) REFERENCES users(id),
    UNIQUE(user_id, recipient_id)
);

-- Create the followers table
CREATE TABLE IF NOT EXISTS followers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    follower_id INTEGER NOT NULL,
    followed_id INTEGER NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (follower_id) REFERENCES users(id),
    FOREIGN KEY (followed_id) REFERENCES users(id),
    UNIQUE(follower_id, followed_id)
);

-- Add a public_profile field to users table
ALTER TABLE users ADD COLUMN public_profile BOOLEAN NOT NULL DEFAULT 0;

-- Create index on private_messages for faster conversation lookups
CREATE INDEX idx_private_messages_users ON private_messages(sender_id, recipient_id);

-- Create index on typing_status for faster lookups
CREATE INDEX idx_typing_status ON typing_status(user_id, recipient_id);

-- Create index on followers for faster following checks
CREATE INDEX idx_followers_relationship ON followers(follower_id, followed_id); 