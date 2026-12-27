// Command gen writes the compressed archives that a release build of govax
// embeds. Package embedzip explains why they exist.
//
// Run it from the root of the repository, without the build tag govax_zip:
//
//	go run ./internal/embedzip/gen
//
// The scripts cmd/govax/build.sh and tools/build run it before they compile
// govax. It has no options.
//
// For each package in the list targets, gen reads the files through the
// exported file system of the package and writes embed.zip in its directory. The
// patterns that select the files are therefore in one place, the //go:embed
// directive in embed_files.go. An archive is rewritten only if its contents
// change. At the end, gen displays the total size before and after compression.
//
// gen refuses to run if it was built with the tag, because it would then read
// the old archives instead of the files. tagged.go and untagged.go record which
// build it is.
//
// The list must name every package that has an embed_zip.go. TestTargetsComplete
// compares it with the source tree, and TestArchivesMatchFiles checks that an
// archive holds the same files as the package.
package main
