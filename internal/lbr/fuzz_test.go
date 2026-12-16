package lbr

import (
	"bytes"
	"os"
	"testing"
)

// A library's reader is fuzzed: LIBRARY, LINK, MACRO, and HELP read libraries a user has
// given them, and a reader that panics on a damaged one would end the
// command (in a multiuser system) or govax (docs/SECURITY.md, finding
// S1-7). Each must give an error, never panic. `go test` runs the seeds,
// real files and their damaged copies; `go test -fuzz FuzzOpen
// ./internal/lbr` fuzzes.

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

// FuzzOpen: a library opened, each index's modules read, and opened
// for an update.
func FuzzOpen(f *testing.F) {
	fuzzSeeds(f, "../../testdata/mar/macros/vax/gv_libmac.mlb", "../bootdata/files/diskquotahelp.hlb")

	f.Fuzz(func(t *testing.T, data []byte) {
		if l, err := Open(data); err == nil {
			for _, x := range l.Indexes {
				for _, k := range x.Keys {
					_, _ = l.Module(k.RFA)
					_, _ = l.HeaderBytes(k.RFA)
					_, _ = l.ModuleName(k.RFA)
				}
			}

			_, _ = l.UpdateHistory()
		}

		_, _ = OpenUpdater(data)
	})
}
