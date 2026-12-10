package lnm

// The locale logical names (docs/planning/PHASE-54, "Locale"): names a
// system manager defines system-wide, and a user can override with a
// process logical name, that tell programs how to format numbers and
// listings. LIBRTL's LIB$DIGIT_SEP, LIB$RADIX_POINT, LIB$CURRENCY, and
// LIB$LP_LINES read them, and so do the compilers' listings, through
// PrinterLines.

// Printer page lengths: the LIB$ manual's range for SYS$LP_LINES, and
// the default, United States paper's 66 lines.
const (
	PrinterLinesMin     = 30
	PrinterLinesMax     = 255
	PrinterLinesDefault = 66
)

// TranslateLocale translates a locale logical name "as a process, group,
// or system logical name, in that order" (the LIB$ manual's words for each
// locale routine): the first table of the three that has it gives its
// first equivalence string. ok is false when none does, or when db is
// nil (a caller with no logical names).
func (db *Database) TranslateLocale(name string) (value string, ok bool) {
	if db == nil {
		return "", false
	}

	for _, table := range []string{ProcessTableName, db.GroupTableName, SystemTableName} {
		if table == "" {
			continue
		}

		e, err := db.Translate(table, name, User, 0)
		if err == nil && len(e.Equivalences) > 0 {
			return e.Equivalences[0].Value, true
		}
	}

	return "", false
}

// PrinterLines is LIB$LP_LINES's answer, the number of lines on a
// printer page: SYS$LP_LINES translated and read as a decimal number (an
// optional sign, then digits, as LIB$CVT_DTB reads it); anything that
// fails, or a value outside 30 to 255, gives 66. A listing's page is this
// less six, the LIB$ manual's three lines of top margin and three of
// bottom margin (ListingPageLines).
func (db *Database) PrinterLines() int {
	text, ok := db.TranslateLocale("SYS$LP_LINES")
	if !ok {
		return PrinterLinesDefault
	}

	value, ok := decimal(text)
	if !ok || value < PrinterLinesMin || value > PrinterLinesMax {
		return PrinterLinesDefault
	}

	return value
}

// ListingPageLines is how many lines a listing file's page has, its
// heading included: PrinterLines less the six lines of margin the LIB$
// manual's LIB$LP_LINES suggests (three at the top, three at the
// bottom), 60 by default. The print symbiont's DEFAULT form, 66 lines
// with a bottom margin of 6, prints such a page on one sheet.
func (db *Database) ListingPageLines() int {
	return db.PrinterLines() - 6
}

// decimal reads text as a signed decimal number, an optional + or -
// then digits; ok is false for anything else, or a value too large for
// a longword.
func decimal(text string) (int, bool) {
	negative := false
	if text != "" && (text[0] == '+' || text[0] == '-') {
		negative, text = text[0] == '-', text[1:]
	}

	value := 0

	for i := range len(text) {
		ch := text[i]
		if ch < '0' || ch > '9' {
			return 0, false
		}

		if value = value*10 + int(ch-'0'); value > 0xFFFFFFFF {
			return 0, false
		}
	}

	if negative {
		value = -value
	}

	return value, true
}
