package dclcmd

import (
	"strings"
	"testing"
)

// TestLibraryAsksForFile: a LIBRARY that names a library and nothing to
// do with it is asked for its input file, as VMS 7.1's was
// (testdata/dcl211's C12): "_File: ", again after an empty reply. The
// reply is the input. Ctrl/Z at the prompt drops the command, and an
// operation that needs no input file isn't asked.
func TestLibraryAsksForFile(t *testing.T) {
	t.Parallel()

	a, _, outA, _ := libraryPair(t)

	var prompts []string

	replies := []string{"", " one.txt "}
	a.AskParameter = func(prompt string) (string, bool) {
		prompts = append(prompts, prompt)

		reply := replies[0]
		replies = replies[1:]

		return reply, true
	}

	if err := a.Library(LibraryOptions{Library: "T.TLB", Text: true}); err != nil {
		t.Fatal(err, outA.String())
	}

	if strings.Join(prompts, "|") != "_File: |_File: " {
		t.Errorf("the prompts were %q, want _File: twice", prompts)
	}

	if listing := libraryModules(t, a, outA); !strings.Contains(listing, "ONE") {
		t.Errorf("the file that the reply named isn't in the library:\n%s", listing)
	}

	if len(prompts) != 2 {
		t.Errorf("LIBRARY/LIST asked for a file: %q", prompts)
	}

	// Ctrl/Z: the command is dropped, with nothing done and no error.
	a.AskParameter = func(string) (string, bool) { return "", false }

	var status uint32

	a.SetStatus = func(s uint32) { status = s }

	if err := a.Library(LibraryOptions{Library: "T.TLB", Text: true}); err != nil {
		t.Errorf("Ctrl/Z at the prompt: %v", err)
	}

	if status != ssNormal|stsInhibitMsg {
		t.Errorf("Ctrl/Z at the prompt left status %#x, want %#x", status, ssNormal|stsInhibitMsg)
	}

	// With no terminal to ask, the command's own refusal.
	a.AskParameter = nil

	if err := a.Library(LibraryOptions{Library: "T.TLB", Text: true}); err == nil {
		t.Error("LIBRARY with nothing to do and no one to ask: no error")
	}
}
