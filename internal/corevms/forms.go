package corevms

import (
	"strings"

	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/vmsdef"
)

// Forms (docs/planning/PHASE-161 - print queues.md, subtask 8;
// internal/jobqueue's forms.go has the rules): DEFINE/FORM and
// DELETE/FORM ($SNDJBC's DEFINE_FORM and DELETE_FORM), and SHOW
// QUEUE/FORM's reading of them. Defining or deleting a form changes the
// database, so the queue manager must run here, and it needs OPER
// (JBC$_NOOPER), as the DCL Dictionary says DEFINE/FORM and DELETE/FORM
// do. Any process may read the forms.

// FormSet changes a form's attributes: DEFINE/FORM's qualifiers, or
// DEFINE_FORM's items.
type FormSet func(*jobqueue.Form)

var jbcNoSuchForm = vmsdef.Symbols["JBC$_NOSUCHFORM"]

// DefineForm is DEFINE/FORM name number: a new form, or the form of that
// name and number changed (jobqueue's DefineForm says what it refuses).
func (env *Environment) DefineForm(name string, number int, set FormSet) error {
	if st := env.MayCreateQueue(); st != 0 {
		return queueStatus(st)
	}

	return env.changeQueuesHere(func(d *jobqueue.Database) error {
		_, err := d.DefineForm(strings.TrimSpace(name), number, set)

		return err
	})
}

// DeleteForm is DELETE/FORM name: JBC$_NOSUCHFORM if it isn't defined,
// JBC$_REFERENCED for DEFAULT or a form a queue or job uses.
func (env *Environment) DeleteForm(name string) error {
	if st := env.MayCreateQueue(); st != 0 {
		return queueStatus(st)
	}

	return env.changeQueuesHere(func(d *jobqueue.Database) error {
		return d.DeleteForm(strings.TrimSpace(name))
	})
}

// FormNamed returns the name of the form numbered number, for an item
// that names a form by its number (DELETE_FORM's FORM_NUMBER, a queue's
// FORM_NUMBER): JBC$_NOSUCHFORM if no form has it.
func (env *Environment) FormNamed(number int) (string, error) {
	d, err := env.readStartedQueues()
	if err != nil {
		return "", err
	}

	if f := d.FormNumbered(number); f != nil {
		return f.Name, nil
	}

	return "", queueStatus(jbcNoSuchForm)
}

// FormViews is SHOW QUEUE/FORM's reading of the forms: those whose names
// match pattern (VMS's wildcards; "" is every form), in order of name. A
// pattern matching none is JBC$_NOSUCHFORM, as VMS 7.1's SHOW
// QUEUE/FORM of a missing form was (A.4's F22).
func (env *Environment) FormViews(pattern string) ([]jobqueue.Form, error) {
	d, err := env.readStartedQueues()
	if err != nil {
		return nil, err
	}

	pattern = strings.ToUpper(strings.TrimSpace(pattern))
	if pattern == "" {
		pattern = "*"
	}

	var forms []jobqueue.Form

	for _, f := range d.Forms {
		if lnm.Match(pattern, f.Name) {
			forms = append(forms, f)
		}
	}

	if len(forms) == 0 {
		return nil, queueStatus(jbcNoSuchForm)
	}

	return forms, nil
}
