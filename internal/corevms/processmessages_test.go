package corevms

import (
	"testing"

	"github.com/tucats/govax/internal/message/section"
)

// TestProcessMessageFile checks the place of the process message file
// in the search: after the image's sections and before the system's
// messages, as VMS 7.1 searched (testdata/msg214b's M02 to M05).
func TestProcessMessageFile(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	first, second, rms := testSections()

	line := func(code uint32) string {
		t.Helper()

		got, _, _ := getmsg(t, env, a, code, 15)

		return got
	}

	if env.HasMessageFile() {
		t.Error("a new process has a message file")
	}

	// With no file, the facility's messages are unknown.
	if got, want := line(testMsgaOne), "%NONAME-E-NOMSG, Message number 0BE9800A"; got != want {
		t.Errorf("with no file: %q, want %q", got, want)
	}

	// The file's messages are the process's (M01).
	env.SetMessageFile([]section.Entry{first})

	if !env.HasMessageFile() {
		t.Error("the process has no message file after SetMessageFile")
	}

	if got, want := line(testMsgaOne), "%MSGA-E-ONE, the first message"; got != want {
		t.Errorf("with the file: %q, want %q", got, want)
	}

	// F$MESSAGE's lookup is the same one.
	if m, ok := env.FindMessage(testMsgaOne); !ok || m.Ident != "ONE" {
		t.Errorf("FindMessage = %+v, %v", m, ok)
	}

	// A second file replaces the first: a message that only the first
	// had is unknown again (M02).
	env.SetMessageFile([]section.Entry{second})

	if got, want := line(testMsgaOne), "%MSGA-E-ONE, the first message, as the second module has it"; got != want {
		t.Errorf("with the second file: %q, want %q", got, want)
	}

	if got, want := line(testMsgaTwo), "%NONAME-E-NOMSG, Message number 0BE98012"; got != want {
		t.Errorf("a message of the replaced file: %q, want %q", got, want)
	}

	// The image's own sections are searched before the file (M02's MB1R
	// and MB2), and the file serves what the image lacks.
	env.SetImageMessages([]section.Entry{first})

	if got, want := line(testMsgaOne), "%MSGA-E-ONE, the first message"; got != want {
		t.Errorf("the image's message with a file: %q, want %q", got, want)
	}

	if got, want := line(testMsgaNine), "%MSGA-E-NINE, the ninth message"; got != want {
		t.Errorf("the file's message with an image: %q, want %q", got, want)
	}

	env.SetImageMessages(nil)

	// The file is searched before the system's messages, so it can
	// replace a system message's text (M04).
	env.SetMessageFile([]section.Entry{rms})

	if got, want := line(testRMSFnf), "%RMS-E-FNF, no such file, says the image"; got != want {
		t.Errorf("a system message that the file replaces: %q, want %q", got, want)
	}

	if got, want := env.StatusText(testRMSFnf), "%RMS-E-FNF, no such file, says the image"; got != want {
		t.Errorf("StatusText: %q, want %q", got, want)
	}

	// A pointer entry holds no messages and is passed over.
	env.SetMessageFile([]section.Entry{{Pointer: &section.Pointer{File: "NOWHERE"}}, first})

	if got, want := line(testMsgaOne), "%MSGA-E-ONE, the first message"; got != want {
		t.Errorf("after a pointer entry: %q, want %q", got, want)
	}

	// With the file gone the system's text is back.
	env.SetMessageFile(nil)

	if env.HasMessageFile() {
		t.Error("the process has a message file after SetMessageFile(nil)")
	}

	if got, want := line(testRMSFnf), "%RMS-E-FNF, file not found"; got != want {
		t.Errorf("after the file is gone: %q, want %q", got, want)
	}

	// An Environment with no process has none, and takes none.
	var none *Environment

	none.SetMessageFile([]section.Entry{first})

	if none.HasMessageFile() {
		t.Error("no Environment has a message file")
	}
}

// TestProcessMessageFilePrivilegedImage checks that the process message
// file is not searched while an image installed with privileges runs,
// and is searched again when the image has run down (findMessage, "A
// privileged image and the process message file").
func TestProcessMessageFilePrivilegedImage(t *testing.T) {
	env, _ := fixture()
	first, _, rms := testSections()

	const (
		mine     = "%MSGA-E-ONE, the first message"
		none     = "%NONAME-E-NOMSG, Message number 0BE9800A"
		mineFNF  = "%RMS-E-FNF, no such file, says the image"
		plainFNF = "%RMS-E-FNF, file not found"
	)

	env.SetMessageFile([]section.Entry{first, rms})

	check := func(what, one, fnf string) {
		t.Helper()

		if got := env.StatusText(testMsgaOne); got != one {
			t.Errorf("%s: %q, want %q", what, got, one)
		}

		if got := env.StatusText(testRMSFnf); got != fnf {
			t.Errorf("%s, a system message: %q, want %q", what, got, fnf)
		}
	}

	check("with no image", mine, mineFNF)

	// An image installed with a privilege: the file's texts are not
	// its, for a message of the user's nor for a system message.
	saved := env.Process.ImagePrivileges
	defer func() { env.Process.ImagePrivileges = saved }()

	env.Process.ImagePrivileges = 1 << 35

	check("an image installed with privileges", none, plainFNF)

	// The image's own sections serve it as always.
	env.SetImageMessages([]section.Entry{first})
	check("its own section", mine, plainFNF)
	env.SetImageMessages(nil)

	// Rundown takes the image's privileges away, and the file is the
	// process's again for the report of the image's final status.
	env.EndImageRundown()
	check("after the image's rundown", mine, mineFNF)
	env.FinishImageRundown()
}
