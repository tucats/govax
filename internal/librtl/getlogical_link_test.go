package librtl_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestLibGetLogicalLinks: a program calling LIB$GET_LOGICAL, govax's own
// LIBRTL entry past 7.3's vector (docs/planning/PHASE-158, D.10), links
// against LIBRTL as it would against any other entry, and runs: the
// routine gives the second string of a search list and its highest index.
func TestLibGetLogicalLinks(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[GL]", "SET DEFAULT SYS$SYSDEVICE:[GL]")

	s.WriteText("[GL]GETLOG.MAR",
		"	.TITLE	GETLOG",
		"	.PSECT	DATA,NOEXE,WRT",
		"NAME:	.ASCID	\"GL_LIST\"",
		"BUF:	.BLKB	32",
		"OUT:	.LONG	32",
		"	.ADDRESS BUF",
		"LEN:	.LONG	0",
		"MAXI:	.LONG	0",
		"IDX:	.LONG	1",
		"LINE:	.LONG	0",
		"	.ADDRESS BUF",
		"FAO:	.ASCID	\"!AS (highest index !UL)\"",
		"TEXT:	.BLKB	64",
		"TDESC:	.LONG	64",
		"	.ADDRESS TEXT",
		"	.PSECT	CODE,NOWRT,EXE",
		"	.ENTRY	GETLOG,^M<>",
		"	PUSHAL	IDX",
		"	PUSHAL	MAXI",
		"	CLRL	-(SP)",
		"	PUSHAW	LEN",
		"	PUSHAQ	OUT",
		"	PUSHAQ	NAME",
		"	CALLS	#6,G^LIB$GET_LOGICAL",
		"	BLBC	R0,9$",
		"	MOVW	LEN,LINE",
		"	$FAO_S	CTRSTR=FAO,OUTLEN=TDESC,OUTBUF=TDESC,P1=#LINE,P2=MAXI",
		"	PUSHAQ	TDESC",
		"	CALLS	#1,G^LIB$PUT_OUTPUT",
		"9$:	RET",
		"	.END	GETLOG",
	)

	s.Quietly("DEFINE GL_LIST FIRST,SECOND_ONE", "MACRO/NOLIST GETLOG", "LINK/NOMAP GETLOG")

	if got := strings.TrimSpace(s.Run("RUN GETLOG")); got != "SECOND_ONE (highest index 1)" {
		t.Errorf("RUN GETLOG: %q", got)
	}
}
