//go:build !govax_zip

package what

import "embed"

// files holds the files themselves, embedded as they are, in a build
// without the govax_zip tag ("go build", "go test", "go install").
// cmd/govax/build.sh's build embeds them compressed instead
// (embed_zip.go; internal/embedzip).
//
//go:embed src/what.pli src/what.cld src/what.hlp src/buildwhat.com src/what.txt what.exe
var files embed.FS
