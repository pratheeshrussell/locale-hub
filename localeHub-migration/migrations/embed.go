package migrations

import "embed"

// FS holds all SQL migration files embedded into the migration binary.
//
//go:embed *.sql
var FS embed.FS
