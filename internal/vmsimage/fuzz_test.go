package vmsimage

import (
	"bytes"
	"encoding/binary"
	"os"
	"runtime"
	"testing"
)

// An image's reader is fuzzed: RUN, LINK, ANALYZE/IMAGE, and the debugger read images a user has
// given them, and a reader that panics on a damaged one would end the
// command (in a multiuser system) or govax (docs/SECURITY.md, finding
// S1-7). Each must give an error, never panic. `go test` runs the seeds,
// real files and their damaged copies; `go test -fuzz FuzzReadImage
// ./internal/vmsimage` fuzzes.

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

// FuzzReadImage: an image's header and tables read, and its sections
// looked at.
func FuzzReadImage(f *testing.F) {
	fuzzSeeds(f, "../../testdata/backup69/vax/pi.exe", "../../testdata/dbg/vax/trdbglnk.exe", "../rtlimage/hfsrtl.exe")

	f.Fuzz(func(t *testing.T, data []byte) {
		img, err := ReadImage(data)
		if err != nil {
			return
		}

		for _, s := range img.ISDs {
			_ = img.At(data, s.VPN<<9, 4)
		}

		_ = img.DSTBlockCount()
		_ = img.GSTRecordCount()
	})
}

// TestForgedGSTCount: a shareable image whose header claims 4 billion
// global symbol table records (the fuzzer's find) costs no more memory
// than its file could hold, not the 100 GB the count asks for
// (docs/SECURITY.md, finding S1-7).
func TestForgedGSTCount(t *testing.T) {
	data, err := os.ReadFile("../../testdata/backup69/vax/pi.exe")
	if err != nil {
		t.Fatal(err)
	}

	img, err := ReadImage(data)
	if err != nil {
		t.Fatal(err)
	}

	if img.SymDbgOffset == 0 {
		t.Fatal("the image has no symbol table block")
	}

	// Made shareable, with a global symbol table at block 2 of
	// ^XFFFFFFFF records (the 32-bit count, at the block's 24).
	h := bytes.Clone(data)
	h[IHDImageType] = TypeShareable
	binary.LittleEndian.PutUint32(h[IHDLinkFlags:], img.LinkFlags|IHDFlagIHSLONG)
	binary.LittleEndian.PutUint32(h[img.SymDbgOffset+4:], 2)
	binary.LittleEndian.PutUint32(h[img.SymDbgOffset+24:], 0xFFFFFFFF)

	var before, after runtime.MemStats

	runtime.ReadMemStats(&before)

	if _, err := ReadImage(h); err != nil {
		t.Fatal(err)
	}

	runtime.ReadMemStats(&after)

	if used := after.TotalAlloc - before.TotalAlloc; used > 16<<20 {
		t.Errorf("reading the image allocated %d bytes", used)
	}
}
