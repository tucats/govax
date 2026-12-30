//go:build !govax_zip

package ftnrtl

import "embed"

// files holds the files themselves, embedded as they are, in a build
// without the govax_zip tag ("go build", "go test", "go install").
// cmd/govax/build.sh's build embeds them compressed instead
// (embed_zip.go; internal/embedzip).
//
//go:embed ftnrtl.opt ftnrtl.exe mar/*.mar mar/*.msg
var files embed.FS
