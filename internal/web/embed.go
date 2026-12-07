package web

import (
	"embed"
	"io/fs"
)

// Dist is the built frontend. The placeholder is replaced by `npm run build`.
//
//go:embed all:dist
var dist embed.FS

// FS returns the frontend files with the dist prefix removed.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
