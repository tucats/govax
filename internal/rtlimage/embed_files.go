//go:build !govax_zip

package rtlimage

import "embed"

// files holds the files themselves, embedded as they are, in a build
// without the govax_zip tag ("go build", "go test", "go install").
// cmd/govax/build.sh's build embeds them compressed instead
// (embed_zip.go; internal/embedzip). A library's options file and image
// join the pattern when it joins Libraries.
//
//go:embed src/*.mar
var files embed.FS
