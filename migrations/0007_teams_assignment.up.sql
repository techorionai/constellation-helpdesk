CREATE TABLE teams (
    id          uuid        PRIMARY KEY,
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    description text        NULL CHECK (description IS NULL OR char_length(description) BETWEEN 1 AND 500),
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL
);

CREATE UNIQUE INDEX teams_name_lower_key ON teams (lower(name));

CREATE TABLE team_members (
    team_id        uuid        NOT NULL,
    principal_id   uuid        NOT NULL,
    principal_type text        NOT NULL,
    added_at       timestamptz NOT NULL,
    PRIMARY KEY (team_id, principal_id),
    CONSTRAINT team_members_team_id_fkey FOREIGN KEY (team_id) REFERENCES teams (id) ON DELETE CASCADE
);

CREATE INDEX team_members_principal_id_idx ON team_members (principal_id);

ALTER TABLE tickets
    ADD COLUMN assignee_team_id uuid        NULL,
    ADD COLUMN assignee_id      uuid        NULL,
    ADD COLUMN assignee_type    text        NULL,
    ADD COLUMN assigned_at      timestamptz NULL,
    ADD CONSTRAINT tickets_assignee_team_id_fkey FOREIGN KEY (assignee_team_id) REFERENCES teams (id) ON DELETE SET NULL;

CREATE INDEX tickets_assignee_id_created_at_id_idx ON tickets (assignee_id, created_at DESC, id DESC);

CREATE INDEX tickets_assignee_team_id_created_at_id_idx ON tickets (assignee_team_id, created_at DESC, id DESC);
