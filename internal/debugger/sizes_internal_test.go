package debugger

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/fortran/dbgtable"
)

// TestElementCount: an array's element count saturates past maxElements
// instead of overflowing, whatever its bounds.
func TestElementCount(t *testing.T) {
	t.Parallel()

	big := dbgtable.Bound{Known: true, Lower: -2147483648, Upper: 2147483647}

	for _, test := range []struct {
		bounds []dbgtable.Bound
		want   int64
	}{
		{[]dbgtable.Bound{{Known: true, Lower: 1, Upper: 3}}, 3},
		{[]dbgtable.Bound{{Known: true, Lower: 1, Upper: 3}, {Known: true, Lower: 0, Upper: 1}}, 6},
		{[]dbgtable.Bound{big}, maxElements + 1},
		{[]dbgtable.Bound{big, big, big}, maxElements + 1},
		{[]dbgtable.Bound{{Known: true, Lower: 1, Upper: 2000}, {Known: true, Lower: 1, Upper: 2000}}, maxElements + 1},
		{[]dbgtable.Bound{{Known: true, Lower: 1, Upper: 0}}, 0},
		{[]dbgtable.Bound{{Known: false}}, 1},
	} {
		if got := elementCount(test.bounds); got != test.want {
			t.Errorf("%v: %d, want %d", test.bounds, got, test.want)
		}
	}
}

// TestDepositForgedSize: DEPOSIT to a CHARACTER or LOGICAL variable whose size,
// from the debug symbol table, is past what VAX FORTRAN allows is refused
// before a buffer of that size is made.
func TestDepositForgedSize(t *testing.T) {
	t.Parallel()

	d := &Debugger{}

	for _, typ := range []string{dbgtable.Char, dbgtable.Logical} {
		p := fortranPlace{addr: 0x1000, size: 0xFFFFFF00, v: &dbgtable.Var{Type: typ}}

		if _, err := d.fortranValue(p, dataType{}, false, "'A'"); err == nil || !strings.Contains(err.Error(), "DEPOSIT") {
			t.Errorf("%s: %v", typ, err)
		}
	}
}
