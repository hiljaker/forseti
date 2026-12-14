-- name: CreateCandidateIfAbsent :one
INSERT INTO candidate_matches (
    id, organization_id, run_id, layer,
    left_entity_type, left_entity_id, right_entity_type, right_entity_id,
    score, evidence, rule_id, rule_version, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
ON CONFLICT (
    organization_id, left_entity_type, left_entity_id,
    right_entity_type, right_entity_id
) WHERE status = 'open'
DO UPDATE SET
    run_id = EXCLUDED.run_id,
    score = EXCLUDED.score,
    evidence = EXCLUDED.evidence,
    rule_id = EXCLUDED.rule_id,
    rule_version = EXCLUDED.rule_version
RETURNING *;

-- name: GetCandidate :one
SELECT * FROM candidate_matches
WHERE id = $1 AND organization_id = $2;

-- name: LockCandidate :one
SELECT * FROM candidate_matches
WHERE id = $1 AND organization_id = $2
FOR UPDATE;

-- name: UpdateCandidateStatus :one
UPDATE candidate_matches
SET status = $3,
    result_match_group_id = $4,
    result_allocation_id = $5
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: ListCandidates :many
SELECT * FROM candidate_matches
WHERE organization_id = $1
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('run_id')::uuid IS NULL OR run_id = sqlc.narg('run_id')::uuid)
  AND (
      sqlc.narg('expected_payment_id')::uuid IS NULL
      OR (left_entity_type = 'expected_payment' AND left_entity_id = sqlc.narg('expected_payment_id')::uuid)
      OR (right_entity_type = 'expected_payment' AND right_entity_id = sqlc.narg('expected_payment_id')::uuid)
  )
ORDER BY created_at DESC, id DESC
LIMIT $2;

-- name: ExpireOpenCandidateByPair :exec
UPDATE candidate_matches
SET status = 'expired'
WHERE organization_id = $1
  AND status = 'open'
  AND (
      (left_entity_type = 'expected_payment' AND left_entity_id = $2
       AND right_entity_type = 'provider_transaction' AND right_entity_id = $3)
      OR
      (left_entity_type = 'provider_transaction' AND left_entity_id = $3
       AND right_entity_type = 'expected_payment' AND right_entity_id = $2)
  );

-- name: CountOpenCandidatesForRun :one
SELECT COUNT(*)::int AS total
FROM candidate_matches
WHERE organization_id = $1 AND run_id = $2 AND status = 'open';
