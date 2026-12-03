package dcl

import (
	"errors"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestIDRefused checks that /id=, which eVAX's grammars gave every
// statement, is refused on each statement that could carry it, as any
// switch the statement doesn't take is (docs/planning/PHASE-142 - DCL API
// support.md, Decision 2).
func TestIDRefused(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"verb":      "grammar g\nverb show/id=1\n",
		"syntax":    "grammar g\nverb show\nsyntax show_x/id=2\n",
		"parameter": "grammar g\nverb show\nparameter what/id=3/prompt=\"What\"\n",
		"qualifier": "grammar g\nverb show\nqualifier full/id=4\n",
		"keyword":   "grammar g\ntype t\nkeyword one/id=5\n",
	}

	for kind, text := range cases {
		_, err := ParseGrammar(text)
		if !errors.Is(err, vmserrors.New(vmserrors.CLI_BADSWITCH)) {
			t.Errorf("%s with /id=: err = %v, want CLI_BADSWITCH", kind, err)
		}
	}
}

// TestUnknownSwitchRefused checks that a parameter or qualifier statement
// refuses a switch it doesn't take, as a verb and a keyword always have,
// and still takes every one it does.
func TestUnknownSwitchRefused(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"grammar g\nverb show\nparameter what/prompt=\"What\"/bogus\n",
		"grammar g\nverb show\nqualifier full/bogus=1\n",
	} {
		if _, err := ParseGrammar(text); !errors.Is(err, vmserrors.New(vmserrors.CLI_BADSWITCH)) {
			t.Errorf("ParseGrammar(%q): err = %v, want CLI_BADSWITCH", text, err)
		}
	}

	good := "grammar g\nverb copy\n" +
		"parameter from/type=$file/prompt=\"From\"/list/joinable\n" +
		"parameter to/type=$file/prompt=\"To\"/single/optional/separator=\"=\"\n" +
		"qualifier host/parameter=from\n" +
		"qualifier library/parameter=from/placement=positional\n" +
		"qualifier width/type=$integer/default=80/nonegatable\n" +
		"qualifier wide/alias=width\n" +
		"qualifier select/type=$any/list\n" +
		"qualifier mode/syntax=copy_mode\n" +
		"syntax copy_mode\n"
	if _, err := ParseGrammar(good); err != nil {
		t.Errorf("ParseGrammar of every switch: %v", err)
	}
}

// TestDeviceKeywordsAreVMSCodes checks that every keyword DEFINE/DEVICE's
// /DEVCLASS and /DEVTYPE take names a VMS device class or type (DC$_ or
// DT$_), whose code the command gives the device: the keywords have no
// numbers of their own.
func TestDeviceKeywordsAreVMSCodes(t *testing.T) {
	t.Parallel()

	g := loadEvaxGrammar(t)

	for _, check := range []struct {
		typeName string
		code     func(string) bool
	}{
		{"DEV_CLASS", func(name string) bool { _, ok := iodev.DeviceClassCode(name); return ok }},
		{"DEV_TYPE", func(name string) bool { _, ok := iodev.DeviceTypeCode(name); return ok }},
	} {
		typ := g.types[check.typeName]
		if typ == nil || len(typ.Keywords) == 0 {
			t.Fatalf("console grammar has no type %s", check.typeName)
		}

		for _, kw := range typ.Keywords {
			if !check.code(kw.Name) {
				t.Errorf("%s keyword %s names no VMS code", check.typeName, kw.Name)
			}
		}
	}
}
