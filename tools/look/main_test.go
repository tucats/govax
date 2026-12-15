package main

import (
	"reflect"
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
	}

	if !reflect.DeepEqual(script, want) {
		t.Errorf("the script:\n%+v\nwant:\n%+v", script, want)
	}

	for _, bad := range []string{"JUMP", "TYPE", "SIZE 1", `TYPE "no end`, "LOGOUT now", "CLICK"} {
		if _, err := parseScript(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}

	if _, err := parseScript(defaultScript); err != nil {
		t.Errorf("the default script: %v", err)
	}
}
