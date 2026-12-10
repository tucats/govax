package jobqueue

import (
	"fmt"
	"slices"
	"strings"
)

// Queue characteristics (docs/planning/PHASE-158 - rounding out LIB.md,
// subtask 4). A characteristic is a number, 0 to 127, that stands for
// something about a queue that matters to the jobs it runs (a printer's
// ink, a batch queue's special hardware); the system manager may give a
// number a name (DEFINE/CHARACTERISTIC), and a queue has a set of them
// (INITIALIZE/QUEUE/CHARACTERISTICS=(...)). A job that asks for
// characteristics a queue hasn't stays pending there ("characterstic
// mismatch", print.go): a print job keeps its /CHARACTERISTICS (Phase
// 161), though SUBMIT's still aren't kept. A queue's are shown (SHOW
// QUEUE/FULL's /CHAR=(23,42), as VMS 7.1 shows them) and asked about
// ($GETQUI's QUI$_CHARACTERISTICS).
//
// The DCL Dictionary's rules: a name is 1 to 31 letters, digits, "$", and
// "_", with at least one letter; one name to a number; to change a
// characteristic, delete it and define it again. What VMS answers when a
// rule is broken is govax's choice (unconfirmed): JBC$_INVCHANAM for a bad
// name, JBC$_INVPARVAL for a number out of range, JBC$_DUPCHARNAME for a
// name defined with another number, JBC$_DUPCHARNUM for a number another
// name has, and JBC$_REFERENCED for deleting one a queue has. VMS 7.1
// answered JBC$_NOSUCHCHAR for deleting one that isn't defined
// (testdata/lib158's sessions).

// MaxCharacteristic is the highest characteristic number.
const MaxCharacteristic = 127

// MaxCharacteristicName is the longest characteristic name.
const MaxCharacteristicName = 31

// Characteristic is a characteristic's definition: its name and number.
type Characteristic struct {
	Name   string `json:"name"`
	Number int    `json:"number"`
}

// ValidCharacteristicName checks a characteristic's name: JBC$_INVCHANAM
// unless it is 1 to 31 letters, digits, "$", and "_", one of them a
// letter.
func ValidCharacteristicName(name string) error {
	if name == "" || len(name) > MaxCharacteristicName {
		return refuse("JBC$_INVCHANAM")
	}

	letter := false

	for _, ch := range name {
		switch {
		case ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z':
			letter = true
		case ch >= '0' && ch <= '9' || ch == '$' || ch == '_':
		default:
			return refuse("JBC$_INVCHANAM")
		}
	}

	if !letter {
		return refuse("JBC$_INVCHANAM")
	}

	return nil
}

// Characteristic returns the characteristic named name (any case), or
// nil.
func (d *Database) Characteristic(name string) *Characteristic {
	for i := range d.Characteristics {
		if strings.EqualFold(d.Characteristics[i].Name, name) {
			return &d.Characteristics[i]
		}
	}

	return nil
}

// CharacteristicNumbered returns the characteristic whose number is n,
// or nil.
func (d *Database) CharacteristicNumbered(n int) *Characteristic {
	for i := range d.Characteristics {
		if d.Characteristics[i].Number == n {
			return &d.Characteristics[i]
		}
	}

	return nil
}

// DefineCharacteristic is DEFINE/CHARACTERISTIC name number. Defining a
// name again with the number it has changes nothing.
func (d *Database) DefineCharacteristic(name string, number int) error {
	if err := ValidCharacteristicName(name); err != nil {
		return err
	}

	if number < 0 || number > MaxCharacteristic {
		return refuse("JBC$_INVPARVAL")
	}

	name = strings.ToUpper(name)

	if c := d.Characteristic(name); c != nil {
		if c.Number == number {
			return nil
		}

		return refuse("JBC$_DUPCHARNAME")
	}

	if d.CharacteristicNumbered(number) != nil {
		return refuse("JBC$_DUPCHARNUM")
	}

	d.Characteristics = append(d.Characteristics, Characteristic{Name: name, Number: number})
	slices.SortFunc(d.Characteristics, func(a, b Characteristic) int { return strings.Compare(a.Name, b.Name) })

	return nil
}

// DeleteCharacteristic is DELETE/CHARACTERISTIC name: JBC$_NOSUCHCHAR if
// it isn't defined, JBC$_REFERENCED while a queue has its number.
func (d *Database) DeleteCharacteristic(name string) error {
	c := d.Characteristic(name)
	if c == nil {
		return refuse("JBC$_NOSUCHCHAR")
	}

	for _, q := range d.Queues {
		if slices.Contains(q.Characteristics, c.Number) {
			return refuse("JBC$_REFERENCED")
		}
	}

	d.Characteristics = slices.DeleteFunc(d.Characteristics, func(x Characteristic) bool { return x.Name == c.Name })

	return nil
}

// SetCharacteristics makes numbers the queue's characteristics, in order,
// each once.
func (q *Queue) SetCharacteristics(numbers []int) {
	set := slices.Clone(numbers)
	slices.Sort(set)
	q.Characteristics = slices.Compact(set)

	if len(q.Characteristics) == 0 {
		q.Characteristics = nil
	}
}

// checkCharacteristics verifies the definitions: each name valid and in
// order, each number in range, no name or number twice.
func (d *Database) checkCharacteristics() error {
	numbers := map[int]bool{}

	for i, c := range d.Characteristics {
		if ValidCharacteristicName(c.Name) != nil || c.Name != strings.ToUpper(c.Name) {
			return fmt.Errorf("characteristic %q: not a characteristic name", c.Name)
		}

		if i > 0 && c.Name <= d.Characteristics[i-1].Name {
			return fmt.Errorf("characteristic %q: not in order of name, or defined twice", c.Name)
		}

		if c.Number < 0 || c.Number > MaxCharacteristic {
			return fmt.Errorf("characteristic %q: number %d is not from 0 to %d", c.Name, c.Number, MaxCharacteristic)
		}

		if numbers[c.Number] {
			return fmt.Errorf("characteristic %q: number %d has another name", c.Name, c.Number)
		}

		numbers[c.Number] = true
	}

	return nil
}
