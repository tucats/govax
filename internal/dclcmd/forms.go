package dclcmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// The form commands (docs/planning/PHASE-161 - print queues.md, subtask
// 8; internal/jobqueue's forms.go has the rules): DEFINE/FORM name
// number, DELETE/FORM name, and SHOW QUEUE/FORM [name]. DEFINE/FORM and
// DELETE/FORM say nothing when they succeed and leave $STATUS
// JBC$_NORMAL, as VMS 7.1's did (testdata/prt161's F02 to F04, F19).
//
// QUEMAN checks DEFINE/FORM's values before it asks the queue manager
// anything: a /LENGTH or /WIDTH out of range is INVQUAVAL (F09, F10), a
// name that isn't one is QUEMAN's own INVFORNAM (F14). Margins too large
// for the page are the queue manager's JBC$_INCFORMPAR (F11), and a name
// or number another form has is JBC$_DUPFORMNAME or JBC$_DUPFORM (F06,
// F07, F12), checked before the form's consistency (F16).
//
// govax has no device control library (Decision 1): a /SETUP or
// /PAGE_SETUP naming a module is JBC$_NOTSUPPORTED, where VMS 7.1 took
// F15's /SETUP=PRT161MOD (it checks the module only when a job prints).

// FormQualifiers are DEFINE/FORM's qualifiers, the grammar's: the console
// reads each into a QueueQualifier.
var FormQualifiers = []string{
	"DESCRIPTION", "LENGTH", "WIDTH", "MARGIN", "STOCK", "TRUNCATE", "WRAP", "SHEET_FEED",
	"SETUP", "PAGE_SETUP",
}

// DefineForm is DEFINE/FORM name number with its qualifiers. A number that
// isn't one from 0 to 9999 is INVQUAVAL (unconfirmed: the probe gave
// none).
func (c *Context) DefineForm(name, number string, quals []QueueQualifier) error {
	if c.RTL == nil {
		return noQueues()
	}

	name = strings.ToUpper(strings.TrimSpace(name))
	if jobqueue.ValidFormName(name) != nil {
		return vmserrors.ConditionError{
			Status: vmsdef.QuemanInvForNam | stsInhibitMsg,
			Text:   "QUEMAN-F-INVFORNAM, '" + name + "' is an invalid form name",
		}
	}

	n, err := strconv.Atoi(strings.TrimSpace(number))
	if err != nil || n < 0 || n > jobqueue.MaxFormNumber {
		return invalidQueueValue(number, "FORM")
	}

	var sets []func(*jobqueue.Form)

	// /WRAP turns truncating off, so it goes first: a /TRUNCATE given with
	// it then makes the form inconsistent, as it should.
	var wrap, truncate func(*jobqueue.Form)

	for _, q := range quals {
		set, err := formAttribute(q)
		if err != nil {
			return err
		}

		switch q.Name {
		case "WRAP":
			wrap = set
		case "TRUNCATE":
			truncate = set
		default:
			if set != nil {
				sets = append(sets, set)
			}
		}
	}

	for _, s := range []func(*jobqueue.Form){wrap, truncate} {
		if s != nil {
			sets = append(sets, s)
		}
	}

	return c.queueDone(c.RTL.DefineForm(name, n, func(f *jobqueue.Form) {
		for _, s := range sets {
			s(f)
		}
	}))
}

// formAttribute reads one of DEFINE/FORM's qualifiers into a change to
// the form.
func formAttribute(q QueueQualifier) (func(*jobqueue.Form), error) {
	value := strings.TrimSpace(q.Value)

	switch q.Name {
	case "DESCRIPTION":
		return func(f *jobqueue.Form) { f.Description = q.Value }, nil
	case "LENGTH", "WIDTH":
		hi := jobqueue.MaxFormLength
		if q.Name == "WIDTH" {
			hi = jobqueue.MaxFormWidth
		}

		n, err := queueNumber(q, 1, hi)
		if err != nil {
			return nil, err
		}

		if q.Name == "LENGTH" {
			return func(f *jobqueue.Form) { f.Length = n }, nil
		}

		return func(f *jobqueue.Form) { f.Width = n }, nil
	case "MARGIN":
		return formMargins(q)
	case "STOCK":
		stock := strings.ToUpper(value)
		if jobqueue.ValidStockName(stock) != nil {
			return nil, invalidQueueValue(q.Value, q.Name)
		}

		return func(f *jobqueue.Form) { f.Stock = stock }, nil
	case "TRUNCATE":
		on := !q.Negated

		return func(f *jobqueue.Form) { f.Truncate = on }, nil
	case "WRAP":
		on := !q.Negated

		return func(f *jobqueue.Form) { f.SetWrap(on) }, nil
	case "SHEET_FEED":
		on := !q.Negated

		return func(f *jobqueue.Form) { f.SheetFeed = on }, nil
	case "SETUP", "PAGE_SETUP":
		if !q.Negated && (value != "" || len(q.List) > 0) {
			return nil, notSupported()
		}

		return nil, nil
	}

	return nil, nil
}

// formMargins reads /MARGIN=(TOP=n,BOTTOM=n,LEFT=n,RIGHT=n), any of them;
// a margin not named keeps its value. A keyword it doesn't have is DCL's
// IVKEYW, a value that isn't a number from 0 to the page's largest is
// INVQUAVAL (both unconfirmed).
func formMargins(q QueueQualifier) (func(*jobqueue.Form), error) {
	items := q.List
	if len(items) == 0 && q.Value != "" {
		items = []string{q.Value}
	}

	var sets []func(*jobqueue.Form)

	for _, item := range items {
		key, value, _ := strings.Cut(strings.TrimSpace(item), "=")
		key = strings.ToUpper(strings.TrimSpace(key))

		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < 0 || n > jobqueue.MaxFormWidth {
			return nil, invalidQueueValue(value, "MARGIN")
		}

		switch {
		case keywordAbbrev(key, "TOP"):
			sets = append(sets, func(f *jobqueue.Form) { f.MarginTop = n })
		case keywordAbbrev(key, "BOTTOM"):
			sets = append(sets, func(f *jobqueue.Form) { f.MarginBottom = n })
		case keywordAbbrev(key, "LEFT"):
			sets = append(sets, func(f *jobqueue.Form) { f.MarginLeft = n })
		case keywordAbbrev(key, "RIGHT"):
			sets = append(sets, func(f *jobqueue.Form) { f.MarginRight = n })
		default:
			return nil, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, key)
		}
	}

	return func(f *jobqueue.Form) {
		for _, s := range sets {
			s(f)
		}
	}, nil
}

// keywordAbbrev reports whether key is word or an abbreviation of it, as
// DCL takes a keyword.
func keywordAbbrev(key, word string) bool {
	return key != "" && strings.HasPrefix(word, key)
}

// DeleteForm is DELETE/FORM name: the form gone, unless it is DEFAULT or a
// queue or job has it (JBC$_REFERENCED). A refusal is DELETE's message
// with the reason under it (F20, F21). /LOG says so with DELETE's DELETED
// message (unconfirmed).
func (c *Context) DeleteForm(name string, log bool) error {
	name = strings.ToUpper(strings.TrimSpace(name))

	if c.RTL == nil {
		return deleteRefusal(name, vmsdef.Symbols["JBC$_JOBQUEDIS"])
	}

	err := c.RTL.DeleteForm(name)
	if err == nil {
		if log {
			c.Printf("%%DELETE-I-DELETED, %s deleted\n", name)
		}

		c.setStatus(jbcNormalStatus)

		return nil
	}

	st := corevms.QueueErrorStatus(err)
	if st == 0 {
		return err
	}

	return deleteRefusal(name, st)
}

// ShowForms is SHOW QUEUE/FORM [name] [/FULL]: the forms whose names match
// name, in order of name, under VMS 7.1's heading (F01, F05). A form of
// another stock shows it after its name; /FULL adds each form's
// attributes, the forms a blank line apart. None is JBC$_NOSUCHFORM
// (F22).
func (c *Context) ShowForms(name string, full bool) error {
	if c.RTL == nil {
		return noQueues()
	}

	forms, err := c.RTL.FormViews(name)
	if err != nil {
		return queueFailure(err)
	}

	c.Printf("%-37s%-9s%s\n%-37s%-9s%s\n", "Form name", "Number", "Description",
		"---------", "------", "-----------")

	for i, f := range forms {
		if full && i > 0 {
			c.Printf("\n")
		}

		// A title longer than a form's name may be has a line of its
		// own, and the number and description follow under their
		// headings: a name of 16 characters with its stock, 32 in all,
		// did at VMS 7.1 (testdata/prt211's N12, M12, and E12).
		title := formTitle(f)
		if len(title) > jobqueue.MaxFormName {
			c.Printf("%s\n", title)

			title = ""
		}

		c.Printf("%-37s%6d   %s\n", title, f.Number, f.Description)

		if full {
			attributes := formAttributes(f)
			c.writeWrapped("    "+attributes[0], attributes[1:], 4)
		}
	}

	c.setStatus(ssNormal | stsInhibitMsg)

	return nil
}

// formTitle is a form's name as SHOW QUEUE shows it: with its stock after
// it when that is another name ("PRT161_F (stock=PRT161_STOCK)").
func formTitle(f jobqueue.Form) string {
	if f.Stock == f.Name {
		return f.Name
	}

	return f.Name + " (stock=" + f.Stock + ")"
}

// formAttributes are a form's attributes as SHOW QUEUE/FORM/FULL lists
// them, in VMS 7.1's order: /LENGTH, /MARGIN (only the margins not 0),
// /SHEET_FEED, /STOCK, /TRUNCATE, /WIDTH, /WRAP. The display indents them
// four columns and wraps them as SHOW ENTRY/FULL wraps a job's options: a
// form with four margins and /WRAP has /WRAP on a second line
// (testdata/prt211's N, E, and L cases).
func formAttributes(f jobqueue.Form) []string {
	parts := []string{fmt.Sprintf("/LENGTH=%d", f.Length)}

	var margins []string

	for _, m := range []struct {
		name  string
		value int
	}{{"TOP", f.MarginTop}, {"BOTTOM", f.MarginBottom}, {"LEFT", f.MarginLeft}, {"RIGHT", f.MarginRight}} {
		if m.value != 0 {
			margins = append(margins, fmt.Sprintf("%s=%d", m.name, m.value))
		}
	}

	if len(margins) > 0 {
		parts = append(parts, "/MARGIN=("+strings.Join(margins, ",")+")")
	}

	if f.SheetFeed {
		parts = append(parts, "/SHEET_FEED")
	}

	parts = append(parts, "/STOCK="+f.Stock)

	if f.Truncate {
		parts = append(parts, "/TRUNCATE")
	}

	parts = append(parts, fmt.Sprintf("/WIDTH=%d", f.Width))

	if f.Wrap {
		parts = append(parts, "/WRAP")
	}

	return parts
}
