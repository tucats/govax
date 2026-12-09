package corevms

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/vmsdef"
)

// Queue characteristics (docs/planning/PHASE-158 - rounding out LIB.md,
// subtask 4; internal/jobqueue's characteristics.go has the rules):
// DEFINE/CHARACTERISTIC and DELETE/CHARACTERISTIC ($SNDJBC's
// DEFINE_CHARACTERISTIC and DELETE_CHARACTERISTIC), a queue's
// /CHARACTERISTICS, SHOW QUEUE/CHARACTERISTICS, and $GETQUI's
// DISPLAY_CHARACTERISTIC. Defining or deleting one is a change to the
// database, so the queue manager must run here, and it needs OPER
// (JBC$_NOOPER), as the DCL Dictionary says.

var (
	jbcNoSuchChar = vmsdef.Symbols["JBC$_NOSUCHCHAR"]
	jbcNoMoreChar = vmsdef.Symbols["JBC$_NOMORECHAR"]
)

// DefineCharacteristic is DEFINE/CHARACTERISTIC name number.
func (env *Environment) DefineCharacteristic(name string, number int) error {
	if st := env.MayCreateQueue(); st != 0 {
		return queueStatus(st)
	}

	return env.changeQueuesHere(func(d *jobqueue.Database) error {
		return d.DefineCharacteristic(name, number)
	})
}

// DeleteCharacteristic is DELETE/CHARACTERISTIC name.
func (env *Environment) DeleteCharacteristic(name string) error {
	if st := env.MayCreateQueue(); st != 0 {
		return queueStatus(st)
	}

	return env.changeQueuesHere(func(d *jobqueue.Database) error {
		return d.DeleteCharacteristic(name)
	})
}

// readStartedQueues is the database for a reading of it (SHOW QUEUE,
// $GETQUI): any session may read it, but not while it says the manager
// is stopped, or when there is none (JBC$_JOBQUEDIS).
func (env *Environment) readStartedQueues() (*jobqueue.Database, error) {
	m := env.System.queues
	if m.Path() == "" {
		return nil, queueStatus(jbcJobQueDis)
	}

	d, err := jobqueue.Read(m.path)
	if err != nil {
		return nil, err
	}

	if d.Manager.State != jobqueue.ManagerStarted {
		return nil, queueStatus(jbcJobQueDis)
	}

	return d, nil
}

// Characteristics is SHOW QUEUE/CHARACTERISTICS's reading: the
// characteristics whose names match pattern (wildcards; "" is every one),
// in order of name. None is JBC$_NOSUCHCHAR (unconfirmed).
func (env *Environment) Characteristics(pattern string) ([]jobqueue.Characteristic, error) {
	d, err := env.readStartedQueues()
	if err != nil {
		return nil, err
	}

	pattern = strings.ToUpper(pattern)
	if pattern == "" {
		pattern = "*"
	}

	var list []jobqueue.Characteristic

	for _, c := range d.Characteristics {
		if lnm.Match(pattern, c.Name) {
			list = append(list, c)
		}
	}

	if len(list) == 0 {
		return nil, queueStatus(jbcNoSuchChar)
	}

	return list, nil
}

// CharacteristicNumbers is /CHARACTERISTICS=(c,...)'s values as numbers:
// each a number from 0 to 127 or a defined characteristic's name, or a
// logical name for one (characteristicName).
// Anything else is JBC$_NOSUCHCHAR (unconfirmed: the DCL Dictionary says
// only that a name must be defined).
func (env *Environment) CharacteristicNumbers(values []string) ([]int, error) {
	var d *jobqueue.Database

	numbers := make([]int, 0, len(values))

	for _, v := range values {
		if n, err := strconv.Atoi(v); err == nil {
			if n < 0 || n > jobqueue.MaxCharacteristic {
				return nil, queueStatus(jbcInvParVal)
			}

			numbers = append(numbers, n)

			continue
		}

		if d == nil {
			var err error

			if d, err = env.readQueues(); err != nil {
				return nil, err
			}
		}

		c := d.Characteristic(env.characteristicName(v))
		if c == nil {
			return nil, queueStatus(jbcNoSuchChar)
		}

		numbers = append(numbers, c.Number)
	}

	return numbers, nil
}

// characteristicName is name through the process's logical names, as
// the DCL Dictionary's DEFINE/CHARACTERISTIC example defines SALES_FLOOR
// as the characteristic SECOND_FLOOR: translated (LNM$FILE_DEV, as a
// queue's name is) until it is no logical name.
func (env *Environment) characteristicName(name string) string {
	name = strings.ToUpper(strings.TrimSpace(name))

	for range lnm.MaxDepth {
		e, err := env.TranslateName("LNM$FILE_DEV", name, lnm.User, 0)
		if err != nil || e == nil || len(e.Equivalences) == 0 {
			break
		}

		name = strings.ToUpper(strings.TrimSpace(e.Equivalences[0].Value))
	}

	return name
}

// SetCharacteristics is a QueueSet that makes numbers the queue's
// characteristics (/CHARACTERISTICS; nil is /NOCHARACTERISTICS).
func SetCharacteristics(numbers []int) QueueSet {
	return func(q *jobqueue.Queue) { q.SetCharacteristics(numbers) }
}

// characteristicMask is a queue's characteristics as $GETQUI's
// QUI$_CHARACTERISTICS gives them: 128 bits, bit n set for number n,
// little-endian, 16 bytes.
func characteristicMask(numbers []int) []byte {
	mask := make([]byte, 16)

	for _, n := range numbers {
		if n >= 0 && n <= jobqueue.MaxCharacteristic {
			mask[n/8] |= 1 << (n % 8)
		}
	}

	return mask
}

// characteristicList is the numbers of a 128-bit mask, separated by
// commas: LIB$GETQUI's text for QUI$_CHARACTERISTICS ("23,42", round 3's
// G06), and F$GETQUI's.
func characteristicList(mask []byte) string {
	var parts []string

	for n := 0; n < len(mask)*8; n++ {
		if mask[n/8]&(1<<(n%8)) != 0 {
			parts = append(parts, strconv.Itoa(n))
		}
	}

	return strings.Join(parts, ",")
}
