# What each kernel of testdata/opt206/kernels must print, computed by means
# of Python's own: integers, exact fractions, and decimals of 60 digits.
# Run it with "python3 model.py"; the .out files hold these values as the
# programs' FORMAT statements lay them out.
from fractions import Fraction
from decimal import Decimal, getcontext
import math


def tdiv(a, b):
    """FORTRAN's integer division: the quotient cut toward zero."""
    q = abs(a) // abs(b)
    return q if (a < 0) == (b < 0) else -q


def tmod(a, b):
    """FORTRAN's MOD: the remainder with the sign of the first operand."""
    return a - b * tdiv(a, b)


print("== dtypes")


def reduce(x):
    r = x - 9973 * tdiv(x, 9973)
    return r + 9973 if r < 0 else r


def make(x, y):
    return [x, y, 0]


def add(a, b):
    if a[2]:
        return list(a)
    if b[2]:
        return list(b)
    return make(reduce(a[0] + b[0]), reduce(a[1] + b[1]))


def mul(a, b):
    if a[2]:
        return list(a)
    if b[2]:
        return list(b)
    return make(reduce(a[0] * b[0] - a[1] * b[1]), reduce(a[0] * b[1] + a[1] * b[0]))


def scalar(v):
    return {"rows": 1, "cols": 1, "s": list(v), "mark": [0] * 6}


acc, step = make(1, 2), make(3, 5)
reals = errs = 0
held = [None] + [scalar(make(k, 0)) for k in range(1, 9)]
for i in range(1, 3001):
    t = mul(acc, step)
    acc = add(t, make(i, 1))
    if i % 7 == 0:
        acc = make(acc[0], 0)
    if acc[1] == 0:
        reals += 1
    q = scalar(acc)
    held[i % 8 + 1] = q
    if i % 500 == 0:
        t = add(acc, [0, 0, i])
        if t[2]:
            errs += 1
        q = scalar(make(i, 0))
        q["mark"][2] = i
        held[1] = q
total = sum(h["s"][0] + h["s"][1] + h["rows"] + h["cols"] + h["mark"][2] for h in held[1:])
print("acc   ", acc[0], acc[1])
print("counts", reals, errs)
print("held  ", total)

print("== leaves")
LIMIT = 1000000
s = Fraction(0)
err = k = 0


def radd(x, y):
    global err
    t = x + y
    if abs(t) > LIMIT:
        if err == 0:
            err = 1
        return t - LIMIT
    return t if abs(t) >= Fraction(1, 10**12) else Fraction(0)


for i in range(1, 20001):
    x = (i * 37) % 1001 - 500
    y = (i * 91) % 777 - 388
    a = min(abs(x), 100)
    s = radd(s, Fraction(a if x >= 0 else -a))
    s = radd(s, Fraction(x * x + y * y, 1024))
    k += max(i % 13, i % 7, i % 11)
whole = math.trunc(s)
print(whole, math.trunc((s - whole) * 1024), err, k)

print("== stencil")
G = [[0] * 34 for _ in range(34)]
G[0] = [1000 * j for j in range(34)]
for sweep in range(18):
    X = [r[:] for r in G]
    for i in range(1, 33):
        for j in range(1, 33):
            X[i][j] = tdiv(G[i - 1][j] + G[i + 1][j] + G[i][j - 1] + G[i][j + 1], 4)
    G = X
print(sum(G[i][j] for i in range(1, 33) for j in range(1, 33)), G[1][1], G[6][20])
L = [[0] * 34 for _ in range(34)]
for i in range(1, 33):
    for j in range(1, 33):
        if (i * 5 + j * j) % 3 == 0:
            L[i][j] = 1
for sweep in range(15):
    for i in range(1, 33):
        L[i][0] = L[i][32]
        L[i][33] = L[i][1]
    for j in range(34):
        L[0][j] = L[32][j]
        L[33][j] = L[1][j]
    N = [r[:] for r in L]
    live = 0
    for i in range(1, 33):
        for j in range(1, 33):
            k = sum(L[i + a][j + b] for a in (-1, 0, 1) for b in (-1, 0, 1) if a or b)
            N[i][j] = int(k == 3 or (k == 2 and L[i][j] == 1))
            live += N[i][j]
    L = N
print(live)

print("== arrayops")
n = 200
a = [0] + [(i * 17) % 101 for i in range(1, n + 1)]
b = [0] + [(i * 29) % 89 for i in range(1, n + 1)]
total = 0
for k in range(1, 61):
    c = [0] + [abs(a[i] + 2 * b[i] - k) for i in range(1, n + 1)]
    new = a[:]
    for i in range(2, n + 1):
        new[i] = (a[i - 1] + c[i]) % 1009
    a = new
    a[1] = sum(c[1 : n + 1 : 2]) % 1009
    total += sum(a[i] * b[150 + i] for i in range(1, 51)) + max(c[1:]) - min(a[1:]) + sum(1 for v in c[1:] if v > 100)
    total %= 1000003
print("vectors", total, a[1], a[n])
m = [[0] * 21 for _ in range(21)]
for i in range(1, 21):
    for k in range(1, 21):
        m[i][k] = (i * k) % 7
for k in range(1, 41):
    t = [r[:] for r in m]
    for i in range(2, 20):
        for j in range(2, 20):
            t[i][j] = (m[i - 1][j] + m[i + 1][j] + m[i][j - 1] + m[i][j + 1] + k) % 11
    m = t
    for i in range(1, 21):
        m[i][1] = m[i][19]
        m[i][20] = m[i][2]
print("matrix ", sum(map(sum, m)), sum(m[i][i] for i in range(1, 21)), max(m[10][1:]))

print("== chartext")
vowels = totlen = order = 0
for p in range(1, 241):
    line = "the quick brown fox jumps over the lazy dog and runs away to sea"
    line = chr(ord("a") + p % 26) + line[1:]
    words = [w.ljust(12)[:12] for w in line.split()][:16]
    nw = len(words)
    words.sort()
    for w in words:
        totlen += len(w.rstrip())
        vowels += sum(1 for ch in w.rstrip() if ch in "aeiou")
    joined = (words[0].rstrip() + "-" + words[nw // 2 - 1].rstrip() + "-" + words[nw - 1]).ljust(40)[:40]
    order += ord(joined[0]) + len(joined.rstrip())
    if joined[:3] == "and":
        order += 1000
print(nw, vowels, totlen, order)
print(joined.rstrip())

print("== recurs")


def fib(n):
    return n if n < 2 else fib(n - 1) + fib(n - 2)


print("fib   ", fib(21))
seed = 4711
keys = []
for i in range(800):
    seed = (seed * 1103 + 12345) % 32749
    keys.append(seed)
keys.sort()
check = 0
for i in range(1, 800):
    check = (check * 3 + keys[i]) % 99991
print("sorted", check, keys[0], keys[799])
print("moves ", 2**12 - 1)

print("== chains")
table = [[] for _ in range(31)]
n = 17
made = digits = vowels = others = 0
uses = {}
for i in range(1, 6001):
    n = (n * 57 + 91) % 211
    w = ("SYM" + chr(65 + n % 26) + chr(48 + n % 10)).ljust(8)
    h = 0
    for ch in w:
        h = (h * 2 + ord(ch)) % 31
    if w not in table[h]:
        table[h].append(w)
        made += 1
    uses[w] = uses.get(w, 0) + 1
    ch = w[3]
    if ch in "AEIOU":
        vowels += 1
    elif ch in "BCDFGH":
        others += 2
    else:
        others += 1
    d = n % 10
    if d <= 4:
        digits += 1
    elif d in (7, 9):
        digits += 3
print("chains", made, max(map(len, table)), sum(uses.values()))
print("cases ", vowels, others, digits)

print("== intmix")
steps = longest = 0
for i in range(1, 1501):
    n, s = i, 0
    while n != 1:
        n = n // 2 if n % 2 == 0 else 3 * n + 1
        assert n < 2**31
        s += 1
    steps += s
    longest = max(longest, s)
print(steps, longest)
g = 0
for i in range(1, 2001):
    g += math.gcd((i * 7919) % 10007 + 1, (i * 104729) % 9973 + 1)
h = 12345
for i in range(1, 20001):
    h ^= h << 5
    assert h < 2**31
    h = (h + i) & 1048575
    h ^= h >> 3
print(g, h)
s = u = v = w = 0
for i in range(1, 20001):
    t = i % 64
    s += 1 + t + 2
    u += 2 * t * 4 + t * 1 + 0
    v += i % 8 + (i * 3) % 16 - 5 + 3
    if t + 1 > 60 and i % 2 == 1:
        w += t - 1 + 4
print(s, u, v, w)

print("== fmtio")
total = tags = 0
quarters = 0
for i in range(1, 601):
    total += i + i % 97
    quarters += i
    tags += 1
    if i % 2 == 0:
        tags += 2
assert quarters < 2**24  # every partial sum is exact in F_floating
print(total, tags, quarters // 4)

print("== dnewton")
# The three sums in decimals of 60 digits. A VAX's D_floating has 56 bits
# and G_floating 53, so a sum of a thousand terms is good to about 1 part
# in 10**13; each value printed is cut to a whole number, and "margin" is
# how far the exact value is from the nearest whole one, which has to be
# far more than that for the kernel to print the same in either format.
getcontext().prec = 60
D = Decimal


def margin(x):
    f = x - int(x)
    return min(f, 1 - f)


sm = D(0)
for i in range(1, 2001):
    x = D(i)
    y = x
    for j in range(12):
        y = (y + x / y) * D("0.5")
    sm += y
v = sm * 1000
print(int(v), "margin %.3g" % margin(v))
coef = [D(i + 1) for i in range(8)]
sm = D(0)
for i in range(1, 3001):
    x = D(i) / 4096
    p = coef[7]
    for j in range(6, -1, -1):
        p = p * x + coef[j]
    sm += p
v = sm * 100
print(int(v), "margin %.3g" % margin(v))
n = 10000
h = D(1) / n
sm = D(0)
for i in range(1, n + 1):
    t = (D(i) - D("0.5")) * h
    sm += 4 / (1 + t * t)
v = sm * h * 100000
print(int(v), "margin %.3g" % margin(v))

print("== elemloop")
n = 36
a = [[tmod(i * j, 7) - 3 for j in range(n + 1)] for i in range(n + 1)]
b = [[tmod(i + 2 * j, 5) - 2 for j in range(n + 1)] for i in range(n + 1)]
c = [[0] * (n + 1) for i in range(n + 1)]
d = [[1] * (n + 1) for i in range(n + 1)]
for j in range(1, n + 1):
    for i in range(1, n + 1):
        p = sum(a[i][k] * b[k][j] for k in range(1, n + 1))
        c[i][j] += p
        d[i][j] += p
        # Every partial sum is a whole number far below 2**24, exact in
        # F_floating.
        assert abs(p) + 1 < 2**20
t = u = 0
for j in range(1, n + 1):
    for i in range(1, n + 1):
        t += c[i][j] * (tmod(i + j, 3) + 1)
        u += d[i][j] * (tmod(i * j, 4) + 1)
print(t, u)
g = [[tmod(i * 37 + j * j * 11, 1009) for j in range(51)] for i in range(61)]
t = u = 0
for l in range(1, 13):
    s = [0] * 51
    m = [0] * 51
    for j in range(1, 51):
        s[j] = l
        m[j] = -1
        for i in range(1, 61):
            s[j] += g[i][j]
            if g[i][j] > m[j] and tmod(i + l, 4) != 0:
                m[j] = g[i][j]
    for j in range(1, 51):
        t += s[j] * tmod(j, 3)
        u += m[j]
print(t, u)
cnt = [0] * 16
for i in range(1, 9001):
    k = tmod(i * 7, 16)
    for j in range(1, tmod(i, 5) + 2):
        cnt[k] += j
print(sum(cnt[k] * (k + 1) for k in range(16)), cnt[0], cnt[15])
tot = [0, 0, 0, 0]
for i in range(1, 20001):
    tot[0] += tmod(i, 11)
    if tmod(i, 3) == 0:
        tot[1] += 1
    if tmod(i * 3, 977) > tot[2]:
        tot[2] = tmod(i * 3, 977)
for i in range(1, 100001):
    tot[3] += i
    if i >= 1500:
        break
tot[3] -= 1
print(*tot)
v = [i for i in range(121)]
w = [tmod(i, 9) - 4 for i in range(121)]
r = [0] * 9
for l in range(30):
    for j in range(1, 9):
        for i in range(1, 121):
            r[j] += v[i] * w[i] * j
            assert abs(r[j]) < 2**53  # exact in D and G
print(r[1], r[8])
