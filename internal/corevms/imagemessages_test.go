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

	// A pointer has no messages of its own to search.
	env.SetImageMessages([]section.Entry{{Pointer: &section.Pointer{File: "NOSUCH"}}, first})
	check("after a pointer", testMsgaOne, want{"%MSGA-E-ONE, the first message", 0, ssNormal})

	env.SetImageMessages(nil)
	check("with the image gone", testMsgaOne, noMessage)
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
