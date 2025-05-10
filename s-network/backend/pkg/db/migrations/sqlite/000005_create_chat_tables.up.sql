-- Chat conversations table
CREATE TABLE IF NOT EXISTS chat_conversations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    is_public BOOLEAN DEFAULT 0
);

-- Chat participants table (for private conversations)
CREATE TABLE IF NOT EXISTS chat_participants (
    conversation_id INTEGER NOT NULL,
    user_id INTEGER NOT NULL,
    joined_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (conversation_id, user_id),
    FOREIGN KEY (conversation_id) REFERENCES chat_conversations(id),
    FOREIGN KEY (user_id) REFERENCES users(id)
);

-- Create chat messages table
CREATE TABLE IF NOT EXISTS chat_messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    content TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

-- Create indexes for chat messages
CREATE INDEX IF NOT EXISTS idx_chat_messages_user_id ON chat_messages (user_id);
CREATE INDEX IF NOT EXISTS idx_chat_messages_created_at ON chat_messages (created_at);

-- Create private messages table
CREATE TABLE IF NOT EXISTS private_messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    sender_id INTEGER NOT NULL,
    recipient_id INTEGER NOT NULL,
    content TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    is_read BOOLEAN NOT NULL DEFAULT 0,
    FOREIGN KEY (sender_id) REFERENCES users (id) ON DELETE CASCADE,
    FOREIGN KEY (recipient_id) REFERENCES users (id) ON DELETE CASCADE
);

-- Create indexes for private messages
CREATE INDEX IF NOT EXISTS idx_private_messages_sender_id ON private_messages (sender_id);
CREATE INDEX IF NOT EXISTS idx_private_messages_recipient_id ON private_messages (recipient_id);
CREATE INDEX IF NOT EXISTS idx_private_messages_created_at ON private_messages (created_at);
CREATE INDEX IF NOT EXISTS idx_private_messages_is_read ON private_messages (is_read);

-- Add online status to users table if it doesn't exist
ALTER TABLE users ADD COLUMN IF NOT EXISTS is_online BOOLEAN DEFAULT 0;

-- Add last_active to users table if it doesn't exist
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_active DATETIME;

-- Create index for faster message retrieval
CREATE INDEX IF NOT EXISTS idx_chat_messages_conversation_id ON chat_messages(conversation_id);
CREATE INDEX IF NOT EXISTS idx_chat_messages_timestamp ON chat_messages(timestamp);
CREATE INDEX IF NOT EXISTS idx_chat_participants_user_id ON chat_participants(user_id);

-- Insert default public chat conversation
INSERT OR REPLACE INTO chat_conversations (id, name, is_public) VALUES (1, 'Public Chat', 1);
