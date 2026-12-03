package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// /CONFIRM, the file selection qualifier that asks (docs/planning/PHASE-139
// - file selection qualifiers.md, Decision 10). A command given it asks
// about each file the other qualifiers selected, just before it acts on
// it, at the terminal, even in a command procedure (VMS 7.3, the
// author's session):
//
//	$ DELETE/CONFIRM ZAP.COM;*
//	DELETE SYS$SYSROOT:[SYSMGR]ZAP.COM;1 ? [N]: y
//
// The answers are the DCL Dictionary's (DELETE/CONFIRM and the others):
// YES, TRUE, or 1 takes the file; NO, FALSE, 0, or RETURN alone passes
// it over; ALL takes it and every file after it, unasked; QUIT or
// Ctrl/Z ends the command. A word may be abbreviated to any of its
// letters, in either case (each word's first letter is its own). Any
// other answer is an error message and the question again.

// confirmPrompt follows the question at the terminal, the default answer
// in brackets. A question that ends with its own prompt (ConfirmAsked)
// is asked as it is: SET FILE's and SET SECURITY's are worded their own
// way (VMS 7.1, testdata/sel139's K12 and K13).
const confirmPrompt = " ? [N]: "

// confirmDefault ends a question that carries its own prompt.
const confirmDefault = "[N]: "

// confirmQuestion is the text asked for question.
func confirmQuestion(question string) string {
	if strings.HasSuffix(question, confirmDefault) {
		return question
	}

	return question + confirmPrompt
}

// confirmWords are the word answers, each with what it says.
var confirmWords = []struct {
	word  string
	reply rms.ConfirmReply
}{
	{"YES", rms.ConfirmYes},
	{"TRUE", rms.ConfirmYes},
	{"NO", rms.ConfirmNo},
	{"FALSE", rms.ConfirmNo},
	{"ALL", rms.ConfirmAll},
	{"QUIT", rms.ConfirmQuit},
}

// confirmReply reads one answer; ok is false for one that isn't an
// answer.
func confirmReply(text string) (reply rms.ConfirmReply, ok bool) {
	text = strings.ToUpper(strings.TrimSpace(text))

	switch text {
	case "", "0":
		return rms.ConfirmNo, true
	case "1":
		return rms.ConfirmYes, true
	}

	for _, w := range confirmWords {
		if strings.HasPrefix(w.word, text) {
			return w.reply, true
		}
	}

	return rms.ConfirmNo, false
}

// confirmer is /CONFIRM's rms.Confirmer for the command: its questions
// asked through AskConfirm. With nothing to ask at (no AskConfirm: a
// batch job, which on VMS 7.3 took no file and said nothing, the
// author's session) or at the terminal's end of file, the answer is
// Ctrl/Z's, QUIT: no file is taken, and no error.
//
// An answer that isn't one is "%CLI-W-INVALANS, XYZ is an invalid
// answer" and the question again, as VMS 7.1 said (testdata/sel139's
// K01).
func (c *Context) confirmer() *rms.Confirmer {
	return &rms.Confirmer{Ask: func(question string) rms.ConfirmReply {
		for {
			if c.AskConfirm == nil {
				return rms.ConfirmQuit
			}

			text, ok := c.AskConfirm(confirmQuestion(question))
			if !ok {
				return rms.ConfirmQuit
			}

			if reply, ok := confirmReply(text); ok {
				return reply
			}

			c.Printf("%%%s\n", vmsdef.FormatMessage(vmsdef.GovaxCLIInvalAns, strings.ToUpper(strings.TrimSpace(text))))
		}
	}}
}
