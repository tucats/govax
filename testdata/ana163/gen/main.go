// Command gen makes the Phase 163 probe's volumes (testdata/ana163/README.md):
// five RX33 containers, each internal/anldisk/damage's sample volume, the
// first left whole and the others damaged, one kind of damage to a volume,
// for VMS's ANALYZE/DISK_STRUCTURE to judge. From the repository root:
//
//	go run ./testdata/ana163/gen
//
// It writes testdata/disks/ana163-N.dsk (N 0 to 4) and a copy of each,
// ana163-N.orig, to keep as it was when VMS's /REPAIR has changed the
// other; and testdata/ana163/volumes.txt, what was done to each volume, by
// file number, for reading VMS's log beside.
//
// The volumes of the run that VMS's log records are kept in
// testdata/ana163/volumes: what this command makes today may be laid out
// otherwise (README.md).
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/anldisk/damage"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

func run() error {
	var record strings.Builder

	fmt.Fprintf(&record, "# What testdata/ana163/gen did to each probe volume (written by it).\n")

	for i, spec := range damage.ProbeVolumes {
		path := filepath.Join("testdata", "disks", fmt.Sprintf("ana163-%d.dsk", i))

		fmt.Fprintf(&record, "\n%s (%s), %s:\n", spec.Label, filepath.Base(path), spec.What)

		log := func(format string, args ...any) {
			fmt.Fprintf(&record, "- "+format+"\n", args...)
		}

		if err := damage.BuildProbeVolume(i, path, log); err != nil {
			return err
		}

		if err := copyFile(path, strings.TrimSuffix(path, ".dsk")+".orig"); err != nil {
			return err
		}
	}

	return os.WriteFile(filepath.Join("testdata", "ana163", "volumes.txt"), []byte(record.String()), 0o644)
}

// copyFile copies a container.
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}

	defer in.Close()

	out, err := os.Create(to)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()

		return err
	}

	return out.Close()
}
