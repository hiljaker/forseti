-- name: GetRoleByName :one
SELECT * FROM roles WHERE name = $1;

-- name: AssignUserRole :exec
INSERT INTO user_roles (user_id, role_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: ListRolesByUser :many
SELECT roles.*
FROM roles
JOIN user_roles ON user_roles.role_id = roles.id
JOIN users ON users.id = user_roles.user_id
WHERE user_roles.user_id = $1
  AND users.organization_id = $2
ORDER BY roles.name;
