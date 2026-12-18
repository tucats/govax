package corevms

import (
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/security"
)

// TestObjectsRoundTrip: VMS$OBJECTS.DAT's records give back the kept
// disk profiles and the templates they were made from; a template as
// shipped isn't written.
func TestObjectsRoundTrip(t *testing.T) {
	t.Parallel()

	kept := map[string]iodev.SecurityProfile{
		"DUA3": {Owner: 0x00010004, Protection: 0xFA00},
		"DUA1": {Owner: 0x00C800C9, Protection: 0, ACL: aceFor(t, "(IDENTIFIER=[200,201],ACCESS=READ)")},
	}

	templates := defaultDeviceTemplates()
	i := slices.IndexFunc(templates, func(d deviceTemplate) bool { return d.name == "TERMINAL" })
	templates[i].profile.Protection = 0xEF00

	records := encodeObjects(kept, templates)

	want := []string{
		"GOVAX$OBJECTS 1",
		"DISK DUA1 00C800C9 0000 " + hexACL(kept["DUA1"].ACL),
		"DISK DUA3 00010004 FA00 -",
		"TEMPLATE TERMINAL 00010004 EF00 -",
	}

	if len(records) != len(want) {
		t.Fatalf("records %q, want %q", records, want)
	}

	for n := range want {
		if string(records[n]) != want[n] {
			t.Errorf("record %d %q, want %q", n+1, records[n], want[n])
		}
	}

	gotKept, gotTemplates, err := decodeObjects(records)
	if err != nil {
		t.Fatal(err)
	}

	for name, p := range kept {
		if !sameProfile(gotKept[name], p) {
			t.Errorf("%s: %+v, want %+v", name, gotKept[name], p)
		}
	}

	for n := range templates {
		if gotTemplates[n].name != templates[n].name || !sameProfile(gotTemplates[n].profile, templates[n].profile) {
			t.Errorf("template %s: %+v, want %+v", templates[n].name, gotTemplates[n].profile, templates[n].profile)
		}
	}
}

// TestObjectsBadFile: a file that isn't one of govax's, or has a record
// it can't read, is an error, and gives nothing.
func TestObjectsBadFile(t *testing.T) {
	t.Parallel()

	cases := [][]string{
		{},
		{"something else"},
		{"GOVAX$OBJECTS 1", "DISK DUA1 00010004"},
		{"GOVAX$OBJECTS 1", "DISK DUA1 XYZ FA00 -"},
		{"GOVAX$OBJECTS 1", "DISK DUA1 00010004 FA00 ZZ"},
		{"GOVAX$OBJECTS 1", "TEMPLATE NOSUCH 00010004 FA00 -"},
		{"GOVAX$OBJECTS 1", "TAPE MUA0 00010004 FA00 -"},
	}

	for _, c := range cases {
		var records [][]byte
		for _, line := range c {
			records = append(records, []byte(line))
		}

		if kept, templates, err := decodeObjects(records); !errors.Is(err, errObjects) || kept != nil || templates != nil {
			t.Errorf("%q: %v, %v, %v", c, kept, templates, err)
		}
	}
}

// aceFor is the ACE text gives, a device's: a UIC identifier needs no
// names.
func aceFor(t *testing.T, text string) []byte {
	t.Helper()

	ace, err := security.ParseACE(text, bat98Names{}, security.DeviceAccessNames)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}

	return ace
}

// hexACL is an ACL as the file writes it.
func hexACL(acl []byte) string { return strings.ToUpper(hex.EncodeToString(acl)) }
