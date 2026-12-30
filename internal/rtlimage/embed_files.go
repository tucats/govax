//go:build !govax_zip

package rtlimage

import "embed"

// files holds the files themselves, embedded as they are, in a build
// without the govax_zip tag ("go build", "go test", "go install").
// cmd/govax/build.sh's build embeds them compressed instead
// (embed_zip.go; internal/embedzip).
//
//go:embed src/*.mar src/*.msg *.opt *.com *.exe
var files embed.FS
