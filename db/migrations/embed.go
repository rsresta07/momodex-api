// Package migrations embeds the goose files, so the server brings its own database up to date.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
