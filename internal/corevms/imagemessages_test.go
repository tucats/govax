package corevms

import (
	"testing"

	"github.com/tucats/govax/internal/message/section"
)

// The values of the test sections, as the probe's sources have them
// (testdata/msg214b): facility MSGA is 1001 with the customer's bit, so
// ^XBE9 in a value.
const (
	testMsgaOne  = 0x0BE9800A // MSGA_ONE, an error
	testMsgaTwo  = 0x0BE98012 // MSGA_TWO, an error with two FAO arguments
	testMsgaUser = 0x0BE9803A // MSGA_USER, an error with user value 200
	testMsgaNine = 0x0BE9804A // MSGA_NINE, which only the second section has
)

// testSections are two message sections of one facility, as two modules
// of an image: the second gives MSGA_ONE another text and has a message
// that the first lacks. A third replaces the text of RMS$_FNF.
func testSections() (first, second, rms section.Entry) {
	msga := []section.Facility{{Number: 0xBE9, Name: "MSGA"}}

	first.Messages = &section.Section{
		Facilities: msga,
		Messages: []section.Message{
			{Code: testMsgaOne &^ 7, Name: "ONE", Text: "the first message"},
			{Code: testMsgaTwo &^ 7, Name: "TWO", Text: "the second message, with !AS and !UL", FAOCount: 2},
			{Code: testMsgaUser &^ 7, Name: "USER", Text: "a message with a user value", UserValue: 200},
		},
	}

	second.Messages = &section.Section{
		Facilities: msga,
		Messages: []section.Message{
			{Code: testMsgaOne &^ 7, Name: "ONE", Text: "the first message, as the second module has it"},
			{Code: testMsgaNine &^ 7, Name: "NINE", Text: "the ninth message"},
		},
	}

	rms.Messages = &section.Section{
		Facilities: []section.Facility{{Number: 1, Name: "RMS"}},
		Messages:   []section.Message{{Code: testRMSFnf &^ 7, Name: "FNF", Text: "no such file, says the image"}},
	}

	return first, second, rms
}

// TestImageMessages checks the search that $GETMSG makes, by VMS 7.1's
// answers (testdata/msg214b's G01 to G06 and M05).
func TestImageMessages(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	first, second, rms := testSections()

	type want struct {
		line string
		out  uint32
		r0   uint32
	}

	check := func(what string, msgid uint32, w want) {
		t.Helper()

		line, out, r0 := getmsg(t, env, a, msgid, 15)
		if line != w.line || out != w.out || r0 != w.r0 {
			t.Errorf("%s: %q, OUTADR %08X, R0 %X; want %q, %08X, %X", what, line, out, r0, w.line, w.out, w.r0)
		}
	}

	noMessage := want{"%NONAME-E-NOMSG, Message number 0BE9800A", 0, ssMsgNotFnd}

	check("with no image", testMsgaOne, noMessage)

	env.SetImageMessages([]section.Entry{first, second})

	check("an image's message", testMsgaOne, want{"%MSGA-E-ONE, the first message", 0, ssNormal})
	check("its FAO count", testMsgaTwo, want{"%MSGA-E-TWO, the second message, with !AS and !UL", 0x200, ssNormal})
	check("its user value", testMsgaUser, want{"%MSGA-E-USER, a message with a user value", 200 << 16, ssNormal})
	check("a message of the second module alone", testMsgaNine, want{"%MSGA-E-NINE, the ninth message", 0, ssNormal})

	// The severity and the control bits are the value's own, and are no
	// part of the search.
	check("another severity", testMsgaOne&^7|4, want{"%MSGA-F-ONE, the first message", 0, ssNormal})
	check("a reserved severity", testMsgaOne|7, want{"%MSGA-?-ONE, the first message", 0, ssNormal})
	check("control bits", testMsgaOne|0xF0000000, want{"%MSGA-E-ONE, the first message", 0, ssNormal})

	// A number that the facility's section doesn't have is NONAME's, not
	// MSGA's, and a value with the facility's own bit clear is a system
	// message under NONAME.
	check("an unknown number", 0x0BE98FFA, want{"%NONAME-E-NOMSG, Message number 0BE98FFA", 0, ssMsgNotFnd})
	check("a shared number", 0x0BE9000A,
		want{"%NONAME-E-ACCVIO, access violation, reason mask=!XB, virtual address=!XL, PC=!XL, PSL=!XL", 0x400, ssNormal})

	// The module that was linked first answers.
	env.SetImageMessages([]section.Entry{second, first})
	check("the other order", testMsgaOne, want{"%MSGA-E-ONE, the first message, as the second module has it", 0, ssNormal})
	check("the other order, a message of the second alone", testMsgaTwo,
		want{"%MSGA-E-TWO, the second message, with !AS and !UL", 0x200, ssNormal})

	// An image's section comes before the system's messages.
	check("the system's text", testRMSFnf, want{"%RMS-E-FNF, file not found", 0, ssNormal})
	env.SetImageMessages([]section.Entry{first, rms})
	check("an image's text for a system value", testRMSFnf, want{"%RMS-E-FNF, no such file, says the image", 0, ssNormal})

	// A pointer has no messages of its own to search, and with no reader
	// of its file there is nothing behind it (TestMessagePointers).
	env.SetImageMessages([]section.Entry{{Pointer: &section.Pointer{File: "NOSUCH"}}, first})
	check("after a pointer", testMsgaOne, want{"%MSGA-E-ONE, the first message", 0, ssNormal})

	env.SetImageMessages(nil)
	check("with the image gone", testMsgaOne, noMessage)
}

// TestMessagePointers checks the search through a message pointer, by
// VMS 7.1's answers (testdata/msg214b's T01 to T04): the pointer's file
// is searched where the pointer stands in the image's list, before the
// process message file; a file that isn't there is no error; and the
// file is read once for each list of images.
func TestMessagePointers(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	first, second, _ := testSections()

	line := func(code uint32) string {
		t.Helper()

		got, _, _ := getmsg(t, env, a, code, 15)

		return got
	}

	// The reader's files, by the pointer's text, and how often each was
	// asked for.
	files := map[string][]section.Entry{}
	reads := map[string]int{}

	// sizes are the sizes that the reader reports, 1,000 bytes for a
	// file that has none here.
	sizes := map[string]int64{}

	env.SetMessagePointerReader(func(file string, limit int64) ([]section.Entry, int64) {
		reads[file]++

		size, ok := sizes[file]
		if !ok {
			size = 1000
		}

		if files[file] == nil || size > limit {
			return nil, 0
		}

		return files[file], size
	})

	pointer := func(file string) section.Entry {
		return section.Entry{Pointer: &section.Pointer{File: file}}
	}

	const (
		none      = "%NONAME-E-NOMSG, Message number 0BE9800A"
		firstOne  = "%MSGA-E-ONE, the first message"
		secondOne = "%MSGA-E-ONE, the first message, as the second module has it"
		nine      = "%MSGA-E-NINE, the ninth message"
	)

	// The file is not read until a message is looked for (T01).
	files["BAFILE"] = []section.Entry{first}
	env.SetImageMessages([]section.Entry{pointer("BAFILE")})

	if len(reads) != 0 {
		t.Errorf("the image's start read the pointer's file: %v", reads)
	}

	if got := line(testMsgaOne); got != firstOne {
		t.Errorf("through the pointer: %q, want %q", got, firstOne)
	}

	// A message that the file lacks is no message, and neither lookup
	// reads the file again.
	if got, want := line(testMsgaNine), "%NONAME-E-NOMSG, Message number 0BE9804A"; got != want {
		t.Errorf("a message that the file lacks: %q, want %q", got, want)
	}

	if reads["BAFILE"] != 1 {
		t.Errorf("the file was read %d times, want once", reads["BAFILE"])
	}

	// The pointer's file answers before the process message file, and
	// the process's file has what the pointer's lacks (T04).
	env.SetMessageFile([]section.Entry{second})

	if got := line(testMsgaOne); got != firstOne {
		t.Errorf("with a process message file: %q, want the pointer's, %q", got, firstOne)
	}

	if got := line(testMsgaNine); got != nine {
		t.Errorf("a message of the process's file alone: %q, want %q", got, nine)
	}

	env.SetMessageFile(nil)

	// An image's own section before the pointer answers first, and the
	// file is not read for it.
	reads = map[string]int{}
	env.SetImageMessages([]section.Entry{second, pointer("BAFILE")})

	if got := line(testMsgaOne); got != secondOne {
		t.Errorf("a section before the pointer: %q, want %q", got, secondOne)
	}

	if len(reads) != 0 {
		t.Errorf("a message found before the pointer read its file: %v", reads)
	}

	// A file that isn't there is no error, and it is asked for once. The
	// next image finds it when it is back (T02).
	reads = map[string]int{}
	env.SetImageMessages([]section.Entry{pointer("GONE")})

	for range 3 {
		if got := line(testMsgaOne); got != none {
			t.Errorf("the file gone: %q, want %q", got, none)
		}
	}

	if reads["GONE"] != 1 {
		t.Errorf("a missing file was asked for %d times, want once", reads["GONE"])
	}

	files["GONE"] = []section.Entry{first}
	env.SetImageMessages([]section.Entry{pointer("GONE")})

	if got := line(testMsgaOne); got != firstOne {
		t.Errorf("the file back, the next image: %q, want %q", got, firstOne)
	}

	// A pointer inside the pointer's file is not followed: its own
	// messages are all that the file gives.
	reads = map[string]int{}
	files["OUTER"] = []section.Entry{pointer("BAFILE"), {Messages: second.Messages}}
	env.SetImageMessages([]section.Entry{pointer("OUTER")})

	if got := line(testMsgaOne); got != secondOne {
		t.Errorf("a pointer in the pointer's file: %q, want the file's own, %q", got, secondOne)
	}

	if reads["BAFILE"] != 0 {
		t.Error("a pointer inside a pointer's file was followed")
	}

	// The files of one list of images hold MaxPointerFiles bytes at
	// most. BIG leaves room for 500 bytes: the file that needs 1,000 is
	// as one that is not there, and the next, of 400, is read.
	sizes["BIG"], sizes["SMALL"] = MaxPointerFiles-500, 400
	files["BIG"] = []section.Entry{{Messages: &section.Section{}}}
	files["MIDDLE"] = []section.Entry{first}
	files["SMALL"] = []section.Entry{second}

	env.SetImageMessages([]section.Entry{pointer("BIG"), pointer("MIDDLE"), pointer("SMALL")})

	if got := line(testMsgaOne); got != secondOne {
		t.Errorf("past the limit of the pointers' files: %q, want the last file's, %q", got, secondOne)
	}

	// With the limit reached, no file is asked for at all.
	reads = map[string]int{}
	sizes["BIG"] = MaxPointerFiles
	env.SetImageMessages([]section.Entry{pointer("BIG"), pointer("MIDDLE"), pointer("SMALL")})

	if got := line(testMsgaOne); got != none {
		t.Errorf("at the limit of the pointers' files: %q, want %q", got, none)
	}

	if reads["MIDDLE"] != 0 || reads["SMALL"] != 0 {
		t.Errorf("files were asked for at the limit: %v", reads)
	}

	// The next list of images starts with nothing counted.
	env.SetImageMessages([]section.Entry{pointer("MIDDLE")})

	if got := line(testMsgaOne); got != firstOne {
		t.Errorf("the next image, after the limit: %q, want %q", got, firstOne)
	}

	// The file serves the report of the image's final status, and goes
	// with the image's sections (T01's exit).
	reads = map[string]int{}
	env.SetImageMessages([]section.Entry{pointer("BAFILE")})
	env.EndImageRundown()

	if got := env.StatusText(testMsgaOne); got != firstOne {
		t.Errorf("after EndImageRundown: %q, want %q", got, firstOne)
	}

	env.FinishImageRundown()

	if got := env.StatusText(testMsgaOne); got != none {
		t.Errorf("after FinishImageRundown: %q, want %q", got, none)
	}

	if reads["BAFILE"] != 1 {
		t.Errorf("the ended image's file was read %d times, want once", reads["BAFILE"])
	}
}

// TestImageMessagesRundown checks that an image's messages last until its
// rundown finishes: a CLI shows the image's final status between
// EndImageRundown and FinishImageRundown, and F$MESSAGE of the value at
// the next prompt finds nothing (testdata/msg214b's X01).
func TestImageMessagesRundown(t *testing.T) {
	env, _ := fixture()
	first, _, _ := testSections()

	const text = "%MSGA-E-ONE, the first message"

	env.SetImageMessages([]section.Entry{first})

	if got := env.StatusText(testMsgaOne); got != text {
		t.Fatalf("while the image runs: %q, want %q", got, text)
	}

	// The inhibit bit is not part of the message's identity.
	if got := env.StatusText(testMsgaOne | stsInhibitMsg); got != text {
		t.Errorf("with STS$M_INHIB_MSG: %q, want %q", got, text)
	}

	env.EndImageRundown()

	if got := env.StatusText(testMsgaOne); got != text {
		t.Errorf("after EndImageRundown: %q, want %q", got, text)
	}

	if _, found := env.FindMessage(testMsgaOne); !found {
		t.Error("after EndImageRundown: FindMessage finds nothing")
	}

	env.FinishImageRundown()

	const none = "%NONAME-E-NOMSG, Message number 0BE9800A"
	if got := env.StatusText(testMsgaOne); got != none {
		t.Errorf("after FinishImageRundown: %q, want %q", got, none)
	}

	// The next image's messages are not the last image's to drop: an
	// EndImageRundown starts with whatever rundown was left unfinished.
	env.SetImageMessages([]section.Entry{first})
	env.EndImageRundown()
	env.SetImageMessages([]section.Entry{first})
	env.FinishImageRundown()

	if got := env.StatusText(testMsgaOne); got != text {
		t.Errorf("a new image's messages after the last image's rundown finished: %q, want %q", got, text)
	}

	// A process with no environment has the system's messages.
	var none2 *Environment
	if m, found := none2.FindMessage(testRMSFnf); !found || m.Ident != "FNF" {
		t.Errorf("with no process: %+v, found %v", m, found)
	}
}

// TestOwnCredentials checks that OwnCredentials leave out the privileges
// that only an installed image gave the process, and keep the process's
// own, one that the image has too among them.
func TestOwnCredentials(t *testing.T) {
	env, _ := fixture()
	p := env.Process

	const (
		own    = uint64(1) << 5  // a privilege of the process alone
		both   = uint64(1) << 9  // one that the process and the image have
		images = uint64(1) << 35 // one that only the image has
	)

	saved := [3]uint64{p.ProcessPrivileges, p.ImagePrivileges, p.CurrentPrivileges}
	defer func() { p.ProcessPrivileges, p.ImagePrivileges, p.CurrentPrivileges = saved[0], saved[1], saved[2] }()

	p.ProcessPrivileges = own | both
	p.ImagePrivileges = both | images
	p.CurrentPrivileges = own | both | images

	if got := env.Credentials().Privileges; got != own|both|images {
		t.Fatalf("Credentials: privileges %X, want %X", got, own|both|images)
	}

	if got := env.OwnCredentials().Privileges; got != own|both {
		t.Errorf("OwnCredentials: privileges %X, want %X", got, own|both)
	}

	// With no image's privileges, the two are the same.
	p.ImagePrivileges, p.CurrentPrivileges = 0, own|both

	if got := env.OwnCredentials().Privileges; got != own|both {
		t.Errorf("OwnCredentials with no installed image: privileges %X, want %X", got, own|both)
	}
}
