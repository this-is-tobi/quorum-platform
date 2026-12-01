// Package migrations holds the schema's migrations, goose's SQL files, as the
// binary carries them: embedded, so that no file is read, and none is missing, when
// the platform is deployed.
package migrations

import "embed"

// FS is the migrations at its root, as goose reads them.
//
//go:embed *.sql
var FS embed.FS
