// Package embedzip compresses the files that are embedded in a release build of
// govax.
//
// govax carries many files inside its executable: help text, grammars, MACRO
// sources, and VAX images. The Go directive //go:embed stores them without
// compression, and the Go tools have no option to change that. This package
// supplies a second form of the files, one compressed archive for each package.
//
// # Two builds
//
// The build tag govax_zip ([Tag]) selects the form. A package that embeds files
// has two source files, and Go compiles one of them:
//
//   - embed_files.go is compiled without the tag. It embeds the files
//     themselves. "go build" and "go test" use it, so a fresh clone builds with
//     no extra step and never uses an old archive.
//   - embed_zip.go is compiled with the tag. It embeds the archive embed.zip
//     and opens it with [Open].
//
// Both files define a file system (fs.FS) with the same names and contents, so
// the rest of the package does not depend on the form. Read an embedded file
// with fs.ReadFile.
//
// The scripts cmd/govax/build.sh and tools/build first run the command
// internal/embedzip/gen, which writes the archives with [Build], and then
// compile with the tag. The archives are not committed.
//
// # Rules for maintainers
//
//   - A new package that embeds files needs both source files, and an entry in
//     the list targets in internal/embedzip/gen/main.go. TestTargetsComplete
//     fails if a package directly under internal/ has an embed_zip.go and no
//     entry. It cannot detect a package that has no embed_zip.go. One package,
//     internal/pli/sysdef, embeds its few small files without compression in
//     both builds.
//   - The same files must always produce the same archive. Build sorts the names
//     and records no times.
//   - A file is decompressed each time that it is opened. A caller that needs a
//     large file often should keep the contents.
//   - The package is a leaf. It imports only the standard library, so any
//     package can use it.
//
// docs/planning/PHASE-160 - a smaller image.md records the measurements behind
// the design.
package embedzip
