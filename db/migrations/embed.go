package migrations

import "embed"

// FS embeds all versioned SQL migration files in db/migrations.
//
//go:embed *.sql
var FS embed.FS
