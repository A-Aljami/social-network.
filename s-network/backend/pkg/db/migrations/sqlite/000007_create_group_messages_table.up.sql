-- SQLite doesn't support DROP COLUMN, so we need to recreate the table
CREATE TABLE group_messages_backup AS SELECT id, group_id, sender_id, content, sent_at FROM group_messages;
DROP TABLE group_messages;
CREATE TABLE group_messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    group_id INTEGER NOT NULL,
    sender_id INTEGER NOT NULL,
    content TEXT NOT NULL,
    sent_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (group_id) REFERENCES groups(id),
    FOREIGN KEY (sender_id) REFERENCES users(id)
);
INSERT INTO group_messages (id, group_id, sender_id, content, sent_at) SELECT id, group_id, sender_id, content, sent_at FROM group_messages_backup;
DROP TABLE group_messages_backup;
CREATE INDEX idx_group_messages_group_id ON group_messages(group_id);
CREATE INDEX idx_group_messages_sender_id ON group_messages(sender_id);
CREATE INDEX idx_group_messages_sent_at ON group_messages(sent_at);