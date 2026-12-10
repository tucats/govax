package jobqueue

import (
	"fmt"
	"slices"
	"strings"
)

// Forms (docs/planning/PHASE-161 - print queues.md, Decision 12). A form
// is a name and a number for a kind of paper and the part of it printed
// on: the page's length in lines and width in columns, the margins left
// blank on each side, and its stock, the paper itself. A printer queue
// has a form mounted (/FORM_MOUNTED) and a default form its jobs get when
// they name none (/DEFAULT=FORM=); a job whose form's stock isn't the
// mounted form's stock waits, "form/stock mismatch", for the operator to
// mount paper of that stock.
//
// The rules, from the DCL Dictionary's DEFINE/FORM and what VMS 7.1 did
// (the phase doc's A.4, cases F01 to F22, and A.5's M02 to M04):
//
//   - DEFAULT, number 0, always exists: 66 lines by 132 columns, a bottom
//     margin of 6, stock DEFAULT, "System-defined default", truncating.
//     It can't be deleted (JBC$_REFERENCED).
//   - A name is 1 to 31 letters, digits, "$", and "_", one at least a
//     letter (JBC$_INVFORNAM); a number 0 to 9999 (the Dictionary's
//     range; VMS 7.1 took 1000, and refusing 10000 with JBC$_INVPARVAL is
//     govax's choice, unconfirmed).
//   - A new form's description and stock are its name, its length 66, its
//     width 132, its bottom margin 6, and it truncates unless /WRAP.
//   - DEFINE/FORM of a name with the number it has changes the form; of
//     a name with another number is JBC$_DUPFORMNAME, of a number another
//     name has JBC$_DUPFORM (number 0 is DEFAULT's).
//   - The length is 1 to 255 and the width 1 to 65535 (VMS 7.1's DCL
//     refused 0 for either); the top and bottom margins together leave at
//     least one line, and the left and right at least one column
//     (JBC$_INCFORMPAR: VMS 7.1 refused margins of 25 lines on a 20-line
//     form; that a page of one line or column is allowed is govax's
//     reading, unconfirmed). /WRAP and /TRUNCATE together are
//     JBC$_INCFORMPAR (the Dictionary: "incompatible").
//   - A form's stock can't change while a queue or job uses the form
//     (JBC$_STKNOTCHANGE, the Dictionary's rule), and a form in use can't
//     be deleted (JBC$_REFERENCED). Whether a job's use counts, as a
//     queue's did on VMS 7.1, is unconfirmed.
//   - Attributes a redefinition doesn't give keep their values (govax's
//     choice, unconfirmed: VMS 7.1's F08 changed a form whose other
//     attributes were the defaults).
//
// /SETUP and /PAGE_SETUP (device control modules) aren't kept: govax has
// no device control library (Decision 1).

// DefaultFormName is the form every system has, number 0.
const DefaultFormName = "DEFAULT"

// The limits of a form's fields.
const (
	MaxFormName        = 31
	MaxFormNumber      = 9999
	MaxFormDescription = 255
	MaxFormLength      = 255   // FORM_LENGTH is one byte
	MaxFormWidth       = 65535 // FORM_WIDTH is two bytes
	MaxStockName       = 31
)

// A new form's attributes.
const (
	DefaultFormLength = 66
	DefaultFormWidth  = 132
	DefaultMargin     = 6 // the bottom margin
)

// Form is one form's definition.
type Form struct {
	// Name and Number name the form; neither changes once defined.
	Name   string `json:"name"`
	Number int    `json:"number"`

	// Description is /DESCRIPTION's text, the name when not given.
	Description string `json:"description"`

	// Length is the page's length in lines, Width its width in columns.
	Length int `json:"length"`
	Width  int `json:"width"`

	// The margins: blank lines at the page's top and bottom, blank columns
	// at its left and right.
	MarginTop    int `json:"margin_top,omitempty"`
	MarginBottom int `json:"margin_bottom"`
	MarginLeft   int `json:"margin_left,omitempty"`
	MarginRight  int `json:"margin_right,omitempty"`

	// Stock is the paper's name, the form's name when not given.
	Stock string `json:"stock"`

	// Truncate cuts a line at the page's width, Wrap continues it on the
	// next line; with neither, the printer prints as much as it can.
	Truncate bool `json:"truncate,omitempty"`
	Wrap     bool `json:"wrap,omitempty"`

	// SheetFeed pauses the job at each page's end for a new sheet.
	SheetFeed bool `json:"sheet_feed,omitempty"`
}

// NewForm returns a form named name, numbered number, with a new form's
// attributes.
func NewForm(name string, number int) Form {
	name = strings.ToUpper(name)

	return Form{
		Name:         name,
		Number:       number,
		Description:  name,
		Length:       DefaultFormLength,
		Width:        DefaultFormWidth,
		MarginBottom: DefaultMargin,
		Stock:        name,
		Truncate:     true,
	}
}

// defaultForm is DEFAULT as every system has it.
func defaultForm() Form {
	f := NewForm(DefaultFormName, 0)
	f.Description = "System-defined default"

	return f
}

// SetWrap is /WRAP (on) or /NOWRAP: wrapping turns truncating off, as a
// form defined /WRAP doesn't truncate (VMS 7.1's PRT161_F); /TRUNCATE,
// if given too, is the caller's to set after, making the form
// inconsistent.
func (f *Form) SetWrap(on bool) {
	f.Wrap = on
	if on {
		f.Truncate = false
	}
}

// Lines is how many lines a page of the form holds: its length less its
// top and bottom margins (60 for DEFAULT).
func (f *Form) Lines() int { return f.Length - f.MarginTop - f.MarginBottom }

// Columns is how many columns a line of the form holds: its width less
// its left and right margins.
func (f *Form) Columns() int { return f.Width - f.MarginLeft - f.MarginRight }

// ValidFormName checks a form's name: JBC$_INVFORNAM
// unless it is 1 to 31 letters, digits, "$", and "_", one of them a
// letter.
func ValidFormName(name string) error {
	if name == "" || len(name) > MaxFormName {
		return refuse("JBC$_INVFORNAM")
	}

	letter := false

	for _, ch := range name {
		switch {
		case ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z':
			letter = true
		case ch >= '0' && ch <= '9' || ch == '$' || ch == '_':
		default:
			return refuse("JBC$_INVFORNAM")
		}
	}

	if !letter {
		return refuse("JBC$_INVFORNAM")
	}

	return nil
}

// ValidStockName checks a stock's name: JBC$_INVFORNAM unless it is 1 to
// 31 letters, digits, "$", and "_" (the DCL Dictionary's /STOCK, which
// asks for no letter).
func ValidStockName(name string) error {
	if name == "" || len(name) > MaxStockName {
		return refuse("JBC$_INVFORNAM")
	}

	for _, ch := range name {
		ok := ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' ||
			ch == '$' || ch == '_'
		if !ok {
			return refuse("JBC$_INVFORNAM")
		}
	}

	return nil
}

// check verifies one form's fields: the JBC condition naming what is
// wrong (INVFORNAM, INVPARVAL, or INCFORMPAR) and why, or "" and nil.
func (f *Form) check() (string, error) {
	if ValidFormName(f.Name) != nil || f.Name != strings.ToUpper(f.Name) {
		return "JBC$_INVFORNAM", fmt.Errorf("%q is not a form name", f.Name)
	}

	if ValidStockName(f.Stock) != nil {
		return "JBC$_INVFORNAM", fmt.Errorf("stock %q is not a stock name", f.Stock)
	}

	switch {
	case f.Number < 0 || f.Number > MaxFormNumber:
		return "JBC$_INVPARVAL", fmt.Errorf("number %d is not from 0 to %d", f.Number, MaxFormNumber)
	case len(f.Description) > MaxFormDescription:
		return "JBC$_INVPARVAL", fmt.Errorf("a description longer than %d characters", MaxFormDescription)
	case f.Length < 1 || f.Length > MaxFormLength:
		return "JBC$_INVPARVAL", fmt.Errorf("length %d is not from 1 to %d", f.Length, MaxFormLength)
	case f.Width < 1 || f.Width > MaxFormWidth:
		return "JBC$_INVPARVAL", fmt.Errorf("width %d is not from 1 to %d", f.Width, MaxFormWidth)
	case f.MarginTop < 0 || f.MarginBottom < 0 || f.MarginLeft < 0 || f.MarginRight < 0:
		return "JBC$_INVPARVAL", fmt.Errorf("a negative margin")
	case f.Lines() < 1:
		return "JBC$_INCFORMPAR", fmt.Errorf("margins of %d lines on a page of %d", f.MarginTop+f.MarginBottom, f.Length)
	case f.Columns() < 1:
		return "JBC$_INCFORMPAR", fmt.Errorf("margins of %d columns on a page of %d", f.MarginLeft+f.MarginRight, f.Width)
	case f.Wrap && f.Truncate:
		return "JBC$_INCFORMPAR", fmt.Errorf("both wrapping and truncating")
	}

	return "", nil
}

// Form returns the form named name (any case), or nil.
func (d *Database) Form(name string) *Form {
	for i := range d.Forms {
		if strings.EqualFold(d.Forms[i].Name, name) {
			return &d.Forms[i]
		}
	}

	return nil
}

// FormNumbered returns the form whose number is n, or nil.
func (d *Database) FormNumbered(n int) *Form {
	for i := range d.Forms {
		if d.Forms[i].Number == n {
			return &d.Forms[i]
		}
	}

	return nil
}

// formReferenced reports whether a queue (its mounted or default form) or
// a job uses the form named name.
func (d *Database) formReferenced(name string) bool {
	for _, q := range d.Queues {
		if strings.EqualFold(q.Form, name) || strings.EqualFold(q.DefaultForm, name) {
			return true
		}
	}

	for _, j := range d.Jobs {
		if strings.EqualFold(j.Form, name) {
			return true
		}
	}

	return false
}

// DefineForm is DEFINE/FORM name number (and $SNDJBC's DEFINE_FORM): a
// new form with NewForm's attributes changed by set, or the form of that
// name and number changed by set. created says which it was. A bad name
// is JBC$_INVFORNAM, a name with another number JBC$_DUPFORMNAME, a
// number another name has JBC$_DUPFORM; a bad value JBC$_INVPARVAL or
// JBC$_INCFORMPAR, and a new stock for a form in use JBC$_STKNOTCHANGE,
// changing nothing.
func (d *Database) DefineForm(name string, number int, set func(*Form)) (created bool, err error) {
	if err := ValidFormName(name); err != nil {
		return false, err
	}

	if number < 0 || number > MaxFormNumber {
		return false, &Refusal{Name: "JBC$_INVPARVAL", Detail: fmt.Sprintf("form number %d", number)}
	}

	old := d.Form(name)

	switch {
	case old != nil && old.Number != number:
		return false, refuse("JBC$_DUPFORMNAME")
	case old == nil && d.FormNumbered(number) != nil:
		return false, refuse("JBC$_DUPFORM")
	}

	f := NewForm(name, number)
	if old != nil {
		f = *old
	}

	if set != nil {
		set(&f)
	}

	f.Name, f.Number = strings.ToUpper(name), number // not set's to change

	if bad, err := f.check(); err != nil {
		return false, &Refusal{Name: bad, Detail: err.Error()}
	}

	if old == nil {
		d.Forms = append(d.Forms, f)
		d.sortForms()

		return true, nil
	}

	if !strings.EqualFold(f.Stock, old.Stock) && d.formReferenced(old.Name) {
		return false, refuse("JBC$_STKNOTCHANGE")
	}

	*old = f

	return false, nil
}

// DeleteForm is DELETE/FORM name: JBC$_NOSUCHFORM if it isn't defined,
// JBC$_REFERENCED for DEFAULT or a form in use.
func (d *Database) DeleteForm(name string) error {
	f := d.Form(name)
	if f == nil {
		return refuse("JBC$_NOSUCHFORM")
	}

	if f.Name == DefaultFormName || d.formReferenced(f.Name) {
		return refuse("JBC$_REFERENCED")
	}

	gone := f.Name
	d.Forms = slices.DeleteFunc(d.Forms, func(x Form) bool { return x.Name == gone })

	return nil
}

// sortForms keeps the forms in order of name, as SHOW QUEUE/FORM lists
// them.
func (d *Database) sortForms() {
	slices.SortFunc(d.Forms, func(a, b Form) int { return strings.Compare(a.Name, b.Name) })
}

// ensureDefaultForm adds DEFAULT to a database without it: a Version 1
// file's, or one written by hand.
func (d *Database) ensureDefaultForm() {
	if d.Form(DefaultFormName) == nil {
		d.Forms = append(d.Forms, defaultForm())
		d.sortForms()
	}
}

// checkForms verifies the forms: DEFAULT there with number 0; each form's
// fields; the names in order, no name or number twice.
func (d *Database) checkForms() error {
	if f := d.Form(DefaultFormName); f == nil || f.Number != 0 {
		return fmt.Errorf("form DEFAULT, number 0, isn't in the file")
	}

	numbers := map[int]bool{}

	for i := range d.Forms {
		f := &d.Forms[i]

		if _, err := f.check(); err != nil {
			return fmt.Errorf("form %q: %w", f.Name, err)
		}

		if i > 0 && f.Name <= d.Forms[i-1].Name {
			return fmt.Errorf("form %q: not in order of name, or defined twice", f.Name)
		}

		if numbers[f.Number] {
			return fmt.Errorf("form %q: number %d has another name", f.Name, f.Number)
		}

		numbers[f.Number] = true
	}

	return nil
}
