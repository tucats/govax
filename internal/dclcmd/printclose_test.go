package dclcmd_test

import (
	"slices"
	"strings"
	"testing"
)

// TestPrintOnClose: a program's $CLOSE with FAB$V_SPL prints the file on
// SYS$PRINT, and with FAB$V_DLT the file goes once printed (RMS's
// fop.go; Phase 161's close-out). PL/I's SPOOL and FDL's PRINT_ON_CLOSE
// ask for the same. (This LPA0: prints upper case only.)
func TestPrintOnClose(t *testing.T) {
	t.Parallel()

	s, c, _ := printSystem(t)
	s.Quietly("STOP/QUEUE/NEXT PQ", "DELETE/QUEUE PQ", "INITIALIZE/QUEUE/ON=LPA0:/START SYS$PRINT")

	s.WriteText("[000000]SPL161.MAR",
		"	.TITLE	SPL161",
		"	$FABDEF",
		"	$RABDEF",
		"OUTFAB:	$FAB	FNM=<SPOOLED.LIS>,FAC=PUT,FOP=<SPL,DLT>,RAT=CR,RFM=VAR",
		"OUTRAB:	$RAB	FAB=OUTFAB,RBF=LINE,RSZ=LINELEN",
		"LINE:	.ASCII	/Printed when closed/",
		"LINELEN = .-LINE",
		"	.ENTRY	START, ^M<>",
		"	$CREATE	FAB=OUTFAB",
		"	BLBC	R0, 9$",
		"	$CONNECT RAB=OUTRAB",
		"	BLBC	R0, 9$",
		"	$PUT	RAB=OUTRAB",
		"	BLBC	R0, 9$",
		"	$CLOSE	FAB=OUTFAB",
		"9$:	RET",
		"	.END	START")

	for _, line := range []string{"MACRO/NOLIST SPL161", "LINK/NOMAP SPL161", "RUN SPL161"} {
		if got := s.Run(line); got != "" {
			t.Fatalf("%s: %q", line, got)
		}
	}

	for range 50 {
		if slices.Contains(c.files(), "SYS_PRINT-SPOOLED.LIS") {
			break
		}

		s.Run("WAIT 0:0:0.10")
	}

	c.mu.Lock()
	got := slices.Clone(c.printed)
	c.mu.Unlock()

	if len(got) != 1 || got[0].name != "SYS_PRINT-SPOOLED.LIS" || !strings.Contains(got[0].text, "PRINTED WHEN CLOSED") {
		t.Fatalf("printed %+v", got)
	}

	// Printed, it is deleted (DLT).
	for range 50 {
		if strings.Contains(s.Run("DIRECTORY SPOOLED.LIS"), "NOFILES") {
			return
		}

		s.Run("WAIT 0:0:0.10")
	}

	t.Errorf("SPOOLED.LIS is still there:\n%s", s.Run("DIRECTORY SPOOLED.LIS"))
}
