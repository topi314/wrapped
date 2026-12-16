CREATE TABLE projects
(
    -- id is the short code in the links to a project.
    id              TEXT PRIMARY KEY,
    -- edit_token_hash is the SHA-256 of the secret in the edit link. There are no accounts, so it is all that proves who may edit.
    edit_token_hash BYTEA       NOT NULL,
    title           TEXT        NOT NULL,
    draft           JSONB       NOT NULL,
    -- version goes up with every save, so nobody overwrites a version they haven't seen.
    version         BIGINT      NOT NULL DEFAULT 1,
    -- published is a copy of the draft from when it was last published, NULL while only the draft exists.
    published       JSONB,
    published_title TEXT,
    published_at    TIMESTAMPTZ,
    -- poster is the JPEG that link previews show.
    poster          BYTEA,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX projects_drafts_idx ON projects (updated_at) WHERE published IS NULL;

-- assets are the pictures and songs of projects. Their bytes are on disk, see internal/storage.
CREATE TABLE assets
(
    project_id TEXT        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    id         TEXT        NOT NULL,
    mime       TEXT        NOT NULL,
    size       BIGINT      NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, id)
);
