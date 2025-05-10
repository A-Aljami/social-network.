-- Drop indexes
DROP INDEX IF EXISTS idx_group_members_group_id;
DROP INDEX IF EXISTS idx_group_members_user_id;
DROP INDEX IF EXISTS idx_group_invitations_user_id;
DROP INDEX IF EXISTS idx_group_invitations_group_id;
DROP INDEX IF EXISTS idx_group_join_requests_user_id;
DROP INDEX IF EXISTS idx_group_join_requests_group_id;

-- Drop tables (in reverse order of creation to avoid foreign key constraint errors)
DROP TABLE IF EXISTS group_join_requests;
DROP TABLE IF EXISTS group_invitations;
DROP TABLE IF EXISTS group_members;
DROP TABLE IF EXISTS groups; 