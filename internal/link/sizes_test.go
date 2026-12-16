package link

import (
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/obj"
)

// The tests in this file hold LINK to SECURITY.md's S2-4: a PSECT's length,
// a repeated store's count, and a debug symbol table's offset are an
// object's longwords, and none of them may make LINK allocate what they
// claim before it has checked it. The memory tests aren't parallel, so the
// process's allocations while they run are their own.

// allocated runs f and returns how many bytes the process allocated meanwhile.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats

	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)

	return after.TotalAlloc - before.TotalAlloc
}

// isConfmem checks that err is LINK's CONFMEM.
func isConfmem(t *testing.T, err error) {
	t.Helper()

	var fe *FatalError
	if !errors.As(err, &fe) || !strings.Contains(fe.Error(), "CONFMEM") {
		t.Errorf("err = %v, want CONFMEM", err)
	}
}

// TestPsectPastP0: a PSECT of 4 GB, which MACRO makes from .BLKB, is
// CONFMEM without the 4 GB allocated first; so are two whose lengths wrap
// past 32 bits when summed.
func TestPsectPastP0(t *testing.T) {
	for _, src := range []string{
		".PSECT BIG,WRT,NOEXE\n\t.BLKB ^XFFFF0000\n.PSECT C,NOWRT,EXE\nGO::\tRET\n\t.END GO",
		".PSECT BIG,WRT,NOEXE\n\t.BLKB ^X80000000\n\t.BLKB ^X80000000\n\t.BLKB ^X1000\n.PSECT C,NOWRT,EXE\nGO::\tRET\n\t.END GO",
	} {
		var err error

		n := allocated(func() { _, err = linkSources(t, src) })

		isConfmem(t, err)

		if n > 64<<20 {
			t.Errorf("the link allocated %d MB", n>>20)
		}
	}
}

// TestLargeDemandZero: a writable PSECT of almost 1 GB, P0 space's most, with
// a longword stored at each end, links without holding the pages between
// them: they're demand-zero in the image, and never stored to.
func TestLargeDemandZero(t *testing.T) {
	var (
		img *Image
		err error
	)

	n := allocated(func() {
		img, err = linkSources(t, ".PSECT BIG,WRT,NOEXE\n\t.LONG 1\n\t.BLKB ^X3FF00000\n\t.LONG 2\n.PSECT C,NOWRT,EXE\nGO::\tRET\n\t.END GO")
	})
	if err != nil {
		t.Fatal(err)
	}

	if n > 64<<20 {
		t.Errorf("the link allocated %d MB", n>>20)
	}

	if len(img.Bytes) > 64*blockSize {
		t.Errorf("the image is %d blocks", len(img.Bytes)/blockSize)
	}
}

// forgedRepeat assembles a module whose .LONG 7[4] has its count changed to
// count: a repeated store of a longword that many times.
func forgedRepeat(t *testing.T, count uint32) *obj.Module {
	t.Helper()

	m := macroModule(t, ".PSECT D,WRT,NOEXE\n\t.LONG 7[4]\n.PSECT C,NOWRT,EXE\nGO::\tRET\n\t.END GO")

	var lw obj.Op

	for op := range obj.Op(256) {
		if op.String() == "STA_LW" {
			lw = op
		}
	}

	for _, r := range m.Records {
		tir, ok := r.(*obj.TIR)
		if !ok {
			continue
		}

		for i, c := range tir.Commands {
			if c.Op.String() == "STO_RL" && i > 0 {
				tir.Commands[i-1] = obj.Command{Op: lw, Value: count}

				return m
			}
		}
	}

	t.Fatal("no STO_RL in the module")

	return nil
}

// TestRepeatedStorePastSection: a repeated store whose count runs it past its
// section is refused in one check, not after storing a value at a time
// until it leaves the section.
func TestRepeatedStorePastSection(t *testing.T) {
	t.Parallel()

	for _, count := range []uint32{200, 1 << 20, 0xFFFFFFFF} {
		_, err := Link([]Input{{File: "R.OBJ", Module: forgedRepeat(t, count)}}, Options{ImageName: "T"})
		if err == nil {
			t.Errorf("count %d: linked", count)
		}
	}

	// The count it was assembled with still links.
	if _, err := Link([]Input{{File: "R.OBJ", Module: forgedRepeat(t, 4)}}, Options{ImageName: "T"}); err != nil {
		t.Errorf("count 4: %v", err)
	}
}

// TestDSTOffset: the debug symbol table doesn't grow to an offset past
// maxDST.
func TestDSTOffset(t *testing.T) {
	t.Parallel()

	l := &linker{}

	if err := l.writeDST(0xFFFFFF00, []byte{1}); !errors.Is(err, errDSTSize) {
		t.Errorf("writeDST: %v", err)
	}

	if err := l.writeDST(100, []byte{1}); err != nil || len(l.dst) != 101 {
		t.Errorf("writeDST at 100: %v, %d bytes", err, len(l.dst))
	}
}

// TestLinkYields: a link calls Options.Yield between its modules and between
// the pieces of a long repeated store, so the DCL command running it can give
// the machine up (docs/SECURITY.md, S2-8). A store of 1 MB is sixteen pieces.
func TestLinkYields(t *testing.T) {
	t.Parallel()

	yields := 0

	_, err := Link([]Input{
		{File: "A.OBJ", Module: macroModule(t, ".PSECT D,WRT,NOEXE\n\t.LONG 7[^X40000]\n.PSECT C,NOWRT,EXE\nGO::\tRET\n\t.END GO")},
		{File: "B.OBJ", Module: macroModule(t, ".PSECT E,WRT,NOEXE\n\t.LONG 1\n\t.END")},
	}, Options{ImageName: "T", Yield: func() bool { yields++; return false }})
	if err != nil {
		t.Fatal(err)
	}

	if yields < 2+16 {
		t.Errorf("%d yields, want at least %d", yields, 2+16)
	}
}
