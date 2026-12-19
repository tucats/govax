package security

import (
	"errors"
	"fmt"
	"strings"
)

// Protection codes as text (docs/planning/PHASE-93 - file protection.md,
// A.4, "Forms and their errors" and "Display").
//
// A protection code is written as a list of categories, each with the
// letters of the access it gives:
//
//	(SYSTEM:RWED, OWNER:RWED, GROUP:RE, WORLD)
//
// A category's name may be shortened to its first letter (or any
// leading part), the separator may be ":" or "=", case doesn't matter,
// and letters may repeat (S:RRR). A category with no letters gives no
// access. A category left out of the list keeps what it had: a code is
// always merged into a base, the code it changes.

// categoryNames are the categories' names, in mask order.
var categoryNames = [...]string{"SYSTEM", "OWNER", "GROUP", "WORLD"}

// ErrUnknownCategory is the error ParseProtection gives for an item whose
// category isn't SYSTEM, OWNER, GROUP, or WORLD: DCL refuses it with
// %DCL-W-IVKEYW, naming Name.
type ErrUnknownCategory struct{ Name string }

func (e ErrUnknownCategory) Error() string {
	return fmt.Sprintf("security: %q is not SYSTEM, OWNER, GROUP, or WORLD", e.Name)
}

// ErrNoCategories is ParseProtection's error for a code with no
// categories at all, "()" or "": DCL's %DCL-W-VALREQ.
var ErrNoCategories = errors.New("security: no categories given")

// ErrRepeatedCategory is ParseProtection's error for a code naming a
// category twice, (S:R,S:W): SET's %SET-F-SYNTAX with -LIB-F-INVARG.
var ErrRepeatedCategory = errors.New("security: a category given twice")

// ErrBadAccess is the error ParseProtection gives for an item whose
// letters aren't R, W, E, and D: SET's %SET-F-SYNTAX with
// -LIB-F-SYNTAXERR, naming Item.
type ErrBadAccess struct{ Item string }

func (e ErrBadAccess) Error() string {
	return fmt.Sprintf("security: %q has a letter other than R, W, E, or D", e.Item)
}

// ParseProtection reads a protection code's text, with or without its
// parentheses, and returns base with each category the text names set to
// what the text gives it.
func ParseProtection(text string, base Protection) (Protection, error) {
	return ParseProtectionLetters(text, base, "RWED")
}

// DeviceLetters are a device's access letters, the protection bits in
// order: read, write, physical I/O, and logical I/O, as VMS shows a
// device's protection (S:RWPL,O:RWPL,G:R,W).
const DeviceLetters = "RWPL"

// DeviceAccessNames name a device's access bits in an ACE, as VMS's
// device ACLs name them.
var DeviceAccessNames = AccessNames{"READ", "WRITE", "PHYSICAL", "LOGICAL", "CONTROL"}

// VolumeLetters are a volume's access letters: read, write, create, and
// delete, as VMS shows a volume's protection (S:RWCD,O:RWCD,G:RW,W:R).
const VolumeLetters = "RWCD"

// VolumeAccessNames name a volume's access bits in an ACE (the Guide to
// System Security's volume class).
var VolumeAccessNames = AccessNames{"READ", "WRITE", "CREATE", "DELETE", "CONTROL"}

// ParseProtectionLetters is ParseProtection for an object class whose
// four access letters, bit 0 first, are letters: "RWED" for a file,
// DeviceLetters for a device. A letter not among them is ErrBadAccess.
func ParseProtectionLetters(text string, base Protection, letters string) (Protection, error) {
	s := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(text), " ", ""))
	s = strings.TrimSuffix(strings.TrimPrefix(s, "("), ")")

	if s == "" {
		return 0, ErrNoCategories
	}

	result := base

	var seen [len(categoryNames)]bool

	for _, item := range strings.Split(s, ",") {
		name, given, _ := strings.Cut(strings.Replace(item, "=", ":", 1), ":")

		c, ok := categoryNamed(name)
		if !ok {
			return 0, ErrUnknownCategory{Name: name}
		}

		if seen[c] {
			return 0, ErrRepeatedCategory
		}

		seen[c] = true

		access, ok := accessFromLetters(given, letters)
		if !ok {
			return 0, ErrBadAccess{Item: item}
		}

		result = result.With(c, access)
	}

	return result, nil
}

// categoryNamed returns the category whose name starts with name.
func categoryNamed(name string) (Category, bool) {
	if name == "" {
		return 0, false
	}

	for c, full := range categoryNames {
		if strings.HasPrefix(full, name) {
			return Category(c), true
		}
	}

	return 0, false
}

// accessFromLetters reads a category's letters, given, in any order and
// repeated, each one of letters, whose positions are the access bits.
func accessFromLetters(given, letters string) (Access, bool) {
	var a Access

	for _, l := range given {
		i := strings.IndexRune(letters, l)
		if i < 0 {
			return 0, false
		}

		a |= 1 << i
	}

	return a, true
}

// Text writes p as DCL's SHOW PROTECTION and F$ENVIRONMENT("PROTECTION")
// write a process's default protection: "SYSTEM=RWED, OWNER=RWED,
// GROUP=RE, WORLD=NO ACCESS". A category with no access is followed by
// "=" and none, or is its name alone when none is "" (F$ENVIRONMENT's
// "WORLD").
func (p Protection) Text(none string) string {
	parts := make([]string, len(categoryNames))

	for c, name := range categoryNames {
		letters := p.Allows(Category(c)).String()

		switch {
		case letters != "":
			parts[c] = name + "=" + letters
		case none != "":
			parts[c] = name + "=" + none
		default:
			parts[c] = name
		}
	}

	return strings.Join(parts, ", ")
}
