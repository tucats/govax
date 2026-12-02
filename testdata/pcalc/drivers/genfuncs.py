# genfuncs.py writes funcs.f90 and funcs.pli, the twin drivers of fcalc's
# FCFUNCS and PCALC's PCFUNCS, from one list of calls, so the two can't
# drift: run it in this directory after changing the lists.
#
# A value is (re numerator, re denominator, power of ten, im numerator, im
# denominator), computed the same way in both programs, so the same bits.
VALUES = [
    (0, 1, 0, 0, 1), (1, 1, 0, 0, 1), (-1, 1, 0, 0, 1), (2, 1, 0, 0, 1), (1, 2, 0, 0, 1),
    (-1, 2, 0, 0, 1), (3, 1, 0, 0, 1), (27, 1, 0, 0, 1), (1, 1, -9, 0, 1), (100, 1, 0, 0, 1),
    (1, 1, 200, 0, 1), (2, 1, 0, 3, 1), (-1, 1, 0, 1, 2), (0, 1, 0, 1, 2), (7, 3, 0, 0, 1),
    (180, 1, 0, 0, 1), (-45, 1, 0, 0, 1), (1, 1, 16, 0, 1), (-7, 2, 0, 0, 1), (1, 3, 0, -1, 3),
]
ONE_ARG = ["sqrt", "cbrt", "exp", "ln", "log10", "log2", "sin", "cos", "tan", "sec", "csc", "cot",
           "asin", "acos", "atan", "sinh", "cosh", "tanh", "asinh", "acosh", "atanh", "re", "im",
           "abs", "arg", "conj", "cis", "floor", "ceil", "round", "trunc", "frac", "sign",
           "isprime", "gamma", "lgamma", "erf", "erfc"]
ANGLED = {"sin", "cos", "tan", "sec", "csc", "cot", "asin", "acos", "atan", "arg", "cis"}
PAIR_VALUES = [1, 2, 3, 4, 5, 6, 8, 10, 12, 13, 15]   # indexes into VALUES
TWO_ARG = ["log", "atan2", "polar", "gcd", "lcm", "ncr", "npr", "beta", "hypot", "rand"]
LISTS = [[1, 2, 4, 7], [4, 7, 2, 2, 5], [12, 2], [10, 11], [3, 5, 6, 7, 15, 16], [9, 9, 9],
         [17, 18], [2]]
LIST_FUNCS = ["min", "max", "sum", "prod", "mean", "median", "var", "stdev", "gcd", "lcm"]
NAMES = ["sqrt", "rand", "if", "hypot", "mean", "nosuch", "SQRT", ""]

calls = []   # (function name, mode, [value indexes])
for name in ONE_ARG:
    modes = [1, 2, 3] if name in ANGLED else [1]
    for mode in modes:
        for k in range(1, len(VALUES) + 1):
            calls.append((name, mode, [k]))
for name in TWO_ARG:
    for a in PAIR_VALUES:
        for b in PAIR_VALUES:
            if name == "rand" and not (VALUES[a - 1][3] != 0 or VALUES[b - 1][3] != 0):
                continue   # a random number itself is no test
            calls.append((name, 2 if name in ("atan2", "polar") else 1, [a, b]))
for name in ["rand"]:
    for k in [1, 6, 9, 12, 19]:   # 0, -1/2, 1e-9, 2+3i, -7/2: each fails
        calls.append((name, 1, [k]))
for name in LIST_FUNCS:
    for lst in LISTS:
        calls.append((name, 1, lst))

n_values = len(VALUES)
def ints(col):
    return ", ".join(str(v[col]) for v in VALUES)

with open("funcs.dat", "w") as dat:
    for name, mode, args in calls:
        dat.write("'%s' %d %d %s\n" % (name, mode, len(args), " ".join(str(k) for k in args)))

f = """! FUNCS: fcalc's module FCFUNCS: every built-in function on a table of
! values, the angle functions in each angle mode, the two-argument
! functions on pairs, and the list functions on lists, each call a line of
! FUNCS.DAT (its function's name, the angle mode, the count of arguments,
! and their places in the table); then the factorial and the table's own
! questions. Written by genfuncs.py with its twin, funcs.pli.
program drvfuncs
  use fckinds
  use fcmessages
  use fcvalues
  use fcfuncs
  implicit none
  integer, parameter :: nv = NV
  integer, parameter :: pr(nv) = (/ PR /)
  integer, parameter :: qr(nv) = (/ QR /)
  integer, parameter :: ex(nv) = (/ EX /)
  integer, parameter :: pim(nv) = (/ PIM /)
  integer, parameter :: qim(nv) = (/ QIM /)
  type(value) :: a(nv), r, args(10)
  real(rk) :: x, y, p
  integer :: i, k, mode, n, at(10), ios
  character(len=12) :: name

  do i = 1, nv
    x = pr(i)
    x = x / qr(i)
    p = 1
    do k = 1, abs(ex(i))
      p = p * 10
    end do
    if (ex(i) < 0) then
      x = x / p
    else
      x = x * p
    end if
    y = pim(i)
    y = y / qim(i)
    a(i) = complex_value(x, y)
  end do

  open (unit=10, file='FUNCS.DAT', status='OLD', action='READ')
  do
    read (10, *, iostat=ios) name, mode, n, (at(k), k = 1, n)
    if (ios /= 0) exit
    angle_mode = mode
    do k = 1, n
      args(k) = a(at(k))
    end do
    r = apply_builtin(builtin_index(trim(name)), args(1:n))
    call show(trim(name), mode, n, at, r)
  end do
  close (10)

  angle_mode = a_radians
  do k = 1, nv
    at(1) = k
    call show('!', 1, 1, at, factorial_value(a(k)))
  end do
NAMESF
contains

  subroutine show(name, mode, n, at, v)
    character(len=*), intent(in) :: name
    integer, intent(in) :: mode, n, at(:)
    type(value), intent(in) :: v
    character(len=40) :: head
    integer :: k

    write (head, '(I1, 10I3)') mode, (at(k), k = 1, n)
    if (v%err /= 0) then
      call say(name // ' ' // trim(head) // ' error ' // trim(error_ident(v%err)))
    else
      call say(name // ' ' // trim(head) // ' ' // trim(format_value(v)))
    end if
  end subroutine show

  subroutine table(name)
    character(len=*), intent(in) :: name
    character(len=40) :: t
    integer :: id

    id = builtin_index(name)
    write (t, '(I4)') id
    if (id > 0) then
      write (t, '(I4, 3L2)') id, takes_list(id), arity_ok(id, 0), arity_ok(id, 2)
    end if
    call say('table ' // name // ' ' // trim(t))
  end subroutine table
end program drvfuncs
""".replace("NV", str(n_values)).replace("PR", ints(0)).replace("QR", ints(1)).replace("EX", ints(2)).replace("PIM", ints(3)).replace("QIM", ints(4)).replace("NAMESF", "".join("  call table('%s')\n" % nm for nm in NAMES))

p = """/* FUNCS: PCALC's PCFUNCS on the calls funcs.f90 makes of fcalc's FCFUNCS,
   each a line of FUNCS.DAT. Written by genfuncs.py. Each call's arguments
   go to APPLY_BUILTIN as two arrays, the parts, made in a begin block of
   the call's own size. */
FUNCS: PROCEDURE OPTIONS(MAIN);
%INCLUDE 'PCKINDS.INC';
%INCLUDE 'PCMESSAGES.INC';
%INCLUDE 'PCVALUES.INC';
%INCLUDE 'PCFUNCS.INC';
    %REPLACE NV BY NVALUES;
    DECLARE PR(NV) FIXED BINARY(31) STATIC INITIAL(PRS);
    DECLARE QR(NV) FIXED BINARY(31) STATIC INITIAL(QRS);
    DECLARE EX(NV) FIXED BINARY(31) STATIC INITIAL(EXS);
    DECLARE PIM(NV) FIXED BINARY(31) STATIC INITIAL(PIMS);
    DECLARE QIM(NV) FIXED BINARY(31) STATIC INITIAL(QIMS);
    DECLARE 1 A(NV) LIKE VALUE, 1 R LIKE VALUE;
    DECLARE (X, Y, P) FLOAT BINARY(53), (I, K, MODE, N) FIXED BINARY(31), AT(10) FIXED BINARY(31);
    DECLARE NAME CHARACTER(12) VARYING, DONE BIT(1) ALIGNED INITIAL('0'B);
    DECLARE CALLS FILE STREAM INPUT;

    DO I = 1 TO NV;
        X = PR(I);
        X = X / QR(I);
        P = 1;
        DO K = 1 TO ABS(EX(I));
            P = P * 10;
        END;
        IF EX(I) < 0 THEN X = X / P;
        ELSE X = X * P;
        Y = PIM(I);
        Y = Y / QIM(I);
        CALL COMPLEX_VALUE(X, Y, A(I));
    END;

    OPEN FILE(CALLS) TITLE('FUNCS.DAT');
    ON ENDFILE(CALLS) DONE = '1'B;
    GET FILE(CALLS) LIST(NAME, MODE, N);
    DO WHILE (^DONE);
        DO K = 1 TO N;
            GET FILE(CALLS) LIST(AT(K));
        END;
        PCFN.ANGLE_MODE = MODE;
        BEGIN;
            DECLARE (ARE(N), AIM(N)) FLOAT BINARY(53);

            DO K = 1 TO N;
                ARE(K) = A(AT(K)).Z.RE;
                AIM(K) = A(AT(K)).Z.IM;
            END;
            CALL APPLY_BUILTIN(BUILTIN_INDEX(NAME), ARE, AIM, R);
        END;
        CALL SHOW(NAME, MODE, N, R);
        GET FILE(CALLS) LIST(NAME, MODE, N);
    END;
    CLOSE FILE(CALLS);

    PCFN.ANGLE_MODE = A_RADIANS;
    DO K = 1 TO NV;
        AT(1) = K;
        CALL FACTORIAL_VALUE(A(K), R);
        CALL SHOW('!', 1, 1, R);
    END;
NAMESP
SHOW: PROCEDURE(NAME, MODE, N, V);
    DECLARE NAME CHARACTER(*) VARYING, (MODE, N) FIXED BINARY(31), 1 V LIKE VALUE;
    DECLARE HEAD CHARACTER(40) VARYING, K FIXED BINARY(31);

    PUT STRING(HEAD) EDIT(MODE, (AT(K) DO K = 1 TO N)) (F(1), (N) F(3));
    IF V.ERR ^= 0 THEN CALL SAY(NAME || ' ' || HEAD || ' error ' || ERROR_IDENT(V.ERR));
    ELSE CALL SAY(NAME || ' ' || HEAD || ' ' || FORMAT_VALUE(V));
END SHOW;

/* TABLE says what the table says of NAME: its index, and then whether it
   takes a list, none, and two arguments, as Fortran's L2 writes them. */
TABLE: PROCEDURE(NAME);
    DECLARE NAME CHARACTER(*) VARYING;
    DECLARE T CHARACTER(40) VARYING, ID FIXED BINARY(31);

    ID = BUILTIN_INDEX(NAME);
    PUT STRING(T) EDIT(ID) (F(4));
    IF ID > 0 THEN T = T || L2(TAKES_LIST(ID)) || L2(ARITY_OK(ID, 0)) || L2(ARITY_OK(ID, 2));
    CALL SAY('table ' || NAME || ' ' || TRIM(T, '', ' '));
END TABLE;

L2: PROCEDURE(B) RETURNS(CHARACTER(2));
    DECLARE B BIT(1) ALIGNED;

    IF B THEN RETURN(' T');
    RETURN(' F');
END L2;
END FUNCS;
""".replace("NVALUES", str(n_values)).replace("PRS", ints(0)).replace("QRS", ints(1)).replace("EXS", ints(2)).replace("PIMS", ints(3)).replace("QIMS", ints(4)).replace("NAMESP", "".join("    CALL TABLE('%s');\n" % nm for nm in NAMES))
open("funcs.f90", "w").write(f)
open("funcs.pli", "w").write(p)
print(len(calls), "calls")
