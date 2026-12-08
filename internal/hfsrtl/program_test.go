package hfsrtl_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// hfsProgram is a MACRO program that calls the HFS$ routines on the host
// directory dir and shows each status: written whole and read back by
// records; a missing file; a file's size; blocks; a rename and a delete; a
// directory made twice; a wildcard search. Each REPORT line is a label and
// the status in hex. HFS$ names need no options file: LINK takes them from
// govax's own tables.
func hfsProgram(dir string) []string {
	return strings.Split(fmt.Sprintf(`	.TITLE	HFSTEST
	$HFSDEF
	.PSECT	DATA,WRT,NOEXE,LONG
HOSTP:	.ASCID	|%[1]s/out.txt|
VOLP:	.ASCID	/SYS$SYSDEVICE:[TEST]A.TXT/
MISS:	.ASCID	|%[1]s/missing.txt|
BLK:	.ASCID	|%[1]s/blk.dat|
REN:	.ASCID	|%[1]s/ren.txt|
SUB:	.ASCID	|%[1]s/sub|
PAT:	.ASCID	|%[1]s/*.dat|
REC1:	.ASCID	/first line/
REC2:	.ASCID	/second line/
	.ALIGN	LONG
HANDLE:	.LONG	0
CONTEXT: .LONG	0
MODE_R:	.LONG	HFS$K_READ
MODE_W:	.LONG	HFS$K_WRITE
VBN2:	.LONG	2
VBN0:	.LONG	0
COUNT:	.LONG	512
GOT:	.LONG	0
SIZE:	.QUAD	0
ITEMS:	.WORD	8,HFI$_SIZE
	.ADDRESS SIZE
	.LONG	0
	.LONG	0
BUF:	.BLKB	512
	.ALIGN	LONG
BUFDSC:	.WORD	512
	.BYTE	14,1
	.ADDRESS BUF
RECLEN:	.WORD	0
NAMEB:	.BLKB	255
	.ALIGN	LONG
NAMDSC:	.WORD	255
	.BYTE	14,1
	.ADDRESS NAMEB
NAMLEN:	.WORD	0
	.ALIGN	LONG
STATUS:	.LONG	0
OUT:	.BLKB	255
	.ALIGN	LONG
OUTDSC:	.LONG	255
	.ADDRESS OUT
OUTLEN:	.WORD	0
CTLST:	.ASCID	/!AS !XL/
CTLREC:	.ASCID	/!AS !AD/
CTLNUM:	.ASCID	/!AS !UL !UL/
L_ISH:	.ASCID	/is_host_file host/
L_ISV:	.ASCID	/is_host_file volume/
L_OPW:	.ASCID	/open write/
L_PUT:	.ASCID	/put_record/
L_CLO:	.ASCID	/close/
L_OPR:	.ASCID	/open read/
L_REC:	.ASCID	/record:/
L_EOR:	.ASCID	/get_record at end/
L_MIS:	.ASCID	/open missing/
L_ATT:	.ASCID	/get_attributes/
L_SIZ:	.ASCID	/size/
L_BLK:	.ASCID	/read_block/
L_GOT:	.ASCID	/bytes, first/
L_REN:	.ASCID	/rename/
L_DEL:	.ASCID	/delete/
L_CRE:	.ASCID	/create_directory/
L_FND:	.ASCID	/found:/
L_SRC:	.ASCID	/search at end/
;
	.PSECT	CODE,EXE,NOWRT,LONG
	.ENTRY	HFSTEST,^M<R2>
	PUSHAQ	HOSTP
	CALLS	#1,G^HFS$IS_HOST_FILE
	MOVAQ	L_ISH,R1
	BSBW	REPORT
	PUSHAQ	VOLP
	CALLS	#1,G^HFS$IS_HOST_FILE
	MOVAQ	L_ISV,R1
	BSBW	REPORT
;
	PUSHAL	MODE_W
	PUSHAQ	HOSTP
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	MOVAQ	L_OPW,R1
	BSBW	REPORT
	PUSHAQ	REC1
	PUSHAL	HANDLE
	CALLS	#2,G^HFS$PUT_RECORD
	MOVAQ	L_PUT,R1
	BSBW	REPORT
	PUSHAQ	REC2
	PUSHAL	HANDLE
	CALLS	#2,G^HFS$PUT_RECORD
	MOVAQ	L_PUT,R1
	BSBW	REPORT
	PUSHAL	HANDLE
	CALLS	#1,G^HFS$CLOSE
	MOVAQ	L_CLO,R1
	BSBW	REPORT
;
	PUSHAL	MODE_R
	PUSHAQ	HOSTP
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	MOVAQ	L_OPR,R1
	BSBW	REPORT
LOOP:	PUSHAW	RECLEN
	PUSHAQ	BUFDSC
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$GET_RECORD
	BLBC	R0,ENDREC
	MOVZWL	RECLEN,R2
	$FAO_S	CTRSTR=CTLREC,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_REC,P2=R2,P3=#BUF
	BSBW	SAY
	BRB	LOOP
ENDREC:	MOVAQ	L_EOR,R1
	BSBW	REPORT
	PUSHAL	HANDLE
	CALLS	#1,G^HFS$CLOSE
	MOVAQ	L_CLO,R1
	BSBW	REPORT
;
	PUSHAL	MODE_R
	PUSHAQ	MISS
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	MOVAQ	L_MIS,R1
	BSBW	REPORT
;
	PUSHAL	ITEMS
	PUSHL	#0
	PUSHAQ	HOSTP
	CALLS	#3,G^HFS$GET_ATTRIBUTES
	MOVAQ	L_ATT,R1
	BSBW	REPORT
	$FAO_S	CTRSTR=CTLNUM,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_SIZ,P2=SIZE,P3=SIZE+4
	BSBW	SAY
;
	PUSHAL	MODE_R
	PUSHAQ	BLK
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	MOVAQ	L_OPR,R1
	BSBW	REPORT
	PUSHAL	VBN2
	BSBW	BLOCK
	PUSHAL	VBN0
	BSBW	BLOCK
	PUSHAL	VBN0
	BSBW	BLOCK
	PUSHAL	HANDLE
	CALLS	#1,G^HFS$CLOSE
	MOVAQ	L_CLO,R1
	BSBW	REPORT
;
	PUSHAQ	REN
	PUSHAQ	HOSTP
	CALLS	#2,G^HFS$RENAME
	MOVAQ	L_REN,R1
	BSBW	REPORT
	PUSHAQ	REN
	CALLS	#1,G^HFS$DELETE
	MOVAQ	L_DEL,R1
	BSBW	REPORT
	PUSHAQ	REN
	CALLS	#1,G^HFS$DELETE
	MOVAQ	L_DEL,R1
	BSBW	REPORT
	PUSHAQ	SUB
	CALLS	#1,G^HFS$CREATE_DIRECTORY
	MOVAQ	L_CRE,R1
	BSBW	REPORT
	PUSHAQ	SUB
	CALLS	#1,G^HFS$CREATE_DIRECTORY
	MOVAQ	L_CRE,R1
	BSBW	REPORT
;
SLOOP:	PUSHAW	NAMLEN
	PUSHAQ	NAMDSC
	PUSHAQ	PAT
	PUSHAL	CONTEXT
	CALLS	#4,G^HFS$SEARCH
	BLBC	R0,SEND
	MOVZWL	NAMLEN,R2
	$FAO_S	CTRSTR=CTLREC,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_FND,P2=R2,P3=#NAMEB
	BSBW	SAY
	BRW	SLOOP
SEND:	MOVAQ	L_SRC,R1
	BSBW	REPORT
	MOVL	#1,R0
	RET
;
; BLOCK reads from the block whose number's address is on the stack, and
; shows the status, the bytes read, and the first of them.
BLOCK:	MOVL	4(SP),R2
	PUSHAL	GOT
	PUSHAL	COUNT
	PUSHAQ	BUFDSC
	PUSHL	R2
	PUSHAL	HANDLE
	CALLS	#5,G^HFS$READ_BLOCK
	MOVAQ	L_BLK,R1
	BSBW	REPORT
	MOVZBL	BUF,R2
	$FAO_S	CTRSTR=CTLNUM,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_GOT,P2=GOT,P3=R2
	BSBW	SAY
	MOVL	(SP)+,(SP)
	RSB
;
; REPORT shows the label R1 describes and the status in R0.
REPORT:	MOVL	R0,STATUS
	$FAO_S	CTRSTR=CTLST,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=R1,P2=STATUS
	BSBW	SAY
	RSB
;
; SAY writes OUT, OUTLEN bytes long.
SAY:	MOVZWL	OUTLEN,OUTDSC
	PUSHAQ	OUTDSC
	CALLS	#1,G^LIB$PUT_OUTPUT
	MOVZWL	#255,OUTDSC
	RSB
	.END	HFSTEST`, dir), "\n")
}

// TestProgram runs hfsProgram: MACRO, LINK with no options file, and RUN,
// on a system whose default directory is on its volume, against a host
// directory of the test's own.
func TestProgram(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Three blocks of 512, 512, and 100 bytes, each byte its block's number.
	blocks := append(append(bytes.Repeat([]byte{1}, 512), bytes.Repeat([]byte{2}, 512)...), bytes.Repeat([]byte{3}, 100)...)
	if err := os.WriteFile(filepath.Join(dir, "blk.dat"), blocks, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "a.dat"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "SET DEFAULT SYS$SYSDEVICE:[TEST]")
	s.WriteText("[TEST]HFSTEST.MAR", hfsProgram(dir)...)

	for _, command := range []string{"MACRO HFSTEST", "LINK HFSTEST"} {
		if out := s.Run(command); out != "" {
			t.Fatalf("%s:\n%s", command, out)
		}
	}

	got := strings.ReplaceAll(s.Run("RUN HFSTEST"), dir, "DIR")

	want := strings.Join([]string{
		"is_host_file host 0FFE8009",
		"is_host_file volume 0FFE8010",
		"open write 00010001",
		"put_record 00010001",
		"put_record 00010001",
		"close 00010001",
		"open read 00010001",
		"record: first line",
		"record: second line",
		"get_record at end 0001827A",
		"close 00010001",
		"open missing 00018292",
		"get_attributes 00010001",
		"size 23 0",
		"open read 00010001",
		"read_block 00010001",
		"bytes, first 512 2",
		"read_block 00010001",
		"bytes, first 100 3",
		"read_block 0001827A",
		"bytes, first 0 3",
		"close 00010001",
		"rename 00010001",
		"delete 00010001",
		"delete 00018292",
		"create_directory 00000619",
		"create_directory 00000001",
		"found: DIR/a.dat",
		"found: DIR/blk.dat",
		"search at end 000182CA",
	}, "\n") + "\n"

	if got != want {
		t.Errorf("RUN HFSTEST:\n got:\n%s\nwant:\n%s", got, want)
	}

	if _, err := os.Stat(filepath.Join(dir, "sub")); err != nil {
		t.Errorf("the directory made: %v", err)
	}
}

// macroProgram is a MACRO program named title: data, its own data, after
// what every test program has (a buffer, BUF, and its descriptor BUFDSC; a
// name buffer, NAMEB, NAMDSC, and NAMLEN; HANDLE and CONTEXT; the output's
// buffer and control strings), and code, its own code, before REPORT (the
// label R1 describes and the status in R0) and SAY (the line in OUT). dir
// stands for DIR in data.
func macroProgram(title, dir, data, code string) []string {
	text := `	.TITLE	` + title + `
	$HFSDEF
	.PSECT	DATA,WRT,NOEXE,LONG
	.ALIGN	LONG
HANDLE:	.LONG	0
CONTEXT: .LONG	0
RECLEN:	.WORD	0
BUF:	.BLKB	512
	.ALIGN	LONG
BUFDSC:	.WORD	512
	.BYTE	14,1
	.ADDRESS BUF
NAMEB:	.BLKB	255
	.ALIGN	LONG
NAMDSC:	.WORD	255
	.BYTE	14,1
	.ADDRESS NAMEB
NAMLEN:	.WORD	0
	.ALIGN	LONG
STATUS:	.LONG	0
OUT:	.BLKB	255
	.ALIGN	LONG
OUTDSC:	.LONG	255
	.ADDRESS OUT
OUTLEN:	.WORD	0
CTLST:	.ASCID	/!AS !XL/
CTLREC:	.ASCID	/!AS !AD/
CTLNUM:	.ASCID	/!AS !UL !UL/
` + strings.ReplaceAll(data, "DIR", dir) + `
	.PSECT	CODE,EXE,NOWRT,LONG
	.ENTRY	` + title + `,^M<R2>
` + code + `
	MOVL	#1,R0
	RET
REPORT:	MOVL	R0,STATUS
	$FAO_S	CTRSTR=CTLST,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=R1,P2=STATUS
	BSBW	SAY
	RSB
SAY:	MOVZWL	OUTLEN,OUTDSC
	PUSHAQ	OUTDSC
	CALLS	#1,G^LIB$PUT_OUTPUT
	MOVZWL	#255,OUTDSC
	RSB
	.END	` + title

	return strings.Split(text, "\n")
}

// runProgram assembles, links, and runs the program source as name on s,
// and returns what it wrote, dir shown as DIR.
func runProgram(t *testing.T, s *consoletest.System, name, dir string, source []string) string {
	t.Helper()

	s.WriteText("[TEST]"+name+".MAR", source...)

	for _, command := range []string{"MACRO " + name, "LINK " + name} {
		if out := s.Run(command); out != "" {
			t.Fatalf("%s:\n%s", command, out)
		}
	}

	return strings.ReplaceAll(s.Run("RUN "+name), dir, "DIR")
}

// testSystem is a system whose default directory is SYS$SYSDEVICE:[TEST].
func testSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "SET DEFAULT SYS$SYSDEVICE:[TEST]")

	return s
}

// TestProgramMore runs the routines TestProgram doesn't: HFS$PARSE with a
// default type; HFS$OPEN of a volume's name; bytes written, the position
// moved, a block written past the end, and read back; a record longer
// than the buffer (RMS$_RTB, its whole length returned); a closed handle
// (RMS$_IFI); HFS$GET_ERROR's host text; HFS$CLOSE with HFS$M_DELETE; a
// search ended early; and a file left open at the image's exit, committed
// by its rundown.
func TestProgramMore(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "long.txt"), []byte("a record longer than eight\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	data := `P_NAME:	.ASCID	|DIR/notes|
P_DEF:	.ASCID	/.LIS/
VOLN:	.ASCID	/SYS$SYSDEVICE:[TEST]X.DAT/
BYT:	.ASCID	|DIR/bytes.dat|
LONGF:	.ASCID	|DIR/long.txt|
MISS:	.ASCID	|DIR/missing.txt|
GONE:	.ASCID	|DIR/gone.txt|
LEFT:	.ASCID	|DIR/left.txt|
PAT:	.ASCID	|DIR/*.txt|
ABC:	.ASCID	/ABCDEFGH/
XY:	.ASCID	/xy/
KEPT:	.ASCID	/kept/
	.ALIGN	LONG
MODE_R:	.LONG	HFS$K_READ
MODE_W:	.LONG	HFS$K_WRITE
F_DEL:	.LONG	HFS$M_DELETE
VBN2:	.LONG	2
GOT:	.LONG	0
POS:	.QUAD	0
TWO:	.QUAD	2
SMALLB:	.BLKB	8
	.ALIGN	LONG
SMALL:	.WORD	8
	.BYTE	14,1
	.ADDRESS SMALLB
L_PAR:	.ASCID	/parse/
L_NAM:	.ASCID	/name:/
L_VOL:	.ASCID	/open volume name/
L_OPN:	.ASCID	/open/
L_WRT:	.ASCID	/write/
L_POS:	.ASCID	/position/
L_SET:	.ASCID	/set_position/
L_WBK:	.ASCID	/write_block/
L_CLO:	.ASCID	/close/
L_RD:	.ASCID	/read/
L_GOT:	.ASCID	/bytes/
L_DAT:	.ASCID	/data:/
L_RTB:	.ASCID	/get_record short buffer/
L_LEN:	.ASCID	/length/
L_IFI:	.ASCID	/get_record closed/
L_ERR:	.ASCID	/get_error/
L_TXT:	.ASCID	/text:/
L_SRC:	.ASCID	/search/
L_END:	.ASCID	/search_end/
L_CTX:	.ASCID	/context/
`
	code := `	PUSHAQ	P_DEF
	PUSHAW	NAMLEN
	PUSHAQ	NAMDSC
	PUSHAQ	P_NAME
	CALLS	#4,G^HFS$PARSE
	MOVAQ	L_PAR,R1
	BSBW	REPORT
	MOVZWL	NAMLEN,R2
	$FAO_S	CTRSTR=CTLREC,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_NAM,P2=R2,P3=#NAMEB
	BSBW	SAY
	PUSHAL	MODE_W
	PUSHAQ	VOLN
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	MOVAQ	L_VOL,R1
	BSBW	REPORT
;
	PUSHAL	MODE_W
	PUSHAQ	BYT
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	MOVAQ	L_OPN,R1
	BSBW	REPORT
	PUSHAQ	ABC
	PUSHAL	HANDLE
	CALLS	#2,G^HFS$WRITE
	MOVAQ	L_WRT,R1
	BSBW	REPORT
	PUSHAQ	POS
	PUSHAL	HANDLE
	CALLS	#2,G^HFS$GET_POSITION
	MOVAQ	L_POS,R1
	BSBW	REPORT
	$FAO_S	CTRSTR=CTLNUM,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_POS,P2=POS,P3=POS+4
	BSBW	SAY
	PUSHAQ	TWO
	PUSHAL	HANDLE
	CALLS	#2,G^HFS$SET_POSITION
	MOVAQ	L_SET,R1
	BSBW	REPORT
	PUSHAQ	XY
	PUSHAL	HANDLE
	CALLS	#2,G^HFS$WRITE
	MOVAQ	L_WRT,R1
	BSBW	REPORT
	PUSHAQ	XY
	PUSHAL	VBN2
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$WRITE_BLOCK
	MOVAQ	L_WBK,R1
	BSBW	REPORT
	PUSHAL	HANDLE
	CALLS	#1,G^HFS$CLOSE
	MOVAQ	L_CLO,R1
	BSBW	REPORT
	PUSHAL	MODE_R
	PUSHAQ	BYT
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	PUSHAL	GOT
	PUSHL	#0
	PUSHAQ	BUFDSC
	PUSHAL	HANDLE
	CALLS	#4,G^HFS$READ
	MOVAQ	L_RD,R1
	BSBW	REPORT
	$FAO_S	CTRSTR=CTLNUM,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_GOT,P2=GOT,P3=#0
	BSBW	SAY
	$FAO_S	CTRSTR=CTLREC,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_DAT,P2=#8,P3=#BUF
	BSBW	SAY
	PUSHAL	HANDLE
	CALLS	#1,G^HFS$CLOSE
;
	PUSHAL	MODE_R
	PUSHAQ	LONGF
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	PUSHAW	RECLEN
	PUSHAQ	SMALL
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$GET_RECORD
	MOVAQ	L_RTB,R1
	BSBW	REPORT
	MOVZWL	RECLEN,R2
	$FAO_S	CTRSTR=CTLNUM,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_LEN,P2=R2,P3=#0
	BSBW	SAY
	$FAO_S	CTRSTR=CTLREC,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_DAT,P2=#8,P3=#SMALLB
	BSBW	SAY
	PUSHAL	HANDLE
	CALLS	#1,G^HFS$CLOSE
	PUSHAW	RECLEN
	PUSHAQ	SMALL
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$GET_RECORD
	MOVAQ	L_IFI,R1
	BSBW	REPORT
;
	PUSHAL	MODE_R
	PUSHAQ	MISS
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	PUSHAW	NAMLEN
	PUSHAQ	NAMDSC
	CALLS	#2,G^HFS$GET_ERROR
	MOVAQ	L_ERR,R1
	BSBW	REPORT
	MOVZWL	NAMLEN,R2
	$FAO_S	CTRSTR=CTLREC,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_TXT,P2=R2,P3=#NAMEB
	BSBW	SAY
;
	PUSHAL	MODE_W
	PUSHAQ	GONE
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	PUSHAQ	KEPT
	PUSHAL	HANDLE
	CALLS	#2,G^HFS$PUT_RECORD
	PUSHAL	F_DEL
	PUSHAL	HANDLE
	CALLS	#2,G^HFS$CLOSE
	MOVAQ	L_CLO,R1
	BSBW	REPORT
;
	PUSHAW	NAMLEN
	PUSHAQ	NAMDSC
	PUSHAQ	PAT
	PUSHAL	CONTEXT
	CALLS	#4,G^HFS$SEARCH
	MOVAQ	L_SRC,R1
	BSBW	REPORT
	PUSHAL	CONTEXT
	CALLS	#1,G^HFS$SEARCH_END
	MOVAQ	L_END,R1
	BSBW	REPORT
	$FAO_S	CTRSTR=CTLNUM,OUTLEN=OUTLEN,OUTBUF=OUTDSC,P1=#L_CTX,P2=CONTEXT,P3=#0
	BSBW	SAY
;
	PUSHAL	MODE_W
	PUSHAQ	LEFT
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	PUSHAQ	KEPT
	PUSHAL	HANDLE
	CALLS	#2,G^HFS$PUT_RECORD`

	s := testSystem(t)
	got := runProgram(t, s, "HFSMORE", dir, macroProgram("HFSMORE", dir, data, code))

	want := strings.Join([]string{
		"parse 00010001",
		"name: DIR/notes.lis",
		"open volume name 0FFE8010",
		"open 00010001",
		"write 00010001",
		"position 00010001",
		"position 8 0",
		"set_position 00010001",
		"write 00010001",
		"write_block 00010001",
		"close 00010001",
		"read 00010001",
		"bytes 512 0",
		"data: ABxyEFGH",
		"get_record short buffer 000181A8",
		"length 26 0",
		"data: a record",
		"get_record closed 00018564",
		"get_error 00010001",
		"text: open DIR/missing.txt: no such file or directory",
		"close 00010001",
		"search 00010001",
		"search_end 00010001",
		"context 0 0",
	}, "\n") + "\n"

	if got != want {
		t.Errorf("RUN HFSMORE:\n got:\n%s\nwant:\n%s", got, want)
	}

	if _, err := os.Stat(filepath.Join(dir, "gone.txt")); !os.IsNotExist(err) {
		t.Errorf("gone.txt, closed with HFS$M_DELETE: %v, want it not made", err)
	}

	if data, err := os.ReadFile(filepath.Join(dir, "left.txt")); err != nil || string(data) != "kept\n" {
		t.Errorf("left.txt, left open at the image's exit: %q, %v; want it committed", data, err)
	}

	if info, err := os.Stat(filepath.Join(dir, "bytes.dat")); err != nil || info.Size() != 514 {
		t.Errorf("bytes.dat: %v, %v; want 514 bytes", info, err)
	}
}

// TestProgramPrivilege runs a program without SYSPRV while host files need
// it (vax.sysprv.host): HFS$IS_HOST_FILE, which opens nothing, answers;
// HFS$OPEN and HFS$DELETE are RMS$_PRV, and the file stays.
func TestProgramPrivilege(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	data := `NAME:	.ASCID	|DIR/a.txt|
	.ALIGN	LONG
MODE_R:	.LONG	HFS$K_READ
L_IS:	.ASCID	/is_host_file/
L_OPN:	.ASCID	/open/
L_DEL:	.ASCID	/delete/
`
	code := `	PUSHAQ	NAME
	CALLS	#1,G^HFS$IS_HOST_FILE
	MOVAQ	L_IS,R1
	BSBW	REPORT
	PUSHAL	MODE_R
	PUSHAQ	NAME
	PUSHAL	HANDLE
	CALLS	#3,G^HFS$OPEN
	MOVAQ	L_OPN,R1
	BSBW	REPORT
	PUSHAQ	NAME
	CALLS	#1,G^HFS$DELETE
	MOVAQ	L_DEL,R1
	BSBW	REPORT`

	s := testSystem(t)
	source := macroProgram("HFSPRV", dir, data, code)
	s.WriteText("[TEST]HFSPRV.MAR", source...)
	s.Quietly("MACRO HFSPRV", "LINK HFSPRV")

	s.Console.RTL.System.HostRequiresSYSPRV = true
	s.Quietly("SET PROCESS/PRIVILEGES=NOSYSPRV")

	got := strings.ReplaceAll(s.Run("RUN HFSPRV"), dir, "DIR")
	want := "is_host_file 0FFE8009\nopen 0001829A\ndelete 0001829A\n"

	if got != want {
		t.Errorf("RUN HFSPRV without SYSPRV:\n got:\n%s\nwant:\n%s", got, want)
	}

	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err != nil {
		t.Errorf("a.txt after a refused delete: %v", err)
	}
}
