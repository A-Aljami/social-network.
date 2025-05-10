-- Drop the indexes
DROP INDEX IF EXISTS idx_private_messages_users;
DROP INDEX IF EXISTS idx_followers_relationship;

-- Drop the private_messages table
DROP TABLE IF EXISTS private_messages;

-- Drop the followers table
DROP TABLE IF EXISTS followers;

-- Drop the typing_status table
DROP TABLE IF EXISTS typing_status;

-- Drop the private_messages table
-- SQLite doesn't support dropping columns directly
-- In a real application, you would need to:
-- 1. Create a temporary table without the column
-- 2. Copy data
-- 3. Drop original table
-- 4. Rename new table
-- For simplicity, we're not handling this in the migration 