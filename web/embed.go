//go:build webui

// Package web holds the built web UI. The build tag webui embeds the folder
// dist. Build the UI with npm in this folder before a build with the tag.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS returns the built UI, with index.html in the root.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil
	}
	return sub
}
