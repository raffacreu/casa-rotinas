// Package migrations embeds the goose migration files so a single binary can
// bring its own database up to date.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
