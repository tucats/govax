// Package strfn is PL/I's string built-in functions as Go functions on Go
// strings: the one definition of each that the preprocessor (prep, which
// runs them on its own values, the 1983 manual's 20.2.4) and the compiler's
// constant folding (sema) both call, and that tests of the run-time code
// are held to, as internal/mthrtl/mthfn is MTHRTL's
// (docs/planning/PHASE-124 - PLI strings bits and pictures.md, A.9 and the
// review's question 9).
//
// A string here is a CHARACTER value's characters, or a BIT value's bits
// written as the characters 0 and 1, first bit first (8.4: the order PUT
// LIST writes them in); the functions don't care which, except where the
// manual's rule is about characters. Positions count from 1, as PL/I's do,
// and 0 means "not there".
//
// A leaf package: it imports nothing of the compiler's.
package strfn

import "strings"

// MaxLength is the longest string PL/I has: 32767 characters (8.3) or bits
// (8.4).
const MaxLength = 32767

// SubstrOK reports whether SUBSTR(s, i, j) of a string n long lies inside
// it (19.2): 1 ≤ i ≤ n+1 and 0 ≤ j ≤ n−i+1.
func SubstrOK(n, i, j int64) bool {
	return i >= 1 && i <= n+1 && j >= 0 && j <= n-i+1
}

// Substr is SUBSTR(s, i, j), the j characters from position i, which must
// lie inside s (SubstrOK); j < 0 means "to the end", SUBSTR(s, i).
func Substr(s string, i, j int64) string {
	if j < 0 {
		j = int64(len(s)) - i + 1
	}

	return s[i-1 : i-1+j]
}

// Index is INDEX(s, c): where c first stands in s, or 0 if nowhere or if
// either is null (19.2).
func Index(s, c string) int64 {
	if s == "" || c == "" {
		return 0
	}

	return int64(strings.Index(s, c) + 1)
}

// Search is SEARCH(s1, s2): the position in s1 of its first character that
// is anywhere in s2, or 0 (19.2's examples and parameter text; Phase 124's
// A.14 on its first sentence).
func Search(s1, s2 string) int64 {
	for i := 0; i < len(s1); i++ {
		if strings.IndexByte(s2, s1[i]) >= 0 {
			return int64(i + 1)
		}
	}

	return 0
}

// Verify is VERIFY(s, c): the position in s of its first character that is
// nowhere in c, or 0 if every one is somewhere in it (19.2).
func Verify(s, c string) int64 {
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(c, s[i]) < 0 {
			return int64(i + 1)
		}
	}

	return 0
}

// Collate is COLLATE(): the 256 characters in ascending order (19.2).
func Collate() string {
	b := make([]byte, 256)
	for i := range b {
		b[i] = byte(i)
	}

	return string(b)
}

// Translate is TRANSLATE(s, c, d) (19.2): each character of s found in d,
// at the leftmost place it stands there, replaced by c's character at that
// place, c padded with blanks to d's length. hasD false is TRANSLATE(s, c),
// d being COLLATE().
func Translate(s, c, d string, hasD bool) string {
	if !hasD {
		d = Collate()
	}

	out := []byte(s)

	for i := range out {
		if j := strings.IndexByte(d, out[i]); j >= 0 {
			out[i] = ' '
			if j < len(c) {
				out[i] = c[j]
			}
		}
	}

	return string(out)
}

// Trim is TRIM(s, e, f) (19.2): the characters of e taken from s's left
// while its first is one of them, f's from its right likewise; a null e or
// f takes none. TRIM(s) is Trim(s, " ", " ").
func Trim(s, e, f string) string {
	return strings.TrimRight(strings.TrimLeft(s, e), f)
}

// Copy is COPY(s, n): n copies of s, n ≥ 0 (19.2). CopyOK says whether the
// result fits PL/I's longest string.
func Copy(s string, n int64) string {
	return strings.Repeat(s, int(n))
}

// CopyOK reports whether COPY of a string n long, count times, is at most
// MaxLength long.
func CopyOK(n int, count int64) bool {
	return n == 0 || count <= int64(MaxLength/n)
}

// Pad is s cut or padded with pad (a blank for characters, 0 for bits) on
// the right to n characters: PL/I's assignment to a fixed-length string
// (12.1) and its comparison of strings of unequal length.
func Pad(s string, n int, pad byte) string {
	if len(s) >= n {
		return s[:n]
	}

	return s + strings.Repeat(string(pad), n-len(s))
}

// Compare compares two strings as PL/I does (12.2.2, with IBM's padding,
// Phase 124's A.4): the shorter padded with pad on the right, then byte by
// byte as unsigned codes. It returns -1, 0, or 1.
func Compare(a, b string, pad byte) int {
	n := max(len(a), len(b))

	return strings.Compare(Pad(a, n, pad), Pad(b, n, pad))
}

// ComplementBits is ^s of a bit string: each bit complemented (12.2.1).
func ComplementBits(s string) string {
	b := []byte(s)
	for i, c := range b {
		b[i] = '0' + '1' - c
	}

	return string(b)
}

// CombineBits is a & b, or a | b when or is set, of two bit strings: the
// shorter padded with zeros on the right, the result as long as the longer
// (12.2.2, IBM's padding: Phase 124's A.4).
func CombineBits(a, b string, or bool) string {
	n := max(len(a), len(b))
	a, b = Pad(a, n, '0'), Pad(b, n, '0')
	out := make([]byte, n)

	for i := range n {
		one := a[i] == '1' && b[i] == '1'
		if or {
			one = a[i] == '1' || b[i] == '1'
		}

		out[i] = '0'
		if one {
			out[i] = '1'
		}
	}

	return string(out)
}

// Bool is BOOL(x, y, z) (19.2): for each pair of bits of x and y, the
// shorter padded with zeros on the right, the bit of z, a 4-bit string, at
// place 2·x+y+1: z's first bit for (0,0), its second for (0,1), its third
// for (1,0), its fourth for (1,1). z shorter than 4 bits is padded with
// zeros, longer cut.
func Bool(x, y, z string) string {
	n := max(len(x), len(y))
	x, y, z = Pad(x, n, '0'), Pad(y, n, '0'), Pad(z, 4, '0')
	out := make([]byte, n)

	for i := range n {
		out[i] = z[2*int(x[i]-'0')+int(y[i]-'0')]
	}

	return string(out)
}
