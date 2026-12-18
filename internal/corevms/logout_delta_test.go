package corevms

import "testing"

// TestAccountingDelta checks the accounting report's times, zero above all:
// a job that used no measurable CPU time shows "0 00:00:00.00", not the
// base date VMS's own report shows for it.
func TestAccountingDelta(t *testing.T) {
	t.Parallel()

	const second = 10_000_000 // 100-nanosecond units

	cases := []struct {
		name string
		t    uint64
		want string
	}{
		{"zero", 0, "0 00:00:00.00"},
		{"one tick", 100_000, "0 00:00:00.01"},
		{"under a tick", 99_999, "0 00:00:00.00"},
		{"a day and more", (86_400 + 3_723) * second, "1 01:02:03.00"},
	}

	for _, c := range cases {
		if got := accountingDelta(c.t); got != c.want {
			t.Errorf("%s: accountingDelta(%d) = %q, want %q", c.name, c.t, got, c.want)
		}
	}
}
