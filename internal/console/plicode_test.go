package console

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// The PL/I code generator's code, run (docs/planning/PHASE-120 - PLI first
// light.md, subtask 7). Until GOVAX$PLIRTL can write (subtask 8) a program
// can't print, so this one checks itself: each wrong answer divides by
// zero, which ends the image with %SYSTEM-F-INTDIV, and a run with every
// answer right says nothing and leaves $STATUS SS$_NORMAL. It uses no
// GOVAX$PLIRTL entry, so it links against nothing.

// pliDeepTerms and pliDeepLevels make an expression needing seven registers
// by Sethi and Ullman's count, one more than the code generator's R0 to R5:
// a balanced tree of 2^7 leaves, which it must compute partly into spill
// slots.
const pliDeepLevels = 7

// pliDeep is the deep expression's text and its value, I and J being 7 and
// 3: at the bottom, products and differences of I and J; above them, sums
// and differences in turn.
func pliDeep() (string, int32) {
	type node struct {
		text  string
		value int32
	}

	var level []node

	for k := range 1 << (pliDeepLevels - 1) {
		if k%2 == 0 {
			level = append(level, node{"I*J", 21})
		} else {
			level = append(level, node{"(I-J)", 4})
		}
	}

	for depth := 0; len(level) > 1; depth++ {
		var up []node

		for k := 0; k < len(level); k += 2 {
			a, b := level[k], level[k+1]

			if (k/2+depth)%2 == 0 {
				up = append(up, node{"(" + a.text + "+" + b.text + ")", a.value + b.value})
			} else {
				up = append(up, node{"(" + a.text + "-" + b.text + ")", a.value - b.value})
			}
		}

		level = up
	}

	return level[0].text, level[0].value
}

// pliCheckProgram is the program, its checks numbered in comments.
func pliCheckProgram() string {
	deep, value := pliDeep()

	// The deep expression on lines of at most 60 characters, broken
	// between operators' operands where a ( starts.
	var lines []string

	for len(deep) > 60 {
		cut := strings.LastIndex(deep[:60], "(")
		if cut <= 0 {
			cut = 60
		}

		lines = append(lines, deep[:cut])
		deep = deep[cut:]
	}

	lines = append(lines, deep)

	return `CHECKS: PROCEDURE OPTIONS(MAIN);
    DECLARE (I, J, K, N, ZERO, BAD) FIXED BINARY(31);
    DECLARE H FIXED BINARY(15), B FIXED BINARY(7) INITIAL(-5);
    DECLARE S CHARACTER(6), T CHARACTER(3) INITIAL('XYZ');
    ZERO = 0;

    /* 1: precedence, and division truncating toward zero */
    I = 7; J = 3;
    K = -I + J * 2 - (I - 1) / 4;
    IF K ^= -2 THEN BAD = 1 / ZERO;
    K = -I / 2;
    IF K ^= -3 THEN BAD = 2 / ZERO;
    K = I - J - 1;
    IF K ^= 3 THEN BAD = 3 / ZERO;

    /* 2: words and bytes, converted to longwords and back */
    H = 300;
    H = H * 100 / I;
    IF H ^= 4285 THEN BAD = 4 / ZERO;
    IF B ^= -5 THEN BAD = 5 / ZERO;
    B = B * 20 + 3;
    IF B ^= -97 THEN BAD = 6 / ZERO;
    H = B - H;
    IF H ^= -4382 THEN BAD = 7 / ZERO;

    /* 3: controlled DO, DO WHILE, and a DO that makes no pass */
    N = 0;
    DO I = 1 TO 10;
        N = N + I;
    END;
    IF N ^= 55 | I ^= 11 THEN BAD = 8 / ZERO;
    DO I = 10 BY -2 TO 1;
        N = N + I;
    END;
    IF N ^= 85 | I ^= 0 THEN BAD = 9 / ZERO;
    DO J = 1 TO 0;
        N = 1000;
    END;
    IF N ^= 85 THEN BAD = 10 / ZERO;
    I = 0;
    DO WHILE (I < 5);
        I = I + 1;
    END;
    K = 3;
    DO J = K TO K * 3 BY K;
        K = 100;
        N = N + J;
    END;
    IF N ^= 103 | I ^= 5 THEN BAD = 11 / ZERO;
    DO K = 42;
        N = N + 1;
    END;
    IF N ^= 104 | K ^= 42 THEN BAD = 12 / ZERO;

    /* 4: character strings, padded and cut */
    S = 'ABC';
    IF S ^= 'ABC' | S ^= 'ABC   ' THEN BAD = 13 / ZERO;
    IF T ^= 'XYZ' THEN BAD = 14 / ZERO;
    T = 'ABCDEF';
    IF T ^= 'ABC' | T = S & S ^= T THEN BAD = 15 / ZERO;
    IF ^(S < 'ABD') | S > 'ABC ' | 'ABB' >= S THEN BAD = 16 / ZERO;
    S = T;
    IF S ^= 'ABC' THEN BAD = 17 / ZERO;

    /* 5: & and | tested as far as they must be */
    IF (I = 5 & N = 104) | ZERO = 1 THEN; ELSE BAD = 18 / ZERO;
    IF I = 5 & ^(N = 104) THEN BAD = 19 / ZERO;
    IF ^(I = 4 | N = 104) THEN BAD = 20 / ZERO;

    /* 6: an expression needing more registers than there are */
    I = 7; J = 3;
    K = ` + strings.Join(lines, "\n        ") + `;
    IF K ^= ` + fmt.Sprint(value) + ` THEN BAD = 21 / ZERO;
END CHECKS;
`
}

// TestPLICodeRuns compiles, assembles, links, and runs the program in both
// paging modes; nothing may be said, and $STATUS must be SS$_NORMAL.
func TestPLICodeRuns(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	eachLoader(t, func(t *testing.T, paging bool) {
		d, c, buf := shareFindConsole(t, paging)

		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]CHECKS.PLI"}, rms.TextRecords, splitSource(pliCheckProgram())); err != nil {
			t.Fatal(err)
		}

		shareFindRun(t, d, "PLI CHECKS")
		shareFindRun(t, d, "MACRO CHECKS")
		shareFindRun(t, d, "LINK CHECKS")

		if out := buf.String(); out != "" {
			t.Fatalf("PLI, MACRO, and LINK said:\n%s", out)
		}

		if got := strings.TrimSpace(shareRun(t, d, buf, "CHECKS")); got != `$STATUS == "%X00000001"` {
			t.Errorf("CHECKS:\n%s", got)
		}
	})
}
