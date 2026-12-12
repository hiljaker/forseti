-- name: CreateOrganization :one
INSERT INTO organizations (id, name, slug, status)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetOrganizationByID :one
SELECT * FROM organizations WHERE id = $1;

-- name: GetOrganizationBySlug :one
SELECT * FROM organizations WHERE slug = $1;

-- name: UpdateOrganization :one
UPDATE organizations
SET name = $2, slug = $3
WHERE id = $1
RETURNING *;

-- name: ListOrganizationsByUser :many
SELECT organizations.*
FROM organizations
JOIN users ON users.organization_id = organizations.id
WHERE users.id = $1
ORDER BY organizations.name, organizations.id;
