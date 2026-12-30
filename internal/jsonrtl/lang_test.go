package jsonrtl_test

import (
	"strings"
	"testing"
)

// The tests here call the library from FORTRAN and from PL/I, each
// program with nothing but its language's definition module: FORSYSDEF's
// $JSONDEF, and PLIGSYSDEF's $JSONDEF and a module for each routine.
// They are tests of the calling conventions (docs/planning/PHASE-213 -
// JSON library.md, S.3): what each compiler passes for a string, a
// number, and an argument left out, and that the library reads and
// writes it. Each program calls every routine and prints what it read,
// and the lines expected were worked by hand from the document.

// document is the JSON that both programs parse, a line a record, as the
// file DOC.JSON. The programs also parse its first line as a text.
var document = []string{
	`{"name": "VAX-11/780", "year": 1977, "mips": 1.0,`,
	` "vms": true, "retired": null,`,
	` "disks": ["RP06", "RM03", "RK07"],`,
	` "big": 12345678901, "caf\u00e9": "\u00e9"}`,
}

// compileAndRun compiles source with command, links it, runs it, and
// returns its lines. The compiler and LINK must print nothing.
func compileAndRun(t *testing.T, command, name, file string, source ...string) []string {
	t.Helper()

	s := newSystem(t)
	s.WriteText("[TEST]DOC.JSON", document...)
	s.WriteText("[TEST]BAD.JSON", `{"a": 1,`, ` "b": }`)
	s.WriteText("[TEST]"+file, source...)

	for _, line := range []string{command + " " + name, "LINK " + name} {
		if out := s.Run(line); out != "" {
			t.Fatalf("%s printed:\n%s", line, out)
		}
	}

	return strings.Split(strings.TrimSuffix(s.Run("RUN "+name), "\n"), "\n")
}

// TestFortran is a Fortran 90 program. FORTRAN passes a CHARACTER value
// by a descriptor of class S and everything else by reference, so a
// string comes back in a fixed-length variable, filled with blanks, and
// the length argument says how much of it is the string. A LOGICAL
// variable takes JSON$BOOLEAN's 1 or 0 as it is. An optional argument is
// left out by ending the list early. (Each format starts with 1X: the
// first character of a printed line is its carriage control.)
func TestFortran(t *testing.T) {
	t.Parallel()

	got := compileAndRun(t, "FORTRAN", "JF", "JF.F90",
		`program jf`,
		`  implicit none`,
		`  include '($JSONDEF)'`,
		`  include '($LIBDEF)'`,
		`  integer :: sts, doc, item, elem, kind, n, i, length, line, column`,
		`  logical :: flag`,
		`  real(kind=8) :: x`,
		`  character(len=20) :: text`,
		`  character(len=4) :: short`,
		``,
		`  ! A text with an error: the position of the first wrong character.`,
		`  sts = json$parse('[1, 2,, 3]', doc, n)`,
		`  if (sts == json$_syntax) print '(1x,a,i0,a,i0)', 'syntax error at ', n, ', item ', doc`,
		``,
		`  ! A file with an error: the line and the column.`,
		`  sts = json$parse_file('BAD', doc, line, column)`,
		`  if (sts == json$_syntax) print '(1x,a,i0,a,i0)', 'line ', line, ' column ', column`,
		``,
		`  sts = json$parse_file('DOC.JSON', doc)`,
		`  if (iand(sts, 1) == 0) call lib$stop(%val(sts))`,
		`  sts = json$type(doc, kind)`,
		`  sts = json$count(doc, n)`,
		`  print '(1x,a,i0,a,i0)', 'type ', kind, ' count ', n`,
		``,
		`  ! Every member: its key, its type, and its value by its type.`,
		`  do i = 1, n`,
		`    sts = json$key(doc, i, text, length)`,
		`    sts = json$element(doc, i, item)`,
		`    sts = json$type(item, kind)`,
		`    select case (kind)`,
		`    case (json$k_string)`,
		`      sts = json$string(item, text(length+2:), line)`,
		`      print '(1x,3a)', 'string  [', text(:length+1+line), ']'`,
		`    case (json$k_integer)`,
		`      sts = json$integer(item, column)`,
		`      print '(1x,3a,i0)', 'integer [', text(:length), '] ', column`,
		`    case (json$k_real)`,
		`      sts = json$real(item, x)`,
		`      print '(1x,3a,f14.1)', 'real    [', text(:length), '] ', x`,
		`    case (json$k_boolean)`,
		`      sts = json$boolean(item, flag)`,
		`      print '(1x,3a,l1)', 'boolean [', text(:length), '] ', flag`,
		`    case (json$k_null)`,
		`      print '(1x,3a)', 'null    [', text(:length), ']'`,
		`    case (json$k_array)`,
		`      sts = json$count(item, column)`,
		`      print '(1x,3a,i0)', 'array   [', text(:length), '] ', column`,
		`    end select`,
		`  end do`,
		``,
		`  ! A member by its key, and an element by its index. One variable`,
		`  ! serves as the item and the element.`,
		`  sts = json$member(doc, 'disks', item)`,
		`  sts = json$element(item, 3, item)`,
		`  sts = json$string(item, text)`,
		`  print '(1x,3a)', 'disks(3) [', text, ']'`,
		``,
		`  ! A string too long for its variable, and the status that says so.`,
		`  sts = json$member(doc, 'name', item)`,
		`  sts = json$string(item, short, length)`,
		`  print '(1x,3a,i0,a,l1)', 'short [', short, '] of ', length, ' truncated ', sts == lib$_strtru`,
		``,
		`  ! An integer as a real, and a number's own text.`,
		`  sts = json$member(doc, 'year', item)`,
		`  sts = json$real(item, x)`,
		`  sts = json$string(item, text, length)`,
		`  print '(1x,a,f6.1,3a)', 'year ', x, ' [', text(:length), ']'`,
		``,
		`  ! What is not there, and what is not of the type.`,
		`  sts = json$member(doc, 'nothing', elem)`,
		`  print '(1x,a,l1,a,i0)', 'no member ', sts == json$_nomember, ' element ', elem`,
		`  sts = json$member(doc, 'name    ', elem)`,
		`  print '(1x,a,l1)', 'blanks are part of a key ', sts == json$_nomember`,
		`  sts = json$boolean(item, flag)`,
		`  print '(1x,a,l1)', 'wrong type ', sts == json$_wrongtype`,
		`  sts = json$element(doc, 9, elem)`,
		`  print '(1x,a,l1)', 'bad index ', sts == json$_badindex`,
		``,
		`  sts = json$free(doc)`,
		`  print '(1x,a,l1,a,i0)', 'freed ', sts == 1, ' item ', doc`,
		`  sts = json$type(item, kind)`,
		`  print '(1x,a,l1,a,i0)', 'invalid ', sts == json$_invitem, ' type ', kind`,
		`end program jf`)

	compareLines(t, got, []string{
		"syntax error at 7, item 0",
		"line 2 column 7",
		"type 5 count 8",
		"string  [name VAX-11/780]",
		"integer [year] 1977",
		"real    [mips]            1.0",
		"boolean [vms] T",
		"null    [retired]",
		"array   [disks] 3",
		"real    [big]  12345678901.0",
		"string  [caf\xc3\xa9 \xc3\xa9]",
		"disks(3) [RK07                ]",
		"short [VAX-] of 10 truncated T",
		"year 1977.0 [1977]",
		"no member T element 0",
		"blanks are part of a key T",
		"wrong type T",
		"bad index T",
		"freed T item 0",
		"invalid T type 0",
	})
}

// TestPLI is the same program in PL/I. A string that a routine writes is
// a VARYING variable, whose length the routine sets. A key or a text is
// a constant, a fixed-length string, or a VARYING variable in
// parentheses. An optional argument is left out by ending the list
// early.
func TestPLI(t *testing.T) {
	t.Parallel()

	got := compileAndRun(t, "PLI", "JP", "JP.PLI",
		`JP: PROCEDURE OPTIONS(MAIN);`,
		`%INCLUDE $JSONDEF;`,
		`%INCLUDE $LIBDEF;`,
		`%INCLUDE JSON$PARSE; %INCLUDE JSON$PARSE_FILE; %INCLUDE JSON$FREE; %INCLUDE JSON$TYPE;`,
		`%INCLUDE JSON$INTEGER; %INCLUDE JSON$REAL; %INCLUDE JSON$BOOLEAN; %INCLUDE JSON$STRING;`,
		`%INCLUDE JSON$COUNT; %INCLUDE JSON$ELEMENT; %INCLUDE JSON$KEY; %INCLUDE JSON$MEMBER;`,
		`DECLARE (STS, DOC, ITEM, ELEM, KIND, N, I, LENGTH, LINE, COLUMN, FLAG) FIXED BINARY(31);`,
		`DECLARE X FLOAT BINARY(53);`,
		`DECLARE (KEY, TEXT) CHARACTER(20) VARYING, SHORT CHARACTER(4) VARYING;`,
		`DECLARE YESNO(0:1) CHARACTER(1) STATIC INITIAL('F', 'T');`,
		`T: PROCEDURE(B) RETURNS(CHARACTER(1));`,
		`    DECLARE B BIT(1);`,
		`    IF B THEN RETURN('T'); ELSE RETURN('F');`,
		`END T;`,
		``,
		`/* A text with an error: the position of the first wrong character. */`,
		`STS = JSON$PARSE('[1, 2,, 3]', DOC, N);`,
		`IF STS = JSON$_SYNTAX THEN`,
		`    PUT SKIP EDIT('syntax error at ', N, ', item ', DOC) (A, F(1), A, F(1));`,
		``,
		`/* A file with an error: the line and the column. */`,
		`STS = JSON$PARSE_FILE('BAD', DOC, LINE, COLUMN);`,
		`IF STS = JSON$_SYNTAX THEN`,
		`    PUT SKIP EDIT('line ', LINE, ' column ', COLUMN) (A, F(1), A, F(1));`,
		``,
		`STS = JSON$PARSE_FILE('DOC.JSON', DOC);`,
		`IF STS ^= 1 THEN STOP;`,
		`STS = JSON$TYPE(DOC, KIND);`,
		`STS = JSON$COUNT(DOC, N);`,
		`PUT SKIP EDIT('type ', KIND, ' count ', N) (A, F(1), A, F(1));`,
		``,
		`/* Every member: its key, its type, and its value by its type. */`,
		`DO I = 1 TO N;`,
		`    STS = JSON$KEY(DOC, I, KEY);`,
		`    STS = JSON$ELEMENT(DOC, I, ITEM);`,
		`    STS = JSON$TYPE(ITEM, KIND);`,
		`    SELECT (KIND);`,
		`    WHEN (JSON$K_STRING) DO;`,
		`        STS = JSON$STRING(ITEM, TEXT);`,
		`        PUT SKIP EDIT('string  [', KEY, ' ', TEXT, ']') (A);`,
		`    END;`,
		`    WHEN (JSON$K_INTEGER) DO;`,
		`        STS = JSON$INTEGER(ITEM, COLUMN);`,
		`        PUT SKIP EDIT('integer [', KEY, '] ', COLUMN) (A, A, A, F(4));`,
		`    END;`,
		`    WHEN (JSON$K_REAL) DO;`,
		`        STS = JSON$REAL(ITEM, X);`,
		`        PUT SKIP EDIT('real    [', KEY, '] ', X) (A, A, A, F(14,1));`,
		`    END;`,
		`    WHEN (JSON$K_BOOLEAN) DO;`,
		`        STS = JSON$BOOLEAN(ITEM, FLAG);`,
		`        PUT SKIP EDIT('boolean [', KEY, '] ', YESNO(FLAG)) (A);`,
		`    END;`,
		`    WHEN (JSON$K_NULL)`,
		`        PUT SKIP EDIT('null    [', KEY, ']') (A);`,
		`    WHEN (JSON$K_ARRAY) DO;`,
		`        STS = JSON$COUNT(ITEM, COLUMN);`,
		`        PUT SKIP EDIT('array   [', KEY, '] ', COLUMN) (A, A, A, F(1));`,
		`    END;`,
		`    OTHERWISE;`,
		`    END;`,
		`END;`,
		``,
		`/* A member by its key, and an element by its index. One variable`,
		`   serves as the item and the element. The key is a VARYING variable`,
		`   in parentheses: its value is passed, as a constant's is. */`,
		`KEY = 'disks';`,
		`STS = JSON$MEMBER(DOC, (KEY), ITEM);`,
		`STS = JSON$ELEMENT(ITEM, 3, ITEM);`,
		`STS = JSON$STRING(ITEM, TEXT);`,
		`PUT SKIP EDIT('disks(3) [', TEXT, ']') (A);`,
		``,
		`/* A string too long for its variable, and the status that says so. */`,
		`STS = JSON$MEMBER(DOC, 'name', ITEM);`,
		`STS = JSON$STRING(ITEM, SHORT, LENGTH);`,
		`PUT SKIP EDIT('short [', SHORT, '] of ', LENGTH, ' truncated ', T(STS = LIB$_STRTRU))`,
		`    (A, A, A, F(2), A, A);`,
		``,
		`/* An integer as a real, and a number's own text. */`,
		`STS = JSON$MEMBER(DOC, 'year', ITEM);`,
		`STS = JSON$REAL(ITEM, X);`,
		`STS = JSON$STRING(ITEM, TEXT, LENGTH);`,
		`PUT SKIP EDIT('year ', X, ' [', TEXT, ']') (A, F(6,1), A, A, A);`,
		``,
		`/* What is not there, and what is not of the type. */`,
		`STS = JSON$MEMBER(DOC, 'nothing', ELEM);`,
		`PUT SKIP EDIT('no member ', T(STS = JSON$_NOMEMBER), ' element ', ELEM) (A, A, A, F(1));`,
		`STS = JSON$MEMBER(DOC, 'name    ', ELEM);`,
		`PUT SKIP EDIT('blanks are part of a key ', T(STS = JSON$_NOMEMBER)) (A);`,
		`STS = JSON$BOOLEAN(ITEM, FLAG);`,
		`PUT SKIP EDIT('wrong type ', T(STS = JSON$_WRONGTYPE)) (A);`,
		`STS = JSON$ELEMENT(DOC, 9, ELEM);`,
		`PUT SKIP EDIT('bad index ', T(STS = JSON$_BADINDEX)) (A);`,
		``,
		`STS = JSON$FREE(DOC);`,
		`PUT SKIP EDIT('freed ', T(STS = 1), ' item ', DOC) (A, A, A, F(1));`,
		`STS = JSON$TYPE(ITEM, KIND);`,
		`PUT SKIP EDIT('invalid ', T(STS = JSON$_INVITEM), ' type ', KIND) (A, A, A, F(1));`,
		`END JP;`)

	compareLines(t, got, []string{
		"syntax error at 7, item 0",
		"line 2 column 7",
		"type 5 count 8",
		"string  [name VAX-11/780]",
		"integer [year] 1977",
		"real    [mips]            1.0",
		"boolean [vms] T",
		"null    [retired]",
		"array   [disks] 3",
		"real    [big]  12345678901.0",
		"string  [caf\xc3\xa9 \xc3\xa9]",
		"disks(3) [RK07]",
		"short [VAX-] of 10 truncated T",
		"year 1977.0 [1977]",
		"no member T element 0",
		"blanks are part of a key T",
		"wrong type T",
		"bad index T",
		"freed T item 0",
		"invalid T type 0",
	})
}
