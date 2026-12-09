//go:build govax_zip

package bootdata

import (
	_ "embed"

	"github.com/tucats/govax/internal/embedzip"
)

// archive is embed.zip, the files directory compressed (its members named
// as FS names them, "startup.com", "help/copy.hlp"), which "go run
// ./internal/embedzip/gen" writes before cmd/govax/build.sh builds with
// the govax_zip tag. It is never committed.
//
//go:embed embed.zip
var archive []byte

// files serves the archive's files by their names, as embed_files.go's
// fs.Sub does in a build without the tag.
var files = embedzip.Open(archive)
