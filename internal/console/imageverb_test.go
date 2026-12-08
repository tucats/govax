package console

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// docs/planning/PHASE-142 - DCL API support.md, subtask 8: a verb whose
// grammar entry names an image (/image=) runs it once DCL has parsed the
// command, and the image reads the parse with the CLI$ routines, as VMS
// 7.1 told the probe's CLIQ (testdata/cli142's I05, K04).

// imageVerbs are the verbs the test adds to the console's grammar: CLIQT,
// whose image reports on its command, and CLIQS, whose /X changes to an
// inheriting syntax with qualifiers of its own.
const imageVerbs = `
    type cliqt_colors
        keyword red
        keyword blue

    verb cliqt/image="SYS$SYSTEM:CLIQT"
        parameter   first/list/joinable
        qualifier   gq
        qualifier   lq/placement=local
        qualifier   kq/type=cliqt_colors/list

    verb cliqs/image="SYS$SYSTEM:CLIQT"
        qualifier   gq
        qualifier   x/syntax=cliqs_x
    syntax cliqs_x/inherit
        qualifier   kq/type=cliqt_colors/list
`

// cliqtProgram asks about CLIQT's command: CLI$PRESENT of GQ; each value
// of FIRST, with CLI$PRESENT of LQ after it; each value of KQ; and
// LIB$GET_FOREIGN. A line each: the entity, the status, and the value.
const cliqtProgram = `	.TITLE	CLIQT
	.PSECT	DATA,NOEXE,WRT
GQ:	.ASCID	/GQ/
FIRST:	.ASCID	/FIRST/
LQ:	.ASCID	/LQ/
KQ:	.ASCID	/KQ/
FOR:	.ASCID	/FOREIGN/
BUF:	.BLKB	80
VAL:	.WORD	80
	.BYTE	14,1
	.ADDRESS BUF
LEN:	.WORD	0
OBUF:	.BLKB	132
ODESC:	.WORD	132
	.BYTE	14,1
	.ADDRESS OBUF
OLEN:	.WORD	0
PDESC:	.WORD	0
	.BYTE	14,1
	.ADDRESS OBUF
CTL1:	.ASCID	/!AS !XL/
CTL2:	.ASCID	/!AS !XL "!AD"/
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	CLIQT,^M<R2>
	PUSHAQ	GQ
	CALLS	#1,PRESENT
10$:	PUSHAQ	FIRST
	CALLS	#1,VALUE
	BLBC	R0,20$
	MOVL	R0,R2
	PUSHAQ	LQ
	CALLS	#1,PRESENT
	CMPL	R2,#1
	BNEQ	10$
20$:	PUSHAQ	KQ
	CALLS	#1,VALUE
	BLBC	R0,30$
	CMPL	R0,#1
	BNEQ	20$
30$:	PUSHAW	LEN
	CLRL	-(SP)
	PUSHAQ	VAL
	CALLS	#3,G^LIB$GET_FOREIGN
	PUSHL	R0
	PUSHAQ	FOR
	CALLS	#2,SHOW
	MOVL	#1,R0
	RET

	.ENTRY	PRESENT,^M<>		; entity
	PUSHL	4(AP)
	CALLS	#1,G^CLI$PRESENT
	$FAO_S	CTRSTR=CTL1,OUTLEN=OLEN,OUTBUF=ODESC,P1=4(AP),P2=R0
	CALLS	#0,PRINT
	RET

	.ENTRY	VALUE,^M<R2,R3>		; entity
	PUSHAW	LEN
	PUSHAQ	VAL
	PUSHL	4(AP)
	CALLS	#3,G^CLI$GET_VALUE
	PUSHL	R0
	PUSHL	4(AP)
	CALLS	#2,SHOW
	RET

	.ENTRY	SHOW,^M<R2,R3>		; entity, status: and the value in BUF
	MOVL	8(AP),R2
	MOVZWL	LEN,R3
	$FAO_S	CTRSTR=CTL2,OUTLEN=OLEN,OUTBUF=ODESC,P1=4(AP),P2=R2,P3=R3,P4=#BUF
	CALLS	#0,PRINT
	MOVL	R2,R0
	RET

	.ENTRY	PRINT,^M<>
	MOVW	OLEN,PDESC
	PUSHAQ	PDESC
	CALLS	#1,G^LIB$PUT_OUTPUT
	RET
	.END	CLIQT
`

// imageVerbConsole is libraryConsole with the console's grammar and
// imageVerbs, CLIQT's image built in SYS$SYSTEM.
func imageVerbConsole(t *testing.T) func(string) string {
	t.Helper()

	run, _ := imageVerbConsoleEdited(t, func(text string) string { return text })

	return run
}

// imageVerbGrammar is the console's grammar with imageVerbs, edited by
// edit first.
func imageVerbGrammar(t *testing.T, edit func(string) string) *dcl.Grammar {
	t.Helper()

	data, err := os.ReadFile(evaxGrammarPathForConsole(t))
	if err != nil {
		t.Fatal(err)
	}

	text := []byte(edit(string(data)))

	end := bytes.LastIndex(text, []byte("\nend"))
	g, err := dcl.ParseGrammar(string(text[:end]) + imageVerbs + string(text[end:]))
	if err != nil {
		t.Fatal(err)
	}

	return g
}

// imageVerbConsoleEdited is imageVerbConsole with the console's grammar
// edited by edit; it returns the console too.
func imageVerbConsoleEdited(t *testing.T, edit func(string) string) (func(string) string, *Console) {
	t.Helper()

	g := imageVerbGrammar(t, edit)

	withSettings(t, map[string]string{"vax.sysgen.paging.defer": "false"})

	c, buf, r := mountTestSystemVolume(t, dclcmd.SystemVolume{File: filepath.Join(t.TempDir(), "govax-system.dsk")})
	if !r.Mounted {
		t.Fatalf("system volume not mounted: %+v\n%s", r, buf)
	}

	c.Paths = respath.New(nil, bootdata.FS)
	d := NewDispatcher(c, g)
	installPlainDebugger(c)

	if err := c.RunStartup(d.Dispatch); err != nil {
		t.Fatalf("RunStartup: %v\n%s", err, buf)
	}

	t.Cleanup(c.EndSession)

	run := func(line string) string {
		t.Helper()

		buf.Reset()

		if err := d.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
			buf.WriteString("%" + err.Error() + "\n")
		}

		return buf.String()
	}

	quietly(t, run, "CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "SET DEFAULT SYS$SYSDEVICE:[TEST]")
	writeText(t, c, "[TEST]CLIQT.MAR", sourceLines(cliqtProgram)...)
	quietly(t, run, "MACRO CLIQT", "LINK CLIQT/EXECUTABLE=SYS$SYSTEM:CLIQT.EXE")

	return run, c
}

// TestImageVerb runs CLIQT and CLIQS, image verbs of the console's
// grammar.
func TestImageVerb(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	run := imageVerbConsole(t)

	for _, tc := range []struct {
		command string
		want    []string
	}{
		// The image is told its own command: a global qualifier, a list
		// with "," and "+", a local qualifier after an element, a
		// keyword list; LIB$GET_FOREIGN the line after the verb,
		// uppercased and compressed (VMS 7.1's I05).
		{"cliqt/gq  x/lq,y+z/nolq /kq=(red,blue)", []string{
			"GQ 0003FD19",
			`FIRST 0003FD39 "X"`,
			"LQ 0003FD31",
			`FIRST 0003FD29 "Y"`,
			"LQ 000381F0",
			`FIRST 00000001 "Z"`,
			"LQ 00038230",
			`KQ 0003FD39 "RED"`,
			`KQ 00000001 "BLUE"`,
			`FOREIGN 00000001 "/GQ X/LQ,Y+Z/NOLQ /KQ=(RED,BLUE)"`,
		}},
		// A syntax change that replaces the qualifiers drops /GQ, given
		// before it, with %DCL-I-IGNQUAL, and the command goes on (K04).
		{"CLIQS/GQ/X/KQ=RED", []string{
			"%DCL-I-IGNQUAL, qualifiers appearing before this item were ignored",
			` \X\`,
			"%CLI-F-SYNTAX, error parsing 'GQ'",
			"-CLI-E-ENTNF, specified entity not found in command tables",
		}},
	} {
		got := strings.Split(strings.TrimSuffix(run(tc.command), "\n"), "\n")
		if len(got) > len(tc.want) {
			got = got[:len(tc.want)]
		}

		if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s:\n got:\n%s\nwant:\n%s", tc.command, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}

	// A foreign command is told the last command DCL parsed (here SHOW
	// DEFAULT, which has no GQ) with its own $LINE (I03).
	quietly(t, run, "CF :== $CLIQT")
	run("SHOW DEFAULT")

	got := run("CF abc")
	if !strings.HasPrefix(got, "%CLI-F-SYNTAX, error parsing 'GQ'\n") {
		t.Errorf("CF abc:\n%s", got)
	}
}

// typeWithImage gives the console grammar's TYPE, which has a Go handler
// as well as its image TYPE.EXE, CLIQT's image instead.
func typeWithImage(t *testing.T, text string) string {
	t.Helper()

	const verb = "    verb type/image=SYS$SYSTEM:TYPE.EXE\n"
	if !strings.Contains(text, verb) {
		t.Fatal("console.dcl's TYPE isn't as this test expects")
	}

	return strings.Replace(text, verb, "    verb type/image=\"SYS$SYSTEM:CLIQT\"\n", 1)
}

// TestImageVerbOverHandler: a command with both an image and a Go handler
// runs the image while it is there, and the handler, saying nothing, when
// it isn't; an image verb with no handler whose image isn't there is
// ACTIMAGE and IMAGEFNF (docs/planning/PHASE-154 - native TYPE.md, D.1).
func TestImageVerbOverHandler(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	run, c := imageVerbConsoleEdited(t, func(text string) string { return typeWithImage(t, text) })
	writeText(t, c, "[TEST]X.TXT", "hello from x")

	// The image is there: CLIQT runs, and asks about GQ, which TYPE
	// hasn't.
	if got := run("TYPE X.TXT"); !strings.HasPrefix(got, "%CLI-F-SYNTAX, error parsing 'GQ'\n") {
		t.Errorf("TYPE with its image there:\n%s", got)
	}

	quietly(t, run, "DELETE SYS$SYSTEM:CLIQT.EXE;*")

	// The image is gone: govax's TYPE, with nothing said.
	if got := run("TYPE X.TXT"); got != "hello from x\n" {
		t.Errorf("TYPE with its image gone:\n%q", got)
	}

	// No handler, and the image gone: the activation fails, as before.
	want := "%DCL-W-ACTIMAGE, error activating image SYS$SYSTEM:CLIQT\n"
	if got := run("CLIQT A"); !strings.HasPrefix(got, want) || !strings.Contains(got, "-CLI-E-IMAGEFNF, image file not found ") {
		t.Errorf("CLIQT with its image gone:\n%s", got)
	}
}

// TestImageVerbOverHandlerNoSystemVolume: with no system volume there is
// no SYS$SYSTEM to find an image in, so a command with a Go handler runs
// the handler (D.1).
func TestImageVerbOverHandlerNoSystemVolume(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, imageVerbGrammar(t, func(text string) string { return typeWithImage(t, text) }))

	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:[000000]"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	writeText(t, c, "[000000]X.TXT", "hello from x")
	buf.Reset()

	if err := d.Dispatch("TYPE X.TXT"); err != nil {
		t.Fatalf("TYPE: %v", err)
	}

	if got := buf.String(); got != "hello from x\n" {
		t.Errorf("TYPE with no system volume:\n%q", got)
	}
}
