// Package resources embeds the Laravel Go views used by the migration experiment.
package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var files embed.FS

var Views, _ = fs.Sub(files, "views")
