package console

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
)

// The files a PL/I program and a FORTRAN program share (docs/planning/
// PHASE-129 - PLI record IO and files.md, subtask 9): FORTRAN's FMAKE makes
// an indexed file (an INTEGER primary key and a CHARACTER*8 alternate,
// unformatted fixed-length records of 12 bytes) and a relative file of
// 12-byte formatted records; PL/I's PSHARE reads FORTRAN's records by the
// primary key, by the alternate one (INDEX_NUMBER(1), the first of two
// duplicates in the order written), and by record number, and writes its
// own to each; FORTRAN's FREAD reads PL/I's back. PL/I's FIXED BINARY(31)
// and CHARACTER(8) are FORTRAN's INTEGER and CHARACTER*8, byte for byte.
const (
	shareFMake = `      PROGRAM FMAKE
      INTEGER NUM
      CHARACTER*8 NAME
      OPEN (1, FILE='SHARE.IDX', STATUS='NEW', ORGANIZATION='INDEXED',
     1 ACCESS='KEYED', FORM='UNFORMATTED', RECORDTYPE='FIXED', RECL=3,
     2 KEY=(1:4:INTEGER, 5:12:CHARACTER))
      WRITE (1) 1007, 'BOLT    '
      WRITE (1) 1042, 'WIDGET  '
      WRITE (1) 1015, 'BOLT    '
      CLOSE (1)
      OPEN (2, FILE='SHARE.REL', STATUS='NEW', ORGANIZATION='RELATIVE',
     1 ACCESS='DIRECT', RECL=12, FORM='FORMATTED', MAXREC=9)
      WRITE (2'2, '(A)') 'FROM FORTRAN'
      CLOSE (2)
      END
`
	sharePShare = `PSHARE: PROCEDURE OPTIONS(MAIN);
    DECLARE (IX, REL) FILE RECORD KEYED;
    DECLARE 1 PART, 2 NUM FIXED BINARY(31), 2 NAME CHARACTER(8);
    DECLARE LINE CHARACTER(12);

    OPEN FILE(IX) TITLE('SHARE.IDX') DIRECT UPDATE;
    READ FILE(IX) INTO(PART) KEY(1042);
    PUT SKIP LIST(PART.NUM, PART.NAME);
    READ FILE(IX) INTO(PART) KEY('BOLT') OPTIONS(INDEX_NUMBER(1));
    PUT SKIP LIST(PART.NUM, PART.NAME);
    PART.NAME = 'PLIPART';
    WRITE FILE(IX) FROM(PART) KEYFROM(2000);
    CLOSE FILE(IX);
    OPEN FILE(REL) TITLE('SHARE.REL') DIRECT UPDATE;
    READ FILE(REL) INTO(LINE) KEY(2);
    PUT SKIP LIST(LINE);
    LINE = 'FROM PL/I';
    WRITE FILE(REL) FROM(LINE) KEYFROM(5);
    CLOSE FILE(REL);
END PSHARE;
`
	shareFRead = `      PROGRAM FREAD
      INTEGER NUM
      CHARACTER*8 NAME
      CHARACTER*12 LINE
      OPEN (1, FILE='SHARE.IDX', STATUS='OLD', ORGANIZATION='INDEXED',
     1 ACCESS='KEYED', FORM='UNFORMATTED', RECORDTYPE='FIXED', RECL=3)
      READ (1, KEY=2000, KEYID=0) NUM, NAME
      WRITE (6, '(1X,I5,1X,A)') NUM, NAME
      CLOSE (1)
      OPEN (2, FILE='SHARE.REL', STATUS='OLD', ORGANIZATION='RELATIVE',
     1 ACCESS='DIRECT', RECL=12, FORM='FORMATTED')
      READ (2'5, '(A)') LINE
      WRITE (6, '(1X,A,''|'')') LINE
      CLOSE (2)
      END
`
)

// TestPLIFortranShare runs the three programs in turn on one volume, and
// checks what PSHARE and FREAD print, worked out by hand: PUT LIST's FIXED
// BINARY(31) 14 characters wide, the next item at a tab stop; FORTRAN's
// I5 and A after a blank of carriage control.
func TestPLIFortranShare(t *testing.T) {
	t.Parallel()

	d, c, buf := shareFindConsole(t, false)

	write := func(name, text string) {
		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + name},
			rms.TextRecords, splitSource(text)); err != nil {
			t.Fatal(err)
		}
	}

	// FORTRAN writes MACRO to assemble; PLI writes its object itself.
	build := func(compiler, name string) {
		commands := []string{compiler + " ", "MACRO ", "LINK "}
		if compiler == "PLI" {
			commands = []string{"PLI ", "LINK "}
		}

		for _, command := range commands {
			buf.Reset()
			shareFindRun(t, d, command+name)

			if out := buf.String(); out != "" {
				t.Fatalf("%s%s said:\n%s", command, name, out)
			}
		}
	}

	write("FMAKE.FOR", shareFMake)
	write("PSHARE.PLI", sharePShare)
	write("FREAD.FOR", shareFRead)
	build("FORTRAN", "FMAKE")
	build("PLI", "PSHARE")
	build("FORTRAN", "FREAD")

	status := "  $STATUS == \"%X00000001\"\n"

	if got := shareRun(t, d, buf, "FMAKE"); got != status {
		t.Errorf("FMAKE printed:\n%s", got)
	}

	want := strings.Join([]string{
		"          1042  WIDGET  ",
		"          1007  BOLT    ",
		"FROM FORTRAN",
	}, "\n") + "\n" + status
	if got := shareRun(t, d, buf, "PSHARE"); got != want {
		t.Errorf("PSHARE printed:\n%s\nwant:\n%s", got, want)
	}

	// The 1X in each of FREAD's formats is the record's carriage control,
	// which the terminal takes, not shows: the first line's blank is I5's.
	want = " 2000 PLIPART \nFROM PL/I   |\n" + status
	if got := shareRun(t, d, buf, "FREAD"); got != want {
		t.Errorf("FREAD printed:\n%s\nwant:\n%s", got, want)
	}
}
