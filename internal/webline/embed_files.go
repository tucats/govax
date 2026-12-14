//go:build !govax_zip

package webline

import "embed"

// files holds the page's files, embedded as they are, in a build without
// the govax_zip tag ("go build", "go test", "go install").
// cmd/govax/build.sh's build embeds them compressed instead
// (embed_zip.go; internal/embedzip).
//
//go:embed static
var files embed.FS
