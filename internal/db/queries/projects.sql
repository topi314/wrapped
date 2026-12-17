-- name: CreateProject :exec
INSERT INTO projects (id, edit_token_hash, title, draft)
VALUES ($1, $2, $3, $4);

-- name: GetProject :one
SELECT id, edit_token_hash, title, draft, version, published_at, updated_at
FROM projects
WHERE id = $1;

-- name: GetEditTokenHash :one
SELECT edit_token_hash
FROM projects
WHERE id = $1;

-- name: UpdateDraft :one
-- Returns no row when someone else saved in the meantime.
UPDATE projects
SET title      = $3,
    draft      = $4,
    version    = version + 1,
    updated_at = NOW()
WHERE id = $1
  AND version = $2
RETURNING version;

-- name: PublishProject :one
-- Returns no row when the draft isn't the version the user has seen.
UPDATE projects
SET published       = draft,
    published_title = title,
    published_at    = NOW(),
    poster          = $3
WHERE id = $1
  AND version = $2
RETURNING published_at;

-- name: UnpublishProject :exec
-- updated_at starts over, so the draft isn't deleted as an old one right away.
UPDATE projects
SET published       = NULL,
    published_title = NULL,
    published_at    = NULL,
    poster          = NULL,
    updated_at      = NOW()
WHERE id = $1;

-- name: DeleteProject :execrows
DELETE
FROM projects
WHERE id = $1;

-- name: GetShare :one
SELECT published, published_at
FROM projects
WHERE id = $1
  AND published IS NOT NULL;

-- name: GetShareInfo :one
-- What link previews say about a wrapped: its visible slides, about how long it runs, its color and if it has music.
SELECT published_title,
       published_at,
       (poster IS NOT NULL)::BOOLEAN                                         AS has_poster,
       COALESCE(published -> 'theme' ->> 'highlight', '')::TEXT              AS color,
       (COALESCE(published -> 'music' ->> 'source', 'none') <> 'none')::BOOLEAN AS has_music,
       visible.slides::INT                                                    AS slides,
       visible.seconds::INT                                                   AS seconds
FROM projects,
     LATERAL (SELECT count(*) AS slides,
                     COALESCE(sum(COALESCE((s ->> 'seconds')::NUMERIC, (published ->> 'seconds')::NUMERIC, 5)), 0) AS seconds
              FROM jsonb_array_elements(COALESCE(published -> 'slides', '[]'::JSONB)) s
              WHERE NOT COALESCE((s ->> 'hidden')::BOOLEAN, FALSE)) visible
WHERE id = $1
  AND published IS NOT NULL;

-- name: GetPoster :one
SELECT poster
FROM projects
WHERE id = $1
  AND poster IS NOT NULL;

-- name: DeleteOldDrafts :many
DELETE
FROM projects
WHERE published IS NULL
  AND updated_at < $1
RETURNING id;

-- name: GetDraftForUpdate :one
-- Locks the project until the end of the transaction, so that changes one after another can't overwrite each other.
SELECT draft, version
FROM projects
WHERE id = $1
    FOR UPDATE;

-- name: ReplaceDraft :one
UPDATE projects
SET title      = $2,
    draft      = $3,
    version    = version + 1,
    updated_at = NOW()
WHERE id = $1
RETURNING version;

-- name: GetVersion :one
SELECT version
FROM projects
WHERE id = $1;
