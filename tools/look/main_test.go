package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestParseScript: statements, strings with escapes, comments, and the
// errors.
func TestParseScript(t *testing.T) {
	t.Parallel()

	script, err := parseScript(`# a comment
LOGIN
type "SHOW TIME\r"   # typed
KEY PF1 KP7 CTRL/Z
DCL "WRITE SYS$OUTPUT \"a # b\""

SIZE 640 480
SHOT after-resize
CLICK "#keypad-button"
SCROLL 10
`)
	if err != nil {
		t.Fatal(err)
	}

	want := []statement{
		{2, "LOGIN", []string{}},
		{3, "TYPE", []string{"SHOW TIME\r"}},
		{4, "KEY", []string{"PF1", "KP7", "CTRL/Z"}},
		{5, "DCL", []string{`WRITE SYS$OUTPUT "a # b"`}},
		{7, "SIZE", []string{"640", "480"}},
		{8, "SHOT", []string{"after-resize"}},
		{9, "CLICK", []string{"#keypad-button"}},
		{10, "SCROLL", []string{"10"}},
	}

	if !reflect.DeepEqual(script, want) {
		t.Errorf("the script:\n%+v\nwant:\n%+v", script, want)
	}

	for _, bad := range []string{"JUMP", "TYPE", "SIZE 1", `TYPE "no end`, "LOGOUT now", "CLICK", "SCROLL"} {
		if _, err := parseScript(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}

	if _, err := parseScript(defaultScript); err != nil {
		t.Errorf("the default script: %v", err)
	}
}

// TestLoadTerminalScript: a terminal script loads by the web-govax
// connection, its INCLUDE from the library and its LOGIN the
// connection's dialog; a bad one is refused with the reason.
func TestLoadTerminalScript(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	good := filepath.Join(dir, "good.script")
	bad := filepath.Join(dir, "bad.script")

	if err := os.WriteFile(good, []byte("INCLUDE \"dcl.inc\"\nLOGIN SYSTEM\nDCL \"SHOW TIME\"\nLOGOUT\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(bad, []byte("DCL \"SHOW TIME\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := loadTerminalScript(good); err != nil {
		t.Errorf("good.script: %v", err)
	}

	if _, err := loadTerminalScript(bad); err == nil || !strings.Contains(err.Error(), "not a statement") {
		t.Errorf("bad.script: %v", err)
	}
}
