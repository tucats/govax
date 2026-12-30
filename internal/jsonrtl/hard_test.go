package jsonrtl_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/vmsdef"
)

// The tests here are the cases that a table of JSON texts cannot reach:
// handles that are no items, memory given back, the kinds of string
// descriptor that FORTRAN, PL/I, and MACRO pass, arguments left out, and
// texts as long as a descriptor describes. Each is a MACRO program that
// prints a line for each fact, and the lines expected were worked by
// hand from the library's interface
// (docs/planning/PHASE-213 - JSON library.md, "The refined interface").

// prelude is the start of each test program: the library's names, and a
// macro SAY that formats a line with $FAO and prints it.
//
//	SAY control-string [, value ...]
//
// The control string is the address of an .ASCID string, and each value
// a longword operand for one of its directives.
const prelude = `
	$JSONDEF
	.PSECT	SAYDATA,NOEXE,WRT,LONG
LINLEN:	.LONG	0			; a line's length ($FAO writes a word)
LINE:	.BLKB	132
LINDSC:	.WORD	132			; the line, for $FAO to write in
	.BYTE	14,1
	.ADDRESS LINE
OUTDSC:	.WORD	0			; the line, as long as it is
	.BYTE	14,1
	.ADDRESS LINE
	.MACRO	SAY CTR,V1=#0,V2=#0,V3=#0,V4=#0,V5=#0,V6=#0
	$FAO_S	CTRSTR=CTR,OUTLEN=LINLEN,OUTBUF=LINDSC,P1=V1,P2=V2,P3=V3,P4=V4,P5=V5,P6=V6
	MOVW	LINLEN,OUTDSC
	PUSHAQ	OUTDSC
	CALLS	#1,G^LIB$PUT_OUTPUT
	.ENDM	SAY
`

// runProgram builds a MACRO program in a system and returns the lines
// that it prints.
func runProgram(t *testing.T, s *consoletest.System, name, source string, modules ...string) []string {
	t.Helper()

	s.WriteText("[TEST]"+name+".MAR", strings.Split(strings.TrimSuffix(source, "\n"), "\n")...)

	link := "LINK " + strings.Join(append([]string{name}, modules...), ",")
	for _, command := range []string{"MACRO " + name, link} {
		if out := s.Run(command); out != "" {
			t.Fatalf("%s printed:\n%s", command, out)
		}
	}

	return strings.Split(strings.TrimSuffix(s.Run("RUN "+name), "\n"), "\n")
}

// compareLines reports the first line of got that is not want's.
func compareLines(t *testing.T, got, want []string) {
	t.Helper()

	for i := 0; i < len(got) || i < len(want); i++ {
		if i >= len(got) || i >= len(want) || got[i] != want[i] {
			t.Fatalf("line %d:\n got %s\nwant %s", i+1, lineOf(got, i), lineOf(want, i))
		}
	}
}

// condition is a condition value as the test programs print one.
func condition(status uint32) string { return fmt.Sprintf("%08X", status) }

// TestHandles gives every routine that takes an item a number that is no
// item: 0, addresses that are not a longword's, addresses in no page,
// memory that is not an item, an item's bytes copied elsewhere, an item
// whose check is right and whose document is not, and the items of a
// document that was freed. Each call must return JSON$_INVITEM: a wrong
// handle is a status and never an access violation. JSON$FREE must
// refuse an item that is not its document's root, and leave the
// document as it was.
func TestHandles(t *testing.T) {
	t.Parallel()

	got := runProgram(t, newSystem(t), "HANDLES", `
	.TITLE	HANDLES
`+prelude+`
	.PSECT	DATA,NOEXE,WRT,LONG
TEXT:	.ASCID	/{"a":[1,2]}/
KEY_A:	.ASCID	/a/
ROOT:	.LONG	0			; the document
ELEM:	.LONG	0			; its array
WAS:	.LONG	0			; a handle as it was
HANDLE:	.LONG	0			; what every routine is given
GROUP:	.LONG	0
STATUS:	.LONG	0
STAT2:	.LONG	0
TYPE:	.LONG	0
LEN:	.LONG	0
BUF1:	.BLKB	16
BUF2:	.BLKB	16
DESC1:	.BLKQ	1			; two string descriptors, made anew
DESC2:	.BLKQ	1			;  for each call
ZEROS:	.BLKL	8			; 32 bytes that are no item
COPY:	.BLKL	8			; an item's bytes, at another address
C_GROUP: .ASCID	/H !UL/
C_STAT:	.ASCID	/!XL/
C_ROOT:	.ASCID	/N !XL !XL !XL/
C_FREE:	.ASCID	/F !XL !XL/

	.PSECT	CODE,EXE,NOWRT,LONG
;
; TRY - call a routine with HANDLE as its item and print the status. The
; other arguments are two string descriptors and a longword, which serve
; for whatever the routine takes there: none of them is reached if the
; handle is refused first, and none can do harm if it is not.
;
	.MACRO	TRY ROUTINE
	BSBW	SETUP
	PUSHAL	LEN
	PUSHAQ	DESC2
	PUSHAQ	DESC1
	PUSHAL	HANDLE
	CALLS	#4,G^ROUTINE
	BSBW	REPORT
	.ENDM	TRY

	.ENTRY	HANDLES,^M<R2,R3,R4,R5>
	PUSHAL	ROOT
	PUSHAQ	TEXT
	CALLS	#2,G^JSON$PARSE
	BLBC	R0,5$
	PUSHAL	ELEM
	PUSHAQ	KEY_A
	PUSHAL	ROOT
	CALLS	#3,G^JSON$MEMBER
	BLBS	R0,10$
5$:	RET				; the test sees the status
10$:	CLRL	HANDLE			; 1: zero
	BSBW	ALL
	ADDL3	#1,ELEM,HANDLE		; 2: an odd address
	BSBW	ALL
	ADDL3	#2,ELEM,HANDLE		; 3: an even one, but no longword's
	BSBW	ALL
	MOVL	#^X3FFFF000,HANDLE	; 4: an address in no page of the program
	BSBW	ALL
	MOVL	#^XC0000000,HANDLE	; 5: an address that no VAX has
	BSBW	ALL
	MNEGL	#4,HANDLE		; 6: the last longword there is
	BSBW	ALL
	MOVAL	ZEROS,HANDLE		; 7: memory that is no item
	BSBW	ALL
	MOVC3	#32,@ELEM,COPY		; 8: an item's bytes somewhere else:
	MOVAL	COPY,HANDLE		;  its check names the other address
	BSBW	ALL
	XORL3	#^X4E534A47,HANDLE,COPY	; 9: the check made right (JSN$K_MAGIC),
	CLRL	COPY+8			;  and no document (JSN$L_DOC)
	BSBW	ALL
	MOVL	#^X3FFFF000,COPY+8	; 10: a document in no page
	BSBW	ALL
	MOVAL	ZEROS,COPY+8		; 11: a document that is none
	BSBW	ALL
	;
	; JSON$FREE takes only a root. The array is refused, its handle is
	; not cleared, and it is still an item.
	;
	MOVL	ELEM,WAS
	PUSHAL	ELEM
	CALLS	#1,G^JSON$FREE
	MOVL	R0,STATUS
	SUBL2	ELEM,WAS		; 0 if the handle is as it was
	PUSHAL	TYPE
	PUSHAL	ELEM
	CALLS	#2,G^JSON$TYPE
	MOVL	R0,STAT2
	SAY	C_ROOT,STATUS,WAS,STAT2
	;
	; Free the document, and try the handles that were good.
	;
	MOVL	ROOT,WAS
	PUSHAL	ROOT
	CALLS	#1,G^JSON$FREE
	MOVL	R0,STATUS
	SAY	C_FREE,STATUS,ROOT
	MOVL	WAS,HANDLE		; 12: the root of a freed document
	BSBW	ALL
	MOVL	ELEM,HANDLE		; 13: another item of it
	BSBW	ALL
	MOVL	#1,R0
	RET

SETUP:	MOVL	#<<1@24>!<14@16>!16>,DESC1 ; 16 bytes, text, fixed length
	MOVAB	BUF1,DESC1+4
	MOVL	#<<1@24>!<14@16>!16>,DESC2
	MOVAB	BUF2,DESC2+4
	RSB

REPORT:	MOVL	R0,STATUS
	SAY	C_STAT,STATUS
	RSB

ALL:	INCL	GROUP
	SAY	C_GROUP,GROUP
	TRY	JSON$FREE
	TRY	JSON$TYPE
	TRY	JSON$INTEGER
	TRY	JSON$STRING
	TRY	JSON$BOOLEAN
	TRY	JSON$ELEMENT
	TRY	JSON$MEMBER
	TRY	JSON$COUNT
	TRY	JSON$KEY
	TRY	JSON$REAL
	RSB
	.END	HANDLES
`)

	var want []string

	group := func(n int) {
		want = append(want, fmt.Sprintf("H %d", n))

		for range 10 {
			want = append(want, condition(vmsdef.JSONInvItem))
		}
	}

	for n := 1; n <= 11; n++ {
		group(n)
	}

	want = append(want, "N "+condition(vmsdef.JSONInvItem)+" 00000000 00000001", "F 00000001 00000000")
	group(12)
	group(13)

	compareLines(t, got, want)
}

// TestMemory parses and frees documents two thousand times over and
// checks that the program's memory ends where it was: JSON$FREE gives
// back all that JSON$PARSE took, and a parse that fails keeps nothing.
// The measure is the first free address of the program region, which
// rises whenever the program's memory grows. Documents are held two at
// a time and freed out of order, as a program would hold them.
//
// Then 4,000 small documents are held at once. A process has about
// 16,000 pages, so a document of a few items must take few of them: the
// library fits each document's zone to its text.
func TestMemory(t *testing.T) {
	t.Parallel()

	got := runProgram(t, newSystem(t), "MEMORY", `
	.TITLE	MEMORY
	$JPIDEF
`+prelude+`
	.PSECT	DATA,NOEXE,WRT,LONG
GOOD:	.ASCID	~{"name":"VAX-11/780","list":[1,2.5,"three",true,null,{"deep":[[],{}]}],"n":-7}~
BAD:	.ASCID	~{"name":"VAX-11/780","list":[1,2.5,"three",true,null,{"deep":[[],{}]}],"n":-7,}~
ITEM1:	.LONG	0
ITEM2:	.LONG	0
ITEM3:	.LONG	0
POS:	.LONG	0
CODE:	.LONG	JPI$_FREP0VA
BEFORE:	.LONG	0
GROWTH:	.LONG	0
C_START: .ASCID	/start/
C_GOOD:	.ASCID	/freed documents left !UL bytes/
C_BAD:	.ASCID	/failed parses left !UL bytes/
C_MANY:	.ASCID	/!UL documents held at once, !UL freed/
SMALL:	.ASCID	/{"a":1}/
HELD:	.LONG	0
FREED:	.LONG	0
MANY:	.BLKL	4000			; the documents held

	.PSECT	CODE,EXE,NOWRT,LONG
	.ENTRY	MEMORY,^M<R2,R3,R4,R5,R6>
	SAY	C_START			; whatever printing allocates, first
	MOVL	#3,R6			; and the library's first use of memory
10$:	BSBW	ROUND
	BSBW	FAILING
	SOBGTR	R6,10$
	BSBW	TOP
	MOVL	R0,BEFORE
	MOVL	#2000,R6
20$:	BSBW	ROUND
	SOBGTR	R6,20$
	BSBW	TOP
	SUBL3	BEFORE,R0,GROWTH
	SAY	C_GOOD,GROWTH
	BSBW	TOP
	MOVL	R0,BEFORE
	MOVL	#2000,R6
30$:	BSBW	FAILING
	SOBGTR	R6,30$
	BSBW	TOP
	SUBL3	BEFORE,R0,GROWTH
	SAY	C_BAD,GROWTH
	;
	; 4,000 small documents at once: each takes little.
	;
	MOVAL	MANY,R6
40$:	PUSHL	R6
	PUSHAQ	SMALL
	CALLS	#2,G^JSON$PARSE
	BLBC	R0,50$
	ADDL2	#4,R6
	AOBLSS	#4000,HELD,40$
50$:	MOVAL	MANY,R6
	MOVL	HELD,R2
	BEQL	70$
60$:	PUSHL	R6
	CALLS	#1,G^JSON$FREE
	BLBC	R0,70$
	INCL	FREED
	ADDL2	#4,R6
	SOBGTR	R2,60$
70$:	SAY	C_MANY,HELD,FREED
	MOVL	#1,R0
	RET
;
; ROUND - three documents, two of them held at any time
;
ROUND:	PUSHAL	ITEM1
	PUSHAQ	GOOD
	CALLS	#2,G^JSON$PARSE
	BLBC	R0,FAIL
	PUSHAL	ITEM2
	PUSHAQ	GOOD
	CALLS	#2,G^JSON$PARSE
	BLBC	R0,FAIL
	PUSHAL	ITEM1
	CALLS	#1,G^JSON$FREE
	BLBC	R0,FAIL
	PUSHAL	ITEM3
	PUSHAQ	GOOD
	CALLS	#2,G^JSON$PARSE
	BLBC	R0,FAIL
	PUSHAL	ITEM2
	CALLS	#1,G^JSON$FREE
	BLBC	R0,FAIL
	PUSHAL	ITEM3
	CALLS	#1,G^JSON$FREE
	BLBC	R0,FAIL
	RSB
FAIL:	$EXIT_S	CODE=R0			; the test sees the status
;
; FAILING - a text that is wrong at its end, after everything is built
;
FAILING:
	PUSHAL	POS
	PUSHAL	ITEM1
	PUSHAQ	BAD
	CALLS	#3,G^JSON$PARSE
	CMPL	R0,#JSON$_SYNTAX
	BNEQ	FAIL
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
	BLBC	R0,FAIL
	MOVL	(SP)+,R0
	RSB
	.END	MEMORY
`)

	compareLines(t, got, []string{
		"start",
		"freed documents left 0 bytes",
		"failed parses left 0 bytes",
		"4000 documents held at once, 4000 freed",
	})
}

// TestStrings reads strings and keys into each kind of string that a
// caller passes: a fixed-length string (FORTRAN's CHARACTER, PL/I's
// CHARACTER(n)), which is filled with blanks or truncated; a varying
// string (PL/I's CHARACTER(n) VARYING), whose length is set; and a
// dynamic string (MACRO's, with the STR$ routines), which is allocated.
// It passes keys and texts by each kind too, leaves the optional
// arguments out both ways (a shorter list, as MACRO and PL/I leave one
// out, and an address of 0, as FORTRAN does), calls each routine with
// too few arguments and with an item of the wrong type, and passes one
// variable as item and element.
func TestStrings(t *testing.T) {
	t.Parallel()

	got := runProgram(t, newSystem(t), "STRINGS", `
	.TITLE	STRINGS
	$DSCDEF
`+prelude+`
	.PSECT	DATA,NOEXE,WRT,LONG
TEXT:	.ASCID	~{"name":"VAX-11/780","n":42}~
BADTXT:	.ASCID	/[1,]/
ROOT:	.LONG	0			; the document
NAME:	.LONG	0			; its first member's value
N:	.LONG	0			; its second's
ELEM:	.LONG	0
ITEM2:	.LONG	0
STATUS:	.LONG	0
STAT2:	.LONG	0
LEN:	.LONG	0
POS:	.LONG	0
CUR:	.LONG	0
WHO:	.LONG	0
ONE:	.LONG	1
TWO:	.LONG	2
BUF:	.BLKB	16
FIX16:	.WORD	16			; a fixed-length string of 16
	.BYTE	DSC$K_DTYPE_T,DSC$K_CLASS_S
	.ADDRESS BUF
FIX4:	.WORD	4			; and of 4, the same bytes
	.BYTE	DSC$K_DTYPE_T,DSC$K_CLASS_S
	.ADDRESS BUF
BADDST:	.WORD	16			; a descriptor of no class
	.BYTE	DSC$K_DTYPE_T,99
	.ADDRESS BUF
VBUF:	.WORD	0			; a varying string: its length now,
	.BLKB	16			;  and its bytes
VAR16:	.WORD	16			; at most 16
	.BYTE	DSC$K_DTYPE_VT,DSC$K_CLASS_VS
	.ADDRESS VBUF
VAR4:	.WORD	4			; at most 4
	.BYTE	DSC$K_DTYPE_VT,DSC$K_CLASS_VS
	.ADDRESS VBUF
DYN:	.WORD	0			; a dynamic string, with nothing yet
	.BYTE	DSC$K_DTYPE_T,DSC$K_CLASS_D
	.LONG	0
K_NAME:	.ASCID	/name/
K_PAD:	.ASCID	/name    /
K_N:	.ASCID	/n/
K_VSB:	.WORD	4			; a varying key: 4 of its 8 bytes
	.ASCII	/nameXXXX/
K_VS:	.WORD	8
	.BYTE	DSC$K_DTYPE_VT,DSC$K_CLASS_VS
	.ADDRESS K_VSB
K_DYN:	.WORD	0			; a dynamic key
	.BYTE	DSC$K_DTYPE_T,DSC$K_CLASS_D
	.LONG	0
K_BAD:	.WORD	4
	.BYTE	DSC$K_DTYPE_T,99
	.ADDRESS BUF
T_VSB:	.WORD	3			; a varying text
	.ASCII	/[1]]]]]]/
T_VS:	.WORD	8
	.BYTE	DSC$K_DTYPE_VT,DSC$K_CLASS_VS
	.ADDRESS T_VSB
T_FIX:	.ASCID	/[1]/
T_DYN:	.WORD	0			; a dynamic text
	.BYTE	DSC$K_DTYPE_T,DSC$K_CLASS_D
	.LONG	0
C_FIX:	.ASCID	/!AC !XL !SL [!AS]/
C_VAR:	.ASCID	/!AC !XL !SL !UL [!AD]/
C_WHO:	.ASCID	/!AC !XL !UL/
C_TWO:	.ASCID	/!AC !XL !XL/
C_PAR:	.ASCID	/!AC !XL !XL !SL/
C_ONE:	.ASCID	/!AC !XL/
A1:	.ASCIC	/a1/
A2:	.ASCIC	/a2/
A3:	.ASCIC	/a3/
A4:	.ASCIC	/a4/
A5:	.ASCIC	/a5/
A6:	.ASCIC	/a6/
A7:	.ASCIC	/a7/
A8:	.ASCIC	/a8/
A9:	.ASCIC	/a9/
B1:	.ASCIC	/b1/
B2:	.ASCIC	/b2/
B3:	.ASCIC	/b3/
B4:	.ASCIC	/b4/
C1:	.ASCIC	/c1/
C2:	.ASCIC	/c2/
C3:	.ASCIC	/c3/
C4:	.ASCIC	/c4/
C5:	.ASCIC	/c5/
D1:	.ASCIC	/d1/
D2:	.ASCIC	/d2/
D3:	.ASCIC	/d3/
D4:	.ASCIC	/d4/
D5:	.ASCIC	/d5/
D6:	.ASCIC	/d6/
E:	.ASCIC	/e/
F:	.ASCIC	/f/
G1:	.ASCIC	/g1/
G2:	.ASCIC	/g2/

	.PSECT	CODE,EXE,NOWRT,LONG
;
; CALL - call a routine with up to four arguments, each the operand of a
; PUSHL (#ROOT is the address of ROOT; #0 is an argument left out as
; FORTRAN leaves one out), and keep the status. LEN, POS, and the bytes
; of BUF and VBUF are first set to what no call leaves there.
;
	.MACRO	CALL COUNT,ROUTINE,ARG1,ARG2,ARG3,ARG4
	BSBW	RESET
	.IRP	X,<ARG4,ARG3,ARG2,ARG1>
	.IF	NB,X
	PUSHL	X
	.ENDC
	.ENDR
	CALLS	#COUNT,G^ROUTINE
	MOVL	R0,STATUS
	.ENDM	CALL

	.ENTRY	STRINGS,^M<R2,R3,R4,R5>
	CALL	2,JSON$PARSE,#TEXT,#ROOT
	BLBS	R0,10$
	RET
10$:	CALL	3,JSON$ELEMENT,#ROOT,#ONE,#NAME
	CALL	3,JSON$ELEMENT,#ROOT,#TWO,#N
	;
	; a: JSON$STRING into each kind of string
	;
	CALL	3,JSON$STRING,#NAME,#FIX16,#LEN
	SAY	C_FIX,#A1,STATUS,LEN,#FIX16
	CALL	3,JSON$STRING,#NAME,#FIX4,#LEN
	SAY	C_FIX,#A2,STATUS,LEN,#FIX16
	CALL	3,JSON$STRING,#NAME,#VAR16,#LEN
	BSBW	VARY
	SAY	C_VAR,#A3,STATUS,LEN,CUR,CUR,#VBUF+2
	CALL	3,JSON$STRING,#NAME,#VAR4,#LEN
	BSBW	VARY
	SAY	C_VAR,#A4,STATUS,LEN,CUR,CUR,#VBUF+2
	CALL	3,JSON$STRING,#NAME,#DYN,#LEN
	SAY	C_FIX,#A5,STATUS,LEN,#DYN
	CALL	3,JSON$STRING,#N,#DYN,#LEN
	SAY	C_FIX,#A6,STATUS,LEN,#DYN
	CALL	2,JSON$STRING,#NAME,#FIX16
	SAY	C_FIX,#A7,STATUS,LEN,#FIX16
	CALL	3,JSON$STRING,#NAME,#FIX16,#0
	SAY	C_FIX,#A8,STATUS,LEN,#FIX16
	CALL	3,JSON$STRING,#NAME,#BADDST,#LEN
	SAY	C_FIX,#A9,STATUS,LEN,#FIX16
	;
	; b: JSON$KEY
	;
	CALL	4,JSON$KEY,#ROOT,#ONE,#FIX16,#LEN
	SAY	C_FIX,#B1,STATUS,LEN,#FIX16
	CALL	4,JSON$KEY,#ROOT,#TWO,#VAR16,#LEN
	BSBW	VARY
	SAY	C_VAR,#B2,STATUS,LEN,CUR,CUR,#VBUF+2
	CALL	3,JSON$KEY,#ROOT,#TWO,#DYN
	SAY	C_FIX,#B3,STATUS,LEN,#DYN
	CALL	4,JSON$KEY,#ROOT,#TWO,#FIX4,#0
	SAY	C_FIX,#B4,STATUS,LEN,#FIX16
	;
	; c: JSON$MEMBER by each kind of key
	;
	CALL	3,JSON$MEMBER,#ROOT,#K_NAME,#ELEM
	BSBW	WHICH
	SAY	C_WHO,#C1,STATUS,WHO
	CALL	3,JSON$MEMBER,#ROOT,#K_PAD,#ELEM
	BSBW	WHICH
	SAY	C_WHO,#C2,STATUS,WHO
	CALL	3,JSON$MEMBER,#ROOT,#K_VS,#ELEM
	BSBW	WHICH
	SAY	C_WHO,#C3,STATUS,WHO
	PUSHAQ	K_N			; a dynamic string that holds "n"
	PUSHAQ	K_DYN
	CALLS	#2,G^STR$COPY_DX
	CALL	3,JSON$MEMBER,#ROOT,#K_DYN,#ELEM
	BSBW	WHICH
	SAY	C_WHO,#C4,STATUS,WHO
	CALL	3,JSON$MEMBER,#ROOT,#K_BAD,#ELEM
	BSBW	WHICH
	SAY	C_WHO,#C5,STATUS,WHO
	;
	; d: JSON$PARSE by each kind of text, and without a position
	;
	CALL	2,JSON$PARSE,#T_VS,#ITEM2
	BSBW	FREE2
	SAY	C_TWO,#D1,STATUS,STAT2
	PUSHAQ	T_FIX
	PUSHAQ	T_DYN
	CALLS	#2,G^STR$COPY_DX
	CALL	2,JSON$PARSE,#T_DYN,#ITEM2
	BSBW	FREE2
	SAY	C_TWO,#D2,STATUS,STAT2
	MNEGL	#1,ITEM2
	CALL	3,JSON$PARSE,#K_BAD,#ITEM2,#POS
	SAY	C_PAR,#D3,STATUS,ITEM2,POS
	MNEGL	#1,ITEM2
	CALL	2,JSON$PARSE,#BADTXT,#ITEM2
	SAY	C_PAR,#D4,STATUS,ITEM2,POS
	MNEGL	#1,ITEM2
	CALL	3,JSON$PARSE,#BADTXT,#ITEM2,#0
	SAY	C_PAR,#D5,STATUS,ITEM2,POS
	MNEGL	#1,ITEM2
	CALL	3,JSON$PARSE,#BADTXT,#ITEM2,#POS
	SAY	C_PAR,#D6,STATUS,ITEM2,POS
	;
	; e: one argument too few
	;
	CALL	0,JSON$FREE
	SAY	C_ONE,#E,STATUS
	CALL	1,JSON$PARSE,#TEXT
	SAY	C_ONE,#E,STATUS
	CALL	1,JSON$TYPE,#ROOT
	SAY	C_ONE,#E,STATUS
	CALL	1,JSON$INTEGER,#N
	SAY	C_ONE,#E,STATUS
	CALL	1,JSON$STRING,#NAME
	SAY	C_ONE,#E,STATUS
	CALL	1,JSON$BOOLEAN,#N
	SAY	C_ONE,#E,STATUS
	CALL	2,JSON$ELEMENT,#ROOT,#ONE
	SAY	C_ONE,#E,STATUS
	CALL	2,JSON$MEMBER,#ROOT,#K_N
	SAY	C_ONE,#E,STATUS
	CALL	1,JSON$COUNT,#ROOT
	SAY	C_ONE,#E,STATUS
	CALL	2,JSON$KEY,#ROOT,#ONE
	SAY	C_ONE,#E,STATUS
	CALL	1,JSON$REAL,#N
	SAY	C_ONE,#E,STATUS
	;
	; f: an item of the wrong type
	;
	CALL	3,JSON$STRING,#ROOT,#FIX16,#LEN
	SAY	C_ONE,#F,STATUS
	CALL	2,JSON$INTEGER,#NAME,#LEN
	SAY	C_ONE,#F,STATUS
	CALL	2,JSON$BOOLEAN,#N,#LEN
	SAY	C_ONE,#F,STATUS
	CALL	2,JSON$COUNT,#NAME,#LEN
	SAY	C_ONE,#F,STATUS
	CALL	3,JSON$ELEMENT,#NAME,#ONE,#ELEM
	SAY	C_ONE,#F,STATUS
	CALL	4,JSON$KEY,#NAME,#ONE,#FIX16,#LEN
	SAY	C_ONE,#F,STATUS
	CALL	3,JSON$MEMBER,#N,#K_N,#ELEM
	SAY	C_ONE,#F,STATUS
	CALL	2,JSON$REAL,#NAME,#BUF
	SAY	C_ONE,#F,STATUS
	;
	; g: one variable as the item and the element
	;
	MOVL	ROOT,ELEM
	CALL	3,JSON$ELEMENT,#ELEM,#TWO,#ELEM
	BSBW	WHICH
	SAY	C_WHO,#G1,STATUS,WHO
	MOVL	ROOT,ELEM
	CALL	3,JSON$MEMBER,#ELEM,#K_NAME,#ELEM
	BSBW	WHICH
	SAY	C_WHO,#G2,STATUS,WHO
	MOVL	#1,R0
	RET
;
; RESET - what no call leaves: -1 in LEN and POS, and "?" in the strings
;
RESET:	MNEGL	#1,LEN
	MNEGL	#1,POS
	MOVC5	#0,BUF,#^A/?/,#16,BUF
	MOVC5	#0,BUF,#^A/?/,#16,VBUF+2
	MOVW	#^XFFFF,VBUF
	RSB
;
; VARY - CUR is the varying string's length now
;
VARY:	MOVZWL	VBUF,CUR
	RSB
;
; WHICH - WHO says what ELEM is: 0 for 0, 1 for the member "name", 2 for
; the member "n", and 3 for anything else
;
WHICH:	CLRL	WHO
	TSTL	ELEM
	BEQL	10$
	INCL	WHO
	CMPL	ELEM,NAME
	BEQL	10$
	INCL	WHO
	CMPL	ELEM,N
	BEQL	10$
	INCL	WHO
10$:	RSB
;
; FREE2 - free the document ITEM2, its status in STAT2
;
FREE2:	PUSHAL	ITEM2
	CALLS	#1,G^JSON$FREE
	MOVL	R0,STAT2
	RSB
	.END	STRINGS
`)

	var (
		normal    = condition(1)
		truncated = condition(vmsdef.Symbols["LIB$_STRTRU"])
		badString = condition(vmsdef.Symbols["LIB$_INVSTRDES"])
		tooFew    = condition(vmsdef.Symbols["LIB$_WRONUMARG"])
		wrongType = condition(vmsdef.JSONWrongType)
		syntax    = condition(vmsdef.JSONSyntax)
	)

	want := []string{
		// a: the string is 10 bytes. A fixed-length result is filled
		// with blanks; one of 4 holds the first 4, and the status says
		// so. len is the whole length each time.
		"a1 " + normal + " 10 [VAX-11/780      ]",
		"a2 " + truncated + " 10 [VAX-????????????]",
		"a3 " + normal + " 10 10 [VAX-11/780]",
		"a4 " + truncated + " 10 4 [VAX-]",
		"a5 " + normal + " 10 [VAX-11/780]",
		"a6 " + normal + " 2 [42]", // a number's text, and the string shrinks
		"a7 " + normal + " -1 [VAX-11/780      ]",
		"a8 " + normal + " -1 [VAX-11/780      ]",
		"a9 " + badString + " 10 [????????????????]",
		// b: keys
		"b1 " + normal + " 4 [name            ]",
		"b2 " + normal + " 1 1 [n]",
		"b3 " + normal + " -1 [n]",
		"b4 " + normal + " -1 [n   ????????????]",
		// c: a key is found by its bytes, whatever kind of string holds
		// them; blanks after it are part of it, so "name    " is no key.
		"c1 " + normal + " 1",
		"c2 " + condition(vmsdef.JSONNoMember) + " 0",
		"c3 " + normal + " 1",
		"c4 " + normal + " 2",
		"c5 " + badString + " 0",
		// d: texts
		"d1 " + normal + " " + normal,
		"d2 " + normal + " " + normal,
		"d3 " + badString + " 00000000 0",
		"d4 " + syntax + " 00000000 -1",
		"d5 " + syntax + " 00000000 -1",
		"d6 " + syntax + " 00000000 4",
	}

	for range 11 {
		want = append(want, "e "+tooFew)
	}

	for range 8 {
		want = append(want, "f "+wrongType)
	}

	want = append(want, "g1 "+normal+" 2", "g2 "+normal+" 1")

	compareLines(t, got, want)
}

// TestLongTexts parses texts at the limits of what a descriptor
// describes, 65,535 bytes: a string that long, arrays nested 30,000
// deep (the parser must not recurse), an error at the last character
// and one past it (the position is a longword, not a word), a number of
// 60,000 digits, and two keys of 30,000 bytes that differ in the last.
func TestLongTexts(t *testing.T) {
	t.Parallel()

	const (
		deep   = 30000
		digits = 60000
		keyLen = 30000
	)

	long := "a" + strings.Repeat("x", 65531) + "z" // 65,533 bytes, and two quotes

	texts := [][]byte{
		[]byte(`"` + long + `"`),
		[]byte(strings.Repeat("[", deep) + strings.Repeat("]", deep)),
		[]byte("[" + strings.Repeat("1,", 32766) + "1x"),
		[]byte("[" + strings.Repeat("1,", 32767)),
		[]byte("1" + strings.Repeat("0", digits-1)),
		[]byte(`{"` + strings.Repeat("k", keyLen-1) + `a":1,"` + strings.Repeat("k", keyLen-1) + `b":2}`),
	}

	if len(texts[0]) != 65535 || len(texts[2]) != 65535 || len(texts[3]) != 65535 {
		t.Fatalf("the texts are %d, %d, and %d bytes, not 65,535", len(texts[0]), len(texts[2]), len(texts[3]))
	}

	s := newSystem(t)
	writeCases(t, s, texts)

	got := runProgram(t, s, "LONGTEXT", fmt.Sprintf(`
	.TITLE	LONGTEXT
	$DSCDEF
`+prelude+`
	.PSECT	DATA,NOEXE,WRT,LONG
ITEM:	.LONG	0
ELEM:	.LONG	0
STATUS:	.LONG	0
STAT2:	.LONG	0
LEN:	.LONG	0
POS:	.LONG	0
TYPE:	.LONG	0
DEPTH:	.LONG	0
FIRST:	.LONG	0
LAST:	.LONG	0
X1:	.LONG	0
X2:	.LONG	0
ONE:	.LONG	1
REAL:	.QUAD	0
DYN:	.WORD	0			; a dynamic string
	.BYTE	DSC$K_DTYPE_T,DSC$K_CLASS_D
	.LONG	0
KEY:	.WORD	%[1]d			; a key, in the text itself
	.BYTE	DSC$K_DTYPE_T,DSC$K_CLASS_S
	.LONG	0
C_1:	.ASCID	/1 !XL !XL !UL !UL !UL !UL/
C_F:	.ASCID	/F !XL/
C_2:	.ASCID	/2 !XL !UL !XL/
C_3:	.ASCID	/3 !XL !UL/
C_4:	.ASCID	/4 !XL !UL/
C_5:	.ASCID	/5 !XL !UL !XL !XL !UL/
C_6:	.ASCID	/6 !XL !XL !UL !XL !UL/

	.PSECT	CODE,EXE,NOWRT,LONG
	.ENTRY	LONGTEXT,^M<R2,R3,R4,R5,R6>
	MOVAL	CASES+4,R6		; the first text's descriptor
	;
	; 1: a string of 65,533 bytes, read into a dynamic string
	;
	BSBW	PARSE
	PUSHAL	LEN
	PUSHAQ	DYN
	PUSHAL	ITEM
	CALLS	#3,G^JSON$STRING
	MOVL	R0,STAT2
	MOVZWL	DYN,X1			; the dynamic string's length
	MOVL	DYN+4,R0
	MOVL	X1,R1
	MOVZBL	(R0),FIRST
	MOVZBL	-1(R0)[R1],LAST
	BSBW	FREE
	MOVL	R0,X2
	SAY	C_1,STATUS,STAT2,LEN,X1,FIRST,LAST
	SAY	C_F,X2
	;
	; 2: arrays in arrays. Go down until there is no element 1.
	;
	BSBW	PARSE
	MOVL	ITEM,ELEM
10$:	PUSHAL	ELEM
	PUSHAL	ONE
	PUSHAL	ELEM
	CALLS	#3,G^JSON$ELEMENT
	BLBC	R0,20$
	INCL	DEPTH
	BRB	10$
20$:	MOVL	R0,STAT2
	SAY	C_2,STATUS,DEPTH,STAT2
	BSBW	FREE
	MOVL	R0,X2
	SAY	C_F,X2
	;
	; 3 and 4: an error at character 65,535, and a text that ends early
	;
	BSBW	PARSE
	SAY	C_3,STATUS,POS
	BSBW	PARSE
	SAY	C_4,STATUS,POS
	;
	; 5: a number of 60,000 digits is a real, too large for D_floating
	;
	BSBW	PARSE
	PUSHAL	TYPE
	PUSHAL	ITEM
	CALLS	#2,G^JSON$TYPE
	PUSHAQ	REAL
	PUSHAL	ITEM
	CALLS	#2,G^JSON$REAL
	MOVL	R0,STAT2
	PUSHAL	LEN
	PUSHAQ	DYN
	PUSHAL	ITEM
	CALLS	#3,G^JSON$STRING
	MOVL	R0,X1
	SAY	C_5,STATUS,TYPE,STAT2,X1,LEN
	BSBW	FREE
	;
	; 6: two long keys, each found by its own bytes in the text
	;
	MOVL	4(R6),R5		; the text that PARSE is about to take
	BSBW	PARSE
	ADDL3	#2,R5,KEY+4		; the first key, after the brace and quote
	BSBW	MEMBER
	MOVL	R0,STAT2
	MOVL	LEN,X1
	ADDL3	#<2+%[1]d+5>,R5,KEY+4	; the second, after the first and ":1,"
	BSBW	MEMBER
	MOVL	R0,X2
	SAY	C_6,STATUS,STAT2,X1,X2,LEN
	BSBW	FREE
	MOVL	#1,R0
	RET
;
; PARSE - parse the next text: ITEM, STATUS, POS
;
PARSE:	PUSHAL	POS
	PUSHAL	ITEM
	PUSHL	R6
	CALLS	#3,G^JSON$PARSE
	MOVL	R0,STATUS
	ADDL2	#8,R6
	RSB
;
; FREE - free ITEM, the status in R0
;
FREE:	PUSHAL	ITEM
	CALLS	#1,G^JSON$FREE
	RSB
;
; MEMBER - the integer value of the member KEY, in LEN; R0 the status
;
MEMBER:	MNEGL	#1,LEN
	PUSHAL	ELEM
	PUSHAQ	KEY
	PUSHAL	ITEM
	CALLS	#3,G^JSON$MEMBER
	BLBC	R0,10$
	PUSHAL	LEN
	PUSHAL	ELEM
	CALLS	#2,G^JSON$INTEGER
10$:	RSB
	.END	LONGTEXT
`, keyLen), "CASES")

	var (
		normal = condition(1)
		syntax = condition(vmsdef.JSONSyntax)
	)

	compareLines(t, got, []string{
		// The whole string, its first and last bytes "a" and "z".
		fmt.Sprintf("1 %s %s 65533 65533 97 122", normal, normal),
		"F " + normal,
		// The root is the first array, so there are deep-1 steps down,
		// and the innermost array has no element.
		fmt.Sprintf("2 %s %d %s", normal, deep-1, condition(vmsdef.JSONBadIndex)),
		"F " + normal,
		"3 " + syntax + " 65535",
		"4 " + syntax + " 65536",
		fmt.Sprintf("5 %s %d %s %s %d", normal, vmsdef.JSONKReal, condition(vmsdef.JSONNumRange), normal, digits),
		fmt.Sprintf("6 %s %s 1 %s 2", normal, normal, normal),
	})

	// An array of 65,535 bytes, against the model.
	var list bytes.Buffer

	list.WriteByte('[')

	for i := 0; ; i++ {
		element := fmt.Sprintf("%d,", i)
		if list.Len()+len(element) > 65535 {
			break
		}

		list.WriteString(element)
	}

	list.Truncate(list.Len() - 1)
	list.WriteByte(']')

	d := &dumper{t: t, system: s}
	d.compare([][]byte{list.Bytes()}, model)
}

// TestNoMemory parses with the program's memory used up. With no page
// left, JSON$PARSE must return LIB$_INSVIRMEM and no item. With a few
// pages left, arrays of 1, 14, 27, ... elements are parsed: the small
// ones fit, and from some size on they do not, each failing at whatever
// allocation came too late (an item, a number's text, the array's
// vector). A parse that fails for memory must give back what it had
// taken, so the largest array that fit must fit again at the end.
//
// How many fit depends on the allocator, so the program counts: arrays
// that parsed, arrays refused for memory, any other outcome, and how
// often the outcome changed from one size to the next.
func TestNoMemory(t *testing.T) {
	t.Parallel()

	got := runProgram(t, newSystem(t), "NOMEMORY", `
	.TITLE	NOMEMORY
`+prelude+`
	.PSECT	DATA,NOEXE,WRT,LONG
ROOM:	.LONG	0			; 64 pages, to give back later
SIXTY4:	.LONG	64
BIG:	.LONG	128
ONE:	.LONG	1
BASE:	.LONG	0
ITEM:	.LONG	0
STATUS:	.LONG	0
OK:	.LONG	0			; arrays that parsed
NONE:	.LONG	0			; arrays refused for memory
OTHER:	.LONG	0			; anything else
CHANGES: .LONG	0			; times the outcome changed
PREV:	.LONG	1			; the last outcome: 1 parsed, 2 refused
MAXOK:	.LONG	0			; the largest array that parsed
DESC:	.WORD	0			; the text: some of BUF
	.BYTE	14,1
	.ADDRESS BUF
BUF:	.ASCII	/[/
	.REPT	2000
	.ASCII	/1,/
	.ENDR
C_NONE:	.ASCID	/none !XL !XL/
C_SUM:	.ASCID	/parsed !UL refused !UL other !UL changes !UL/
C_LAST:	.ASCID	/last !XL/

	.PSECT	CODE,EXE,NOWRT,LONG
	.ENTRY	NOMEMORY,^M<R2,R6>
	MOVL	#1,R6			; a first parse, so that what follows is
	BSBW	TRY			;  not the run-time library's own first
	BLBC	STATUS,5$		;  use of memory
	PUSHAL	ITEM
	CALLS	#1,G^JSON$FREE
	BLBS	R0,7$
5$:	RET
7$:	PUSHAL	ROOM			; the pages to give back
	PUSHAL	SIXTY4
	CALLS	#2,G^LIB$GET_VM_PAGE
	BLBS	R0,10$
	RET
10$:	PUSHAL	BASE			; then all the rest: 128 pages at a time,
	PUSHAL	BIG
	CALLS	#2,G^LIB$GET_VM_PAGE
	BLBS	R0,10$
20$:	PUSHAL	BASE			;  and a page at a time
	PUSHAL	ONE
	CALLS	#2,G^LIB$GET_VM_PAGE
	BLBS	R0,20$
	;
	; No page is left.
	;
	MOVL	#1,R6
	BSBW	TRY
	SAY	C_NONE,STATUS,ITEM
	;
	; 64 pages are.
	;
	PUSHAL	ROOM
	PUSHAL	SIXTY4
	CALLS	#2,G^LIB$FREE_VM_PAGE
	BLBS	R0,30$
	RET
30$:	BSBW	TRY			; an array of R6 elements
	BLBC	STATUS,40$
	PUSHAL	ITEM			; it parsed
	CALLS	#1,G^JSON$FREE
	BLBC	R0,50$
	INCL	OK
	MOVL	R6,MAXOK
	MOVL	#1,R2
	BRB	60$
40$:	CMPL	STATUS,#LIB$_INSVIRMEM	; it was refused: for memory,
	BNEQ	50$
	TSTL	ITEM			;  and with no item?
	BNEQ	50$
	INCL	NONE
	MOVL	#2,R2
	BRB	60$
50$:	INCL	OTHER
	MOVL	#3,R2
60$:	CMPL	R2,PREV
	BEQL	70$
	INCL	CHANGES
	MOVL	R2,PREV
70$:	ACBL	#2000,#13,R6,30$
	SAY	C_SUM,OK,NONE,OTHER,CHANGES
	;
	; The largest that fit, again.
	;
	MOVL	MAXOK,R6
	BSBW	TRY
	SAY	C_LAST,STATUS
	MOVL	#1,R0
	RET
;
; TRY - parse an array of R6 elements: STATUS and ITEM
;
; The text is "[1,1,1," and so on. The comma after element R6 is made a
; bracket for the parse and a comma again after it.
;
TRY:	ADDL3	R6,R6,R0		; where that comma is
	MOVB	#^A/]/,BUF(R0)
	ADDW3	#1,R0,DESC		; the text's length
	MNEGL	#1,ITEM
	PUSHAL	ITEM
	PUSHAQ	DESC
	CALLS	#2,G^JSON$PARSE
	MOVL	R0,STATUS
	ADDL3	R6,R6,R0
	MOVB	#^A/,/,BUF(R0)
	RSB
	.END	NOMEMORY
`)

	if len(got) != 3 {
		t.Fatalf("NOMEMORY printed:\n%s", strings.Join(got, "\n"))
	}

	if want := "none " + condition(vmsdef.Symbols["LIB$_INSVIRMEM"]) + " 00000000"; got[0] != want {
		t.Errorf("with no page left: %s, want %s", got[0], want)
	}

	var parsed, refused, other, changes int

	if _, err := fmt.Sscanf(got[1], "parsed %d refused %d other %d changes %d", &parsed, &refused, &other, &changes); err != nil {
		t.Fatalf("%s: %v", got[1], err)
	}

	// Arrays parse up to some size and are refused from there on: one
	// change, and nothing but those two outcomes.
	if parsed == 0 || refused == 0 || other != 0 || changes != 1 {
		t.Errorf("with 64 pages left: %s", got[1])
	}

	if want := "last " + condition(1); got[2] != want {
		t.Errorf("the largest array that fit, parsed again: %s, want %s", got[2], want)
	}

	t.Log(got[1])
}
