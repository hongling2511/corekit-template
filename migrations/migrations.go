// Package migrations holds the database migrations, embedded in the binary:
// one directory per driver, each with the same versions. `migrate` applies
// those of the database it opens.
package migrations

import (
	"embed"
	"io/fs"
)

//go:embed */*.sql
var files embed.FS

// For returns the migrations written for driver, "mysql" or "postgres".
func For(driver string) (fs.FS, error) { return fs.Sub(files, driver) }
