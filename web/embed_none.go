//go:build !webui

// Package web holds the built web UI. A build without the tag webui has no UI.
package web

import "io/fs"

// FS returns nil. The binary has no web UI.
func FS() fs.FS { return nil }
