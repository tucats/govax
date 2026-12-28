package console_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/respath"
)

// spinSource loops COUNT times (forever when COUNT is 0, since SOBGTR
// counts down from 0 through the negative numbers before it stops), then
// writes "spun".
const spinSource = `	.title	spin
	.psect	data,noexe,wrt
spun:	.ascid	/spun/
	.psect	code,exe,nowrt
	.entry	start,^m<r2>
	movl	#COUNT,r2
	beql	forever
loop:	sobgtr	r2,loop
	pushaq	spun
	calls	#1,g^lib$put_output
	movl	#1,r0
	ret
forever: brb	forever
	.end	start
`

// TestControlY_image: Ctrl/Y typed while an image a procedure runs is
// computing (from another goroutine, as the terminal's keys arrive):
// at the Ctrl/Y level STOP ends the procedure, and CONTINUE lets the
// image finish and the procedure go on (13.11.1); with ON CONTROL_Y,
// the image is forced to exit and the command runs (13.12.1). The image
// is run down either way, and no ATTENTION message is shown.
func TestControlY_image(t *testing.T) {
	t.Parallel()

	out := &cueBuffer{}

	c := console.New(out)
	c.Paths = respath.New(nil, bootdata.FS)
	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))
	consoletest.InstallDebugger(t, c, d)

	c.In = strings.NewReader("")

	if err := c.RunHostProcedure("startup.com", d.Dispatch); err != nil {
		t.Fatalf("STARTUP.COM: %v\n%s", err, out.String())
	}

	forever := buildImage(t, c, "forever", strings.Replace(cuedSpinSource, "COUNT", "0", 1))
	finite := buildImage(t, c, "finite", strings.Replace(cuedSpinSource, "COUNT", "2000000", 1))

	for _, tc := range []struct {
		name, typed string
		lines       []string
		want        string
	}{
		{"STOP", "STOP\n", []string{`$ RUN "` + forever + `"`, `$ WRITE SYS$OUTPUT "after"`}, ""},
		{"ON CONTROL_Y", "", []string{
			"$ ON CONTROL_Y THEN GOTO DONE",
			`$ RUN "` + forever + `"`,
			`$ WRITE SYS$OUTPUT "after"`,
			`$ DONE: WRITE SYS$OUTPUT "done"`,
		}, "done\n"},
		{"CONTINUE", "CONTINUE\n", []string{`$ RUN "` + finite + `"`, `$ WRITE SYS$OUTPUT "after"`}, "spun\nafter\n"},
	} {
		out.Reset()

		c.In = strings.NewReader(tc.typed)

		proc := filepath.Join(t.TempDir(), "spin.com")
		if err := os.WriteFile(proc, []byte(strings.Join(tc.lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		// The key is typed when the image says it has begun
		// (typeCtrlYOnCue), not by the clock: a key that came before the
		// procedure's ON CONTROL_Y was established would be DCL's to
		// take with nothing to run. The finite image may end before the
		// key comes, and then DCL takes it after RUN, with the same
		// result.
		typed := typeCtrlYOnCue(t, c.Engine, out)

		_ = d.Dispatch(`@"` + proc + `"`)

		typed()

		got := withoutCue(strings.ReplaceAll(out.String(), c.Prompt(), ""))
		if got != tc.want || c.CommandLevel() != 0 || c.ImageActive() {
			t.Errorf("%s: output %q, level %d, image active %v; want %q, 0, false", tc.name, got, c.CommandLevel(), c.ImageActive(), tc.want)
		}
	}
}
