DROP INDEX tickets_assignee_team_id_created_at_id_idx;
DROP INDEX tickets_assignee_id_created_at_id_idx;

ALTER TABLE tickets
    DROP CONSTRAINT tickets_assignee_team_id_fkey,
    DROP COLUMN assigned_at,
    DROP COLUMN assignee_type,
    DROP COLUMN assignee_id,
    DROP COLUMN assignee_team_id;

DROP TABLE team_members;
DROP TABLE teams;
