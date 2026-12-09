//go:build !govax_zip

package bootdata

import (
	"embed"
	"io/fs"
)

// embedded holds the files directory, embedded as it is, in a build
// without the govax_zip tag ("go build", "go test", "go install").
// cmd/govax/build.sh's build embeds it compressed instead (embed_zip.go;
// internal/embedzip).
//
//go:embed files
var embedded embed.FS

// files serves the embedded files by their bare names.
var files = mustSub(embedded, "files")

func mustSub(f embed.FS, dir string) fs.FS {
	sub, err := fs.Sub(f, dir)
	if err != nil {
		panic(err)
	}

	return sub
}
