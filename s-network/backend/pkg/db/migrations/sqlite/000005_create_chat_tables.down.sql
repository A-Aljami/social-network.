DROP TABLE IF EXISTS chat_messages;
DROP TABLE IF EXISTS private_messages;

-- Remove added columns from users table (not dropping the table itself)
CREATE TABLE users_temp AS SELECT id, email, username, password_hash, avatar, created_at FROM users;
DROP TABLE users;
ALTER TABLE users_temp RENAME TO users;

DROP TABLE IF EXISTS chat_participants;
DROP TABLE IF EXISTS chat_conversations; 