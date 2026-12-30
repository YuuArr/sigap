// Package web holds the built dashboard so the server binary can serve it.
//
// Build it with `npm --prefix web ci && npm --prefix web run build` before
// `go build`. A fresh clone only has dist/.gitkeep; the server then shows a
// short "frontend belum dibangun" page.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the contents of web/dist.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		// "dist" is a constant, valid path, so this cannot happen.
		panic(err)
	}
	return sub
}
