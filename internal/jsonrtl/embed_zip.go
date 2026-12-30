//go:build govax_zip

package jsonrtl

import (
	_ "embed"

	"github.com/tucats/govax/internal/embedzip"
)

// archive is embed.zip, the files of the //go:embed line in
// embed_files.go, compressed. "go run ./internal/embedzip/gen" writes it
// before cmd/govax/build.sh builds with the govax_zip tag. It is never
// committed.
//
//go:embed embed.zip
var archive []byte

// files serves the files of the archive by their names, as the embed.FS
// of embed_files.go does in a build without the tag.
var files = embedzip.Open(archive)
