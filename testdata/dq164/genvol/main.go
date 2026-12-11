// Command genvol makes the volume of the Phase 164 probe's second round
// (testdata/dq164/README.md, "Round 2"): an RX33 container,
// internal/anldisk/damage's sample volume given a quota file by govax
// (damage.BuildQuotaProbeVolume), with the round's MACRO program on it.
// From the repository root:
//
//	go run ./testdata/dq164/genvol
//
// It writes testdata/disks/dq164-r2.dsk, a copy of it, dq164-r2.orig, to
// keep as govax made it when VMS has changed the other, and
// testdata/dq164/volume2.txt, what was done to the volume, for reading
// VMS's log beside.
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/anldisk/damage"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "genvol:", err)
		os.Exit(1)
	}
}

func run() error {
	source, err := os.ReadFile(filepath.Join("testdata", "dq164", "acpq164.mar"))
	if err != nil {
		return err
	}

	records := bytes.Split(bytes.TrimRight(source, "\n"), []byte("\n"))

	var record strings.Builder

	fmt.Fprintf(&record, "# What testdata/dq164/genvol did to the second round's volume (written by it).\n\n")

	log := func(format string, args ...any) {
		fmt.Fprintf(&record, "- "+format+"\n", args...)
	}

	path := filepath.Join("testdata", "disks", "dq164-r2.dsk")
	if err := damage.BuildQuotaProbeVolume(path, records, log); err != nil {
		return err
	}

	if err := copyFile(path, strings.TrimSuffix(path, ".dsk")+".orig"); err != nil {
		return err
	}

	return os.WriteFile(filepath.Join("testdata", "dq164", "volume2.txt"), []byte(record.String()), 0o644)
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
