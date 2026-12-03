package webarchiver

import (
	"io/fs"
	"testing"
)

func TestDistFSContainsAssets(t *testing.T) {
	fsys := DistFS()
	for _, name := range []string{"index.html", "app.css", "app.js", "favicon.svg"} {
		info, err := fs.Stat(fsys, name)
		if err != nil {
			t.Fatalf("expected embedded asset %s: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("embedded asset %s is empty", name)
		}
	}
}
