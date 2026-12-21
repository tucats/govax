package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// tapeLanguageSystem is a system with a labeled reel in MUA0:,
// initialized RMS003 and mounted, and SYS$SYSDEVICE:[LANG] the default
// directory, for the compilers' programs on a tape (Phase 200's subtask
// 10).
func tapeLanguageSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := consoletest.NewSystem(t, nil)
	initializedReel(t, s, "MUA0", "RMS003", "")

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[LANG]", "SET DEFAULT SYS$SYSDEVICE:[LANG]")

	if got := s.Run("MOUNT/NOASSIST MUA0: RMS003"); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT\n%s", got)
	}

	return s
}

// TestTapeFortran: a FORTRAN program writes a sequential file on a tape,
// formatted, reads it back, and appends to it, through FTNRTL and RMS.
func TestTapeFortran(t *testing.T) {
	t.Parallel()

	s := tapeLanguageSystem(t)

	s.WriteText("[LANG]TF.FOR",
		"      PROGRAM TF",
		"      CHARACTER*40 LINE",
		"      INTEGER I, N",
		"      OPEN (UNIT=1, FILE='MUA0:TF.DAT', STATUS='NEW')",
		"      DO 10 I = 1, 3",
		"         WRITE (1, '(1X,A,I2)') 'RECORD', I",
		"   10 CONTINUE",
		"      CLOSE (UNIT=1)",
		"      OPEN (UNIT=1, FILE='MUA0:TF.DAT', STATUS='OLD', READONLY)",
		"      N = 0",
		"   20 READ (1, '(A)', END=30) LINE",
		"      N = N + 1",
		"      TYPE *, LINE(2:9)",
		"      GO TO 20",
		"   30 CLOSE (UNIT=1)",
		"      TYPE *, 'READ', N",
		"      OPEN (UNIT=1, FILE='MUA0:TF.DAT', STATUS='OLD', ACCESS='APPEND')",
		"      WRITE (1, '(1X,A)') 'APPENDED'",
		"      CLOSE (UNIT=1)",
		"      END")

	for _, cmd := range []string{"FORTRAN TF", "LINK TF"} {
		if got := s.Run(cmd); got != "" {
			t.Fatalf("%s\n%s", cmd, got)
		}
	}

	// List-directed output's leading blank is its carriage control,
	// not shown at a terminal.
	got := s.Run("RUN TF")
	if want := "RECORD 1\nRECORD 2\nRECORD 3\nREAD           3\n"; got != want {
		t.Errorf("RUN TF\n%s\nwant\n%s", got, want)
	}

	if got, want := s.Run("TYPE MUA0:TF.DAT"), "RECORD 1\nRECORD 2\nRECORD 3\nAPPENDED\n"; got != want {
		t.Errorf("TYPE MUA0:TF.DAT\n%s\nwant\n%s", got, want)
	}

	// The file is FORTRAN's: variable-length records, FORTRAN carriage
	// control, which HDR2 gives as 'A'.
	if full := s.Run("DIRECTORY/FULL MUA0:TF.DAT"); !strings.Contains(full, "Variable length") || !strings.Contains(full, "Fortran carriage control") {
		t.Errorf("DIRECTORY/FULL MUA0:TF.DAT\n%s", full)
	}
}

// TestTapePLI: a PL/I program writes a file on a tape with RECORD and
// STREAM output, reads both back, and appends to one, through PLIGRTL
// and RMS; NEXT_VOLUME in the file's last section is ERROR, RMS$_EOF,
// and ENVIRONMENT(BLOCK_SIZE) sets the file's block size.
func TestTapePLI(t *testing.T) {
	t.Parallel()

	s := tapeLanguageSystem(t)

	s.WriteText("[LANG]TP.PLI",
		"TP: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE SQ FILE RECORD;",
		"    DECLARE ST FILE STREAM;",
		"    DECLARE LINE CHARACTER(20) VARYING;",
		"    DECLARE (I, N) FIXED BINARY(31);",
		"    DECLARE EOF BIT(1) ALIGNED;",
		"    DECLARE RMS$_EOF GLOBALREF FIXED BINARY(31) VALUE;",
		"",
		"    OPEN FILE(SQ) TITLE('MUA0:TP.DAT') OUTPUT;",
		"    DO I = 1 TO 3;",
		"        LINE = 'RECORD ' || TRIM(CHARACTER(I));",
		"        WRITE FILE(SQ) FROM(LINE);",
		"    END;",
		"    CLOSE FILE(SQ);",
		"",
		"    OPEN FILE(SQ) TITLE('MUA0:TP.DAT') INPUT;",
		"    EOF = '0'B;",
		"    ON ENDFILE(SQ) EOF = '1'B;",
		"    N = 0;",
		"    READ FILE(SQ) INTO(LINE);",
		"    DO WHILE(^EOF);",
		"        N = N + 1;",
		"        PUT EDIT(LINE) (A);",
		"        PUT SKIP;",
		"        READ FILE(SQ) INTO(LINE);",
		"    END;",
		"    BEGIN;",
		"        ON ERROR BEGIN;",
		"            PUT EDIT('NEXT_VOLUME ', ONCODE() = RMS$_EOF) (A, B(1));",
		"            PUT SKIP;",
		"            GOTO NV;",
		"        END;",
		"        CALL NEXT_VOLUME(SQ);",
		"NV: ;",
		"    END;",
		"    CLOSE FILE(SQ);",
		"    PUT EDIT('READ ', N) (A, F(1));",
		"    PUT SKIP;",
		"",
		"    OPEN FILE(SQ) TITLE('MUA0:TP.DAT') OUTPUT ENV(APPEND);",
		"    LINE = 'APPENDED';",
		"    WRITE FILE(SQ) FROM(LINE);",
		"    CLOSE FILE(SQ);",
		"",
		"    OPEN FILE(SQ) TITLE('MUA0:TB.DAT') OUTPUT ENV(BLOCK_SIZE(1024));",
		"    DO I = 1 TO 100;",
		"        LINE = 'RECORD ' || TRIM(CHARACTER(I));",
		"        WRITE FILE(SQ) FROM(LINE);",
		"    END;",
		"    CLOSE FILE(SQ);",
		"",
		"    OPEN FILE(ST) TITLE('MUA0:TS.TXT') OUTPUT;",
		"    PUT FILE(ST) EDIT('STREAM ONE') (A);",
		"    PUT FILE(ST) SKIP EDIT('STREAM TWO') (A);",
		"    CLOSE FILE(ST);",
		"END TP;")

	for _, cmd := range []string{"PLI TP", "LINK TP"} {
		if got := s.Run(cmd); got != "" {
			t.Fatalf("%s\n%s", cmd, got)
		}
	}

	if got, want := s.Run("RUN TP"), "RECORD 1\nRECORD 2\nRECORD 3\nNEXT_VOLUME 1\nREAD 3\n"; got != want {
		t.Errorf("RUN TP\n%q\nwant\n%q", got, want)
	}

	if got, want := s.Run("TYPE MUA0:TP.DAT"), "RECORD 1\nRECORD 2\nRECORD 3\nAPPENDED\n"; got != want {
		t.Errorf("TYPE MUA0:TP.DAT\n%s\nwant\n%s", got, want)
	}

	if got, want := s.Run("TYPE MUA0:TS.TXT"), "STREAM ONE\nSTREAM TWO\n"; got != want {
		t.Errorf("TYPE MUA0:TS.TXT\n%s\nwant\n%s", got, want)
	}

	// ENVIRONMENT(BLOCK_SIZE(1024)) is the file's FAB$W_BLS: its 100
	// records, some 1,400 bytes, take two blocks of 1024, not one of
	// the mount's 2048.
	if got := s.Run("DIRECTORY/SIZE MUA0:TB.DAT"); !strings.Contains(got, "TB.DAT;1                   2\n") {
		t.Errorf("DIRECTORY/SIZE MUA0:TB.DAT\n%s", got)
	}
}
