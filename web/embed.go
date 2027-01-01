// Package console bundles the built React console with the gateway binary.
package console

import (
	"embed"
	"io/fs"
)

// The tracked fallback keeps Go tests and API-only builds usable on a fresh
// checkout. Release builds generate static/dist before compiling the binary.
//
//go:embed all:static
var files embed.FS

func Files() fs.FS {
	root := "static"
	if _, err := fs.Stat(files, "static/dist/index.html"); err == nil {
		root = "static/dist"
	}
	web, err := fs.Sub(files, root)
	if err != nil {
		panic(err)
	}
	return web
}
