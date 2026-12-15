// Package migrations embeds the goose SQL migrations so the API binary can apply them.
package migrations

import "embed"

// FS holds every migration file in this directory.
//
//go:embed *.sql
var FS embed.FS
