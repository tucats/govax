//go:build ignore

// gen.go writes the Phase 142 probe of DCL's command tables and the CLI$
// routines (docs/planning/PHASE-142 - DCL API support.md, subtask 2, the
// questions P1 to P9). Run it from the repository root:
//
//	go run testdata/cli142/gen.go
//
// The probe asks VMS what the manuals leave open about CLI$PRESENT,
// CLI$GET_VALUE, CLI$DCL_PARSE, CLI$DISPATCH, SET COMMAND, and the
// command definition language. Its programs are two images built from
// MACRO on the VAX:
//
//   - CLIQ (cliq.mar and the query engine cliqsub.mar) is the image the
//     probe's own verbs run. It asks the CLI$ routines about the command
//     that ran it, the entities named by the DCL symbol CLIQ_ITEMS (and,
//     after each value, the local qualifiers named by CLIQ_LOCAL), so
//     each case is a symbol assignment and a command in cli142.com.
//   - CLIP (clip.mar, with cliqsub.mar and the table SET COMMAND/OBJECT
//     makes from cliptab.cld) parses commands by its own table with
//     CLI$DCL_PARSE and dispatches them with CLI$DISPATCH. It reads its
//     lines from SYS$INPUT, the procedure's data lines, which also answer
//     the prompts CLI$DCL_PARSE makes through LIB$GET_INPUT.
//
// The other files:
//
//   - cli142.com: the probe, as SYSTEM, logging to [CLI142LOG]CLI142.LOG.
//   - cli142b.com: the batch job it submits (a qualifier's BATCH clause).
//   - cli142p.com: the subprocess it spawns (a process table's copy, and
//     replacing and deleting a system verb in a process of its own).
//   - cli142t.com: the terminal part, set up by the procedure and typed
//     by hand (DCL's prompts, which a procedure never sees).
//   - *.cld: the command definitions, a file per area so that a statement
//     VMS's CDU refuses costs only its own cases; cli142e*.cld are the
//     files that ask for CDU's messages, one fault each.
//   - exchange.cmd, copyout.cmd: the govax console scripts that build the
//     exchange volume and bring the logs back.
//   - Round 2 (subtask 13), for what round 1 left open: cli142r2.com, its
//     own procedure (it builds what it needs again), cli142r2t.com, its
//     terminal part, and its command definitions (round2CLDs).
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const dir = "testdata/cli142"

func main() {
	files := map[string]string{
		"cliqsub.mar": cliqsubMar,
		"cliq.mar":    cliqMar,
		"clip.mar":    clipMar(),
		"cliptab.cld": cliptabCLD,
		"cli142a.cld": cli142aCLD,
		"cli142v.cld": cli142vCLD,
		"cli142k.cld": cli142kCLD,
		"cli142s.cld": cli142sCLD,
		"cli142x.cld": cli142xCLD,
		"cli142y.cld": cli142yCLD,
		"cli142z.cld": cli142zCLD,
		"cli142c.cld": cli142cCLD,
		"cli142n.cld": cli142nCLD,
		"cli142r.cld": cli142rCLD,
		"cli142w1.cld": "! CLI142W1.CLD - a wildcard's first file\n" +
			"DEFINE VERB QW1\n    IMAGE \"CLI142$DIR:CLIQ\"\n    PARAMETER P1, LABEL=FIRST\n",
		"cli142w2.cld": "! CLI142W2.CLD - a wildcard's second file\n" +
			"DEFINE VERB QW2\n    IMAGE \"CLI142$DIR:CLIQ\"\n    QUALIFIER ONE\n",
		"cli142u.cld": "! CLI142U.CLD - QW1 again, replacing CLI142W1's\n" +
			"DEFINE VERB QW1\n    IMAGE \"CLI142$DIR:CLIQ\"\n    QUALIFIER TWO\n",
		"cli142.com":   cli142Com(),
		"cli142b.com":  cli142bCom(),
		"cli142p.com":  cli142pCom(),
		"cli142t.com":  cli142tCom,
		"exchange.cmd": exchangeCmd(),
		"copyout.cmd":  copyoutCmd,
	}

	for _, e := range errorCLDs {
		files[strings.ToLower(e.file)+".cld"] = e.text
	}

	// Round 2.
	files["cli142r2.com"] = cli142r2Com()
	files["cli142r2t.com"] = cli142r2tCom

	for _, f := range round2CLDs {
		files[strings.ToLower(f.file)+".cld"] = f.text
	}

	for name, text := range files {
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}

		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			log.Fatal(err)
		}
	}

	fmt.Printf("wrote %d files to %s\n", len(files), dir)
}

// pcase is one case of a procedure: a header, the symbols CLIQ reads,
// and the commands, each followed by its status.
type pcase struct {
	id, title     string
	items, locals string   // CLIQ_ITEMS and CLIQ_LOCAL ("-" leaves them as they are)
	cmds          []string // each followed by a STATUS line
	after         []string // commands after the status (TYPE a listing), no status
}

type section struct {
	name  string
	cases []pcase
}

// write emits a section's cases.
func write(b *strings.Builder, s section) {
	fmt.Fprintf(b, "$ !\n$ WRITE SYS$OUTPUT \"######## %s\"\n", s.name)

	for _, c := range s.cases {
		fmt.Fprintf(b, "$ WRITE SYS$OUTPUT \"#### CASE %s: %s\"\n", c.id, c.title)

		if c.items != "-" {
			fmt.Fprintf(b, "$ CLIQ_ITEMS == \"%s\"\n", c.items)
			fmt.Fprintf(b, "$ CLIQ_LOCAL == \"%s\"\n", c.locals)
		}

		for _, cmd := range c.cmds {
			if strings.HasPrefix(cmd, "=") { // a line as it is, a data line
				b.WriteString(cmd[1:] + "\n")

				continue
			}

			fmt.Fprintf(b, "$ %s\n", cmd)

			if !strings.HasPrefix(cmd, "RUN CLI142$DIR:CLIP") {
				b.WriteString("$ S = $STATUS\n$ WRITE SYS$OUTPUT \"STATUS \", S, \" \", F$MESSAGE(S)\n")
			}
		}

		if len(c.cmds) > 0 && strings.HasPrefix(c.cmds[0], "RUN CLI142$DIR:CLIP") {
			b.WriteString("$ S = $STATUS\n$ WRITE SYS$OUTPUT \"STATUS \", S, \" \", F$MESSAGE(S)\n")
		}

		for _, cmd := range c.after {
			fmt.Fprintf(b, "$ %s\n", cmd)
		}
	}
}

// The query engine. Its comment says how CLIQ_ITEMS is read.
const cliqsubMar = `	.TITLE	CLIQSUB	Phase 142 probe: what the CLI$ routines say
	.IDENT	/CLI142-1/
;
; CLIQSUB is the query engine of Phase 142's probe (testdata/cli142,
; written by gen.go), linked into CLIQ, the image the probe's verbs run,
; and CLIP, the program that parses by a table of its own.
;
; CLIQ_QUERY items, locals
;
; items and locals are class S descriptors of comma lists of entity
; names (CLI$PRESENT's and CLI$GET_VALUE's entity_desc). For each item:
;
;   NAME	CLI$PRESENT; then CLI$GET_VALUE until it returns SS$_NORMAL
;		or a failure, at most 12 times; after each value, CLI$PRESENT
;		of each name in locals (a local qualifier's context is the
;		parameter value fetched last).
;   +NAME	The same, with 3 more CLI$GET_VALUE calls after SS$_NORMAL.
;   @NAME	CLI$PRESENT only.
;   #NAME	One CLI$GET_VALUE, then the locals.
;   !F		LIB$GET_FOREIGN.
;
; Each routine is called under CLIQ_HANDLER, which prints the condition
; of each signal and its message ($PUTMSG's lines) and continues a
; software signal, so the log shows both what a routine signals and what
; it returns (a hardware condition unwinds the call). A line is
;
;   PRESENT name R0=xxxxxxxx message
;     VALUE name R0=xxxxxxxx retlen=xxxx "value" message
;       LOCAL name R0=xxxxxxxx message
;   FOREIGN R0=xxxxxxxx retlen=xxxx "text" message
;     SIGNAL xxxxxxxx, then the message's lines
;
; retlen is the word CLI$GET_VALUE was given for the length, 5555 if it
; wasn't written; the value is copied into a dynamic string.
;
	$SSDEF

	.PSECT	CLIQ_DATA,NOEXE,WRT,RD,NOSHR,LONG
FAOLEN:	.WORD	0
FAODSC:	.WORD	600
	.BYTE	14,1
	.ADDRESS	FAOBUF
PUTDSC:	.WORD	0
	.BYTE	14,1
	.ADDRESS	FAOBUF
FAOBUF:	.BLKB	600
HFAOLEN: .WORD	0
HFAODSC: .WORD	200
	.BYTE	14,1
	.ADDRESS	HFAOBUF
HPUTDSC: .WORD	0
	.BYTE	14,1
	.ADDRESS	HFAOBUF
HFAOBUF: .BLKB	200
MSGLEN:	.WORD	0
MSGDSC:	.WORD	256
	.BYTE	14,1
	.ADDRESS	MSGBUF
MSGBUF:	.BLKB	256
ENTDSC:	.WORD	0
	.BYTE	14,1
	.LONG	0
LOCDSC:	.WORD	0
	.BYTE	14,1
	.LONG	0
VALDSC:	.WORD	0
	.BYTE	14,2
	.LONG	0
RETLEN:	.WORD	0
EXTRA:	.LONG	0
SIGCOUNT: .LONG	0			; the signals CLIQ_HANDLER has had
PRESCTL: .ASCID	"PRESENT !AS R0=!XL !AD"
VALCTL:	.ASCID	/  VALUE !AS R0=!XL retlen=!XW "!AS" !AD/
LOCCTL:	.ASCID	"    LOCAL !AS R0=!XL !AD"
FORCTL:	.ASCID	/FOREIGN R0=!XL retlen=!XW "!AS" !AD/
SIGCTL:	.ASCID	"  SIGNAL !XL"

	.PSECT	CLIQ_CODE,EXE,NOWRT,RD,SHR,LONG

; CLIQ_QUERY items, locals: asks about each item, as above.
	.ENTRY	CLIQ_QUERY,^M<R2,R3,R4,R5,R6,R7,R8,R9,R10,R11>
	MOVL	4(AP),R0
	MOVZWL	(R0),R6			; what is left of the items: length
	MOVL	4(R0),R7		; and address
10$:	TSTL	R6
	BGTR	11$
	BRW	90$
11$:	LOCC	#44,R6,(R7)		; the item ends at a comma (44) or the end
	SUBL3	R7,R1,R8		; R8: the item's length
	MOVL	R7,R9			; R9: its address
	SUBL2	R8,R6			; past it
	MOVL	R1,R7
	TSTL	R6			; and past its comma
	BEQL	12$
	DECL	R6
	INCL	R7
12$:	TSTL	R8
	BEQL	10$
	CLRL	R10			; R10: the item's kind
	CMPB	(R9),#^A/+/
	BNEQ	13$
	MOVL	#1,R10
	BRB	19$
13$:	CMPB	(R9),#^A/@/
	BNEQ	14$
	MOVL	#2,R10
	BRB	19$
14$:	CMPB	(R9),#^A/#/
	BNEQ	15$
	MOVL	#3,R10
	BRB	19$
15$:	CMPB	(R9),#^A/!/
	BNEQ	20$
	CALLS	#0,CLIQ_FOREIGN
	BRB	10$
19$:	INCL	R9			; the name after the mark
	DECL	R8
20$:	MOVW	R8,ENTDSC
	MOVL	R9,ENTDSC+4
	CMPL	R10,#3
	BEQL	40$
	CALLS	#0,CLIQ_PRESENT
	CMPL	R10,#2
	BNEQ	30$
	BRW	10$
30$:	MOVL	#12,R11			; at most 12 values
	CLRL	EXTRA
	CMPL	R10,#1
	BNEQ	31$
	MOVL	#3,EXTRA
31$:	CALLS	#0,CLIQ_VALUE
	BLBC	R0,39$			; a failure (CLI$_ABSENT) ends the list
	MOVL	R0,R5
	PUSHL	8(AP)
	CALLS	#1,CLIQ_LOCALS
	CMPL	R5,#SS$_NORMAL		; the last value
	BNEQ	32$
	TSTL	EXTRA
	BEQL	39$
	DECL	EXTRA
32$:	SOBGTR	R11,31$
39$:	BRW	10$
40$:	CALLS	#0,CLIQ_VALUE
	PUSHL	8(AP)
	CALLS	#1,CLIQ_LOCALS
	BRW	10$
90$:	MOVL	#SS$_NORMAL,R0
	RET

; CLIQ_PRESENT: CLI$PRESENT of ENTDSC, printed.
	.ENTRY	CLIQ_PRESENT,^M<R2>
	PUSHAQ	ENTDSC
	CALLS	#1,CLIQ_PRESENT1
	MOVL	R0,R2
	PUSHL	R2
	CALLS	#1,CLIQ_MESSAGE
	MOVZWL	MSGLEN,R0
	$FAO_S	CTRSTR=PRESCTL,OUTLEN=FAOLEN,OUTBUF=FAODSC,-
		P1=#ENTDSC,P2=R2,P3=R0,P4=#MSGBUF
	CALLS	#0,CLIQ_PRINT
	MOVL	R2,R0
	RET

; CLIQ_VALUE: CLI$GET_VALUE of ENTDSC, printed.
	.ENTRY	CLIQ_VALUE,^M<R2,R3>
	PUSHAQ	VALDSC
	CALLS	#1,G^STR$FREE1_DX
	MOVW	#^X5555,RETLEN
	PUSHAW	RETLEN
	PUSHAQ	VALDSC
	PUSHAQ	ENTDSC
	CALLS	#3,CLIQ_VALUE1
	MOVL	R0,R2
	PUSHL	R2
	CALLS	#1,CLIQ_MESSAGE
	MOVZWL	MSGLEN,R0
	MOVZWL	RETLEN,R3
	$FAO_S	CTRSTR=VALCTL,OUTLEN=FAOLEN,OUTBUF=FAODSC,-
		P1=#ENTDSC,P2=R2,P3=R3,P4=#VALDSC,P5=R0,P6=#MSGBUF
	CALLS	#0,CLIQ_PRINT
	MOVL	R2,R0
	RET

; CLIQ_LOCALS locals: CLI$PRESENT of each name in locals, printed.
	.ENTRY	CLIQ_LOCALS,^M<R2,R3,R4,R6,R7>
	MOVL	4(AP),R0
	MOVZWL	(R0),R6
	MOVL	4(R0),R7
10$:	TSTL	R6
	BLEQ	90$
	LOCC	#44,R6,(R7)		; a comma
	SUBL3	R7,R1,R2
	MOVL	R7,R3
	SUBL2	R2,R6
	MOVL	R1,R7
	TSTL	R6
	BEQL	20$
	DECL	R6
	INCL	R7
20$:	TSTL	R2
	BEQL	10$
	MOVW	R2,LOCDSC
	MOVL	R3,LOCDSC+4
	PUSHAQ	LOCDSC
	CALLS	#1,CLIQ_PRESENT1
	MOVL	R0,R4
	PUSHL	R4
	CALLS	#1,CLIQ_MESSAGE
	MOVZWL	MSGLEN,R0
	$FAO_S	CTRSTR=LOCCTL,OUTLEN=FAOLEN,OUTBUF=FAODSC,-
		P1=#LOCDSC,P2=R4,P3=R0,P4=#MSGBUF
	CALLS	#0,CLIQ_PRINT
	BRW	10$
90$:	RET

; CLIQ_FOREIGN: LIB$GET_FOREIGN, printed.
	.ENTRY	CLIQ_FOREIGN,^M<R2,R3>
	PUSHAQ	VALDSC
	CALLS	#1,G^STR$FREE1_DX
	MOVW	#^X5555,RETLEN
	PUSHAW	RETLEN
	PUSHAQ	VALDSC
	CALLS	#2,CLIQ_FOREIGN1
	MOVL	R0,R2
	PUSHL	R2
	CALLS	#1,CLIQ_MESSAGE
	MOVZWL	MSGLEN,R0
	MOVZWL	RETLEN,R3
	$FAO_S	CTRSTR=FORCTL,OUTLEN=FAOLEN,OUTBUF=FAODSC,-
		P1=R2,P2=R3,P3=#VALDSC,P4=R0,P5=#MSGBUF
	CALLS	#0,CLIQ_PRINT
	RET

; The calls themselves, each under CLIQ_HANDLER.
	.ENTRY	CLIQ_PRESENT1,^M<>	; entity
	MOVAB	CLIQ_HANDLER,(FP)
	PUSHL	4(AP)
	CALLS	#1,G^CLI$PRESENT
	RET

	.ENTRY	CLIQ_VALUE1,^M<>	; entity, value, length
	MOVAB	CLIQ_HANDLER,(FP)
	PUSHL	12(AP)
	PUSHL	8(AP)
	PUSHL	4(AP)
	CALLS	#3,G^CLI$GET_VALUE
	RET

	.ENTRY	CLIQ_FOREIGN1,^M<>	; text, length
	MOVAB	CLIQ_HANDLER,(FP)
	PUSHL	8(AP)
	PUSHL	#0
	PUSHL	4(AP)
	CALLS	#3,G^LIB$GET_FOREIGN
	RET

; CLIQ_MESSAGE status: the status's message in MSGBUF, MSGLEN long (0
; if there is none).
	.ENTRY	CLIQ_MESSAGE,^M<>
	MOVW	#256,MSGDSC
	$GETMSG_S MSGID=4(AP),MSGLEN=MSGLEN,BUFADR=MSGDSC,FLAGS=#15
	BLBS	R0,10$
	CLRW	MSGLEN
10$:	RET

; CLIQ_PRINT: FAOBUF's FAOLEN characters to SYS$OUTPUT.
	.ENTRY	CLIQ_PRINT,^M<>
	MOVW	FAOLEN,PUTDSC
	PUSHAQ	PUTDSC
	CALLS	#1,G^LIB$PUT_OUTPUT
	RET

; CLIQ_HANDLER prints a signal's condition and message. A software
; signal (a facility other than SYSTEM's, as a CLI$ routine's) is
; continued, so the routine goes on to return its status. A hardware
; condition (SYSTEM's: an access violation, which continuing would only
; raise again), or any after the 50th in the image, unwinds the call
; instead, the condition its R0.
	.ENTRY	CLIQ_HANDLER,^M<R2>
	MOVL	4(AP),R2		; the signal array
	CMPL	4(R2),#SS$_UNWIND
	BNEQ	10$
	RET
10$:	$FAO_S	CTRSTR=SIGCTL,OUTLEN=HFAOLEN,OUTBUF=HFAODSC,P1=4(R2)
	MOVW	HFAOLEN,HPUTDSC
	PUSHAQ	HPUTDSC
	CALLS	#1,G^LIB$PUT_OUTPUT
	SUBL2	#2,(R2)			; the message vector: less the PC and PSL
	$PUTMSG_S MSGVEC=(R2),ACTRTN=CLIQ_PUTACT
	ADDL2	#2,(R2)
	INCL	SIGCOUNT
	CMPL	SIGCOUNT,#50
	BGTR	20$
	EXTZV	#16,#12,4(R2),R0	; the condition's facility
	BEQL	20$			; SYSTEM's
	MOVL	#SS$_CONTINUE,R0
	RET
20$:	MOVL	8(AP),R1		; the mechanism array
	MOVL	4(R2),12(R1)		; the condition as the call's R0
	$UNWIND_S
	RET

; CLIQ_PUTACT is $PUTMSG's action routine: it prints the line itself.
	.ENTRY	CLIQ_PUTACT,^M<>
	PUSHL	4(AP)
	CALLS	#1,G^LIB$PUT_OUTPUT
	CLRL	R0			; so $PUTMSG writes nothing more
	RET

	.END
`

// CLIQ, the image the probe's verbs run.
const cliqMar = `	.TITLE	CLIQ	Phase 142 probe: the image the probe's verbs run
	.IDENT	/CLI142-1/
;
; CLIQ asks the CLI$ routines about the command that ran it (CLIQSUB's
; CLIQ_QUERY), the entities named by the DCL symbol CLIQ_ITEMS and the
; local qualifiers named by CLIQ_LOCAL (testdata/cli142, written by
; gen.go).
;
	$SSDEF

	.PSECT	CLIQ_MAIN_DATA,NOEXE,WRT,RD,NOSHR,LONG
ITEMSYM: .ASCID	"CLIQ_ITEMS"
LOCSYM:	.ASCID	"CLIQ_LOCAL"
ITEMGET: .WORD	1024
	.BYTE	14,1
	.ADDRESS	ITEMBUF
ITEMS:	.WORD	0			; the items: its length LIB$GET_SYMBOL's
	.BYTE	14,1
	.ADDRESS	ITEMBUF
ITEMBUF: .BLKB	1024
LOCGET:	.WORD	1024
	.BYTE	14,1
	.ADDRESS	LOCBUF
LOCALS:	.WORD	0
	.BYTE	14,1
	.ADDRESS	LOCBUF
LOCBUF:	.BLKB	1024

	.PSECT	CLIQ_MAIN_CODE,EXE,NOWRT,RD,SHR,LONG
	.ENTRY	CLIQ,^M<>
	PUSHAW	ITEMS
	PUSHAQ	ITEMGET
	PUSHAQ	ITEMSYM
	CALLS	#3,G^LIB$GET_SYMBOL
	BLBS	R0,10$
	CLRW	ITEMS
10$:	PUSHAW	LOCALS
	PUSHAQ	LOCGET
	PUSHAQ	LOCSYM
	CALLS	#3,G^LIB$GET_SYMBOL
	BLBS	R0,20$
	CLRW	LOCALS
20$:	PUSHAQ	LOCALS
	PUSHAQ	ITEMS
	CALLS	#2,G^CLIQ_QUERY
	MOVL	#SS$_NORMAL,R0
	RET
	.END	CLIQ
`

// clipRoutines are CLIP's action routines, CLIPTAB.CLD's ROUTINE clauses,
// and the status each returns (SEARCH's a failure, so the log shows that
// CLI$DISPATCH returns the routine's).
var clipRoutines = []struct{ name, status string }{
	{"SEND_RTN", "#SS$_NORMAL"},
	{"SEARCH_RTN", "#SS$_ABORT"},
	{"LISTP_RTN", "#SS$_NORMAL"},
	{"EXIT_RTN", "#SS$_NORMAL"},
}

// clipDirectives are the lines CLIP takes as its own, not as commands.
// exact ones must be the whole line; the others are followed by text.
var clipDirectives = []struct {
	text, label string
	exact       bool
}{
	{"*ITEMS ", "D_ITEMS", false},
	{"*LOCAL ", "D_LOCAL", false},
	{"*NOLOCAL", "D_NOLOCAL", true},
	{"*NOPROMPT ", "D_NOPROMPT", false},
	{"*NULLDEF", "D_NULLDEF", true},
	{"*NULL", "D_NULL", true},
	{"*RESTORE", "D_RESTORE", true},
	{"*QUERY", "D_QUERY", true},
	{"*DISPATCH", "D_DISPATCH", true},
	{"*NOARG", "D_NOARG", true},
	{"*EXIT", "D_EXIT", true},
}

func clipMar() string {
	var b strings.Builder

	b.WriteString(`	.TITLE	CLIP	Phase 142 probe: a program that parses by its own table
	.IDENT	/CLI142-1/
;
; CLIP reads lines from SYS$INPUT (the probe's data lines) and parses each
; with CLI$DCL_PARSE by CLIP_TABLE, the table SET COMMAND/OBJECT makes
; from CLIPTAB.CLD, with LIB$GET_INPUT as both the parameter and the
; prompt routine and "CLIP> " as the prompt; when the parse succeeds, it
; calls CLI$DISPATCH with the userarg 1234 (hex). Each action routine
; prints its name, its argument count, and its userarg, then asks about
; the command (CLIQSUB's CLIQ_QUERY, the items and locals below). A line
; starting with "*" is CLIP's own:
;
;   *ITEMS text	the items CLIQ_QUERY asks about (at first, the DCL symbol
;		CLIQ_ITEMS); *LOCAL text, the locals (CLIQ_LOCAL); *NOLOCAL,
;		none
;   *NOPROMPT text	CLI$DCL_PARSE(text, table), no routines
;   *NULL	CLI$DCL_PARSE(0, table, LIB$GET_INPUT, LIB$GET_INPUT, "CLIP> ")
;   *NULLDEF	the same, with no prompt string
;   *RESTORE	CLI$DCL_PARSE(0, table, 0, 0)
;   *QUERY	CLIQ_QUERY now, without dispatching
;   *DISPATCH	CLI$DISPATCH(1234); *NOARG, CLI$DISPATCH()
;   *EXIT	the end
;
; Its lines: INPUT "line" for each it reads, PARSE R0=..., DISPATCH
; R0=..., ROUTINE name args=n userarg=..., CLIQ_QUERY's, and CLIP END
; R0=... with LIB$GET_INPUT's status at the end of the input.
;
	$SSDEF

	.PSECT	CLIP_DATA,NOEXE,WRT,RD,NOSHR,LONG
INLEN:	.WORD	0
INDSC:	.WORD	255
	.BYTE	14,1
	.ADDRESS	INBUF
INBUF:	.BLKB	255
CMDDSC:	.WORD	0
	.BYTE	14,1
	.LONG	0
PROMPT:	.ASCID	"CLIP> "
ITEMSYM: .ASCID	"CLIQ_ITEMS"
LOCSYM:	.ASCID	"CLIQ_LOCAL"
ITEMGET: .WORD	1024
	.BYTE	14,1
	.ADDRESS	ITEMBUF
ITEMS:	.WORD	0
	.BYTE	14,1
	.ADDRESS	ITEMBUF
ITEMBUF: .BLKB	1024
LOCGET:	.WORD	1024
	.BYTE	14,1
	.ADDRESS	LOCBUF
LOCALS:	.WORD	0
	.BYTE	14,1
	.ADDRESS	LOCBUF
LOCBUF:	.BLKB	1024
PARGS:	.BLKL	6			; CLI$DCL_PARSE's argument list
DARGS:	.BLKL	2			; CLI$DISPATCH's
DONE:	.LONG	0
FAOLEN:	.WORD	0
FAODSC:	.WORD	600
	.BYTE	14,1
	.ADDRESS	FAOBUF
PUTDSC:	.WORD	0
	.BYTE	14,1
	.ADDRESS	FAOBUF
FAOBUF:	.BLKB	600
MSGLEN:	.WORD	0
MSGDSC:	.WORD	256
	.BYTE	14,1
	.ADDRESS	MSGBUF
MSGBUF:	.BLKB	256
INCTL:	.ASCID	/INPUT "!AD"/
PARCTL:	.ASCID	"PARSE R0=!XL !AD"
DISCTL:	.ASCID	"DISPATCH R0=!XL !AD"
RTNCTL:	.ASCID	"ROUTINE !AC args=!UL userarg=!XL"
ENDCTL:	.ASCID	"CLIP END R0=!XL"
`)

	for _, d := range clipDirectives {
		fmt.Fprintf(&b, "%s_T:\t.ASCII\t/%s/\n", d.label, d.text)
	}

	for _, r := range clipRoutines {
		fmt.Fprintf(&b, "%s_N:\t.ASCIC\t/%s/\n", r.name, r.name)
	}

	b.WriteString(`
	.PSECT	CLIP_CODE,EXE,NOWRT,RD,SHR,LONG
	.ENTRY	CLIP,^M<R2>
	PUSHAW	ITEMS
	PUSHAQ	ITEMGET
	PUSHAQ	ITEMSYM
	CALLS	#3,G^LIB$GET_SYMBOL
	BLBS	R0,1$
	CLRW	ITEMS
1$:	PUSHAW	LOCALS
	PUSHAQ	LOCGET
	PUSHAQ	LOCSYM
	CALLS	#3,G^LIB$GET_SYMBOL
	BLBS	R0,LOOP
	CLRW	LOCALS
LOOP:	TSTL	DONE
	BEQL	2$
	BRW	FINISH
2$:	PUSHAW	INLEN
	PUSHAQ	PROMPT
	PUSHAQ	INDSC
	CALLS	#3,G^LIB$GET_INPUT
	BLBS	R0,3$
	MOVL	R0,R2
	$FAO_S	CTRSTR=ENDCTL,OUTLEN=FAOLEN,OUTBUF=FAODSC,P1=R2
	CALLS	#0,CLIP_PRINT
	BRW	FINISH
3$:	MOVZWL	INLEN,R0
	$FAO_S	CTRSTR=INCTL,OUTLEN=FAOLEN,OUTBUF=FAODSC,P1=R0,P2=#INBUF
	CALLS	#0,CLIP_PRINT
	MOVW	INLEN,CMDDSC
	MOVAB	INBUF,CMDDSC+4
`)

	for i, d := range clipDirectives {
		n := len(d.text)
		branch := "BLSSU"

		if d.exact {
			branch = "BNEQ"
		}

		fmt.Fprintf(&b, "\tCMPW\tINLEN,#%d\n\t%s\t%d$\n\tCMPC3\t#%d,%s_T,INBUF\n\tBNEQ\t%d$\n\tBRW\t%s\n%d$:\n",
			n, branch, 10+i, n, d.label, 10+i, d.label, 10+i)
	}

	b.WriteString(`
; A command: parse it, and dispatch it if the parse worked.
	MOVL	#5,PARGS
	MOVAQ	CMDDSC,PARGS+4
	MOVAB	G^CLIP_TABLE,PARGS+8
	MOVAB	G^LIB$GET_INPUT,PARGS+12
	MOVAB	G^LIB$GET_INPUT,PARGS+16
	MOVAQ	PROMPT,PARGS+20
	CALLS	#0,CLIP_PARSE
	BLBC	R0,4$
	CALLS	#0,CLIP_DISPATCH
4$:	BRW	LOOP

D_ITEMS:
	SUBW3	#7,INLEN,ITEMS
	MOVC3	ITEMS,INBUF+7,ITEMBUF
	BRW	LOOP
D_LOCAL:
	SUBW3	#7,INLEN,LOCALS
	MOVC3	LOCALS,INBUF+7,LOCBUF
	BRW	LOOP
D_NOLOCAL:
	CLRW	LOCALS
	BRW	LOOP
D_NOPROMPT:
	SUBW3	#10,INLEN,CMDDSC
	MOVAB	INBUF+10,CMDDSC+4
	MOVL	#2,PARGS
	MOVAQ	CMDDSC,PARGS+4
	MOVAB	G^CLIP_TABLE,PARGS+8
	CALLS	#0,CLIP_PARSE
	BRW	LOOP
D_NULLDEF:
	MOVL	#4,PARGS
	BRB	NULLCOM
D_NULL:	MOVL	#5,PARGS
NULLCOM: CLRL	PARGS+4
	MOVAB	G^CLIP_TABLE,PARGS+8
	MOVAB	G^LIB$GET_INPUT,PARGS+12
	MOVAB	G^LIB$GET_INPUT,PARGS+16
	MOVAQ	PROMPT,PARGS+20
	CALLS	#0,CLIP_PARSE
	BRW	LOOP
D_RESTORE:
	MOVL	#4,PARGS
	CLRL	PARGS+4
	MOVAB	G^CLIP_TABLE,PARGS+8
	CLRL	PARGS+12
	CLRL	PARGS+16
	CALLS	#0,CLIP_PARSE
	BRW	LOOP
D_QUERY:
	PUSHAQ	LOCALS
	PUSHAQ	ITEMS
	CALLS	#2,G^CLIQ_QUERY
	BRW	LOOP
D_DISPATCH:
	CALLS	#0,CLIP_DISPATCH
	BRW	LOOP
D_NOARG:
	CLRL	DARGS
	CALLS	#0,CLIP_CALLDISP
	BRW	LOOP
D_EXIT:	MOVL	#1,DONE
	BRW	LOOP

FINISH:	MOVL	#SS$_NORMAL,R0
	RET

; CLIP_PARSE: CLI$DCL_PARSE with PARGS, printed.
	.ENTRY	CLIP_PARSE,^M<R2>
	CALLS	#0,CLIP_CALLPARSE
	MOVL	R0,R2
	PUSHL	R2
	CALLS	#1,CLIP_MESSAGE
	MOVZWL	MSGLEN,R0
	$FAO_S	CTRSTR=PARCTL,OUTLEN=FAOLEN,OUTBUF=FAODSC,P1=R2,P2=R0,P3=#MSGBUF
	CALLS	#0,CLIP_PRINT
	MOVL	R2,R0
	RET

; CLIP_DISPATCH: CLI$DISPATCH(1234), printed.
	.ENTRY	CLIP_DISPATCH,^M<>
	MOVL	#1,DARGS
	MOVL	#^X1234,DARGS+4
	CALLS	#0,CLIP_CALLDISP
	RET

	.ENTRY	CLIP_CALLDISP,^M<R2>
	CALLS	#0,CLIP_CALLDISP1
	MOVL	R0,R2
	PUSHL	R2
	CALLS	#1,CLIP_MESSAGE
	MOVZWL	MSGLEN,R0
	$FAO_S	CTRSTR=DISCTL,OUTLEN=FAOLEN,OUTBUF=FAODSC,P1=R2,P2=R0,P3=#MSGBUF
	CALLS	#0,CLIP_PRINT
	MOVL	R2,R0
	RET

; The calls themselves, under CLIQSUB's handler.
	.ENTRY	CLIP_CALLPARSE,^M<>
	MOVAB	G^CLIQ_HANDLER,(FP)
	CALLG	PARGS,G^CLI$DCL_PARSE
	RET

	.ENTRY	CLIP_CALLDISP1,^M<>
	MOVAB	G^CLIQ_HANDLER,(FP)
	CALLG	DARGS,G^CLI$DISPATCH
	RET

; CLIP_ROUTINE name, args, userarg: an action routine's line, then the
; query.
	.ENTRY	CLIP_ROUTINE,^M<>
	$FAO_S	CTRSTR=RTNCTL,OUTLEN=FAOLEN,OUTBUF=FAODSC,-
		P1=4(AP),P2=8(AP),P3=12(AP)
	CALLS	#0,CLIP_PRINT
	PUSHAQ	LOCALS
	PUSHAQ	ITEMS
	CALLS	#2,G^CLIQ_QUERY
	RET

	.ENTRY	CLIP_MESSAGE,^M<>
	MOVW	#256,MSGDSC
	$GETMSG_S MSGID=4(AP),MSGLEN=MSGLEN,BUFADR=MSGDSC,FLAGS=#15
	BLBS	R0,10$
	CLRW	MSGLEN
10$:	RET

	.ENTRY	CLIP_PRINT,^M<>
	MOVW	FAOLEN,PUTDSC
	PUSHAQ	PUTDSC
	CALLS	#1,G^LIB$PUT_OUTPUT
	RET

; The action routines CLIPTAB.CLD's ROUTINE clauses name.
`)

	for _, r := range clipRoutines {
		fmt.Fprintf(&b, "\t.ENTRY\t%s,^M<>\n\tMOVZBL\t(AP),R0\n\tCLRL\tR1\n\tTSTL\tR0\n\tBEQL\t1$\n\tMOVL\t4(AP),R1\n"+
			"1$:\tPUSHL\tR1\n\tPUSHL\tR0\n\tPUSHAB\t%s_N\n\tCALLS\t#3,CLIP_ROUTINE\n",
			r.name, r.name)

		if r.name == "EXIT_RTN" {
			b.WriteString("\tMOVL\t#1,DONE\n")
		}

		fmt.Fprintf(&b, "\tMOVL\t%s,R0\n\tRET\n\n", r.status)
	}

	b.WriteString("\t.END\tCLIP\n")

	return b.String()
}

const cliptabCLD = `! CLIPTAB.CLD - Phase 142's probe: CLIP's own table (SET COMMAND/OBJECT)
MODULE CLIP_TABLE
IDENT "CLI142-1"
DEFINE VERB SEND
    ROUTINE SEND_RTN
    PARAMETER P1, LABEL=FILESPEC
    QUALIFIER EDIT
DEFINE VERB SEARCH
    ROUTINE SEARCH_RTN
    PARAMETER P1, LABEL=STRING, PROMPT="String", VALUE(REQUIRED)
    PARAMETER P2, LABEL=MORE, PROMPT="More"
DEFINE VERB LISTP
    ROUTINE LISTP_RTN
    PARAMETER P1, LABEL=ITEMS, VALUE(LIST)
    QUALIFIER LQ, PLACEMENT=LOCAL
    QUALIFIER PQ, PLACEMENT=POSITIONAL
DEFINE VERB NOROUT
    PARAMETER P1
DEFINE VERB SWITCH
    ROUTINE SEND_RTN
    QUALIFIER OTHER, SYNTAX=SWITCH_OTHER
DEFINE SYNTAX SWITCH_OTHER
    ROUTINE SEARCH_RTN
DEFINE VERB EXIT
    ROUTINE EXIT_RTN`

// The verbs whose image asks about them. A: the query rules.
const cli142aCLD = `! CLI142A.CLD - Phase 142's probe: the query rules (QA, QB)
DEFINE VERB QA
    IMAGE "CLI142$DIR:CLIQ"
    PARAMETER P1, LABEL=FIRST, PROMPT="First", VALUE(LIST, CONCATENATE)
    PARAMETER P2
    QUALIFIER GQ
    QUALIFIER LQ, PLACEMENT=LOCAL
    QUALIFIER PQ, PLACEMENT=POSITIONAL
    QUALIFIER DQ, DEFAULT
    QUALIFIER BQ, BATCH
    QUALIFIER NN, NONNEGATABLE
    QUALIFIER VQ, VALUE
    QUALIFIER RQ, VALUE(REQUIRED)
    QUALIFIER DV, VALUE(DEFAULT="DEFVAL")
    QUALIFIER DDV, DEFAULT, VALUE(DEFAULT="DEFVAL2")
    QUALIFIER LV, VALUE(LIST)
    QUALIFIER KQ, VALUE(TYPE=KTYPE, LIST)
    QUALIFIER KR, VALUE(TYPE=KTYPE, LIST)
    QUALIFIER KD, DEFAULT, VALUE(TYPE=KTYPE)
    QUALIFIER LONGQUALIFIER
    QUALIFIER LB, LABEL=LBLQ
    QUALIFIER LP, PLACEMENT=LOCAL, VALUE
DEFINE TYPE KTYPE
    KEYWORD K1, DEFAULT
    KEYWORD K2, NEGATABLE
    KEYWORD K3, VALUE(TYPE=$NUMBER)
    KEYWORD K4, VALUE(TYPE=SUBK, LIST)
    KEYWORD K5, LABEL=K5LBL, VALUE
DEFINE TYPE SUBK
    KEYWORD S1
    KEYWORD S2
DEFINE VERB QB
    SYNONYM QBSYN
    IMAGE "CLI142$DIR:CLIQ"
    PARAMETER P1, LABEL=KW, VALUE(TYPE=QBTYPE), DEFAULT
DEFINE TYPE QBTYPE
    KEYWORD NUMBER, DEFAULT
    KEYWORD LETTER
DEFINE VERB QN
    PARAMETER P1`

// V: the value types.
const cli142vCLD = `! CLI142V.CLD - Phase 142's probe: the value types (QT, QR)
DEFINE VERB QT
    IMAGE "CLI142$DIR:CLIQ"
    PARAMETER P1, VALUE(TYPE=$FILE)
    QUALIFIER NUM, VALUE(TYPE=$NUMBER)
    QUALIFIER DT, VALUE(TYPE=$DATETIME)
    QUALIFIER DELTA, VALUE(TYPE=$DELTATIME)
    QUALIFIER EXPR, VALUE(TYPE=$EXPRESSION)
    QUALIFIER FIL, VALUE(TYPE=$FILE)
    QUALIFIER QS, VALUE(TYPE=$QUOTED_STRING)
    QUALIFIER PV, VALUE(TYPE=$PARENTHESIZED_VALUE)
    QUALIFIER ACL, VALUE(TYPE=$ACL)
    QUALIFIER UV, VALUE
DEFINE VERB QR
    IMAGE "CLI142$DIR:CLIQ"
    PARAMETER P1, VALUE(TYPE=$REST_OF_LINE)`

// K: a keyword parameter that changes the syntax.
const cli142kCLD = `! CLI142K.CLD - Phase 142's probe: a keyword parameter's syntax (QK)
DEFINE VERB QK
    IMAGE "CLI142$DIR:CLIQ"
    PARAMETER P1, LABEL=WHAT, PROMPT="What", VALUE(REQUIRED, TYPE=QKTYPE)
    QUALIFIER ALL
DEFINE TYPE QKTYPE
    KEYWORD ALPHA, SYNTAX=QK_ALPHA
    KEYWORD BETA
DEFINE SYNTAX QK_ALPHA
    PARAMETER P1, LABEL=WHAT, VALUE(REQUIRED)
    PARAMETER P2, LABEL=TARGET
    QUALIFIER SMALL`

// S: qualifiers that change the syntax, and what a syntax inherits.
const cli142sCLD = `! CLI142S.CLD - Phase 142's probe: syntax changes and inheritance (QS)
DEFINE VERB QS
    IMAGE "CLI142$DIR:CLIQ"
    PARAMETER P1, LABEL=FIRST
    QUALIFIER A
    QUALIFIER B
    QUALIFIER XI, SYNTAX=QS_IMAGE
    QUALIFIER XQ, SYNTAX=QS_QUALS
    QUALIFIER XN, SYNTAX=QS_NOQUALS
    QUALIFIER XP, SYNTAX=QS_PARAMS
    QUALIFIER XZ, SYNTAX=QS_NOPARAMS
    QUALIFIER XD, SYNTAX=QS_NODIS
    DISALLOW A AND B
DEFINE SYNTAX QS_IMAGE
    IMAGE "CLI142$DIR:CLIQ"
DEFINE SYNTAX QS_QUALS
    QUALIFIER C
DEFINE SYNTAX QS_NOQUALS
    NOQUALIFIERS
DEFINE SYNTAX QS_PARAMS
    PARAMETER P1, LABEL=FIRST
    PARAMETER P2, LABEL=SECOND
DEFINE SYNTAX QS_NOPARAMS
    NOPARAMETERS
DEFINE SYNTAX QS_NODIS
    NODISALLOWS`

// X: the DISALLOW operators.
const cli142xCLD = `! CLI142X.CLD - Phase 142's probe: DISALLOW's operators
DEFINE VERB QDA
    IMAGE "CLI142$DIR:CLIQ"
    QUALIFIER A
    QUALIFIER B
    DISALLOW A AND B
DEFINE VERB QDO
    IMAGE "CLI142$DIR:CLIQ"
    QUALIFIER A
    QUALIFIER B
    QUALIFIER C
    DISALLOW C AND (A OR B)
DEFINE VERB QDN
    IMAGE "CLI142$DIR:CLIQ"
    QUALIFIER A
    QUALIFIER B
    DISALLOW A AND NOT B
DEFINE VERB QDG
    IMAGE "CLI142$DIR:CLIQ"
    QUALIFIER A
    QUALIFIER B
    DISALLOW NEG A
DEFINE VERB QDY
    IMAGE "CLI142$DIR:CLIQ"
    QUALIFIER A
    QUALIFIER B
    QUALIFIER C
    DISALLOW ANY2(A, B, C)
DEFINE VERB QDD
    IMAGE "CLI142$DIR:CLIQ"
    QUALIFIER A
    QUALIFIER D, DEFAULT
    DISALLOW D AND A
DEFINE VERB QDL
    IMAGE "CLI142$DIR:CLIQ"
    PARAMETER P1
    PARAMETER P2
    QUALIFIER GQ
    QUALIFIER LQ, PLACEMENT=LOCAL
    DISALLOW LQ AND GQ`

// Y: a keyword path in a DISALLOW.
const cli142yCLD = `! CLI142Y.CLD - Phase 142's probe: a keyword path in DISALLOW
DEFINE VERB QDK
    IMAGE "CLI142$DIR:CLIQ"
    QUALIFIER E, VALUE(TYPE=QDTYPE)
    QUALIFIER F, VALUE(TYPE=QDTYPE)
    QUALIFIER G
    DISALLOW E.X AND G
DEFINE TYPE QDTYPE
    KEYWORD X
    KEYWORD Y`

// Z: a definition path in a syntax's DISALLOW.
const cli142zCLD = `! CLI142Z.CLD - Phase 142's probe: a definition path in DISALLOW
DEFINE VERB QDP
    IMAGE "CLI142$DIR:CLIQ"
    QUALIFIER A
    QUALIFIER S, SYNTAX=QDP_S
DEFINE SYNTAX QDP_S
    DISALLOW <QDP>A`

// C: a small file for /LISTING; N: one for /NOOUTPUT; R: TYPE replaced.
const cli142cCLD = `! CLI142C.CLD - Phase 142's probe: SET COMMAND/LISTING's file
DEFINE VERB QC
    IMAGE "CLI142$DIR:CLIQ"
    PARAMETER P1, LABEL=FIRST, PROMPT="First"
    QUALIFIER ONE
    QUALIFIER TWO, VALUE(TYPE=QCTYPE)
DEFINE TYPE QCTYPE
    KEYWORD RED
    KEYWORD BLUE`

const cli142nCLD = `! CLI142N.CLD - Phase 142's probe: SET COMMAND/NOOUTPUT's file
DEFINE VERB QNO
    IMAGE "CLI142$DIR:CLIQ"`

const cli142rCLD = `! CLI142R.CLD - Phase 142's probe: a process's own TYPE (in CLI142P.COM)
DEFINE VERB TYPE
    IMAGE "CLI142$DIR:CLIQ"
    PARAMETER P1, LABEL=FILE`

// errorCLDs are the files that ask CDU for its messages, a fault each,
// and the value types the 6.0 manual doesn't list (accepted, the case
// then runs the verb).
var errorCLDs = []struct{ file, title, text, run, items string }{
	{"CLI142E01", "a clause CDU doesn't have", "DEFINE VERB XE01\n    IMAGE \"CLI142$DIR:CLIQ\"\n    FROBNICATE", "", ""},
	{"CLI142E02", "an abbreviated statement", "DEF VERB XE02\n    IMAGE \"CLI142$DIR:CLIQ\"", "", ""},
	{"CLI142E03", "a ninth parameter", "DEFINE VERB XE03\n    IMAGE \"CLI142$DIR:CLIQ\"\n    PARAMETER P9", "", ""},
	{"CLI142E04", "P2 without P1", "DEFINE VERB XE04\n    IMAGE \"CLI142$DIR:CLIQ\"\n    PARAMETER P2", "XE04 A B", "P1,P2"},
	{"CLI142E05", "qualifiers alike in four letters", "DEFINE VERB XE05\n    IMAGE \"CLI142$DIR:CLIQ\"\n    QUALIFIER ABCDE\n    QUALIFIER ABCDF", "XE05/ABCDF", "ABCDE,ABCDF"},
	{"CLI142E06", "an unknown type", "DEFINE VERB XE06\n    IMAGE \"CLI142$DIR:CLIQ\"\n    QUALIFIER V, VALUE(TYPE=NOSUCHTYPE)", "", ""},
	{"CLI142E07", "REQUIRED and DEFAULT together", "DEFINE VERB XE07\n    IMAGE \"CLI142$DIR:CLIQ\"\n    QUALIFIER V, VALUE(REQUIRED, DEFAULT=\"X\")", "", ""},
	{"CLI142E08", "a SYNTAX= with no such syntax", "DEFINE VERB XE08\n    IMAGE \"CLI142$DIR:CLIQ\"\n    QUALIFIER V, SYNTAX=NOSUCHSYNTAX", "XE08/V", "V"},
	{"CLI142E09", "an unterminated string", "DEFINE VERB XE09\n    IMAGE \"CLI142$DIR:CLIQ", "", ""},
	{"CLI142E10", "a verb defined twice", "DEFINE VERB XE10\n    IMAGE \"CLI142$DIR:CLIQ\"\nDEFINE VERB XE10\n    QUALIFIER TWICE", "XE10/TWICE", "TWICE"},
	{"CLI142E11", "ROUTINE in a process table", "DEFINE VERB XE11\n    ROUTINE XE11_RTN", "XE11", "$VERB"},
	{"CLI142E12", "a keyword DEFAULT the entity doesn't default", "DEFINE VERB XE12\n    IMAGE \"CLI142$DIR:CLIQ\"\n    QUALIFIER V, VALUE(TYPE=XE12T)\nDEFINE TYPE XE12T\n    KEYWORD ON, DEFAULT\n    KEYWORD OFF", "XE12", "V,ON"},
	{"CLI142E13", "a prompt of 40 characters", "DEFINE VERB XE13\n    IMAGE \"CLI142$DIR:CLIQ\"\n    PARAMETER P1, PROMPT=\"ABCDEFGHIJABCDEFGHIJABCDEFGHIJABCDEFGHIJ\"", "", ""},
	{"CLI142E14", "verbs alike in four letters", "DEFINE VERB QAZZ1\n    IMAGE \"CLI142$DIR:CLIQ\"\nDEFINE VERB QAZZ2\n    IMAGE \"CLI142$DIR:CLIQ\"", "QAZZ2", "$VERB"},
	{"CLI142E15", "an unquoted IMAGE and PROMPT", "DEFINE VERB XE15\n    IMAGE CLI142$DIR:CLIQ\n    PARAMETER P1, PROMPT=lower", "XE15 A", "P1"},
	{"CLI142E16", "clauses on one line, with commas and blanks", "DEFINE VERB XE16, IMAGE \"CLI142$DIR:CLIQ\" QUALIFIER A, QUALIFIER B", "XE16/A/B", "A,B"},
	{"CLI142E17", "REQUIRED after an optional parameter", "DEFINE VERB XE17\n    IMAGE \"CLI142$DIR:CLIQ\"\n    PARAMETER P1\n    PARAMETER P2, VALUE(REQUIRED)", "XE17 A", "P1,P2"},
	{"CLI142E18", "a value type $INFILE", typeCLD("XE18", "$INFILE"), "XE18/V=A.B", "V"},
	{"CLI142E19", "a value type $OUTFILE", typeCLD("XE19", "$OUTFILE"), "XE19/V=A.B", "V"},
	{"CLI142E20", "a value type $DEVICE", typeCLD("XE20", "$DEVICE"), "XE20/V=DUA0", "V"},
	{"CLI142E21", "a value type $DIRECTORY", typeCLD("XE21", "$DIRECTORY"), "XE21/V=[A.B]", "V"},
	{"CLI142E22", "a value type $UIC", typeCLD("XE22", "$UIC"), "XE22/V=[1,4]", "V"},
	{"CLI142E23", "a value type $PROTECTION", typeCLD("XE23", "$PROTECTION"), "XE23/V=(S:RWED,O:RWED)", "V"},
	{"CLI142E24", "a value type $LOGICAL", typeCLD("XE24", "$LOGICAL"), "XE24/V=SYS$LOGIN", "V"},
	{"CLI142E25", "a value type $SYMBOL", typeCLD("XE25", "$SYMBOL"), "XE25/V=ABC", "V"},
	{"CLI142E26", "a value type $NODE", typeCLD("XE26", "$NODE"), "XE26/V=NODEA", "V"},
	{"CLI142E27", "a value type $PROCESS", typeCLD("XE27", "$PROCESS"), "XE27/V=NAME", "V"},
	{"CLI142E28", "a value type $PRIVILEGE", typeCLD("XE28", "$PRIVILEGE"), "XE28/V=SYSPRV", "V"},
	{"CLI142E29", "a value type $NUMBER on a parameter, with LIST", "DEFINE VERB XE29\n    IMAGE \"CLI142$DIR:CLIQ\"\n    PARAMETER P1, VALUE(TYPE=$NUMBER, LIST)", "XE29 1,%X10,%O10", "P1"},
}

func typeCLD(verb, typ string) string {
	return fmt.Sprintf("DEFINE VERB %s\n    IMAGE \"CLI142$DIR:CLIQ\"\n    QUALIFIER V, VALUE(TYPE=%s)", verb, typ)
}

// The sections of cli142.com.
func sections() []section {
	a := section{"QUERY RULES", []pcase{
		{"A01", "nothing given: the defaults", "FIRST,P2,GQ,DQ,BQ,DV,DDV,KD,KD.K1,K1,KQ", "", []string{"QA"}, nil},
		{"A02", "one parameter", "FIRST,P2,P1", "", []string{"QA X"}, nil},
		{"A03", "a list with a comma and a plus, and calls past its end", "+FIRST", "", []string{"QA X,Y+Z"}, nil},
		{"A04", "two parameters", "FIRST,P2", "", []string{"QA X Y"}, nil},
		{"A05", "a global qualifier after the verb and after a parameter", "@GQ,GQ", "", []string{"QA/GQ X/GQ"}, nil},
		{"A06", "a global qualifier negated", "@GQ", "", []string{"QA/NOGQ X"}, nil},
		{"A07", "local qualifiers after list elements", "FIRST,P2,@LQ", "LQ,PQ", []string{"QA X/LQ,Y/NOLQ Z/LQ"}, nil},
		{"A08", "a local qualifier after the verb", "@LQ", "", []string{"QA/LQ X"}, nil},
		{"A09", "a positional qualifier after the verb and after an element", "@PQ,FIRST,@PQ", "PQ", []string{"QA/PQ X/NOPQ,Y"}, nil},
		{"A10", "a positional qualifier only after an element", "@PQ,FIRST,@PQ", "PQ", []string{"QA X/PQ,Y"}, nil},
		{"A11", "a DEFAULT qualifier negated", "@DQ", "", []string{"QA/NODQ"}, nil},
		{"A12", "a DEFAULT qualifier given", "@DQ", "", []string{"QA/DQ"}, nil},
		{"A13", "a NONNEGATABLE qualifier negated", "@NN", "", []string{"QA/NONN"}, nil},
		{"A14", "an optional value not given", "VQ", "", []string{"QA/VQ"}, nil},
		{"A15", "an optional value, lowercase", "VQ", "", []string{"QA/VQ=abc"}, nil},
		{"A16", "an optional value, quoted", "VQ", "", []string{`QA/VQ="Mixed  Case"`}, nil},
		{"A17", "a list given to a value that isn't a list", "VQ", "", []string{"QA/VQ=(A,B)"}, nil},
		{"A18", "a required value left out", "RQ", "", []string{"QA/RQ"}, nil},
		{"A19", "a required value given", "RQ", "", []string{"QA/RQ=V"}, nil},
		{"A20", "a value's default", "DV", "", []string{"QA/DV"}, nil},
		{"A21", "a value with a default, given", "DV", "", []string{"QA/DV=X"}, nil},
		{"A22", "a DEFAULT qualifier's default value, not given", "DDV", "", []string{"QA"}, nil},
		{"A23", "a DEFAULT qualifier with a value, negated", "DDV", "", []string{"QA/NODDV"}, nil},
		{"A24", "a list value, and calls past its end", "+LV", "", []string{"QA/LV=(A,B,C)"}, nil},
		{"A25", "a plus in a qualifier's list", "LV", "", []string{"QA/LV=(A+B)"}, nil},
		{"A26", "keyword values and keyword paths", "KQ,KQ.K1,KQ.K2,KQ.K3,KQ.K4,K3,K4,S1,K4.S2,KQ.K4.S1,KQ.K5", "", []string{"QA/KQ=(K1,NOK2,K3=5,K4=(S1,S2))"}, nil},
		{"A27", "one keyword under two qualifiers: an ambiguous name", "K3,KQ.K3,KR.K3", "", []string{"QA/KQ=K3=7/KR=K3=8"}, nil},
		{"A28", "a keyword not negatable, negated", "KQ", "", []string{"QA/KQ=NOK1"}, nil},
		{"A29", "a keyword's label", "K5LBL,K5,KQ.K5LBL,KQ.K5", "", []string{"QA/KQ=K5=Z"}, nil},
		{"A30", "a keyword qualifier with no value", "KQ", "", []string{"QA/KQ"}, nil},
		{"A31", "a keyword present by default", "KD,KD.K1,K1", "", []string{"QA"}, nil},
		{"A32", "a qualifier's label and its name", "LBLQ,LB", "", []string{"QA/LB"}, nil},
		{"A33", "an entity's name abbreviated", "LONGQUALIFIER,LONGQ,LONG,LON", "", []string{"QA/LONGQ"}, nil},
		{"A34", "an entity's name in lowercase", "gq,Gq", "", []string{"QA/GQ"}, nil},
		{"A35", "entities the table doesn't have", "NOSUCH,P3,@NOSUCH2", "", []string{"QA"}, nil},
		{"A36", "$VERB and $LINE", "$VERB,$LINE", "", []string{`qa  x/gq   "Quoted  Text"/lq  ! a comment`}, nil},
		{"A37", "numbers in $LINE", "$LINE,FIRST,P2", "", []string{"QA 17 %X1F"}, nil},
		{"A38", "a verb's synonym", "$VERB,$LINE", "", []string{"QBSYN"}, nil},
		{"A39", "a keyword parameter present by default", "@KW,KW,NUMBER,LETTER", "", []string{"QB"}, nil},
		{"A40", "a keyword parameter given", "KW,LETTER,NUMBER", "", []string{"QB LETTER"}, nil},
		{"A41", "two lists interleaved", "#LV,#FIRST,#LV,#FIRST,LV,FIRST", "", []string{"QA/LV=(A,B,C) X,Y,Z"}, nil},
		{"A42", "a list asked for twice", "FIRST,FIRST", "", []string{"QA X,Y"}, nil},
		{"A43", "a local qualifier's value", "#FIRST,#LP,#FIRST,#LP", "", []string{"QA X/LP=V1,Y/LP"}, nil},
		{"A44", "the verb abbreviated, and a qualifier given twice", "$VERB,LV", "", []string{"QA/LV=A/LV=B"}, nil},
		{"A45", "a parameter asked for twice", "FIRST,FIRST", "", []string{"QA X"}, nil},
	}}

	t := section{"VALUE TYPES", []pcase{
		{"T01", "$NUMBER, decimal", "NUM,$LINE", "", []string{"QT/NUM=10"}, nil},
		{"T02", "$NUMBER, hexadecimal", "NUM,$LINE", "", []string{"QT/NUM=%X1F"}, nil},
		{"T03", "$NUMBER, octal", "NUM", "", []string{"QT/NUM=%O17"}, nil},
		{"T04", "$NUMBER, negative", "NUM", "", []string{"QT/NUM=-5"}, nil},
		{"T05", "$NUMBER, not a number", "NUM", "", []string{"QT/NUM=ABC"}, nil},
		{"T06", "$NUMBER, an expression", "NUM", "", []string{"QT/NUM=1+2"}, nil},
		{"T07", "$DATETIME, TODAY", "DT,$LINE", "", []string{"QT/DT=TODAY"}, nil},
		{"T08", "$DATETIME, a date", "DT", "", []string{"QT/DT=1-JAN-2020"}, nil},
		{"T09", "$DATETIME, a combination", "DT", "", []string{`QT/DT="YESTERDAY+1-"`}, nil},
		{"T10", "$DATETIME, a time", "DT", "", []string{"QT/DT=10:30"}, nil},
		{"T11", "$DATETIME, not a time", "DT", "", []string{"QT/DT=BADDATE"}, nil},
		{"T12", "$DELTATIME, a day", "DELTA", "", []string{"QT/DELTA=1-"}, nil},
		{"T13", "$DELTATIME, minutes", "DELTA", "", []string{"QT/DELTA=0:10"}, nil},
		{"T14", "$DELTATIME, not a time", "DELTA", "", []string{"QT/DELTA=X"}, nil},
		{"T15", "$EXPRESSION, arithmetic", "EXPR", "", []string{"QT/EXPR=1+2"}, nil},
		{"T16", "$EXPRESSION, strings", "EXPR", "", []string{`QT/EXPR="A"+"B"`}, nil},
		{"T17", "$EXPRESSION, a symbol", "EXPR", "", []string{"QSYM = 5", "QT/EXPR=QSYM*2"}, nil},
		{"T18", "$FILE", "FIL", "", []string{"QT/FIL=a.b"}, nil},
		{"T19", "$FILE, a wildcard", "FIL", "", []string{"QT/FIL=[x]*.*"}, nil},
		{"T20", "$FILE on a parameter, with a version", "P1", "", []string{"QT a.b;3"}, nil},
		{"T21", "$FILE, a bad directory", "P1", "", []string{"QT DUA0:[X.TXT"}, nil},
		{"T22", "$QUOTED_STRING", "QS", "", []string{`QT/QS="Hello"`}, nil},
		{"T23", "$QUOTED_STRING, not quoted", "QS", "", []string{"QT/QS=bare"}, nil},
		{"T24", "$PARENTHESIZED_VALUE", "PV", "", []string{"QT/PV=(A,b)"}, nil},
		{"T25", "$PARENTHESIZED_VALUE, no parentheses", "PV", "", []string{"QT/PV=X"}, nil},
		{"T26", "$ACL", "ACL", "", []string{"QT/ACL=(IDENTIFIER=[1,4],ACCESS=READ)"}, nil},
		{"T27", "an untyped value, lowercase", "UV", "", []string{"QT/UV=abc"}, nil},
		{"T28", "an untyped value, quoted with quotes in it", "UV", "", []string{`QT/UV="Ab  ""c"""`}, nil},
		{"T29", "$REST_OF_LINE", "P1,$LINE", "", []string{`QR a b/c "d"  e`}, nil},
	}}

	k := section{"KEYWORD SYNTAX", []pcase{
		{"K01", "the keyword's syntax: P2 and its qualifier", "WHAT,TARGET,SMALL,ALL,$VERB", "", []string{"QK ALPHA X/SMALL"}, nil},
		{"K02", "a keyword with no syntax", "WHAT,TARGET,ALL", "", []string{"QK BETA/ALL"}, nil},
		{"K03", "the verb's qualifier after the change", "ALL", "", []string{"QK ALPHA/ALL"}, nil},
		{"K04", "the verb's qualifier before the change", "ALL,SMALL", "", []string{"QK/ALL ALPHA"}, nil},
		{"K05", "a keyword the type lacks", "WHAT", "", []string{"QK GAMMA"}, nil},
		{"K06", "a keyword abbreviated", "WHAT,ALPHA,$LINE", "", []string{"QK AL"}, nil},
	}}

	s := section{"SYNTAX CHANGES", []pcase{
		{"S01", "a syntax of IMAGE alone", "FIRST,A,B,XI", "", []string{"QS/XI X/A"}, nil},
		{"S02", "a syntax's own qualifier", "C,A,XQ", "", []string{"QS/XQ/C"}, nil},
		{"S03", "a replaced qualifier after the change", "A", "", []string{"QS/XQ/A"}, nil},
		{"S04", "a replaced qualifier before the change", "A,C", "", []string{"QS/A/XQ/C"}, nil},
		{"S05", "NOQUALIFIERS, a qualifier after", "A", "", []string{"QS/XN/A"}, nil},
		{"S06", "NOQUALIFIERS, a qualifier before", "A,XN", "", []string{"QS/A/XN"}, nil},
		{"S07", "a syntax's own parameters", "FIRST,SECOND", "", []string{"QS/XP X Y"}, nil},
		{"S08", "the change after the first parameter", "FIRST,SECOND", "", []string{"QS X/XP Y"}, nil},
		{"S09", "NOPARAMETERS, a parameter after", "FIRST", "", []string{"QS/XZ X"}, nil},
		{"S10", "NOPARAMETERS, a parameter before", "FIRST", "", []string{"QS X/XZ"}, nil},
		{"S11", "two changes", "XI,XQ,C,$VERB", "", []string{"QS/XI/XQ/C"}, nil},
		{"S12", "the primary's DISALLOW after a change", "A,B", "", []string{"QS/XI/A/B"}, nil},
		{"S13", "NODISALLOWS", "A,B", "", []string{"QS/XD/A/B"}, nil},
		{"S14", "the primary's DISALLOW, no change", "A,B", "", []string{"QS/A/B"}, nil},
	}}

	d := section{"DISALLOW", []pcase{
		{"D01", "A AND B, both", "A,B", "", []string{"QDA/A/B"}, nil},
		{"D02", "A AND B, one", "A,B", "", []string{"QDA/A"}, nil},
		{"D03", "C AND (A OR B), C and B", "A,B,C", "", []string{"QDO/C/B"}, nil},
		{"D04", "C AND (A OR B), C alone", "C", "", []string{"QDO/C"}, nil},
		{"D05", "A AND NOT B, A alone", "A", "", []string{"QDN/A"}, nil},
		{"D06", "A AND NOT B, both", "A,B", "", []string{"QDN/A/B"}, nil},
		{"D07", "NEG A, negated", "A", "", []string{"QDG/NOA"}, nil},
		{"D08", "NEG A, given", "A", "", []string{"QDG/A"}, nil},
		{"D09", "ANY2, two", "A,C", "", []string{"QDY/A/C"}, nil},
		{"D10", "ANY2, one", "B", "", []string{"QDY/B"}, nil},
		{"D11", "a keyword path, disallowed", "E,G", "", []string{"QDK/E=X/G"}, nil},
		{"D12", "a keyword path, the other keyword", "E,G", "", []string{"QDK/E=Y/G"}, nil},
		{"D13", "a DEFAULT qualifier, by default", "A,@D", "", []string{"QDD/A"}, nil},
		{"D14", "a DEFAULT qualifier, given", "A,@D", "", []string{"QDD/D/A"}, nil},
		{"D15", "a definition path in a syntax", "A,S", "", []string{"QDP/S/A"}, nil},
		{"D16", "a local qualifier in a DISALLOW", "P1,P2", "", []string{"QDL X/LQ Y/GQ"}, nil},
		{"D17", "a local qualifier alone", "P1,P2", "LQ", []string{"QDL X/LQ Y"}, nil},
	}}

	i := section{"IMAGES", []pcase{
		{"I01", "RUN's own command", "$VERB,$LINE,P1,!F", "", []string{"RUN CLI142$DIR:CLIQ"}, nil},
		{"I02", "MCR", "$VERB,$LINE,P1,!F", "", []string{"MCR CLI142$DIR:CLIQ ABC/X"}, nil},
		{"I03", "a foreign command", "$VERB,$LINE,P1,!F", "", []string{"CQF ABC/X"}, nil},
		{"I04", "a foreign command after a QA command", "-", "", []string{
			`CLIQ_ITEMS == ""`, "QA PREVIOUS/GQ", `CLIQ_ITEMS == "$VERB,$LINE,FIRST,GQ,!F"`, "CQF NEXT"}, nil},
		{"I05", "LIB$GET_FOREIGN in a verb's image", "!F,FIRST", "", []string{"QA ABC/GQ  Second"}, nil},
		{"I06", "a verb with no IMAGE clause", "", "", []string{"QN"}, nil},
	}}

	var errs []pcase
	for i, e := range errorCLDs {
		c := pcase{id: fmt.Sprintf("E%02d", i+1), title: e.title, items: e.items,
			cmds: []string{"SET COMMAND CLI142$DIR:" + e.file}}
		if e.run != "" {
			c.cmds = append(c.cmds, e.run)
		}

		errs = append(errs, c)
	}

	e := section{"CDU MESSAGES", errs}

	c := section{"SET COMMAND", []pcase{
		{"C01", "/LISTING", "FIRST", "", []string{"SET COMMAND/LISTING=CLI142$LOG:CLI142C.LIS CLI142$DIR:CLI142C", "QC ABC"},
			[]string{"TYPE CLI142$LOG:CLI142C.LIS"}},
		{"C02", "/NOOUTPUT", "$VERB", "", []string{"SET COMMAND/NOOUTPUT CLI142$DIR:CLI142N", "QNO"}, nil},
		{"C03", "a wildcard", "FIRST,ONE", "", []string{"SET COMMAND CLI142$DIR:CLI142W*.CLD", "QW1 A", "QW2/ONE"}, nil},
		{"C04", "a verb replaced", "TWO,FIRST", "", []string{"SET COMMAND CLI142$DIR:CLI142U", "QW1/TWO", "QW1 A"}, nil},
		{"C05", "/DELETE of a synonym", "$VERB", "", []string{"SET COMMAND/DELETE=QBSYN", "QBSYN", "QB"}, nil},
		{"C06", "/DELETE of a verb its synonym is gone from", "$VERB", "", []string{"SET COMMAND/DELETE=QB", "QB"}, nil},
		{"C07", "/DELETE of a verb there isn't", "", "", []string{"SET COMMAND/DELETE=(QW2,NOSUCHVERB)", "QW2"}, nil},
		{"C08", "/OBJECT of a file with IMAGE", "", "", []string{"SET COMMAND/OBJECT=CLI142$DIR:E27.OBJ CLI142$DIR:CLI142A"}, nil},
		{"C09", "/OBJECT of two files", "", "", []string{"SET COMMAND/OBJECT=CLI142$DIR:E28.OBJ CLI142$DIR:CLIPTAB,CLI142$DIR:CLI142C"}, nil},
		{"C10", "a file that isn't there", "", "", []string{"SET COMMAND CLI142$DIR:NOSUCHFILE"}, nil},
		{"C11", "/REPLACE and /DELETE together", "", "", []string{"SET COMMAND/REPLACE/DELETE=QC CLI142$DIR:CLI142C"}, nil},
		{"C12", "/TABLE and /OUTPUT", "", "", []string{"SET COMMAND/TABLE=CLI142$DIR:NOTABLE/OUTPUT=CLI142$DIR:NEWTABLE CLI142$DIR:CLI142C"}, nil},
		{"C13", "a subprocess: the parent's verbs, TYPE deleted and replaced there",
			"$VERB,FIRST", "", []string{"SPAWN/WAIT/NOLOG/OUTPUT=CLI142$LOG:CLI142P.LOG @CLI142$DIR:CLI142P"},
			[]string{"TYPE CLI142$LOG:CLI142P.LOG"}},
		{"C14", "the parent's TYPE after the subprocess", "", "", []string{"TYPE CLI142$DIR:CLI142N.CLD"}, nil},
	}}

	p := section{"DCL_PARSE AND DISPATCH", []pcase{{"P01", "CLIP's run (the data lines are its input; the log shows each line it read)",
		"$VERB,FILESPEC,EDIT", "", []string{
			"RUN CLI142$DIR:CLIP",
			"=SEND MSG.TXT/EDIT",
			"=*ITEMS $VERB,$LINE,FILESPEC,EDIT",
			"=SEND",
			"=send  lower.txt  ! a comment",
			"=SEND 'SYM'",
			"=SEND A B",
			"=SEND/BOGUS",
			"=NOSUCHVERB",
			"=SE ABC",
			"=*ITEMS $VERB,P1",
			"=NOROUT X",
			"=*ITEMS $VERB,STRING,MORE",
			"=SEARCH ABC",
			"=SEARCH",
			"=FOUNDIT",
			"=MORE1",
			"=SEARCH",
			"=",
			"=SEND X -",
			"=/EDIT",
			"=",
			"=*NULL",
			"=SEND FROMPROMPT",
			"=*NULL",
			"=",
			"=*QUERY",
			"=*NOPROMPT SEARCH",
			"=*NOPROMPT SEND NOPROMPT/EDIT",
			"=*DISPATCH",
			"=*NOARG",
			"=*ITEMS $VERB,ITEMS",
			"=*LOCAL LQ,PQ",
			"=LISTP/PQ A/LQ,B/NOPQ,C",
			"=*NOLOCAL",
			"=*ITEMS $VERB",
			"=SWITCH",
			"=SWITCH/OTHER",
			"=*ITEMS $VERB,$LINE,P1",
			"=*RESTORE",
			"=*QUERY",
			"=*ITEMS $VERB,FILESPEC,NOSUCH",
			"=SEND LAST",
			"=EXIT",
			"=SEND AFTER EXIT",
		}, nil},
		{"P02", "CLIP to the end of its input: CLI$DCL_PARSE's prompts at the end", "$VERB", "", []string{
			"RUN CLI142$DIR:CLIP",
			"=SEND FIRST",
			"=SEARCH",
		}, nil},
	}}

	return []section{a, t, k, s, d, i, e, c, p}
}

func cli142Com() string {
	var b strings.Builder

	b.WriteString(`$ ! CLI142.COM - Phase 142's probe: DCL's command tables and the CLI$
$ ! routines. Written by testdata/cli142/gen.go. Run it as SYSTEM, with
$ ! the exchange volume mounted (README.md):
$ !
$ !     @DUA1:[000000]CLI142
$ !
$ ! Its log is [CLI142LOG]CLI142.LOG. It builds CLIQ and CLIP in [CLI142],
$ ! adds the probe's verbs to the process's command table, and submits
$ ! CLI142B.COM to SYS$BATCH if that queue is there and started.
$ !
$ IF P1 .EQS. "LOGGED" THEN GOTO BEGIN
$ HERE = F$ENVIRONMENT("PROCEDURE")
$ DEV = F$PARSE(HERE,,,"DEVICE")
$ LOGFILE = DEV + "[CLI142LOG]CLI142.LOG"
$ @'HERE'/OUTPUT='LOGFILE' LOGGED
$ WRITE SYS$OUTPUT "CLI142 finished; the log is ", LOGFILE
$ EXIT
$ BEGIN:
$ SET NOON
$ SET VERIFY
$ WRITE SYS$OUTPUT "######## ENVIRONMENT"
$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME"), " ", F$GETSYI("NODENAME")
$ WRITE SYS$OUTPUT F$GETJPI("","USERNAME"), " ", F$GETJPI("","UIC"), " ", F$MODE()
$ TOP = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")
$ DEFINE CLI142$DIR 'TOP'[CLI142]
$ DEFINE CLI142$LOG 'TOP'[CLI142LOG]
$ SET DEFAULT CLI142$DIR
$ IF F$SEARCH("CLI142$DIR:*.OBJ") .NES. "" THEN DELETE CLI142$DIR:*.OBJ;*
$ IF F$SEARCH("CLI142$DIR:*.EXE") .NES. "" THEN DELETE CLI142$DIR:*.EXE;*
$ IF F$SEARCH("CLI142$LOG:*.LIS") .NES. "" THEN DELETE CLI142$LOG:*.LIS;*
$ IF F$SEARCH("CLI142$LOG:CLI142P.LOG") .NES. "" THEN DELETE CLI142$LOG:CLI142P.LOG;*
$ IF F$SEARCH("CLI142$LOG:CLI142B.LOG") .NES. "" THEN DELETE CLI142$LOG:CLI142B.LOG;*
$ !
$ WRITE SYS$OUTPUT "######## BUILD"
$ MACRO CLI142$DIR:CLIQSUB
$ MACRO CLI142$DIR:CLIQ
$ MACRO CLI142$DIR:CLIP
$ WRITE SYS$OUTPUT "#### CASE L01: where LINK finds the CLI$ routines"
$ LINK/MAP=CLI142$LOG:CLIQ.MAP/FULL/EXECUTABLE=CLI142$DIR:CLIQ CLI142$DIR:CLIQ,CLIQSUB
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ SEARCH CLI142$LOG:CLIQ.MAP "CLI$","STARLET","IMAGELIB","LIBRTL"
$ WRITE SYS$OUTPUT "#### CASE L02: SET COMMAND/OBJECT of CLIP's table"
$ SET COMMAND/OBJECT=CLI142$DIR:CLIPTAB CLI142$DIR:CLIPTAB
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ DIRECTORY/SIZE=ALL CLI142$DIR:CLIPTAB.OBJ
$ WRITE SYS$OUTPUT "#### CASE L03: CLIP linked with its table"
$ LINK/MAP=CLI142$LOG:CLIP.MAP/FULL/EXECUTABLE=CLI142$DIR:CLIP CLI142$DIR:CLIP,CLIQSUB,CLIPTAB
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ SEARCH CLI142$LOG:CLIP.MAP "CLIP_TABLE","CLI$","_RTN"
$ CQF :== $CLI142$DIR:CLIQ
$ WRITE SYS$OUTPUT "#### CASE L04: the probe's verbs added"
`)

	for _, f := range []string{"CLI142A", "CLI142V", "CLI142K", "CLI142S", "CLI142X", "CLI142Y", "CLI142Z"} {
		fmt.Fprintf(&b, "$ SET COMMAND CLI142$DIR:%s\n$ S = $STATUS\n$ WRITE SYS$OUTPUT \"STATUS %s \", S, \" \", F$MESSAGE(S)\n", f, f)
	}

	for _, s := range sections() {
		write(&b, s)
	}

	b.WriteString(`$ !
$ WRITE SYS$OUTPUT "######## BATCH"
$ IF F$GETQUI("DISPLAY_QUEUE","QUEUE_NAME","SYS$BATCH") .EQS. "" THEN GOTO NOBATCH
$ IF F$GETQUI("DISPLAY_QUEUE","QUEUE_STOPPED","SYS$BATCH") THEN GOTO NOBATCH
$ SUBMIT/NOPRINTER/NAME=CLI142B/LOG_FILE=CLI142$LOG:CLI142B.LOG/QUEUE=SYS$BATCH/PARAMETERS=("''TOP'") CLI142$DIR:CLI142B
$ SYNCHRONIZE CLI142B
$ TYPE CLI142$LOG:CLI142B.LOG
$ GOTO BATCHDONE
$ NOBATCH:
$ WRITE SYS$OUTPUT "NO SYS$BATCH, or it is stopped: the batch cases were not run"
$ BATCHDONE:
$ !
$ WRITE SYS$OUTPUT "######## END"
$ SET DEFAULT SYS$LOGIN
$ WRITE SYS$OUTPUT "CLI142 FINISHED"
$ EXIT
`)

	return b.String()
}

func cli142bCom() string {
	var b strings.Builder

	b.WriteString(`$ ! CLI142B.COM - Phase 142's probe: the batch job CLI142.COM submits,
$ ! for a qualifier's BATCH clause. Written by testdata/cli142/gen.go. P1
$ ! is the exchange volume's device.
$ SET NOON
$ SET VERIFY
$ DEFINE CLI142$DIR 'P1'[CLI142]
$ DEFINE CLI142$LOG 'P1'[CLI142LOG]
$ WRITE SYS$OUTPUT "MODE ", F$MODE()
$ SET COMMAND CLI142$DIR:CLI142A
`)
	write(&b, section{"BATCH", []pcase{
		{"B01", "a BATCH qualifier, in a batch job", "@BQ,@DQ", "", []string{"QA"}, nil},
		{"B02", "a BATCH qualifier negated", "@BQ", "", []string{"QA/NOBQ"}, nil},
		{"B03", "a BATCH qualifier given", "@BQ", "", []string{"QA/BQ"}, nil},
	}})
	b.WriteString("$ WRITE SYS$OUTPUT \"CLI142B FINISHED\"\n$ EXIT\n")

	return b.String()
}

func cli142pCom() string {
	var b strings.Builder

	b.WriteString(`$ ! CLI142P.COM - Phase 142's probe: the subprocess CLI142.COM spawns.
$ ! Written by testdata/cli142/gen.go. It has the parent's command table,
$ ! symbols, and logical names (SPAWN's defaults).
$ SET NOON
$ SET VERIFY
`)
	write(&b, section{"SUBPROCESS", []pcase{
		{"C13A", "a parent's verb in the subprocess", "$VERB,FIRST", "", []string{"QA FROMCHILD"}, nil},
		{"C13B", "a system verb deleted here", "", "", []string{"SET COMMAND/DELETE=TYPE", "TYPE CLI142$DIR:CLI142N.CLD"}, nil},
		{"C13C", "a system verb replaced here", "$VERB,FILE,$LINE", "", []string{"SET COMMAND CLI142$DIR:CLI142R", "TYPE ABC"}, nil},
		{"C13D", "a verb added here", "$VERB", "", []string{"SET COMMAND CLI142$DIR:CLI142N", "QNO"}, nil},
	}})
	b.WriteString("$ WRITE SYS$OUTPUT \"CLI142P FINISHED\"\n$ LOGOUT\n")

	return b.String()
}

const cli142tCom = `$ ! CLI142T.COM - Phase 142's probe: the terminal part. Written by
$ ! testdata/cli142/gen.go. Run it as SYSTEM at a terminal, after
$ ! CLI142.COM (which builds CLIQ and CLIP):
$ !
$ !     @DUA1:[000000]CLI142T
$ !
$ ! It sets the probe's verbs up in the process and lists what to type:
$ ! DCL prompts for a command's parameters only when the command was
$ ! typed, and the prompts CLI$DCL_PARSE writes are seen only at a
$ ! terminal. Keep everything the terminal shows, from this procedure's
$ ! list to the last command, for testdata/cli142/vax/terminal.log.
$ !
$ TOP = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")
$ DEFINE CLI142$DIR 'TOP'[CLI142]
$ SET COMMAND CLI142$DIR:CLI142A
$ SET COMMAND CLI142$DIR:CLI142K
$ SET COMMAND CLI142$DIR:CLI142C
$ CLIQ_ITEMS == "$VERB,$LINE,WHAT,TARGET,FIRST"
$ CLIQ_LOCAL == ""
$ TYPE SYS$INPUT
Type each command after its number, and answer each prompt as listed.
When a command asks fewer questions than listed, go on to the next
command; when it asks more, press RETURN.

 1. QK               at "What": ALPHA, then RETURN at any further prompt
 2. QK               at "What": press Ctrl/Z
 3. QK               at "What": RETURN, then BETA
 4. QC               at "First": X
 5. QA               (P1 has a prompt but isn't required)
 6. QK -             at the continuation prompt: ALPHA Y
 7. RUN CLI142$DIR:CLIP
    a. SEND X -      at the continuation prompt: /EDIT
    b. SEARCH        at "String": FOUND, then at "More": RETURN
    c. SEARCH        at "String": press Ctrl/Z
    d. SEARCH        at "String": RETURN, then ABC, then at "More": DEF
    e. *NULL         at the prompt: SEND Y
    f. *NULLDEF      at the prompt: SEND Z
    g. *NULLDEF      at the prompt: RETURN
    h. *NULL         at the prompt: press Ctrl/Z
    i. press Ctrl/Z  (CLIP ends)
 8. @CLI142$DIR:CLI142N.CLD    (a CLD isn't a procedure: what DCL says)

Then type: WRITE SYS$OUTPUT "CLI142T FINISHED"
$ EXIT
`

func exchangeCmd() string {
	var b strings.Builder

	b.WriteString(`! EXCHANGE.CMD - builds Phase 142's probe exchange volume with govax.
! Written by testdata/cli142/gen.go. Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/cli142/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/cli142-exchange.dsk" /DEVICE=RD53 CLI142
MOUNT/CONTAINER="testdata/disks/cli142-exchange.dsk"/WRITE DUA5
CREATE/DIRECTORY DUA5:[CLI142]
CREATE/DIRECTORY DUA5:[CLI142LOG]
COPY "testdata/cli142/cli142.com"/HOST DUA5:[000000]CLI142.COM
COPY "testdata/cli142/cli142t.com"/HOST DUA5:[000000]CLI142T.COM
COPY "testdata/cli142/cli142r2.com"/HOST DUA5:[000000]CLI142R2.COM
COPY "testdata/cli142/cli142r2t.com"/HOST DUA5:[000000]CLI142R2T.COM
`)

	names := []string{"cli142b.com", "cli142p.com", "cliqsub.mar", "cliq.mar", "clip.mar", "cliptab.cld",
		"cli142a.cld", "cli142v.cld", "cli142k.cld", "cli142s.cld", "cli142x.cld", "cli142y.cld", "cli142z.cld",
		"cli142c.cld", "cli142n.cld", "cli142r.cld", "cli142w1.cld", "cli142w2.cld", "cli142u.cld"}

	for _, e := range errorCLDs {
		names = append(names, strings.ToLower(e.file)+".cld")
	}

	for _, f := range round2CLDs {
		names = append(names, strings.ToLower(f.file)+".cld")
	}

	for _, n := range names {
		fmt.Fprintf(&b, "COPY \"testdata/cli142/%s\"/HOST DUA5:[CLI142]%s\n", n, strings.ToUpper(n))
	}

	b.WriteString("DIRECTORY DUA5:[000000...]\nDISMOUNT DUA5\n")

	return b.String()
}

const copyoutCmd = `! COPYOUT.CMD - copies Phase 142's probe logs off cli142-exchange.dsk into
! testdata/cli142/vax (README.md). Written by testdata/cli142/gen.go. Run
! from the repository root after the VAX runs:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/cli142/copyout.cmd
!
MOUNT/CONTAINER="testdata/disks/cli142-exchange.dsk" DUA5
DIRECTORY DUA5:[CLI142LOG]
COPY DUA5:[CLI142LOG]CLI142.LOG "testdata/cli142/vax/cli142.log"/HOST/QUIET
COPY DUA5:[CLI142LOG]CLIQ.MAP "testdata/cli142/vax/cliq.map"/HOST/QUIET
COPY DUA5:[CLI142LOG]CLIP.MAP "testdata/cli142/vax/clip.map"/HOST/QUIET
COPY DUA5:[CLI142LOG]CLI142R2.LOG "testdata/cli142/vax/cli142r2.log"/HOST/QUIET
COPY DUA5:[CLI142LOG]CLI142R2C.LIS "testdata/cli142/vax/cli142r2c.lis"/HOST/QUIET
COPY DUA5:[CLI142LOG]CLI142R2G.LIS "testdata/cli142/vax/cli142r2g.lis"/HOST/QUIET
DISMOUNT DUA5`

// Round 2 (docs/planning/PHASE-142 - DCL API support.md, subtask 13):
// what round 1 left open, and what govax chose where the manuals and round
// 1 said nothing. Its cases are numbered R01 on.

// round2CLDs are round 2's command definitions.
var round2CLDs = []struct{ file, text string }{
	// QD: a parameter's VALUE(DEFAULT=), and keywords alike in four
	// letters.
	{"CLI142D2", "! CLI142D2.CLD - Phase 142's probe, round 2: a parameter's default, keywords alike in four letters\n" +
		"DEFINE VERB QD\n    IMAGE \"CLI142$DIR:CLIQ\"\n    PARAMETER P1, LABEL=FIRST, VALUE(DEFAULT=\"DEFP1\")\n" +
		"    QUALIFIER COLOR, VALUE(TYPE=QDCOLORS)\nDEFINE TYPE QDCOLORS\n    KEYWORD YELLOWISH\n    KEYWORD YELLOWED"},
	// DUPDEF when another DEFINE ends the duplicate.
	{"CLI142F1", "! CLI142F1.CLD - a verb defined twice, another DEFINE after it\n" +
		"DEFINE VERB XF1\n    IMAGE \"CLI142$DIR:CLIQ\"\nDEFINE VERB XF1\n    QUALIFIER TWICE\nDEFINE VERB XF1B\n    IMAGE \"CLI142$DIR:CLIQ\""},
	// A name of 32 characters.
	{"CLI142F2", "! CLI142F2.CLD - a qualifier's name of 32 characters\n" +
		"DEFINE VERB XF2\n    IMAGE \"CLI142$DIR:CLIQ\"\n    QUALIFIER ABCDEFGHIJABCDEFGHIJABCDEFGHIJAB"},
	// Two P1s.
	{"CLI142F3", "! CLI142F3.CLD - two P1s\n" +
		"DEFINE VERB XF3\n    IMAGE \"CLI142$DIR:CLIQ\"\n    PARAMETER P1\n    PARAMETER P1"},
	// A DISALLOW naming nothing.
	{"CLI142F4", "! CLI142F4.CLD - a DISALLOW naming no entity\n" +
		"DEFINE VERB XF4\n    IMAGE \"CLI142$DIR:CLIQ\"\n    QUALIFIER A\n    DISALLOW A AND NOSUCH"},
	// A syntax named as a verb is.
	{"CLI142F5", "! CLI142F5.CLD - a syntax with a verb's name\n" +
		"DEFINE VERB XF5\n    IMAGE \"CLI142$DIR:CLIQ\"\n    QUALIFIER S, SYNTAX=XF5\nDEFINE SYNTAX XF5\n    QUALIFIER T"},
	// IMAGE and ROUTINE together, for /OBJECT.
	{"CLI142F6", "! CLI142F6.CLD - IMAGE and ROUTINE together\n" +
		"MODULE XF6_TABLE\nDEFINE VERB XF6\n    IMAGE \"CLI142$DIR:CLIQ\"\n    ROUTINE SEND_RTN"},
	// /OBJECT's second file: a verb CLIP's SEND_RTN runs.
	{"CLI142O2", "! CLI142O2.CLD - /OBJECT's second file\nDEFINE VERB EXTRA\n    ROUTINE SEND_RTN\n    PARAMETER P1"},
	// A listing of more lines than a page.
	{"CLI142G", longCLD()},
}

// longCLD is a definition of 150 lines, for the listing's pages.
func longCLD() string {
	var b strings.Builder

	b.WriteString("! CLI142G.CLD - a listing of more lines than a page\nDEFINE VERB XG\n    IMAGE \"CLI142$DIR:CLIQ\"\n")

	for i := 1; i <= 147; i++ {
		fmt.Fprintf(&b, "    QUALIFIER Q%03d\n", i)
	}

	return b.String()
}

// round2Sections are round 2's cases.
func round2Sections() []section {
	delta := section{"DELTA TIMES", []pcase{
		{"R01", "$DELTATIME, not a time", "DELTA", "", []string{"QT/DELTA=X"}, nil},
		{"R02", "$DELTATIME, a day and no time (not at the line's end)", "DELTA,NUM", "", []string{"QT/DELTA=1- /NUM=1"}, nil},
		{"R03", "$DELTATIME, letters in the fields", "DELTA", "", []string{"QT/DELTA=AB:CD"}, nil},
		{"R04", "$DELTATIME, too many days", "DELTA", "", []string{"QT/DELTA=10000-0"}, nil},
		{"R05", "$DELTATIME, an hour out of range", "DELTA", "", []string{"QT/DELTA=1-25:00"}, nil},
		{"R06", "$DELTATIME, hundredths with no seconds", "DELTA", "", []string{"QT/DELTA=1:2.5"}, nil},
		{"R07", "$DELTATIME, the fields as typed", "DELTA", "", []string{"QT/DELTA=12:5:1.5"}, nil},
	}}

	queries := section{"QUERIES", []pcase{
		{"R10", "$VERB and $LINE asked for again and again", "+$VERB,+$LINE", "", []string{"QA X"}, nil},
		{"R11", "a parameter's VALUE(DEFAULT=), not given", "@FIRST,FIRST", "", []string{"QD"}, nil},
		{"R12", "a parameter's VALUE(DEFAULT=), given", "@FIRST,FIRST", "", []string{"QD X"}, nil},
		{"R13", "a verb typed past its four letters, two alike", "$VERB", "", []string{"QAZZX"}, nil},
		{"R14", "a keyword typed past four letters, two alike", "COLOR", "", []string{"QD/COLOR=YELLX"}, nil},
		{"R15", "a keyword's four letters", "COLOR", "", []string{"QD/COLOR=YELL"}, nil},
	}}

	cdu := section{"CDU", []pcase{
		{"R20", "a verb defined twice, another DEFINE after it", "", "", []string{"SET COMMAND CLI142$DIR:CLI142F1"}, nil},
		{"R21", "a name of 32 characters", "", "", []string{"SET COMMAND CLI142$DIR:CLI142F2"}, nil},
		{"R22", "two P1s", "", "", []string{"SET COMMAND CLI142$DIR:CLI142F3"}, nil},
		{"R23", "a DISALLOW naming no entity", "", "", []string{"SET COMMAND CLI142$DIR:CLI142F4"}, nil},
		{"R24", "a syntax with a verb's name", "S,T", "", []string{"SET COMMAND CLI142$DIR:CLI142F5", "XF5/S/T"}, nil},
		{"R25", "/OBJECT of IMAGE and ROUTINE together", "", "", []string{"SET COMMAND/OBJECT=CLI142$DIR:XF6 CLI142$DIR:CLI142F6"}, nil},
		{"R26", "a listing of more lines than a page", "", "", []string{"SET COMMAND/LISTING=CLI142$LOG:CLI142R2G.LIS CLI142$DIR:CLI142G"},
			[]string{"TYPE CLI142$LOG:CLI142R2G.LIS"}},
		{"R27", "which of the listing's times is which (a file revised now, the listing a minute after)", "", "",
			[]string{
				"COPY CLI142$DIR:CLI142C.CLD CLI142$DIR:CLI142R2C.CLD",
				`WRITE SYS$OUTPUT "REVISED ", F$FILE_ATTRIBUTES("CLI142$DIR:CLI142R2C.CLD", "RDT")`,
				"WAIT 'CLI142_WAIT'",
				`WRITE SYS$OUTPUT "NOW ", F$TIME()`,
				"SET COMMAND/LISTING=CLI142$LOG:CLI142R2C.LIS CLI142$DIR:CLI142R2C",
			},
			[]string{"TYPE CLI142$LOG:CLI142R2C.LIS"}},
	}}

	setcmd := section{"SET COMMAND", []pcase{
		{"R30", "a refused file, then a good one", "$VERB", "", []string{"SET COMMAND/DELETE=QW1", "SET COMMAND CLI142$DIR:CLI142E01,CLI142$DIR:CLI142W1", "QW1"}, nil},
		{"R31", "a missing file, then a good one", "$VERB", "", []string{"SET COMMAND/DELETE=QW2", "SET COMMAND CLI142$DIR:NOSUCHFILE,CLI142$DIR:CLI142W2", "QW2"}, nil},
		{"R32", "/DELETE of a verb abbreviated", "$VERB", "", []string{"SET COMMAND CLI142$DIR:CLI142W1", "SET COMMAND/DELETE=QW", "QW1"}, nil},
		{"R33", "/REPLACE and /OBJECT together", "", "", []string{"SET COMMAND/REPLACE/OBJECT=CLI142$DIR:R33 CLI142$DIR:CLIPTAB"}, nil},
		{"R34", "/LISTING and /DELETE together", "", "", []string{"SET COMMAND/LISTING/DELETE=QW1"}, nil},
		{"R35", "/OBJECT of two files: is the second's verb in the table?", "", "", []string{
			"SET COMMAND/OBJECT=CLI142$DIR:CLIP2TAB CLI142$DIR:CLIPTAB,CLI142$DIR:CLI142O2",
			"LINK/EXECUTABLE=CLI142$DIR:CLIP2 CLI142$DIR:CLIP,CLIQSUB,CLIP2TAB",
		}, nil},
	}}

	parse := section{"DCL_PARSE", []pcase{
		{"R40", "CLIP2: the second file's verb", "$VERB,P1", "", []string{
			"RUN CLI142$DIR:CLIP2",
			"=EXTRA X",
			"=SEND Y",
		}, nil},
		{"R41", "a command string ending in a hyphen (not a prompt's reply)", "$VERB,$LINE,FILESPEC,EDIT", "", []string{
			"RUN CLI142$DIR:CLIP",
			"=SEND X -",
			"=/EDIT",
			"=SEND Z",
		}, nil},
	}}

	return []section{delta, queries, cdu, setcmd, parse}
}

// cli142r2Com is round 2's procedure.
func cli142r2Com() string {
	var b strings.Builder

	b.WriteString(`$ ! CLI142R2.COM - Phase 142's probe, round 2. Written by
$ ! testdata/cli142/gen.go. Run it as SYSTEM, with the exchange volume
$ ! mounted, after round 1 (README.md):
$ !
$ !     @DUA1:[000000]CLI142R2
$ !
$ ! Its log is [CLI142LOG]CLI142R2.LOG. It builds CLIQ and CLIP in
$ ! [CLI142] again, and adds the verbs it uses to the process's table.
$ !
$ IF P1 .EQS. "LOGGED" THEN GOTO BEGIN
$ HERE = F$ENVIRONMENT("PROCEDURE")
$ DEV = F$PARSE(HERE,,,"DEVICE")
$ LOGFILE = DEV + "[CLI142LOG]CLI142R2.LOG"
$ @'HERE'/OUTPUT='LOGFILE' LOGGED
$ WRITE SYS$OUTPUT "CLI142R2 finished; the log is ", LOGFILE
$ EXIT
$ BEGIN:
$ SET NOON
$ SET VERIFY
$ WRITE SYS$OUTPUT "######## ENVIRONMENT"
$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME"), " ", F$GETSYI("NODENAME")
$ ! R27's wait, a minute and more on the VAX; govax's rehearsal makes it
$ ! short (internal/console's TestCli142Round2).
$ IF F$TYPE(CLI142_WAIT) .EQS. "" THEN CLI142_WAIT = "00:01:05"
$ TOP = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")
$ DEFINE CLI142$DIR 'TOP'[CLI142]
$ DEFINE CLI142$LOG 'TOP'[CLI142LOG]
$ SET DEFAULT CLI142$DIR
$ IF F$SEARCH("CLI142$DIR:*.OBJ") .NES. "" THEN DELETE CLI142$DIR:*.OBJ;*
$ IF F$SEARCH("CLI142$DIR:*.EXE") .NES. "" THEN DELETE CLI142$DIR:*.EXE;*
$ IF F$SEARCH("CLI142$DIR:CLI142R2C.CLD") .NES. "" THEN DELETE CLI142$DIR:CLI142R2C.CLD;*
$ IF F$SEARCH("CLI142$LOG:CLI142R2*.LIS") .NES. "" THEN DELETE CLI142$LOG:CLI142R2*.LIS;*
$ !
$ WRITE SYS$OUTPUT "######## BUILD"
$ MACRO CLI142$DIR:CLIQSUB
$ MACRO CLI142$DIR:CLIQ
$ MACRO CLI142$DIR:CLIP
$ LINK/EXECUTABLE=CLI142$DIR:CLIQ CLI142$DIR:CLIQ,CLIQSUB
$ SET COMMAND/OBJECT=CLI142$DIR:CLIPTAB CLI142$DIR:CLIPTAB
$ LINK/EXECUTABLE=CLI142$DIR:CLIP CLI142$DIR:CLIP,CLIQSUB,CLIPTAB
`)

	for _, f := range []string{"CLI142A", "CLI142V", "CLI142E14", "CLI142D2", "CLI142W1", "CLI142W2"} {
		fmt.Fprintf(&b, "$ SET COMMAND CLI142$DIR:%s\n", f)
	}

	for _, s := range round2Sections() {
		write(&b, s)
	}

	b.WriteString(`$ !
$ WRITE SYS$OUTPUT "######## END"
$ SET DEFAULT SYS$LOGIN
$ WRITE SYS$OUTPUT "CLI142R2 FINISHED"
$ EXIT
`)

	return b.String()
}

// cli142r2tCom is round 2's terminal part: what round 1's terminal part
// mistyped (its terminal.log: SEMD for SEND, and *NULLDEF typed at
// *NULL's prompt).
const cli142r2tCom = `$ ! CLI142R2T.COM - Phase 142's probe, round 2's terminal part. Written by
$ ! testdata/cli142/gen.go. Run it as SYSTEM at a terminal, after
$ ! CLI142R2.COM (which builds CLIP):
$ !
$ !     @DUA1:[000000]CLI142R2T
$ !
$ ! Keep everything the terminal shows, from this procedure's list to the
$ ! last command, for testdata/cli142/vax/terminal2.log.
$ !
$ TOP = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")
$ DEFINE CLI142$DIR 'TOP'[CLI142]
$ CLIQ_ITEMS == "$VERB,$LINE,FILESPEC,EDIT"
$ CLIQ_LOCAL == ""
$ TYPE SYS$INPUT
Type each command after its number, and answer each prompt as listed.

 1. RUN CLI142$DIR:CLIP
    a. SEND X -      (a command typed ending in a hyphen): at the
                     continuation prompt, if there is one, /EDIT
    b. *NULLDEF      (no prompt string: CLI$DCL_PARSE's default prompt)
                     at the prompt: SEND Z
    c. *NULLDEF      at the prompt: SEND X -, then at the continuation
                     prompt: /EDIT
    d. press Ctrl/Z  (CLIP ends)

Then type: WRITE SYS$OUTPUT "CLI142R2T FINISHED"
$ EXIT
`
