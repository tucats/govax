package main

import (
	"bytes"
	"path/filepath"
	"testing"
)

// TestCopyProfileSettings: a copy leaves out vax.root and the keys that
// would make the new profile share the old one's files; a relative path,
// "none", and every other key are copied.
func TestCopyProfileSettings(t *testing.T) {
	t.Parallel()

	abs := filepath.Join(string(filepath.Separator)+"vax", "uaf.json")
	items := map[string]string{
		"vax.root":                  "/Volumes/Data/govax",
		"vax.default.volume.file":   "~/work.dsk",
		"vax.authorization.file":    abs,
		"vax.queue.file":            "queues/qman.json",
		"vax.default.system.file":   "none",
		"vax.console.prompt":        "$ ",
		"vax.printer.default.queue": "/tmp/spool",
	}

	var out bytes.Buffer

	got, err := copyProfileSettings(&out)("default", "testing", items)
	if err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"vax.root", "vax.default.volume.file", "vax.authorization.file"} {
		if _, ok := got[key]; ok {
			t.Errorf("%s copied", key)
		}
	}

	for _, key := range []string{"vax.queue.file", "vax.default.system.file", "vax.console.prompt", "vax.printer.default.queue"} {
		if _, ok := got[key]; !ok {
			t.Errorf("%s not copied", key)
		}
	}

	want := `%GOVAX-I-NOTCOPIED, vax.root not copied, so that the profiles don't share "/Volumes/Data/govax"` + "\n" +
		`%GOVAX-I-NOTCOPIED, vax.authorization.file not copied, so that the profiles don't share "` + abs + `"` + "\n" +
		`%GOVAX-I-NOTCOPIED, vax.default.volume.file not copied, so that the profiles don't share "~/work.dsk"` + "\n"
	if out.String() != want {
		t.Errorf("said\n%s\nwant\n%s", out.String(), want)
	}
}
