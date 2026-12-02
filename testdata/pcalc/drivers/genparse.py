# genparse.py writes parse.f90 and parse.pli, the twin drivers of fcalc's
# FCLEXER and FCTREE and PCALC's PCLEXER and PCTREE, from one list of lines,
# so the two can't drift: run it in this directory after changing LINES.
LINES = [
 "1 + 2 * 3", "-2^2", "2^3^2", "2^-1", "a .* b ./ c .^ d", "x' + y.'", "[1, 2; 3, 4]",
 "f(1, 2:3, :, ::2, 1:, :4, 1:2:3)", "not a and b or c", "1 <= 2 == 3", "1 <> 2", "5! mod 3",
 "0x1F + 0o17 + 0b101 + 0Xffi + 0B11", "1.5e-3 + .5 + 5. + 3i + 2.5E+10i", "1e300", "1e301",
 "1e-400", "1e-301", "123456789012345678901234567890", "0.1 + 0.2", "1.7976931348623157e300",
 "2.2250738585072014e-300", "9.99999999999999999e299", "name_with$dollar + Mixed_Case",
 "aVeryLongNameThatIsMoreThanThirtyOneCharactersLong", "(1 + 2", "1 + )", "[1, 2", "1 # 2",
 "(" * 99 + "1" + ")" * 99, "-" * 101 + "1", "0b102", "0x", "0xg", "f()", "mod", "3 \\ 4", "x - - y", "1 2",
 "  \t 7 ", "3ix", "4i", "1e", "1e+", "2 ** 3", "a(1)(2)", "[1, 2, 3]'", "- + - 1", "",
 "0.000123e-2", "12.5e2i", "f(:)", "g(1:, :2)", "1 < 2 > 3", "x >= y",
]
f = ["""! PARSE: fcalc's modules FCLEXER and FCTREE on lines of every kind of
! token, operator, and error: each line's tokens, then its tree (or its
! error), a copy of the tree, and the nodes left in use once both are
! freed. PCALC's twin, parse.pli, must print the same lines.
program drvparse
  use fckinds
  use fcmessages
  use fcvalues
  use fclexer
  use fctree
  implicit none
  integer, parameter :: n = NLINES
  type(token) :: tokens(line_length + 1)
  type(node), pointer :: p, q
  integer :: i, k, count
  character(len=300) :: line
  integer :: length

  digits = 15
  number_format = f_scientific
  do i = 1, n
    call line_of(i, line, length)
    call say('line ' // line(:length))
    call tokenize(line(:length), tokens, count)
    if (failed()) then
      call report()
    else
      do k = 1, count
        call show_token(tokens(k))
      end do
    end if
    call clear_error()
    call scan_line(line(:length))
    p => parse_expression()
    if (failed()) then
      call report()
    else
      if (.not. at_end()) call say('extra at column ' // trim(int_text(current_column())))
      call dump(p, 0)
      q => copy_tree(p)
      call dump(q, 0)
      call free_tree(q)
    end if
    call free_tree(p)
    call say('nodes ' // trim(int_text(nodes_in_use())))
  end do

contains

  function int_text(k) result(text)
    integer, intent(in) :: k
    character(len=12) :: text

    write (text, '(I12)') k
    text = adjustl(text)
  end function int_text

  subroutine show_token(t)
    type(token), intent(in) :: t
    character(len=30) :: x

    write (x, '(ES26.16E3)') t%number
    if (t%imaginary) then
      call say('  ' // trim(int_text(t%kind)) // ' ' // trim(int_text(t%column)) // ' [' // trim(t%text) &
        // '] ' // trim(adjustl(x)) // ' i')
    else
      call say('  ' // trim(int_text(t%kind)) // ' ' // trim(int_text(t%column)) // ' [' // trim(t%text) &
        // '] ' // trim(adjustl(x)))
    end if
  end subroutine show_token

  recursive subroutine dump(p, depth)
    type(node), pointer :: p
    integer, intent(in) :: depth
    type(node), pointer :: kid

    if (.not. associated(p)) then
      call say(repeat(' ', depth) // 'null')
      return
    end if
    call say(repeat(' ', depth) // 'kind ' // trim(int_text(p%kind)) // ' op ' // trim(int_text(p%op)) // &
      ' col ' // trim(int_text(p%column)) // ' [' // trim(p%name) // '] ' // trim(format_value(p%number)))
    kid => p%kid
    do while (associated(kid))
      call dump(kid, depth + 2)
      kid => kid%next
    end do
  end subroutine dump

  subroutine line_of(i, line, length)
    integer, intent(in) :: i
    character(len=*), intent(out) :: line
    integer, intent(out) :: length

    select case (i)
""".replace("NLINES", str(len(LINES)))]
p = ["""/* PARSE: PCALC's PCLEXER and PCTREE on the lines parse.f90 gives fcalc's
   FCLEXER and FCTREE: each line's tokens, then its tree (or its error), a
   copy of the tree, and the nodes left in use once both are freed. */
PARSE: PROCEDURE OPTIONS(MAIN);
%INCLUDE 'PCKINDS.INC';
%INCLUDE 'PCMESSAGES.INC';
%INCLUDE 'PCVALUES.INC';
%INCLUDE 'PCLEXER.INC';
%INCLUDE 'PCTREE.INC';
    %REPLACE N BY NLINES;
    DECLARE 1 TOKENS(MAX_TOKENS) LIKE TOKEN;
    DECLARE (P, Q) POINTER, (I, K, COUNT) FIXED BINARY(31), LINE CHARACTER(300) VARYING;

    PCVAL.DIGITS = 15;
    PCVAL.NUMBER_FORMAT = F_SCIENTIFIC;
    DO I = 1 TO N;
        LINE = TRIM(LINE_OF(I), '', ' ');
        CALL SAY('line ' || LINE);
        CALL TOKENIZE(LINE, TOKENS, COUNT);
        IF FAILED() THEN CALL REPORT;
        ELSE
            DO K = 1 TO COUNT;
                CALL SHOW_TOKEN(TOKENS(K));
            END;
        CALL CLEAR_ERROR;
        CALL SCAN_LINE(LINE);
        P = PARSE_EXPRESSION();
        IF FAILED() THEN CALL REPORT;
        ELSE DO;
            IF ^AT_END() THEN CALL SAY('extra at column ' || INT_TEXT(CURRENT_COLUMN()));
            CALL DUMP(P, 0);
            Q = COPY_TREE(P);
            CALL DUMP(Q, 0);
            CALL FREE_TREE(Q);
        END;
        CALL FREE_TREE(P);
        CALL SAY('nodes ' || INT_TEXT(NODES_IN_USE()));
    END;

INT_TEXT: PROCEDURE(K) RETURNS(CHARACTER(12) VARYING);
    DECLARE K FIXED BINARY(31);

    RETURN(TRIM(CHARACTER(K)));
END INT_TEXT;

SHOW_TOKEN: PROCEDURE(T);
    DECLARE 1 T LIKE TOKEN;
    DECLARE X CHARACTER(30) VARYING;

    PUT STRING(X) EDIT(T.NUMBER) (E(26,16));
    X = TRIM(X);
    IF T.IMAGINARY THEN
        CALL SAY('  ' || INT_TEXT(T.KIND) || ' ' || INT_TEXT(T.COLUMN) || ' [' || T.TEXT || '] ' || X || ' i');
    ELSE
        CALL SAY('  ' || INT_TEXT(T.KIND) || ' ' || INT_TEXT(T.COLUMN) || ' [' || T.TEXT || '] ' || X);
END SHOW_TOKEN;

DUMP: PROCEDURE(P, DEPTH);
    DECLARE P POINTER, DEPTH FIXED BINARY(31);
    DECLARE KID POINTER, PAD CHARACTER(100) VARYING;

    PAD = COPY(' ', DEPTH);
    IF P = NULL() THEN DO;
        CALL SAY(PAD || 'null');
        RETURN;
    END;
    CALL SAY(PAD || 'kind ' || INT_TEXT(P->NODE.KIND) || ' op ' || INT_TEXT(P->NODE.OP) ||
        ' col ' || INT_TEXT(P->NODE.COLUMN) || ' [' || P->NODE.NAME || '] ' || FORMAT_VALUE(P->NODE.NUMBER));
    KID = P->NODE.KID;
    DO WHILE (KID ^= NULL());
        CALL DUMP(KID, DEPTH + 2);
        KID = KID->NODE.NEXT;
    END;
END DUMP;

LINE_OF: PROCEDURE(I) RETURNS(CHARACTER(300) VARYING);
    DECLARE I FIXED BINARY(31);

    SELECT;
""".replace("NLINES", str(len(LINES)))]
for i, s in enumerate(LINES, 1):
    fl = "'" + s.replace("'", "''") + "'"
    fl = fl.replace("\t", "' // achar(9) // '")
    # Fortran free-form line length: split long constants with //
    if len(fl) > 100:
        parts = [fl[k:k+90] for k in range(0, len(fl), 90)]
        fl = "' // &\n        '".join(x.strip("'") if False else x for x in [fl])  # placeholder
        body = s.replace("'", "''")
        chunks = [body[k:k+80] for k in range(0, len(body), 80)]
        fl = " // &\n        ".join("'" + c + "'" for c in chunks)
    f.append("    case (%d)\n      line = %s\n" % (i, fl))
    body = s.replace("'", "''")
    chunks = [body[k:k+80] for k in range(0, len(body), 80)] or [""]
    pl = " ||\n            ".join("'" + c + "'" for c in chunks)
    pl = pl.replace("\t", "' || BYTE(9) || '")
    p.append("        WHEN (I = %d) RETURN(%s);\n" % (i, pl))
f.append("""    end select
    length = len_trim(line)
  end subroutine line_of
end program drvparse
""")
p.append("""    END;
    RETURN('');
END LINE_OF;
END PARSE;
""")
open("parse.f90","w").write("".join(f))
open("parse.pli","w").write("".join(p))
