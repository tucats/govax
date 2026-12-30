package jsonrtl_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/sysvol"
	"github.com/tucats/govax/internal/vmsdef"
)

// fileModel is what the dump program must print for a file that
// JSON$PARSE_FILE reads as text: the model's lines for the text, with
// the position of a syntax error turned into its line and its column,
// both from 1 (0 and 0 when there is no error).
func fileModel(number int, text []byte) []string {
	lines := model(number, text)

	var (
		n, position int
		status      uint32
	)

	if _, err := fmt.Sscanf(lines[0], "# %d %X %d", &n, &status, &position); err != nil {
		panic(lines[0])
	}

	line, column := 0, 0

	if position > 0 {
		before := text[:position-1]
		line = 1 + bytes.Count(before, []byte("\n"))
		column = position - (bytes.LastIndexByte(before, '\n') + 1)
	}

	lines[0] = fmt.Sprintf("# %d %08X %d %d", n, status, line, column)

	return lines
}

// fileCase is a file for JSON$PARSE_FILE and the text that the parser
// must be given for it.
type fileCase struct {
	name string // the file's name as the program gives it
	text []byte // what the file holds, as JSON sees it
}

// TestParseFile reads files of each kind that JSON$PARSE_FILE tells
// apart and holds what it parses to the model: files of records, whose
// text is the records with a line feed between each two, and files that
// are read as bytes (a stream with line feeds, a file with no record
// format, and a file of 512-byte records, as a file copied block for
// block from another system arrives), whose text is their bytes without
// the zeros that fill the last block.
//
// The error of each bad file must be at the right line and column,
// which are worked from the model's position.
func TestParseFile(t *testing.T) {
	t.Parallel()

	d := newDumper(t)
	s := d.system

	var cases []fileCase

	// text writes a file of records, a line each, as an editor does.
	text := func(name string, lines ...string) {
		s.WriteText("[TEST]"+name, lines...)
		cases = append(cases, fileCase{name, []byte(strings.Join(lines, "\n"))})
	}

	// blocks writes a file of 512-byte records that holds the bytes and
	// zeros to the end of the last block, and then makes its record
	// format the one given, if any, as SET FILE/ATTRIBUTE does for a
	// file that was copied block for block.
	blocks := func(name, format string, contents []byte) {
		padded := append([]byte{}, contents...)
		for len(padded)%512 != 0 {
			padded = append(padded, 0)
		}

		s.WriteFile("[TEST]"+name, padded, sysvol.Binary)

		if format != "" {
			s.Quietly("SET FILE/ATTRIBUTE=(RFM:" + format + ") " + name)
		}

		cases = append(cases, fileCase{name, contents})
	}

	pretty := []string{
		`{`,
		`  "name": "VAX-11/780",`,
		`  "list": [1, 2.5, "three", true, null],`,
		`  "nested": {"deep": [[], {}]}`,
		`}`,
	}

	// Files of records.
	text("GOOD.JSON", pretty...)
	text("ONE.JSON", `[1,2,3]`)
	text("EMPTY.JSON")                         // no records: line 1, column 1
	text("BLANKS.JSON", ``, ``, `[1,`, `]`)    // an error on line 4, after two empty records
	text("SHORT.JSON", `[1,`, `2,`)            // ends too soon: line 2, column 3
	text("MIDDLE.JSON", `{"a": 1,`, ` "b" 2}`) // line 2, column 6
	text("FIRST.JSON", `x`)                    // line 1, column 1
	text("NOTYPE.JSON", `"found with no type"`)

	// A long file of records, to make the text's block grow: 9,000
	// lines, about 200,000 bytes.
	long := []string{"["}
	for i := range 9000 {
		long = append(long, fmt.Sprintf(`  {"n": %d},`, i))
	}

	text("LONG.JSON", append(long, "  null", "]")...)

	// The same with an error at its end, for a line number in the
	// thousands.
	text("LONGBAD.JSON", append(long, "  null,", "]")...)

	// Files of fixed-length records that are not 512 bytes are records
	// too: each line here is 20 characters, and CONVERT makes them a
	// file of 20-byte records.
	fixed := []string{
		`[                   `,
		`  "fixed",          `,
		`  20                `,
		`]                   `,
	}

	for _, line := range fixed {
		if len(line) != 20 {
			t.Fatalf("%q is %d characters, not 20", line, len(line))
		}
	}

	s.WriteText("[TEST]FIXED.TXT", fixed...)
	s.WriteText("[TEST]FIXED.FDL", "RECORD", "\tFORMAT\tfixed", "\tSIZE\t20")
	s.Quietly("CONVERT/FDL=FIXED.FDL FIXED.TXT FIXED.JSON")

	cases = append(cases, fileCase{"FIXED.JSON", []byte(strings.Join(fixed, "\n"))})

	// A stream whose lines end with a line feed, as CONVERT writes one:
	// its bytes are the text, and its end is in the middle of a block.
	s.WriteText("[TEST]STREAM.FDL", "RECORD", "\tFORMAT\tstream_lf")
	s.Quietly("CONVERT/FDL=STREAM.FDL GOOD.JSON STREAM.JSON", "CONVERT/FDL=STREAM.FDL MIDDLE.JSON STREAMBAD.JSON")

	cases = append(cases,
		fileCase{"STREAM.JSON", []byte(strings.Join(pretty, "\n") + "\n")},
		fileCase{"STREAMBAD.JSON", []byte("{\"a\": 1,\n \"b\" 2}\n")})

	// Files read as bytes: one line of 150,000 bytes, which no record
	// could hold, in each of the three forms. The model's text has no
	// zeros at the end: the routine drops them.
	var line bytes.Buffer

	line.WriteString(`{"items":[`)

	for i := 0; line.Len() < 150000; i++ {
		fmt.Fprintf(&line, `{"id":%d,"text":"item number %d"},`, i, i)
	}

	line.WriteString(`null]}`)

	blocks("COPIED.JSON", "", line.Bytes())                       // 512-byte records
	blocks("LINE.JSON", "STMLF", line.Bytes())                    // a stream, once its attributes are set
	blocks("BYTES.JSON", "UDF", line.Bytes())                     // no format
	blocks("CRLF.JSON", "STMLF", []byte("[1,\r\n 2,\r\n x]\r\n")) // lines as another system ends them
	blocks("BOM.JSON", "STMLF", []byte("\xef\xbb\xbf{\"a\":1}\n"))
	blocks("BOMBAD.JSON", "STMLF", []byte("\xef\xbb\xbf{\"a\":1,}\n"))

	// A byte order mark is passed over, so the text starts after it.
	cases[len(cases)-2].text = cases[len(cases)-2].text[3:]
	cases[len(cases)-1].text = cases[len(cases)-1].text[3:]

	// Each file by name. NOTYPE is named with no type, and gets .JSON.
	list := make([][]byte, len(cases))
	for i, c := range cases {
		list[i] = []byte("\x01" + strings.TrimSuffix(c.name, ".JSON"))

		if c.name != "NOTYPE.JSON" {
			list[i] = []byte("\x01" + c.name)
		}
	}

	got := d.run(list)
	if len(got) != len(cases) {
		t.Fatalf("JSONDUMP printed %d cases for %d files", len(got), len(cases))
	}

	for i, c := range cases {
		want := fileModel(i+1, c.text)

		if strings.Join(got[i], "\n") == strings.Join(want, "\n") {
			continue
		}

		n := 0
		for n < len(got[i]) && n < len(want) && got[i][n] == want[n] {
			n++
		}

		t.Errorf("%s, at line %d:\n got %s\nwant %s", c.name, n+1, lineOf(got[i], n), lineOf(want, n))
	}

	// The lines and columns, worked by hand for the files that are
	// wrong, so that fileModel's arithmetic is not the only judge.
	for name, want := range map[string]string{
		"EMPTY.JSON":     "1 1",
		"BLANKS.JSON":    "4 1",
		"SHORT.JSON":     "2 3",
		"MIDDLE.JSON":    "2 6",
		"FIRST.JSON":     "1 1",
		"LONGBAD.JSON":   "9003 1",
		"STREAMBAD.JSON": "2 6",
		"CRLF.JSON":      "3 2",
		"BOMBAD.JSON":    "1 8",
	} {
		for i, c := range cases {
			if c.name != name {
				continue
			}

			if header := fmt.Sprintf("# %d %08X %s", i+1, vmsdef.JSONSyntax, want); got[i][0] != header {
				t.Errorf("%s: %s, want %s", name, got[i][0], header)
			}
		}
	}
}

// TestParseFileErrors gives JSON$PARSE_FILE what it cannot read or
// parse, and leaves its optional arguments out: a file that is not
// there (RMS's status, and no item), a directory that is not there, a
// name too long for RMS, a descriptor of
// no class, too few arguments, names with blanks after them (a FORTRAN
// CHARACTER variable's, which are not part of the name), and a syntax error with the line and
// column left out both ways. Then it reads good and bad files two
// hundred times and checks that the program's memory ends where it was:
// the text's block is freed whatever happens.
func TestParseFileErrors(t *testing.T) {
	t.Parallel()

	s := newSystem(t)
	s.WriteText("[TEST]GOOD.JSON", `{"a": [1, 2, 3]}`)
	s.WriteText("[TEST]BAD.JSON", `{"a": [1, 2,`, ` 3}`)

	got := runProgram(t, s, "FILES", `
	.TITLE	FILES
	$JPIDEF
	$RMSDEF
`+prelude+`
	.PSECT	DATA,NOEXE,WRT,LONG
GOOD:	.ASCID	/GOOD/
BAD:	.ASCID	/BAD.JSON/
NONE:	.ASCID	/NONE.JSON/
NODIR:	.ASCID	/[NOSUCH]GOOD.JSON/
LONG:	.WORD	300			; a name of 300 characters
	.BYTE	14,1
	.ADDRESS LONGS
LONGS:	.REPT	30
	.ASCII	/ABCDEFGHIJ/
	.ENDR
PADDED:	.ASCID	/GOOD.JSON   /		; blanks after the name
WIDE:	.WORD	300			; a short name in a variable of 300
	.BYTE	14,1
	.ADDRESS WIDES
WIDES:	.ASCII	/GOOD/
	.REPT	296
	.ASCII	/ /
	.ENDR
BLANK:	.ASCID	/    /			; no name at all: the file .JSON
NOCLAS:	.WORD	4			; a descriptor of no class
	.BYTE	14,99
	.ADDRESS LONGS
ITEM:	.LONG	0
LNO:	.LONG	0
COL:	.LONG	0
STATUS:	.LONG	0
CODE:	.LONG	JPI$_FREP0VA
BEFORE:	.LONG	0
GROWTH:	.LONG	0
C_CALL:	.ASCID	/!AC !XL !XL !SL !SL/
C_GROW:	.ASCID	/memory grew by !UL bytes/
T_A:	.ASCIC	/none/
T_B:	.ASCIC	/nodir/
T_C:	.ASCIC	/long/
T_D:	.ASCIC	/noclass/
T_E:	.ASCIC	/one argument/
T_F:	.ASCIC	/bad, 2 arguments/
T_G:	.ASCIC	/bad, 3 arguments/
T_H:	.ASCIC	/bad, 4 arguments/
T_I:	.ASCIC	/bad, no line/
T_J:	.ASCIC	/bad, neither/
T_K:	.ASCIC	/good, 2 arguments/
T_L:	.ASCIC	/padded/
T_M:	.ASCIC	/wide/
T_N:	.ASCIC	/blank/

	.PSECT	CODE,EXE,NOWRT,LONG
;
; FILE - call JSON$PARSE_FILE with up to four arguments, each the operand
; of a PUSHL, print the status, the item, the line, and the column, and
; free the document if there is one. ITEM, LNO, and COL start at -1.
;
	.MACRO	FILE TAG,COUNT,ARG1,ARG2,ARG3,ARG4
	MNEGL	#1,ITEM
	MNEGL	#1,LNO
	MNEGL	#1,COL
	.IRP	X,<ARG4,ARG3,ARG2,ARG1>
	.IF	NB,X
	PUSHL	X
	.ENDC
	.ENDR
	CALLS	#COUNT,G^JSON$PARSE_FILE
	MOVAB	TAG,R6
	BSBW	AFTER
	.ENDM	FILE

	.ENTRY	FILES,^M<R2,R3,R4,R5,R6>
	FILE	T_A,4,#NONE,#ITEM,#LNO,#COL
	FILE	T_B,4,#NODIR,#ITEM,#LNO,#COL
	FILE	T_C,4,#LONG,#ITEM,#LNO,#COL
	FILE	T_D,4,#NOCLAS,#ITEM,#LNO,#COL
	FILE	T_E,1,#GOOD
	FILE	T_F,2,#BAD,#ITEM
	FILE	T_G,3,#BAD,#ITEM,#LNO
	FILE	T_H,4,#BAD,#ITEM,#LNO,#COL
	FILE	T_I,4,#BAD,#ITEM,#0,#COL
	FILE	T_J,4,#BAD,#ITEM,#0,#0
	FILE	T_K,2,#GOOD,#ITEM
	FILE	T_L,2,#PADDED,#ITEM
	FILE	T_M,2,#WIDE,#ITEM
	FILE	T_N,2,#BLANK,#ITEM
	;
	; Memory: a good file, a bad one, and one that is not there, 200
	; times each.
	;
	BSBW	TOP
	MOVL	R0,BEFORE
	MOVL	#200,R6
10$:	PUSHAL	ITEM
	PUSHAQ	GOOD
	CALLS	#2,G^JSON$PARSE_FILE
	BLBS	R0,12$
	RET
12$:	PUSHAL	ITEM
	CALLS	#1,G^JSON$FREE
	BLBS	R0,14$
	RET
14$:	PUSHAL	ITEM
	PUSHAQ	BAD
	CALLS	#2,G^JSON$PARSE_FILE
	CMPL	R0,#JSON$_SYNTAX
	BNEQ	20$
	PUSHAL	ITEM
	PUSHAQ	NONE
	CALLS	#2,G^JSON$PARSE_FILE
	CMPL	R0,#RMS$_FNF
	BNEQ	20$
	SOBGTR	R6,10$
	BSBW	TOP
	SUBL3	BEFORE,R0,GROWTH
	SAY	C_GROW,GROWTH
	MOVL	#1,R0
	RET
20$:	RET				; the test sees the status
;
; AFTER - after a call: R0 is its status and R6 the line's tag. A
; document is freed, and ITEM is then 1, to print.
;
AFTER:	MOVL	R0,STATUS
	TSTL	ITEM
	BLEQ	10$
	PUSHAL	ITEM
	CALLS	#1,G^JSON$FREE
	MOVL	#1,ITEM
10$:	SAY	C_CALL,R6,STATUS,ITEM,LNO,COL
	RSB
;
; TOP - the first free address of the program region, in R0
;
TOP:	CLRL	-(SP)			; the value's place
	PUSHAL	(SP)
	PUSHL	#0			; this process
	PUSHL	#0
	PUSHAL	CODE
	CALLS	#4,G^LIB$GETJPI
	MOVL	(SP)+,R0
	RSB
	.END	FILES
`)

	var (
		normal = condition(1)
		syntax = condition(vmsdef.JSONSyntax)
		symbol = func(name string) string { return condition(vmsdef.Symbols[name]) }
	)

	compareLines(t, got, []string{
		// RMS's own status, no item, and no line or column: both 0.
		"none " + symbol("RMS$_FNF") + " 00000000 0 0",
		"nodir " + symbol("RMS$_DNF") + " 00000000 0 0",
		"long " + symbol("RMS$_FNM") + " 00000000 0 0",
		"noclass " + symbol("LIB$_INVSTRDES") + " 00000000 0 0",
		// With one argument nothing is touched.
		"one argument " + symbol("LIB$_WRONUMARG") + " FFFFFFFF -1 -1",
		// BAD.JSON is wrong at line 2, column 3: a brace closes an array.
		"bad, 2 arguments " + syntax + " 00000000 -1 -1",
		"bad, 3 arguments " + syntax + " 00000000 2 -1",
		"bad, 4 arguments " + syntax + " 00000000 2 3",
		"bad, no line " + syntax + " 00000000 -1 3",
		"bad, neither " + syntax + " 00000000 -1 -1",
		"good, 2 arguments " + normal + " 00000001 -1 -1",
		// Blanks at the end of a name are dropped before RMS sees it,
		// and before its length is judged.
		"padded " + normal + " 00000001 -1 -1",
		"wide " + normal + " 00000001 -1 -1",
		"blank " + symbol("RMS$_FNF") + " 00000000 -1 -1",
		"memory grew by 0 bytes",
	})
}

// TestParseFileInput reads SYS$INPUT, which is no disk file: in a
// command procedure it is the lines after RUN, up to the next line that
// starts with a dollar sign. The routine reads them as records, so the
// lines of a procedure can be a program's JSON.
func TestParseFileInput(t *testing.T) {
	t.Parallel()

	s := newSystem(t)

	build(t, s, "INPUT", `
	.TITLE	INPUT
`+prelude+`
	.PSECT	DATA,NOEXE,WRT,LONG
NAME:	.ASCID	/SYS$INPUT/
ITEM:	.LONG	0
LNO:	.LONG	0
COL:	.LONG	0
COUNT:	.LONG	0
STATUS:	.LONG	0
C_READ:	.ASCID	/!XL line !UL column !UL count !UL/
	.PSECT	CODE,EXE,NOWRT,LONG
	.ENTRY	INPUT,^M<>
	PUSHAL	COL
	PUSHAL	LNO
	PUSHAL	ITEM
	PUSHAQ	NAME
	CALLS	#4,G^JSON$PARSE_FILE
	MOVL	R0,STATUS
	BLBC	R0,10$
	PUSHAL	COUNT
	PUSHAL	ITEM
	CALLS	#2,G^JSON$COUNT
10$:	SAY	C_READ,STATUS,LNO,COL,COUNT
	MOVL	#1,R0
	RET
	.END	INPUT
`)

	s.WriteText("[TEST]READ.COM",
		"$ RUN INPUT",
		`[1, 2,`,
		` 3, 4]`,
		"$ RUN INPUT",
		`[1, 2,`,
		` 3, 4}`,
		"$ EXIT")

	want := condition(1) + " line 0 column 0 count 4\n" +
		condition(vmsdef.JSONSyntax) + " line 2 column 6 count 0\n"

	if got := s.Run("@READ"); got != want {
		t.Errorf("@READ printed:\n%s\nwant:\n%s", got, want)
	}
}

// TestParseFileFromHost is the guide's advice for a JSON file of the
// host computer: COPY it to a volume, and JSON$PARSE_FILE reads the
// copy. COPY makes a stream-LF file, which the routine reads by blocks,
// so a line of 70,000 characters, longer than any record, is no
// trouble. The file's name is a FORTRAN CHARACTER variable's, with
// blanks after it.
func TestParseFileFromHost(t *testing.T) {
	t.Parallel()

	s := newSystem(t)
	host := filepath.Join(t.TempDir(), "long.json")

	if err := os.WriteFile(host, []byte(`{"long": "`+strings.Repeat("x", 70000)+`", "n": [1, 2, 3]}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if out := s.Run(`COPY "` + host + `" LONG.JSON`); out != "" {
		t.Fatalf("COPY printed:\n%s", out)
	}

	if out := s.Run("DIRECTORY/FULL LONG.JSON"); !strings.Contains(out, "Record format:      Stream_LF") {
		t.Errorf("the copy's record format:\n%s", out)
	}

	s.WriteText("[TEST]HOSTFILE.F90",
		`program hostfile`,
		`  implicit none`,
		`  include '($JSONDEF)'`,
		`  integer :: sts, doc, item, n, length`,
		`  character(len=40) :: name`,
		`  character(len=4) :: text`,
		`  name = 'LONG'`,
		`  sts = json$parse_file(name, doc)`,
		`  if (iand(sts, 1) == 0) call sys$exit(%val(sts))`,
		`  sts = json$member(doc, 'long', item)`,
		`  sts = json$string(item, text, length)`,
		`  sts = json$member(doc, 'n', item)`,
		`  sts = json$count(item, n)`,
		`  print '(1x,a,1x,i0,1x,i0)', text, length, n`,
		`end program hostfile`)

	for _, command := range []string{"FORTRAN HOSTFILE", "LINK HOSTFILE"} {
		if out := s.Run(command); out != "" {
			t.Fatalf("%s printed:\n%s", command, out)
		}
	}

	if got := s.Run("RUN HOSTFILE"); got != "xxxx 70000 3\n" {
		t.Errorf("RUN HOSTFILE printed:\n%s", got)
	}
}

// TestParseFileDevices reads a text from devices that have no blocks: a
// mailbox, whose messages are the text's lines, and the terminal. VMS 7.1
// read both at the author's simh VAX. $OPEN reports what kind of device
// it opened in FAB$L_DEV, and a record format of variable-length records
// (testdata/rms213), and the library reads a record-oriented device
// (DEV$M_REC) by records.
//
// The program writes three messages and an end of file to a mailbox
// without waiting for a reader, and parses the mailbox by its logical
// name. Then it opens TT: as the library does, with a FAB that is all
// zero but its name and access, and prints what $OPEN stored: the
// terminal's characteristics, and a record format of 2, FAB$C_VAR, where
// the FAB had 0. A terminal with nothing typed is at its end, so parsing
// it finds no text: a syntax error at line 1, column 1, and not
// RMS$_IOP, which a read by blocks once was. (multitest's
// TestJSONTerminal213 types a text at one.)
func TestParseFileDevices(t *testing.T) {
	t.Parallel()

	s := newSystem(t)

	got := runProgram(t, s, "DEVICES", `
	.TITLE	DEVICES
	$DEVDEF
	$FABDEF
	$IODEF
`+prelude+`
	.PSECT	DATA,NOEXE,WRT,LONG
MBXNAM:	.ASCID	/JSONMBX/
TTNAM:	.ASCID	/TT:/
CHAN:	.LONG	0
ITEM:	.LONG	0
LNO:	.LONG	0
COL:	.LONG	0
COUNT:	.LONG	0
STATUS:	.LONG	0
REC1:	.ASCII	/{"queues": ["SYS$BATCH",/
N_REC1	= .-REC1
REC2:	.ASCII	/  "SYS$PRINT"],/
N_REC2	= .-REC2
REC3:	.ASCII	/ "limit": 8}/
N_REC3	= .-REC3
	.ALIGN	LONG
FAB:	$FAB	FNM=<TT:>,FAC=<GET,BRO>,SHR=<GET>,RFM=UDF
C_READ:	.ASCID	/!AC !XL line !UL column !UL count !UL/
C_OPEN:	.ASCID	/open !XL rfm !UB dev !XL/
T_MBX:	.ASCIC	/mailbox/
T_TT:	.ASCIC	/terminal/
	.PSECT	CODE,EXE,NOWRT,LONG
	.ENTRY	DEVICES,^M<R2,R3>
	$CREMBX_S CHAN=CHAN,LOGNAM=MBXNAM
	BLBS	R0,10$
	RET
10$:	$QIOW_S	CHAN=CHAN,FUNC=#<IO$_WRITEVBLK!IO$M_NOW>,P1=REC1,P2=#N_REC1
	$QIOW_S	CHAN=CHAN,FUNC=#<IO$_WRITEVBLK!IO$M_NOW>,P1=REC2,P2=#N_REC2
	$QIOW_S	CHAN=CHAN,FUNC=#<IO$_WRITEVBLK!IO$M_NOW>,P1=REC3,P2=#N_REC3
	$QIOW_S	CHAN=CHAN,FUNC=#<IO$_WRITEOF!IO$M_NOW>
	BLBS	R0,20$
	RET
20$:	PUSHAL	COL
	PUSHAL	LNO
	PUSHAL	ITEM
	PUSHAQ	MBXNAM
	CALLS	#4,G^JSON$PARSE_FILE
	MOVL	R0,STATUS
	BLBC	R0,30$
	PUSHAL	COUNT
	PUSHAL	ITEM
	CALLS	#2,G^JSON$COUNT
30$:	SAY	C_READ,#T_MBX,STATUS,LNO,COL,COUNT
	;
	; The terminal, opened as the library opens a file.
	;
	$OPEN	FAB=FAB
	MOVL	R0,R2
	MOVZBL	FAB+FAB$B_RFM,R3
	SAY	C_OPEN,R2,R3,FAB+FAB$L_DEV
	$CLOSE	FAB=FAB
	CLRL	COUNT
	PUSHAL	COL
	PUSHAL	LNO
	PUSHAL	ITEM
	PUSHAQ	TTNAM
	CALLS	#4,G^JSON$PARSE_FILE
	MOVL	R0,STATUS
	SAY	C_READ,#T_TT,STATUS,LNO,COL,COUNT
	MOVL	#1,R0
	RET
	.END	DEVICES
`)

	compareLines(t, got, []string{
		// An object of two members, read from three messages.
		"mailbox " + condition(1) + " line 0 column 0 count 2",
		// DEV$M_REC, CCL, TRM, AVL, IDV, and ODV, as VMS 7.1 reported its
		// console terminal's characteristics.
		"open " + condition(0x10001) + " rfm 2 dev 0C040007",
		"terminal " + condition(vmsdef.JSONSyntax) + " line 1 column 1 count 0",
	})
}
