package dclcmd

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// The characteristic commands (docs/planning/PHASE-158 - rounding out
// LIB.md, subtask 4; internal/jobqueue's characteristics.go has the
// rules): DEFINE/CHARACTERISTIC name number, DELETE/CHARACTERISTIC name,
// and SHOW QUEUE/CHARACTERISTICS [name]. A queue's /CHARACTERISTICS is
// queues.go's queueAttribute. Each says nothing when it succeeds, as VMS
// 7.1's did, and leaves $STATUS JBC$_NORMAL.
//
// DELETE/CHARACTERISTIC's refusal is DELETE's message with the reason
// under it, as DELETE/QUEUE's is; VMS 7.1 gave, for one not defined:
//
//	%DELETE-W-SEARCHFAIL, error searching for L158_C1
//	-JBC-E-NOSUCHCHAR, no such characteristic

// DefineCharacteristic is DEFINE/CHARACTERISTIC name number. A number
// that isn't one from 0 to 127 is QUEMAN's INVQUAVAL, as a queue
// qualifier's bad value is (unconfirmed).
func (c *Context) DefineCharacteristic(name, number string) error {
	if c.RTL == nil {
		return noQueues()
	}

	n, err := strconv.Atoi(strings.TrimSpace(number))
	if err != nil || n < 0 || n > jobqueue.MaxCharacteristic {
		return invalidQueueValue(number, "CHARACTERISTIC")
	}

	return c.queueDone(c.RTL.DefineCharacteristic(strings.TrimSpace(name), n))
}

// DeleteCharacteristic is DELETE/CHARACTERISTIC name: the definition
// gone, unless a queue has it (JBC$_REFERENCED). /LOG says so with
// DELETE's DELETED message (unconfirmed: the probe never gave it).
func (c *Context) DeleteCharacteristic(name string, log bool) error {
	name = strings.ToUpper(strings.TrimSpace(name))

	if c.RTL == nil {
		return deleteRefusal(name, vmsdef.Symbols["JBC$_JOBQUEDIS"])
	}

	err := c.RTL.DeleteCharacteristic(name)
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

// deleteRefusal is DELETE/QUEUE's and DELETE/CHARACTERISTIC's failure:
// SEARCHFAIL for an object that isn't there (st JBC$_NOSUCHQUE or
// JBC$_NOSUCHCHAR), NOTDELETED for any other refusal, st's message under
// it. DELETE/FORM's is the same, SEARCHFAIL for JBC$_NOSUCHFORM.
func deleteRefusal(name string, st uint32) error {
	switch st &^ 7 {
	case vmsdef.Symbols["JBC$_NOSUCHQUE"] &^ 7, vmsdef.Symbols["JBC$_NOSUCHCHAR"] &^ 7,
		vmsdef.Symbols["JBC$_NOSUCHFORM"] &^ 7:
		return vmserrors.ConditionError{
			Status: deleteQueueSearchFail | stsInhibitMsg,
			Text:   "DELETE-W-SEARCHFAIL, error searching for " + name + "\n" + ConditionLine(st),
		}
	}

	return vmserrors.ConditionError{
		Status: deleteNotDeleted | stsInhibitMsg,
		Text:   "DELETE-E-NOTDELETED, error deleting " + name + "\n" + ConditionLine(st),
	}
}

// ShowCharacteristics is SHOW QUEUE/CHARACTERISTICS [name]: the
// characteristics whose names match name (every one when it is empty),
// in order of name, under a heading. The DCL Dictionary names the two
// columns; their widths are govax's (unconfirmed). None is JBC$_NOSUCHCHAR.
func (c *Context) ShowCharacteristics(name string) error {
	if c.RTL == nil {
		return noQueues()
	}

	list, err := c.RTL.Characteristics(strings.TrimSpace(name))
	if err != nil {
		return queueFailure(err)
	}

	c.Printf("%-31s %6s\n%-31s %6s\n", "Characteristic name", "Number", "-------------------", "------")

	for _, ch := range list {
		c.Printf("%-31s %6d\n", ch.Name, ch.Number)
	}

	c.setStatus(ssNormal | stsInhibitMsg)

	return nil
}

// queueCharacteristics reads a queue's /CHARACTERISTICS=(c,...): its
// values as numbers, a name looked up now (JBC$_NOSUCHCHAR for one not
// defined); /NOCHARACTERISTICS is none. A number out of range is
// INVQUAVAL.
func (c *Context) queueCharacteristics(q QueueQualifier) (corevms.QueueSet, error) {
	if q.Negated {
		return corevms.SetCharacteristics(nil), nil
	}

	values := q.List
	if len(values) == 0 && q.Value != "" {
		values = []string{q.Value}
	}

	for _, v := range values {
		if n, err := strconv.Atoi(v); err == nil && (n < 0 || n > jobqueue.MaxCharacteristic) {
			return nil, invalidQueueValue(v, q.Name)
		}
	}

	if c.RTL == nil {
		return nil, noQueues()
	}

	numbers, err := c.RTL.CharacteristicNumbers(values)
	if err != nil {
		return nil, queueFailure(err)
	}

	return corevms.SetCharacteristics(numbers), nil
}
