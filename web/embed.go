package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distFS embed.FS

// DistFS returns the filesystem containing the dashboard static files.
// Returns nil if the dist directory doesn't exist (development mode).
func DistFS() fs.FS {
	subFS, err := fs.Sub(distFS, "dist")
	if err != nil {
		return nil
	}
	return subFS
}
