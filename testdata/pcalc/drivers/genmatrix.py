# genmatrix.py writes matrix.dat, the calls the twin drivers matrix.f90 (of
# fcalc's FCMATRIX and FCPOLY) and matrix.pli (of PCALC's PCMATRIX and
# PCPOLY) both make: run it in this directory after changing the lists.
#
# Each call is a line, its operation's name and its count of arguments,
# then a line for each argument: its rows, its columns, and its elements'
# places in the drivers' table of values, in column order (down each
# column in turn). The table's values are computed from whole numbers the
# same way in both drivers, so they are the same bits; its rows are
# (re numerator, re denominator, power of ten, im numerator, im
# denominator), and must match the drivers' PR, QR, EX, PIM, QIM.
VALUES = {
    "0": (0, 1, 0, 0, 1), "1": (1, 1, 0, 0, 1), "-1": (-1, 1, 0, 0, 1), "2": (2, 1, 0, 0, 1),
    "3": (3, 1, 0, 0, 1), "4": (4, 1, 0, 0, 1), "5": (5, 1, 0, 0, 1), "1/3": (1, 3, 0, 0, 1),
    "-2/7": (-2, 7, 0, 0, 1), "1+2i": (1, 1, 0, 2, 1), "2-i": (2, 1, 0, -1, 1), "i": (0, 1, 0, 1, 1),
    "1e-150": (1, 1, -150, 0, 1), "1e150": (1, 1, 150, 0, 1), "7": (7, 1, 0, 0, 1),
    "10": (10, 1, 0, 0, 1), "1/2": (1, 2, 0, 0, 1), "-3": (-3, 1, 0, 0, 1), "6": (6, 1, 0, 0, 1),
    "8": (8, 1, 0, 0, 1), "9": (9, 1, 0, 0, 1), "1/10": (1, 10, 0, 0, 1), "1e20": (1, 1, 20, 0, 1),
    "-4": (-4, 1, 0, 0, 1), "1e300": (1, 1, 300, 0, 1), "-6": (-6, 1, 0, 0, 1), "11": (11, 1, 0, 0, 1),
    "-1/2+i/3": (-1, 2, 0, 1, 3), "3/2": (3, 2, 0, 0, 1), "-2": (-2, 1, 0, 0, 1), "-11": (-11, 1, 0, 0, 1),
}
ORDER = list(VALUES)


def matrix(rows):
    """A matrix from its rows, each a list of the table's names."""
    m, n = len(rows), len(rows[0])
    return (m, n, [ORDER.index(rows[i][j]) + 1 for j in range(n) for i in range(m)])


def s(name):
    return matrix([[name]])


def row(*names):
    return matrix([list(names)])


def col(*names):
    return matrix([[x] for x in names])


A22 = matrix([["1", "2"], ["3", "4"]])
B22 = matrix([["0", "1"], ["-1", "0"]])
C22 = matrix([["1+2i", "2-i"], ["i", "3"]])
A23 = matrix([["1", "2", "3"], ["4", "5", "6"]])
A32 = matrix([["1", "-1"], ["2", "1/3"], ["0", "5"]])
SING = matrix([["1", "2", "3"], ["4", "5", "6"], ["7", "8", "9"]])
A33 = matrix([["2", "-1", "0"], ["-1", "2", "-1"], ["0", "-1", "2"]])
N33 = matrix([["4", "-2/7", "1"], ["1/3", "3", "-1"], ["2", "1", "5"]])
C33 = matrix([["1+2i", "0", "i"], ["2-i", "3", "1"], ["-1", "i", "-1/2+i/3"]])
A44 = matrix([["4", "1", "0", "1/2"], ["1", "3", "1", "0"], ["0", "1", "2", "1/3"], ["1/2", "0", "1/3", "1"]])
C44 = matrix([["1", "2-i", "0", "i"], ["i", "-1", "3", "1"], ["0", "1+2i", "2", "-2/7"], ["1/3", "0", "1", "5"]])
BIG22 = matrix([["1e150", "1"], ["2", "1e150"]])
TINY22 = matrix([["1e-150", "1"], ["2", "1e-150"]])
DEFECT = matrix([["1", "1"], ["0", "1"]])
ZERO22 = matrix([["0", "0"], ["0", "0"]])
COMPANION = matrix([["0", "0", "6"], ["1", "0", "-11"], ["0", "1", "6"]])
HIGH55 = matrix([[str(v) for v in r] for r in
                 [["5", "4", "1", "1", "0"], ["4", "5", "1", "1", "1"], ["1", "1", "4", "2", "-1"],
                  ["1", "1", "2", "4", "0"], ["0", "1", "-1", "0", "3"]]])
U3 = row("1", "2", "3")
V3 = row("4", "-1", "1/2")
CU3 = col("1+2i", "i", "2-i")
CV3 = col("3", "-1", "i")
B2 = col("5", "6")
B23 = matrix([["5", "6"], ["7", "8"]])

CALLS = [
    ("size", [A23]), ("size", [A23, s("1")]), ("size", [A23, s("2")]), ("size", [A23, s("3")]),
    ("size", [s("7")]), ("rows", [A32]), ("cols", [A32]), ("numel", [A32]),
    ("transpose", [A23]), ("transpose", [C22]), ("ctrans", [C22]), ("ctrans", [s("1+2i")]),
    ("trace", [A22]), ("trace", [C33]), ("trace", [A23]), ("trace", [s("5")]),
    ("det", [A22]), ("det", [SING]), ("det", [A33]), ("det", [N33]), ("det", [C33]), ("det", [A44]),
    ("det", [C44]), ("det", [s("-3")]), ("det", [A23]), ("det", [BIG22]), ("det", [TINY22]),
    ("det", [HIGH55]),
    ("inv", [A22]), ("inv", [A33]), ("inv", [N33]), ("inv", [C33]), ("inv", [SING]), ("inv", [s("4")]),
    ("inv", [s("0")]), ("inv", [A23]), ("inv", [BIG22]),
    ("rank", [SING]), ("rank", [A33]), ("rank", [A23]), ("rank", [ZERO22]), ("rank", [s("0")]),
    ("rank", [s("5")]), ("rank", [C44]), ("rank", [A32]),
    ("norm", [U3]), ("norm", [U3, s("1")]), ("norm", [U3, s("3")]), ("norm", [U3, s("1e300")]),
    ("norm", [CU3]), ("norm", [A22]), ("norm", [A22, s("1")]), ("norm", [A22, s("1e300")]),
    ("norm", [A22, s("2")]), ("norm", [U3, s("1/2")]), ("norm", [ZERO22]), ("norm", [s("-3")]),
    ("norm", [BIG22]), ("norm", [U3, s("i")]),
    ("dot", [U3, V3]), ("dot", [CU3, CV3]), ("dot", [U3, B2]), ("dot", [s("2"), s("3")]),
    ("cross", [U3, V3]), ("cross", [CU3, CV3]), ("cross", [B2, B2]),
    ("kron", [A22, B22]), ("kron", [U3, B2]), ("kron", [s("2"), C22]),
    ("reshape", [A23, s("3"), s("2")]), ("reshape", [A23, s("1"), s("6")]), ("reshape", [A23, s("4"), s("2")]),
    ("reshape", [A23, s("1/2"), s("2")]), ("reshape", [s("7"), s("1"), s("1")]),
    ("diag", [U3]), ("diag", [CU3]), ("diag", [A23]), ("diag", [A32]), ("diag", [s("2")]),
    ("eye", [s("3")]), ("eye", [s("1")]), ("eye", [s("0")]), ("zeros", [s("2"), s("3")]), ("zeros", [s("2")]),
    ("ones", [s("2"), s("1")]), ("ones", [s("3/2")]), ("ones", [s("1e20")]), ("ones", [U3]),
    ("linspace", [s("0"), s("1"), s("5")]), ("linspace", [s("1"), s("10"), s("1")]),
    ("linspace", [s("1+2i"), s("3"), s("3")]), ("linspace", [U3, s("1"), s("2")]),
    ("linspace", [s("-1"), s("1"), s("4")]),
    ("range", [s("1"), s("5")]), ("range", [s("0"), s("1"), s("1/10")]), ("range", [s("5"), s("1"), s("-1")]),
    ("range", [s("1"), s("5"), s("0")]), ("range", [s("5"), s("1")]), ("range", [s("1"), s("1e20")]),
    ("range", [s("1/3"), s("3"), s("1/2")]), ("range", [s("i"), s("3")]),
    ("cumsum", [U3]), ("cumsum", [A32]), ("cumsum", [CU3]), ("cumsum", [s("4")]),
    ("sort", [row("3", "-1", "2", "1/3", "-2/7", "0")]), ("sort", [A32]),
    ("sort", [col("2-i", "1+2i", "i", "-1", "1/2")]), ("sort", [s("6")]),
    ("eig", [A22]), ("eig", [B22]), ("eig", [A33]), ("eig", [SING]), ("eig", [N33]), ("eig", [C33]),
    ("eig", [A44]), ("eig", [C44]), ("eig", [ZERO22]), ("eig", [DEFECT]), ("eig", [COMPANION]),
    ("eig", [BIG22]), ("eig", [TINY22]), ("eig", [HIGH55]), ("eig", [s("-1/2+i/3")]), ("eig", [A23]),
    ("roots", [row("1", "-3", "2")]), ("roots", [row("1", "0", "1")]), ("roots", [row("1", "-6", "11", "-6")]),
    ("roots", [row("0", "0", "2", "-4")]), ("roots", [row("2")]), ("roots", [row("1+2i", "i", "-1")]),
    ("roots", [col("1", "0", "0", "0", "-1")]), ("roots", [row("1", "-4", "6", "-4", "1")]),
    ("roots", [row("0", "0")]), ("roots", [A22]), ("roots", [s("3")]),
    ("poly", [row("1", "2", "3")]), ("poly", [col("1+2i", "2-i")]), ("poly", [A22]), ("poly", [A33]),
    ("poly", [s("2")]), ("poly", [A23]),
    ("polyval", [row("1", "2", "3"), s("2")]), ("polyval", [row("1", "-3", "2"), U3]),
    ("polyval", [row("1", "0", "1"), s("i")]), ("polyval", [A22, s("1")]), ("polyval", [row("1", "2"), A22]),
    ("mul", [A22, B22]), ("mul", [A23, A32]), ("mul", [A32, A23]), ("mul", [C33, N33]), ("mul", [A22, A23]),
    ("mul", [A23, A22]), ("mul", [BIG22, BIG22]), ("mul", [BIG22, TINY22]), ("mul", [U3, CU3]),
    ("solve", [A22, B2]), ("solve", [A33, col("1", "2", "3")]), ("solve", [N33, A32]), ("solve", [C33, CU3]),
    ("solve", [SING, col("1", "2", "3")]), ("solve", [A22, U3]), ("solve", [A23, B2]),
    ("rdiv", [row("5", "6"), A22]), ("rdiv", [A23, A33]), ("rdiv", [U3, A22]), ("rdiv", [B23, A23]),
    ("pow", [A22, s("2")]), ("pow", [A22, s("3")]), ("pow", [A22, s("0")]), ("pow", [A22, s("-1")]),
    ("pow", [C22, s("5")]), ("pow", [A33, s("-2")]), ("pow", [A22, s("1/2")]), ("pow", [A23, s("2")]),
    ("pow", [A22, s("1e20")]), ("pow", [SING, s("-1")]), ("pow", [A22, U3]), ("pow", [B22, s("11")]),
    ("pow", [BIG22, s("3")]),
    ("det", [A22, A22]), ("nosuch", [A22]),
]

with open("matrix.dat", "w") as f:
    for name, args in CALLS:
        f.write("'%s' %d\n" % (name, len(args)))
        for m, n, at in args:
            f.write(" ".join(str(x) for x in [m, n] + at) + "\n")

print("values:", len(ORDER))
for key in ("PR", "QR", "EX", "PIM", "QIM"):
    k = ("PR", "QR", "EX", "PIM", "QIM").index(key)
    print(key, ", ".join(str(VALUES[v][k]) for v in ORDER))
print("calls:", len(CALLS))
