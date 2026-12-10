package lnm

import "testing"

// TestPrinterLines checks LIB$LP_LINES's rule for SYS$LP_LINES: a number
// from 30 to 255, else 66; a listing's page is six lines fewer; a process
// name overrides a system one; and no database is the default.
func TestPrinterLines(t *testing.T) {
	var none *Database
	if got := none.PrinterLines(); got != 66 {
		t.Errorf("no database: %d, want 66", got)
	}

	cases := []struct {
		value string
		want  int
	}{
		{"", 66}, {"72", 72}, {"+40", 40}, {"30", 30}, {"255", 255},
		{"29", 66}, {"256", 66}, {"-60", 66}, {"6O", 66}, {" 60", 66},
	}

	for _, tc := range cases {
		db := NewDatabase(testUIC)
		if tc.value != "" {
			mustDefine(t, db, ProcessTableName, "SYS$LP_LINES", User, tc.value)
		}

		if got := db.PrinterLines(); got != tc.want {
			t.Errorf("SYS$LP_LINES %q: %d, want %d", tc.value, got, tc.want)
		}

		if got := db.ListingPageLines(); got != tc.want-6 {
			t.Errorf("SYS$LP_LINES %q: a listing's page %d, want %d", tc.value, got, tc.want-6)
		}
	}

	db := NewDatabase(testUIC)
	mustDefine(t, db, SystemTableName, "SYS$LP_LINES", Executive, "80")
	mustDefine(t, db, ProcessTableName, "SYS$LP_LINES", User, "50")

	if got := db.PrinterLines(); got != 50 {
		t.Errorf("process over system: %d, want 50", got)
	}
}
