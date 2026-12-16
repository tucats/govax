package obj

import (
	"bytes"
	"os"
	"testing"
)

// The object language's readers are fuzzed (docs/SECURITY.md, finding
// S1-7): LINK, LIBRARY, and ANALYZE/OBJECT read object files a user
// gives them, and a reader that panics on a damaged one would end the
// command (in a multiuser system) or govax. Each reader must give an
// error, never panic. `go test` runs the seeds, an object file and its
// damaged copies; `go test -fuzz FuzzDecodeModule ./internal/obj` fuzzes.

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

		for i := 0; i < len(data); i += 97 {
			damaged := bytes.Clone(data)
			damaged[i] ^= 0xA5
			f.Add(damaged)
		}
	}
}

// FuzzDecodeModule: a whole object file, its records, then its module.
func FuzzDecodeModule(f *testing.F) {
	fuzzSeeds(f, "../../testdata/backup69/vax/pi.obj")

	f.Fuzz(func(t *testing.T, data []byte) {
		records, err := ReadRecords(bytes.NewReader(data))
		if err != nil {
			return
		}

		_, _ = Decode(records)
	})
}

// FuzzDecodeSubrecord: one GSD subrecord.
func FuzzDecodeSubrecord(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0, 0, 0})

	if records, err := ReadRecords(bytes.NewReader(mustRead(f, "../../testdata/backup69/vax/pi.obj"))); err == nil {
		for _, r := range records {
			if len(r) > 1 {
				f.Add(r[1:])
			}
		}
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, _ = DecodeSubrecord(data)
	})
}

// FuzzDecodeCommand: one TIR or DST command.
func FuzzDecodeCommand(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0x80})
	f.Add([]byte{0x7F, 0, 0})

	if records, err := ReadRecords(bytes.NewReader(mustRead(f, "../../testdata/backup69/vax/pi.obj"))); err == nil {
		for _, r := range records {
			if len(r) > 1 {
				f.Add(r[1:])
			}
		}
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, _ = DecodeCommand(data)
	})
}

func mustRead(f *testing.F, path string) []byte {
	f.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		f.Fatal(err)
	}

	return data
}
