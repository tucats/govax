// Command gen writes each package's embed.zip, the compressed copy of its
// embedded files that cmd/govax/build.sh's build embeds (internal/embedzip;
// docs/planning/PHASE-160 - a smaller image.md). Run it from the repository's
// root, built without the govax_zip tag:
//
//	go run ./internal/embedzip/gen
//
// It reads each package's files through the package itself: built without
// the tag, the package's exported file system is its //go:embed of the
// files themselves, so the archive holds exactly what that directive
// names, and the patterns live in one place (the package's
// embed_files.go). An archive is rewritten only when its bytes change.
package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/embedzip"
	"github.com/tucats/govax/internal/fcalc"
	"github.com/tucats/govax/internal/ftnrtl"
	"github.com/tucats/govax/internal/mountcmd"
	"github.com/tucats/govax/internal/pcalc"
	"github.com/tucats/govax/internal/plirtl"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/sysdeflib"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/webline"
	"github.com/tucats/govax/internal/what"
)

// target is one package whose files are archived: its directory, from the
// repository's root, and its file system of the files themselves.
type target struct {
	dir  string
	fsys fs.FS
}

// targets are the packages with an embed_zip.go. TestTargetsComplete holds
// this list to the files on disk.
var targets = []target{
	{"internal/bootdata", bootdata.FS},
	{"internal/dclshr", dclshr.Files},
	{"internal/fcalc", fcalc.Files},
	{"internal/ftnrtl", ftnrtl.Files},
	{"internal/mountcmd", mountcmd.Files},
	{"internal/pcalc", pcalc.Files},
	{"internal/plirtl", plirtl.Files},
	{"internal/rtlimage", rtlimage.Files},
	{"internal/sysdeflib", sysdeflib.Files},
	{"internal/termscript", termscript.Library},
	{"internal/webline", webline.Files},
	{"internal/what", what.Files},
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "embedzip:", err)
		os.Exit(1)
	}
}

func run() error {
	if tagged {
		return fmt.Errorf("run gen without the %s tag", embedzip.Tag)
	}

	// The directories are relative to the root, so insist on being there.
	if _, err := os.Stat("go.mod"); err != nil {
		return fmt.Errorf("run from the repository's root (no go.mod here)")
	}

	var raw, packed int

	for _, t := range targets {
		data, err := embedzip.Build(t.fsys)
		if err != nil {
			return fmt.Errorf("%s: %w", t.dir, err)
		}

		size, err := rawSize(t.fsys)
		if err != nil {
			return fmt.Errorf("%s: %w", t.dir, err)
		}

		raw += size
		packed += len(data)

		name := filepath.Join(t.dir, embedzip.ArchiveName)

		// Leave an unchanged archive alone, so its time stamp says when
		// its files last changed.
		if old, err := os.ReadFile(name); err == nil && bytes.Equal(old, data) {
			continue
		}

		if err := os.WriteFile(name, data, 0o644); err != nil {
			return err
		}
	}

	fmt.Printf("embedzip: %d archives, %d bytes of files in %d\n", len(targets), raw, packed)

	return nil
}

// rawSize returns the total size of the regular files in fsys.
func rawSize(fsys fs.FS) (int, error) {
	total := 0

	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}

		info, err := d.Info()
		if err != nil {
			return err
		}

		total += int(info.Size())

		return nil
	})

	return total, err
}
