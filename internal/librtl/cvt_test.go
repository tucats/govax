package librtl

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// cvtRow is one of testdata/for114's part C rows: the call's arguments from
// for114.mar, and what VMS 7.1 gave from its log.
type cvtRow struct {
	title                    string
	inType, outType, options uint32
	nargs                    int
	in                       []byte
	status                   uint32
	out                      []byte
}

var (
	// CRn:	.LONG	in,out,^Xoptions,^Xflags (the argument count, bit 8 in place)
	cvtRowArgs = regexp.MustCompile(`^CR(\d+):\t\.LONG\t(-?\d+),(-?\d+),\^X([0-9A-F]+),\^X([0-9A-F]+)$`)
	// #Cn title in=hex s=status out=hex
	cvtRowLine = regexp.MustCompile(`^#C(\d+) (.*) in=([0-9A-F]+) s=([0-9A-F]+) out=([0-9A-F]+)$`)
)

// cvtRows reads part C: the arguments from for114.mar, the input's bytes and
// the results from VMS's run.
func cvtRows(t *testing.T) []cvtRow {
	t.Helper()

	var rows []cvtRow

	read := func(name string, each func(string)) {
		f, err := os.Open("../../testdata/for114/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()

		sc := bufio.NewScanner(f)
		for sc.Scan() {
			each(sc.Text())
		}
	}

	number := func(s string, base int) uint32 {
		n, err := strconv.ParseInt(s, base, 64)
		if err != nil {
			t.Fatalf("%q: %v", s, err)
		}

		return uint32(n)
	}

	read("for114.mar", func(line string) {
		m := cvtRowArgs.FindStringSubmatch(line)
		if m == nil {
			return
		}

		if n := int(number(m[1], 10)); n != len(rows) {
			t.Fatalf("row CR%d out of order", n)
		}

		rows = append(rows, cvtRow{
			inType: number(m[2], 10), outType: number(m[3], 10),
			options: number(m[4], 16), nargs: int(number(m[5], 16) & 0xFF),
		})
	})

	seen := 0

	read("vax/for114-vax.txt", func(line string) {
		m := cvtRowLine.FindStringSubmatch(line)
		if m == nil {
			return
		}

		n := int(number(m[1], 10))
		if n >= len(rows) {
			t.Fatalf("#C%d has no row in for114.mar", n)
		}

		r := &rows[n]
		r.title = m[2]
		r.in, _ = hex.DecodeString(m[3])
		r.status = number(m[4], 16)
		r.out, _ = hex.DecodeString(m[5])
		seen++
	})

	if seen != len(rows) || len(rows) != 1321 {
		t.Fatalf("%d rows in for114.mar, %d in VMS's log; want 1321", len(rows), seen)
	}

	return rows
}

// TestCVTConvertFloatAsVMS holds CVT$CONVERT_FLOAT to every row of
// testdata/for114's part C, as VMS 7.1 ran it: the status, and the output's
// bytes (VMS's program filled the output with 55s first, so a byte the
// routine didn't write shows as 55).
func TestCVTConvertFloatAsVMS(t *testing.T) {
	t.Parallel()

	failed := 0

	for n, r := range cvtRows(t) {
		status, out := convertFloat(r.in, r.inType, r.outType, r.options, r.nargs)

		got := bytes.Repeat([]byte{0x55}, len(r.out))
		copy(got, out)

		if status == r.status && bytes.Equal(got, r.out) {
			continue
		}

		if failed++; failed <= 40 {
			t.Errorf("#C%d %s\n\tgot  s=%08X out=%X\n\twant s=%08X out=%X", n, r.title, status, got, r.status, r.out)
		}
	}

	if failed > 0 {
		t.Errorf("%d rows differ", failed)
	}
}

// TestCVTArgumentsChecked: a refused argument writes nothing, and the checks
// come in the order the routine makes them.
func TestCVTArgumentsChecked(t *testing.T) {
	t.Parallel()

	one := []byte{0x80, 0x40, 0, 0}

	for _, c := range []struct {
		inType, outType, options uint32
		nargs                    int
		want                     uint32
	}{
		{0, 4, 0, 4, cvtInvOpt},
		{10, 4, 0, 5, cvtInvInpTyp},
		{0, 12, 0, 5, cvtInvOutTyp},
		{0, 4, 0x80, 5, cvtInvOpt},
		{0, 4, 0x05, 5, cvtInvOpt},
		{0, 4, 0x41, 5, cvtNormal},
	} {
		status, out := convertFloat(one, c.inType, c.outType, c.options, c.nargs)
		if status != c.want || (status != cvtNormal) != (out == nil) {
			t.Errorf("%+v: s=%08X out=%X, want s=%08X", c, status, out, c.want)
		}
	}
}

// TestCVTForeignPairs converts between foreign formats, which FORRTL never
// asks for: through the exact value, so 1.0 and -2.5 come out as each
// format's.
func TestCVTForeignPairs(t *testing.T) {
	t.Parallel()

	ones := map[uint32]string{
		4: "0000803F", 5: "000000000000F03F", 6: "4110000000000000", 7: "41100000",
		8: "4001800000000000", 9: "0000000000000000000000000000FF3F",
	}

	for in, inHex := range ones {
		for out, want := range ones {
			b, _ := hex.DecodeString(inHex)

			status, got := convertFloat(b, in, out, 0, 5)
			if status != cvtNormal || strings.ToUpper(hex.EncodeToString(got)) != want {
				t.Errorf("%d>%d: s=%08X out=%X, want %s", in, out, status, got, want)
			}
		}
	}
}

// TestCVTThroughTheShim calls CVT$CONVERT_FLOAT as a program does, the types
// and options by value: F's 1.0 to IEEE S in place, as FORRTL converts a
// copy of an item; with four arguments nothing is written; and IEEE T's 1.0
// to D into a buffer of its own.
func TestCVTThroughTheShim(t *testing.T) {
	t.Parallel()

	env := fixture(t)
	putLongword(t, env, 0x1000, 0x00004080) // F_floating 1.0

	if s := call(t, env, "CVT$CONVERT_FLOAT", 0x1000, 0, 0x1000, 4, 0); s != cvtNormal {
		t.Fatalf("F>S in place: %08X", s)
	}

	if got := longword(t, env, 0x1000); got != 0x3F800000 {
		t.Errorf("F>S in place: %08X, want 3F800000", got)
	}

	putLongword(t, env, 0x1100, 0x55555555)

	if s := call(t, env, "CVT$CONVERT_FLOAT", 0x1000, 4, 0x1100, 0); s != cvtInvOpt {
		t.Errorf("four arguments: %08X, want INVOPT", s)
	}

	if got := longword(t, env, 0x1100); got != 0x55555555 {
		t.Errorf("four arguments wrote %08X", got)
	}

	putLongword(t, env, 0x1200, 0)
	putLongword(t, env, 0x1204, 0x3FF00000) // IEEE T 1.0, little-endian

	if s := call(t, env, "CVT$CONVERT_FLOAT", 0x1200, 5, 0x1300, 1, 0); s != cvtNormal {
		t.Fatalf("T>D: %08X", s)
	}

	if lo, hi := longword(t, env, 0x1300), longword(t, env, 0x1304); lo != 0x00004080 || hi != 0 {
		t.Errorf("T>D: %08X %08X, want 00004080 00000000", lo, hi)
	}
}
