package sshline_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/testproc"
)

// The EDT program's milestone 5 (docs/planning/PHASE-172 - EDT
// milestone.md, Part A.5): two users edit at once over SSH, in EDT's
// keypad mode, while a third runs DCL commands, and the third's commands
// aren't held up. EDT reads its keys as any program waiting at its
// terminal does, so the machine runs the others while it waits.

// edtReplyBound is how long CAROL's command may take, in the host's time,
// while ALICE's and BOB's EDT sessions take keys: generous, so that a
// loaded host doesn't fail the test, and far below what a CPU held by an
// editor would give.
const edtReplyBound = 5 * time.Second

func TestSSHTwoEditors(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{Homes: true, Accounts: multitest.MilestoneAccounts[2:]}, sshline.Config{})
	ss.sys.WriteFile("DUA1:[ALICE]A.TXT", "alpha one", "alpha two")
	ss.sys.WriteFile("DUA1:[BOB]B.TXT", "bravo one", "bravo two")

	a := ss.login("alice")
	b := ss.login("bob")
	c := ss.login("carol")

	// The two editors start, each on the screen in keypad mode.
	for _, e := range []struct {
		cl   *client
		file string
	}{{a, "A.TXT"}, {b, "B.TXT"}} {
		e.cl.send(t, "EDIT/EDT "+e.file+"\r")
		ss.run(e.cl, e.cl.has("\n*", 1))
		e.cl.send(t, "CHANGE\r")
		ss.run(e.cl, e.cl.has("[EOB]", 1))
	}

	// Five rounds: each editor gets a line typed, the keypad's LINE key,
	// and Ctrl/W (REFRESH, which draws whole rows, so that the typed
	// words are in the output together), and CAROL a command, all sent
	// at once; then the system runs until all three have answered.
	for i := 1; i <= 5; i++ {
		typed := fmt.Sprintf("round %d", i)

		a.send(t, "alice "+typed+"\r\x1bOp\x17")
		b.send(t, "bob "+typed+"\r\x1bOp\x17")
		c.send(t, fmt.Sprintf("WRITE SYS$OUTPUT \"carol %s\"\r", typed))

		start := time.Now()

		ss.run(c, c.has("carol "+typed+"\n", 1))

		if took := time.Since(start); took > edtReplyBound {
			t.Errorf("CAROL's command in round %d took %v while the others edited", i, took)
		}

		ss.run(a, a.has("alice "+typed, 1))
		ss.run(b, b.has("bob "+typed, 1))
	}

	// The editors leave: Ctrl/Z, then EXIT.
	for _, cl := range []*client{a, b} {
		cl.send(t, "\x1a")
		ss.run(cl, cl.has("\n*", 2))
		cl.send(t, "EXIT\r")
		ss.run(cl, cl.has(" lines", 1))
	}

	// Each round's line goes in above the line the cursor is on, and LINE
	// takes the cursor to the next line's start: past the file's two
	// lines after rounds 1 and 2, then to [EOB]. From round 3 the text is
	// typed at [EOB], which makes it a line of its own (testdata/edt170's
	// I01); RETURN at that line's end leaves an empty line, the cursor on
	// it, and LINE takes the cursor past it to [EOB] again.
	for _, f := range []struct{ file, who, word string }{
		{"DUA1:[ALICE]A.TXT;2", "alice", "alpha"}, {"DUA1:[BOB]B.TXT;2", "bob", "bravo"},
	} {
		want := fmt.Sprintf("%[1]s round 1\n%[2]s one\n%[1]s round 2\n%[2]s two\n"+
			"%[1]s round 3\n\n%[1]s round 4\n\n%[1]s round 5\n\n", f.who, f.word)

		if got := ss.sys.Dispatch("TYPE " + f.file); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", f.file, got, want)
		}
	}
}
