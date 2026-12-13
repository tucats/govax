//go:build !govax_zip

package termscript

import "embed"

// files holds the built-in library's files (library.go), embedded as
// they are, in a build without the govax_zip tag ("go build", "go test",
// "go install"). cmd/govax/build.sh's build embeds them compressed
// instead (embed_zip.go; internal/embedzip).
//
//go:embed library/*.inc library/*.connection
var files embed.FS
