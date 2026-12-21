package ansilabel

import (
	"fmt"
	"time"
)

// Date is a label's date, as HDR1 keeps its creation and expiration
// dates: a year and the day of that year. The zero Date is "no date",
// written as a space and five zeros.
type Date struct {
	Year int // 1900 to 2099
	Day  int // 1 to 366; 0 for no date
}

// IsZero reports whether d is no date.
func (d Date) IsZero() bool { return d.Day == 0 }

// String is d as a label writes it, the 6-character Julian form
// "cyyddd": c a space for a year in the 1900s and a zero for the 2000s
// (the File Applications guide, 1.3.1.6.1), yy the year's last two
// digits, ddd the day of the year. No date is " 00000".
func (d Date) String() string {
	if d.IsZero() {
		return " 00000"
	}

	century := byte(' ')
	if d.Year >= 2000 {
		century = '0'
	}

	return fmt.Sprintf("%c%02d%03d", century, d.Year%100, d.Day)
}

// ParseDate reads a label's date. It reports false for anything but the
// "cyyddd" form with c a space or a zero, or for a day that isn't in its
// year. A day of 0, " 00000" or "000000", is no date.
func ParseDate(s string) (Date, bool) {
	if len(s) != 6 || (s[0] != ' ' && s[0] != '0') {
		return Date{}, false
	}

	n := 0

	for i := 1; i < 6; i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return Date{}, false
		}

		n = n*10 + int(c-'0')
	}

	year, day := n/1000, n%1000
	if day == 0 {
		return Date{}, true
	}

	year += 1900
	if s[0] == '0' {
		year += 100
	}

	if day > daysIn(year) {
		return Date{}, false
	}

	return Date{Year: year, Day: day}, true
}

// DateOf is the date of t in t's location, its time of day dropped.
func DateOf(t time.Time) Date {
	return Date{Year: t.Year(), Day: t.YearDay()}
}

// Time is the start of d's day in loc; the zero Time for no date.
func (d Date) Time(loc *time.Location) time.Time {
	if d.IsZero() {
		return time.Time{}
	}

	return time.Date(d.Year, time.January, d.Day, 0, 0, 0, 0, loc)
}

// Before reports whether d is earlier than e. No date is before every
// date.
func (d Date) Before(e Date) bool {
	if d.Year != e.Year {
		return d.Year < e.Year
	}

	return d.Day < e.Day
}

// daysIn is the number of days in year.
func daysIn(year int) int {
	if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
		return 366
	}

	return 365
}
