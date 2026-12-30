//go:build !govax_zip

package jsonrtl

import "embed"

// files holds the files themselves, embedded as they are, in a build
// without the govax_zip tag ("go build", "go test", "go install").
// The build of cmd/govax/build.sh embeds them compressed instead
// (embed_zip.go; internal/embedzip).
//
//go:embed jsonrtl.opt jsonrtl.exe jsonmsg.exe buildjsonrtl.com src/*.mar src/*.msg examples/*
var files embed.FS
