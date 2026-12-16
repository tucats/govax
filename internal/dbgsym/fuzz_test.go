package dbgsym

import (
	"bytes"
	"os"
	"testing"

	"github.com/tucats/govax/internal/vmsimage"
)

// An image's debug symbols' reader is fuzzed: the debugger and a traceback read the tables of images a user has
// given them, and a reader that panics on a damaged one would end the
// command (in a multiuser system) or govax (docs/SECURITY.md, finding
// S1-7). Each must give an error, never panic. `go test` runs the seeds,
// real files and their damaged copies; `go test -fuzz FuzzRead
// ./internal/dbgsym` fuzzes.

// fuzzSeeds adds each file's bytes to f, with damaged copies: cut short
// at a few lengths, and with a byte changed here and there.
func fuzzSeeds(f *testing.F, paths ...string) {
	f.Helper()

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}

		f.Add(data)

		for _, n := range []int{1, 2, 7, 64, len(data) / 3, len(data) / 2, len(data) - 1} {
			if n > 0 && n < len(data) {
				f.Add(data[:n])
			}
		}

		for i := 0; i < len(data); i += max(97, len(data)/64) {
			damaged := bytes.Clone(data)
			damaged[i] ^= 0xA5
			f.Add(damaged)
		}
	}
}

// FuzzRead: an image's debug symbol table, debug module table, and
// global symbol table.
func FuzzRead(f *testing.F) {
	fuzzSeeds(f, "../../testdata/dbg/vax/trdbglnk.exe", "../../testdata/dbg/vax/dbgtrc.exe", "../../testdata/dbg85/vax/dbg85.exe")

	f.Fuzz(func(t *testing.T, data []byte) {
		img, err := vmsimage.ReadImage(data)
		if err != nil {
			return
		}

		_, _ = Read(img, data, 0)
		_, _ = ReadGlobals(data, 0x200)
	})
}

// FuzzReadDST: a debug symbol table on its own.
func FuzzReadDST(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{1, 0xBC})

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ReadDST(data, 0)
	})
}
