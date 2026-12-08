package migrations

import "embed"

// FS berisi seluruh SQL migration. File .down.sql tidak dipakai sqlc.
//
//go:embed *.sql
var FS embed.FS
