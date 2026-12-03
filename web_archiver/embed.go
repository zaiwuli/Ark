package webarchiver

import (
	"embed"
	"io/fs"
)

//go:embed dist/*
var embedded embed.FS

// DistFS returns the embedded static frontend assets under dist/.
func DistFS() fs.FS {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
