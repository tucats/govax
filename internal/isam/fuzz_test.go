package isam

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// FuzzBucketLinks rewrites one bucket's link in a VMS file from
// testdata/idx88: its next pointer set to any VBN, and its last-bucket mark
// cleared or set. Random bytes rarely make a loop, which is why S2-1 hid from
// the readers' other fuzzing; here every input is a chain changed. Every
// reader must come back with an answer or an error, whatever the links say
// (docs/SECURITY.md, S2-1): a test that hangs is the finding. `go test` runs
// the seeds; `go test -fuzz FuzzBucketLinks ./internal/isam` fuzzes.
func FuzzBucketLinks(f *testing.F) {
	files := fuzzFiles(f)

	for i := range files {
		for _, pick := range []uint16{0, 1, 2, 3, 7} {
			for _, next := range []uint32{0, 1, 2, 4, 7, 12, 0xFFFFFFFF} {
				f.Add(uint8(i), pick, next, true)
				f.Add(uint8(i), pick, next, false)
			}
		}
	}

	f.Fuzz(func(t *testing.T, which uint8, pick uint16, next uint32, clearLast bool) {
		v := files[int(which)%len(files)]

		buckets := bucketVBNs(v)
		if len(buckets) == 0 {
			return
		}

		at := int(buckets[int(pick)%len(buckets)]-1) * BlockSize

		blocks := bytes.Clone(v.blocks)
		binary.LittleEndian.PutUint32(blocks[at+bktNext:], next)

		if clearLast {
			blocks[at+bktControl] &^= bktLast
		} else {
			blocks[at+bktControl] |= bktLast
		}

		g, err := Open(memoryBlocks(blocks), v.attr)
		if err != nil {
			return
		}

		for ref := range g.Keys {
			_ = g.Walk(ref, func(Entry) bool { return true })

			k := g.Keys[ref]
			for _, value := range [][]byte{bytes.Repeat([]byte{0xFF}, k.Size), make([]byte, k.Size)} {
				for _, match := range []Match{Equal, EqualOrNext, Next, EqualOrPrevious, Previous} {
					_, _ = g.Find(ref, value, match)
				}
			}
		}

		_, _ = g.CheckCompression()
		_ = g.Check()
		_ = g.Dump(&bytes.Buffer{})
	})
}

// fuzzFiles is the probe's files the fuzzing changes: those with an index
// of at least one level, so there are chains at two levels to change.
func fuzzFiles(f *testing.F) []*vmsFile {
	f.Helper()

	var files []*vmsFile

	for _, v := range readSaveSet(f, "../../testdata/idx88/vax/idx88.bck") {
		if _, skip := unreadable[v.name]; skip {
			continue
		}

		g, err := Open(v.blocks, v.attr)
		if err == nil && g.Keys[0].RootLevel > 0 {
			files = append(files, v)
		}
	}

	if len(files) == 0 {
		f.Fatal("no file of the probe has an index")
	}

	return files
}

// bucketVBNs lists a file's buckets, by the chains of its unchanged copy: each
// key's root and first data bucket, and the buckets along their levels.
func bucketVBNs(v *vmsFile) []uint32 {
	g, err := Open(v.blocks, v.attr)
	if err != nil {
		return nil
	}

	var list []uint32

	for _, k := range g.Keys {
		if !k.HasIndex() {
			continue
		}

		for _, start := range []uint32{k.RootVBN, k.FirstData} {
			vbn := start

			for range 1000 {
				at := int(vbn-1) * BlockSize
				if vbn == 0 || at+BlockSize > len(v.blocks) {
					break
				}

				list = append(list, vbn)

				if v.blocks[at+bktControl]&bktLast != 0 {
					break
				}

				vbn = binary.LittleEndian.Uint32(v.blocks[at+bktNext:])
			}
		}
	}

	return list
}
