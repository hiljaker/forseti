-- name: CreateRawSource :one
INSERT INTO raw_sources (
    id, organization_id, source_type, source_id, storage_uri, checksum,
    size_bytes, content_type, received_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetRawSource :one
SELECT * FROM raw_sources WHERE id = $1 AND organization_id = $2;

-- name: CreateImportBatch :one
INSERT INTO import_batches (
    id, organization_id, source_type, provider_account_id, bank_account_id,
    filename, checksum, status, total_rows, valid_rows, invalid_rows,
    supersedes_import_id, raw_source_id, received_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: GetImportBatch :one
SELECT * FROM import_batches WHERE id = $1 AND organization_id = $2;

-- name: LockImportBatch :one
SELECT * FROM import_batches WHERE id = $1 AND organization_id = $2 FOR UPDATE;

-- name: GetImportBatchByChecksum :one
SELECT * FROM import_batches
WHERE organization_id = $1 AND source_type = $2 AND checksum = $3;

-- name: ListImportBatches :many
SELECT * FROM import_batches
WHERE organization_id = $1
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('source_type')::text IS NULL OR source_type = sqlc.narg('source_type')::text)
ORDER BY received_at DESC, id DESC;

-- name: UpdateImportBatchStatus :one
UPDATE import_batches
SET status = $3,
    total_rows = $4,
    valid_rows = $5,
    invalid_rows = $6,
    completed_at = $7
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: CreateImportRowError :exec
INSERT INTO import_row_errors (
    id, organization_id, import_batch_id, row_number, field, raw_value,
    error_code, error_message, row_hash
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (import_batch_id, row_number, field, error_code) DO NOTHING;

-- name: ListImportRowErrors :many
SELECT * FROM import_row_errors
WHERE organization_id = $1 AND import_batch_id = $2
ORDER BY row_number, field, error_code;

-- name: CreateOutboxEvent :one
INSERT INTO outbox_events (
    id, aggregate_type, aggregate_id, event_type, payload, status
) VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListPendingOutboxEvents :many
SELECT * FROM outbox_events
WHERE status = 'pending'
ORDER BY created_at, id
LIMIT $1
FOR UPDATE SKIP LOCKED;

-- name: MarkOutboxPublished :exec
UPDATE outbox_events
SET status = 'published', published_at = now()
WHERE id = $1;

-- name: IncrementOutboxRetry :exec
UPDATE outbox_events
SET retry_count = retry_count + 1,
    status = CASE WHEN retry_count + 1 >= 5 THEN 'failed' ELSE status END
WHERE id = $1;

-- name: CountPendingOutbox :one
SELECT count(*) FROM outbox_events WHERE status = 'pending';
