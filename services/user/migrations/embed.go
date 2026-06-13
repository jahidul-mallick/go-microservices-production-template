// Package migrations embeds the user-service SQL migrations into the binary so
// schema and code ship together and migrations run on startup (or via the
// `migrate` subcommand) with no external files or tools required.
package migrations

import "embed"

// FS holds the embedded *.sql migration files.
//
//go:embed *.sql
var FS embed.FS

// Dir is the directory within FS that contains the migrations.
const Dir = "."
