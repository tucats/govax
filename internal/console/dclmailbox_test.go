package console_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/testproc"
)

// fillMailboxSource creates a permanent mailbox, FILLBOX, and leaves
// three messages in it: two records and an end-of-file message, each
// written with IO$M_NOW, so that no write waits for a reader. The
// mailbox and its messages outlive the image.
const fillMailboxSource = `	.title	fillbox
	$iodef
	.psect	data,noexe,wrt
chan:	.blkw	1
name:	.ascid	/FILLBOX/
m1:	.ascii	/one/
m2:	.ascii	/two two/
	.psect	code,exe,nowrt
	.entry	start,^m<>
	$crembx_s prmflg=#1,chan=chan,maxmsg=#64,lognam=name
	blbc	r0,10$
	$qiow_s	chan=chan,func=#io$_writevblk!io$m_now,p1=m1,p2=#3
	$qiow_s	chan=chan,func=#io$_writevblk!io$m_now,p1=m2,p2=#7
	$qiow_s	chan=chan,func=#io$_writeof!io$m_now
10$:	ret
	.end	start
`

// TestDCLOpenMailbox is DCL's OPEN of a mailbox at process 1 of a
// single-user govax: READ takes the messages that a program left, oldest
// first, the end-of-file message is RMS$_EOF, and CLOSE closes the file.
// The logical name that OPEN is given names the mailbox, as a program's
// $ASSIGN finds it. (Two users' procedures, a WRITE that waits for its
// reader, and a refused mailbox are multitest's TestDCLMailbox211.)
func TestDCLOpenMailbox(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, _ := scheduledConsole(t, longQuantum, brbSelf)
	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))

	if err := c.Run(buildImage(t, c, "fillbox", fillMailboxSource), machine.RunOptions{}); err != nil {
		t.Fatal(err)
	}

	// say gives a command's output with the text of its error, if it
	// failed, after it.
	say := func(line string) string {
		t.Helper()

		got, err := sayConsole(t, c, d, line)
		if err != nil {
			got += err.Error()
		}

		return strings.ReplaceAll(got, "\r", "")
	}

	if got := say("OPEN/READ BOX FILLBOX"); got != "" {
		t.Fatalf("OPEN/READ BOX FILLBOX:\n%s", got)
	}

	for _, want := range []string{"one", "two two"} {
		if got := say("READ BOX LINE"); got != "" {
			t.Fatalf("READ BOX LINE:\n%s", got)
		}

		if got := say("SHOW SYMBOL LINE"); !strings.Contains(got, `LINE = "`+want+`"`) {
			t.Errorf("SHOW SYMBOL LINE = %q, want the record %q", got, want)
		}
	}

	// The third message is the end of the file.
	if got := say("READ BOX LINE"); !strings.Contains(got, "RMS-E-EOF, end of file detected") {
		t.Errorf("READ at the end-of-file message:\n%s", got)
	}

	if got := say("CLOSE BOX"); got != "" {
		t.Errorf("CLOSE BOX:\n%s", got)
	}

	if got := say("READ BOX LINE"); !strings.Contains(got, "DCL-W-UNDFIL") {
		t.Errorf("READ after CLOSE:\n%s", got)
	}
}
