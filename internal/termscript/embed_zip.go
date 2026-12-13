//go:build govax_zip

package termscript

import (
	_ "embed"

	"github.com/tucats/govax/internal/embedzip"
)

// archive is embed.zip, the files of embed_files.go's //go:embed
// compressed, which "go run ./internal/embedzip/gen" writes before
// cmd/govax/build.sh builds with the govax_zip tag. It is never committed.
//
//go:embed embed.zip
var archive []byte

// files serves the archive's files by their names, as embed_files.go's
// embed.FS does in a build without the tag.
var files = embedzip.Open(archive)
