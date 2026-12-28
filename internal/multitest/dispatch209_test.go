package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestDispatchRuined209: what a program can do to the condition
// dispatcher's own state, which is on the program's stack and so the
// program's to ruin (docs/planning/PHASE-209 - a process's failure.md,
// subtask 3). Each program here reached one of the dispatcher's returns
// written for what couldn't happen, a Go error. Since subtask 2 such an
// error ends only the image, with SS$_BUGCHECK and a report to the
// operator; each of these now gets the answer VMS's own dispatcher would
// give, an access violation, and the operator hears nothing:
//
//   - XCOUNT: a handler stores -1 in the signal array's count and
//     resignals. The catch-all read the array by its count: four billion
//     longwords.
//   - XCOUNT0: the same with a count of 0, an array with no condition in
//     it.
//   - XPROT: a handler makes the page that holds the condition's arrays
//     no-access ($SETPRT) and says "continue".
//   - XJSIG: a jump into LIB$SIGNAL past its entry mask, with FP 0: no
//     call frame to find the caller by.
//   - XEST: LIB$ESTABLISH called with FP 4, so the frame it is to store
//     the handler in can't be written.
//   - XAST: an AST comes due with the stack pointer at 4, where its
//     frame can't be pushed.
//   - XUNW: a handler asks $UNWIND for a thousand frames, of a chain
//     whose third saved FP is 4.
//
// What VMS reports in each case hasn't been probed; that it is the
// program's own condition, and nobody else's business, is VMS's rule
// throughout (testdata/cond209). VMS reports an AST that can't be
// delivered as SS$_ASTFLT (the Internals book's Table 4-2), where
// govax's XAST ends with the access violation.
func TestDispatchRuined209(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	// divide is a routine's divide by zero under the handler H.
	divide := []string{
		"\tMOVAB\tH,(FP)",
		"\tCLRL\tR1",
		"\tDIVL3\tR1,#1,R0",
		"\tRET",
		"\t.ENTRY\tH,^M<R2>",
	}

	security1Program(s, "XCOUNT", nil, append(divide,
		"\tMOVL\t4(AP),R0",
		"\tMNEGL\t#1,(R0)",
		"\tCLRL\tR0")...)

	security1Program(s, "XCOUNT0", nil, append(divide,
		"\tMOVL\t4(AP),R0",
		"\tCLRL\t(R0)",
		"\tCLRL\tR0")...)

	// The stack pointer is put 48 bytes above a page's start: the
	// condition's arrays are 48 bytes (an argument list of three
	// longwords, a mechanism array of five, a signal array of four), so
	// they fill the page's first bytes and the handler's own frame is in
	// the page below, which stays as it is.
	security1Program(s, "XPROT", []string{"RANGE:\t.LONG\t0,0"}, append([]string{
		"\tBICL3\t#^X1FF,SP,R2",
		"\tSUBL2\t#<512-48>,R2",
		"\tMOVL\tR2,SP"}, append(divide,
		"\tMOVL\t4(AP),R0",
		"\tBICL3\t#^X1FF,R0,RANGE",
		"\tADDL3\t#511,RANGE,RANGE+4",
		"\tCLRQ\t-(SP)", // prvprt, prot (PRT$C_NA)
		"\tCLRQ\t-(SP)", // acmode, retadr
		"\tPUSHAL\tRANGE",
		"\tCALLS\t#5,G^SYS$SETPRT",
		"\tMOVL\t#1,R0")...)...)

	security1Program(s, "XJSIG", nil,
		"\tCLRL\tFP",
		"\tJMP\tG^LIB$SIGNAL+2")

	security1Program(s, "XEST", nil,
		"\tMOVL\t#4,FP",
		"\tPUSHAB\tSTART",
		"\tCALLS\t#1,G^LIB$ESTABLISH")

	security1Program(s, "XAST", []string{"DELTA:\t.LONG\t-1000000,-1"},
		"\tCLRL\t-(SP)",
		"\tPUSHAB\tAST",
		"\tPUSHAQ\tDELTA",
		"\tCLRL\t-(SP)",
		"\tCALLS\t#4,G^SYS$SETIMR",
		"\tMOVL\t#4,SP",
		"10$:\tBRB\t10$",
		"\t.ENTRY\tAST,^M<R2>")

	security1Program(s, "XUNW", []string{"DEPTH:\t.LONG\t1000"},
		"\tMOVAB\tH,(FP)",
		"\tMOVL\t#4,12(FP)",
		"\tCALLS\t#0,INNER",
		"\tRET",
		"\t.ENTRY\tINNER,^M<R2>",
		"\tCLRL\tR1",
		"\tDIVL3\tR1,#1,R0",
		"\tRET",
		"\t.ENTRY\tH,^M<R2>",
		"\tCLRL\t-(SP)",
		"\tPUSHAL\tDEPTH",
		"\tCALLS\t#2,G^SYS$UNWIND",
		"\tCLRL\tR0")

	programs := []string{"XCOUNT", "XCOUNT0", "XPROT", "XJSIG", "XEST", "XAST", "XUNW"}

	got, op, out := security1Sessions(t, s, programs)

	for _, text := range []string{got, op, out} {
		for _, bad := range []string{"HALT", "BUGCHECK", "PROCFAIL", "rtl:", "X000002A4"} {
			if strings.Contains(text, bad) {
				t.Errorf("%q is shown:\n%s", bad, text)
			}
		}
	}

	// Every one ends with a condition of its own as its status, its
	// message shown once or not at all, and DCL goes on: an access
	// violation, but for XUNW, whose unwind can't be carried out, so its
	// handler's answer is to resignal the divide by zero.
	for _, p := range programs {
		_, after, _ := strings.Cut(got, "$ RUN "+p+"\n")
		run, rest, _ := strings.Cut(after, "$ SHOW SYMBOL $STATUS\n")
		status, _, _ := strings.Cut(rest, "\n")

		want, message := "%X1000000C", "%SYSTEM-F-ACCVIO"
		if p == "XUNW" {
			want, message = "%X10000484", "%SYSTEM-F-INTDIV"
		}

		if !strings.Contains(status, want) || strings.Count(run, "%SYSTEM-F-") != strings.Count(run, message) ||
			strings.Count(run, message) > 1 {
			t.Errorf("RUN %s wrote:\n%s\nand left%s; want %s once at most and %s", p, run, status, message, want)
		}
	}

	if !strings.Contains(got, "logged out at") {
		t.Errorf("ALICE didn't log out:\n%s", got)
	}

	if t.Failed() {
		t.Logf("ALICE's session:\n%s", got)
	}
}
