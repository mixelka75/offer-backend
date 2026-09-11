package migrations

import "embed"

// Files contains ordered, immutable SQL migrations.
//
//go:embed *.sql
var Files embed.FS
