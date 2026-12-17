-- name: AddAsset :exec
INSERT INTO assets (project_id, id, mime, size)
VALUES ($1, $2, $3, $4)
ON CONFLICT (project_id, id) DO NOTHING;

-- name: GetAsset :one
SELECT mime, size, created_at
FROM assets
WHERE project_id = $1
  AND id = $2;

-- name: ProjectSize :one
SELECT COALESCE(SUM(size), 0)::BIGINT
FROM assets
WHERE project_id = $1;

-- name: TotalSize :one
SELECT COALESCE(SUM(size), 0)::BIGINT
FROM assets;

-- name: DeleteUnusedAssets :many
-- Deletes what neither the draft nor the published version mentions anymore. New ones stay for a while, because files are
-- uploaded before the draft that uses them is saved.
DELETE
FROM assets
    USING projects
WHERE projects.id = assets.project_id
  AND assets.created_at < $1
  AND STRPOS(projects.draft::TEXT, assets.id) = 0
  AND STRPOS(COALESCE(projects.published::TEXT, ''), assets.id) = 0
RETURNING assets.project_id, assets.id;

-- name: ListAssets :many
SELECT id
FROM assets
WHERE project_id = $1;
