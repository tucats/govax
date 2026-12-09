// Package embedzip keeps a package's embedded files compressed in the
// govax executable (docs/planning/PHASE-160 - a smaller image.md).
//
// Go's //go:embed stores files as they are: every byte of a help file or
// a MACRO source is in the binary uncompressed. Go can't compress them
// while it builds, so a compressed copy has to exist before the build.
// govax does that with a build tag:
//
//   - A package that embeds files keeps its //go:embed of the files
//     themselves in a file built without the tag ("//go:build
//     !govax_zip"), so "go build", "go test", and "go install" work from
//     a fresh clone with no extra step, and are never stale.
//   - A second file, built with the tag ("//go:build govax_zip"),
//     embeds one archive, embed.zip, and serves it with Open.
//   - cmd/govax/build.sh runs "go run ./internal/embedzip/gen", which
//     writes each package's embed.zip from the package's own files (with
//     Build), then builds with "-tags govax_zip". The archives are never
//     committed (.gitignore).
//
// Either way the package exports an fs.FS with the same names and the
// same bytes; gen's test holds every archive to the files it is made
// from. A file is decompressed each time it is opened, which costs about
// a millisecond for the largest.
//
// The package is a leaf: it imports only the standard library.
package embedzip

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"io"
	"io/fs"
	"sort"
)

// Tag is the build tag that selects the compressed copies.
const Tag = "govax_zip"

// ArchiveName is the archive's file name in each package's directory.
const ArchiveName = "embed.zip"

// Open returns the archive in data as a file system. The archive is
// embedded in the executable, built by Build, so an error opening it
// can only be a broken build; Open panics on one.
//
// archive/zip's reader is an fs.FS itself: Open, ReadFile (through
// fs.ReadFile), and ReadDir all work, and the directories a member's
// name implies ("help" for "help/copy.hlp") are there too.
func Open(data []byte) fs.FS {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		panic("embedzip: the embedded archive is unreadable: " + err.Error())
	}

	return r
}

// Build returns an archive of every regular file in fsys, each under its
// name in fsys ("help/copy.hlp"), deflated at the best compression.
//
// The same files always give the same archive: the members are in name
// order and carry no time stamps, so a rebuild with nothing changed
// writes the same bytes.
func Build(fsys fs.FS) ([]byte, error) {
	var names []string

	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.Type().IsRegular() {
			names = append(names, name)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	// WalkDir already visits in lexical order within each directory; sort
	// the whole list so the order doesn't depend on that.
	sort.Strings(names)

	var buf bytes.Buffer

	w := zip.NewWriter(&buf)

	// The default compressor uses flate's default level; ask for its best.
	w.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestCompression)
	})

	for _, name := range names {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}

		// CreateHeader, not Create: Create would stamp the member with
		// the current time. A zero Modified leaves the time fields zero.
		f, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return nil, err
		}

		if _, err := f.Write(data); err != nil {
			return nil, err
		}
	}

	if err := w.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
