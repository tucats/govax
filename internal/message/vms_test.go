package message

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The tests in this file hold the compiler to what VMS 7.1's MESSAGE made
// of the sources of Phase 214's probe (testdata/msg214): the object modules
// and the listings in its vax directory.

// probeDir is the probe's directory.
var probeDir = filepath.Join("..", "..", "testdata", "msg214")

// probeSources reads sources of the probe by name, as the MESSAGE command
// would be given them.
func probeSources(t testing.TB, names ...string) []Source {
	t.Helper()

	var sources []Source

	for _, name := range names {
		text, err := os.ReadFile(filepath.Join(probeDir, name+".msg"))
		if err != nil {
			t.Fatal(err)
		}

		sources = append(sources, Source{
			Name: strings.ToUpper(name),
			Spec: "DUA1:[MSG214]" + strings.ToUpper(name) + ".MSG;1",
			Text: text,
		})
	}

	return sources
}

// vmsObject is what a test needs of an object module that VMS's MESSAGE
// wrote.
type vmsObject struct {
	module, ident string
	symbols       []Symbol          // in the module's order
	sections      map[string][]byte // the bytes stored in each program section
}

// readVMSObject reads an object module of the probe. It understands the
// records and the commands that the Message utility writes
// (docs/planning/MESSAGE-FORMAT.md, section 5) and stops the test at any
// other.
func readVMSObject(t testing.TB, name string) vmsObject {
	t.Helper()

	object, err := os.ReadFile(filepath.Join(probeDir, "vax", name))
	if err != nil {
		t.Fatal(err)
	}

	var (
		o        = vmsObject{sections: map[string][]byte{}}
		names    []string // program sections in the order defined
		stack    []int64
		current  string
		location int
	)

	// A host copy of a VMS object file is its records, each after a word
	// with its length and padded to an even length.
	for at := 0; at+2 <= len(object); {
		n := int(binary.LittleEndian.Uint16(object[at:]))
		r := object[at+2 : at+2+n]
		at += 2 + n + n&1

		switch r[0] {
		case 0: // a header record: subtype 0 has the module's name and version
			if r[1] == 0 {
				o.module = string(r[6 : 6+int(r[5])])
				rest := r[6+int(r[5]):]
				o.ident = string(rest[1 : 1+int(rest[0])])
			}

		case 1: // a global symbol directory record
			for p := 1; p < len(r); {
				switch r[p] {
				case 0: // a program section: alignment, flags, allocation, name
					allocation := int(binary.LittleEndian.Uint32(r[p+4:]))
					name := string(r[p+9 : p+9+int(r[p+8])])
					names = append(names, name)
					o.sections[name] = make([]byte, allocation)
					p += 9 + len(name)
				case 1: // a symbol definition: type, flags, section, value, name
					name := string(r[p+10 : p+10+int(r[p+9])])
					o.symbols = append(o.symbols, Symbol{Name: name, Value: binary.LittleEndian.Uint32(r[p+5:])})
					p += 10 + len(name)
				default:
					t.Fatalf("%s: directory entry of type %d", name, r[p])
				}
			}

		case 2: // a text record
			for p := 1; p < len(r); {
				c := r[p]

				switch {
				case c >= 0x80: // store immediate: 256-c bytes follow
					count := 256 - int(c)
					copy(o.sections[current][location:], r[p+1:p+1+count])
					location += count
					p += 1 + count
				case c == 0x01: // stack a signed byte
					stack = append(stack, int64(int8(r[p+1])))
					p += 2
				case c == 0x04: // stack a program section's base plus a byte
					stack = append(stack, int64(r[p+1])<<32|int64(r[p+2]))
					p += 3
				case c == 0x50: // set the location from the stack
					top := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					current, location = names[top>>32], int(top&0xFFFFFFFF)
					p++
				case c == 0x2A, c == 0x27: // store a relative longword, store repeated bytes
					stack = stack[:len(stack)-2]
					location += 4
					p++
				default:
					t.Fatalf("%s: text command %02X", name, c)
				}
			}
		}
	}

	return o
}

// vmsListingBody reads a listing of the probe and returns the lines that
// show the sources: everything but the page headings, the blank lines of the
// layout, and the summary. The second result is the summary line.
func vmsListingBody(t testing.TB, name string) ([]string, string) {
	t.Helper()

	listing, err := os.ReadFile(filepath.Join(probeDir, "vax", name))
	if err != nil {
		t.Fatal(err)
	}

	var body []string

	lines := strings.Split(string(listing), "\n")

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSuffix(lines[i], "\r")

		switch {
		case strings.HasPrefix(line, "\f"):
			// A page heading is this line and the next.
			i++
		case strings.TrimSpace(line) == "":
			// The layout's blank lines. A blank source line still
			// has its number.
		case strings.HasPrefix(line, "There were "):
			return body, line
		default:
			body = append(body, line)
		}
	}

	t.Fatalf("%s has no summary line", name)

	return nil, ""
}

// compileCase is one compilation of the probe: its sources, and the files
// in which VMS answered.
type compileCase struct {
	sources []string
	listing string // VMS's listing
	object  string // VMS's object module, or empty when VMS wrote none
}

// compileCases lists every compilation of the probe that has a listing.
func compileCases() []compileCase {
	cases := []compileCase{
		{[]string{"ma"}, "ma.lis", "ma.obj"},
		{[]string{"mf"}, "mf.lis", "mf.obj"},
		{[]string{"ml"}, "ml.lis", "ml.obj"},
		{[]string{"mt"}, "mt.lis", ""},
		{[]string{"ma", "mg"}, "c07.lis", "c07.obj"},
		{[]string{"mg", "ma"}, "c08.lis", "c08.obj"},
		{[]string{"mg"}, "c11.lis", "c11.obj"},
	}

	// The 40 sources with one question each. VMS wrote an object module
	// for those that it accepted.
	accepted := map[string]bool{}
	for _, n := range []string{"02", "05", "06", "07", "11", "12", "13", "14", "20", "24", "25", "26", "27", "28",
		"30", "31", "33", "34", "35", "36", "40"} {
		accepted[n] = true
	}

	for i := 1; i <= 40; i++ {
		n := string([]byte{'0' + byte(i/10), '0' + byte(i%10)})

		c := compileCase{sources: []string{"e" + n}, listing: "e" + n + ".lis"}
		if accepted[n] {
			c.object = "e" + n + ".obj"
		}

		cases = append(cases, c)
	}

	return cases
}

// knownDifferences lists, by listing, the lines where govax's answer is
// known to differ from VMS's, each with govax's line. A test fails when a
// listed difference is gone, so that the list stays true.
var knownDifferences = map[string]map[string]string{
	// E36's second facility number is the expression (1@10)-13. VMS makes
	// it 13, where 1024-13 is 1011, and where the same forms give the
	// expected values in .BASE and .LITERAL (MF). govax evaluates it as
	// written. The phase doc lists it for a second round at the VAX.
	"e36.lis": {
		"                         0000080D     6 \t.FACILITY\tMSGH,(1@10)-13 /PREFIX=H_":    "                         00000BF3     6 \t.FACILITY\tMSGH,(1@10)-13 /PREFIX=H_",
		"                         080D800A     8 EXPR\t<facility (1@10)-13, which is 1011>": "                         0BF3800A     8 EXPR\t<facility (1@10)-13, which is 1011>",
	},
}

// TestVMSListings compiles each source of the probe and compares the
// listing's body with VMS's: every line's value, every diagnostic's place,
// marker, and text, and the count in the summary.
func TestVMSListings(t *testing.T) {
	t.Parallel()

	for _, c := range compileCases() {
		t.Run(strings.TrimSuffix(c.listing, ".lis"), func(t *testing.T) {
			t.Parallel()

			r := Compile(probeSources(t, c.sources...))
			want, summary := vmsListingBody(t, c.listing)
			got := r.listingBody()

			differences := knownDifferences[c.listing]
			seen := 0

			for i := 0; i < len(got) || i < len(want); i++ {
				g, w := "", ""
				if i < len(got) {
					g = got[i]
				}

				if i < len(want) {
					w = want[i]
				}

				if g == w {
					continue
				}

				if differences[w] == g && g != "" {
					seen++

					continue
				}

				t.Errorf("line %d of the listing's body:\n got %q\nwant %q", i+1, g, w)
			}

			if seen != len(differences) {
				t.Errorf("%d of the %d known differences were seen: bring the list up to date", seen, len(differences))
			}

			if got := r.Summary(); got != summary {
				t.Errorf("summary:\n got %q\nwant %q", got, summary)
			}

			if (c.object != "") != r.OK() && c.listing != "e38.lis" {
				t.Errorf("OK() = %v with status %08X, and VMS wrote an object module: %v", r.OK(), r.Status, c.object != "")
			}
		})
	}
}

// TestVMSObjects compiles each source that VMS accepted and compares the
// symbols, in the object module's order, and the bytes of the message
// section with VMS's.
func TestVMSObjects(t *testing.T) {
	t.Parallel()

	for _, c := range compileCases() {
		if c.object == "" || c.object == "e36.obj" {
			continue
		}

		t.Run(strings.TrimSuffix(c.object, ".obj"), func(t *testing.T) {
			t.Parallel()

			r := Compile(probeSources(t, c.sources...))
			vms := readVMSObject(t, c.object)

			if !r.OK() {
				t.Fatalf("status %08X: %v", r.Status, r.Diagnostics)
			}

			// The object module lists the symbols last defined first.
			if len(r.Symbols) != len(vms.symbols) {
				t.Fatalf("%d symbols, VMS has %d", len(r.Symbols), len(vms.symbols))
			}

			for i, want := range vms.symbols {
				if got := r.Symbols[len(r.Symbols)-1-i]; got != want {
					t.Errorf("symbol %d: got %s = %08X, want %s = %08X", i, got.Name, got.Value, want.Name, want.Value)
				}
			}

			got, err := r.Section.Bytes()
			if err != nil {
				t.Fatal(err)
			}

			if want := vms.sections["MSG$SECTION"]; !bytes.Equal(got, want) {
				t.Errorf("the section differs from VMS's: %d bytes, want %d", len(got), len(want))
			}

			// The module's version is .IDENT's, or 0. Its name is
			// .TITLE's when there is one source; the rule for more
			// is the command's (the object file's name).
			wantIdent := r.Ident
			if wantIdent == "" {
				wantIdent = "0"
			}

			if vms.ident != wantIdent {
				t.Errorf("ident %q, VMS has %q", r.Ident, vms.ident)
			}

			if len(c.sources) == 1 {
				wantModule := r.Module
				if wantModule == "" {
					wantModule = strings.ToUpper(c.sources[0])
				}

				if vms.module != wantModule {
					t.Errorf("module %q, VMS has %q", r.Module, vms.module)
				}
			}
		})
	}
}

// TestVMSStatus checks the status that a compilation ends with against the
// $STATUS that DCL showed after VMS's (the probe's capture), without the
// bit that says the message was already displayed.
func TestVMSStatus(t *testing.T) {
	t.Parallel()

	tests := map[string]uint32{
		"ma":  StatusNormal,
		"e01": StatusSymTooLong,
		"e03": StatusBadValue,
		"e09": StatusNoSeverity,
		"e10": StatusDupSymbol,
		"e17": StatusSyntax,
		"e22": StatusDupMessage,
		"e32": StatusSyntax, // a syntax error and a missing severity
		"e38": StatusNoMessages,
		"e39": StatusConflictFac,
		"mt":  StatusSharedConf,
	}

	for name, want := range tests {
		r := Compile(probeSources(t, name))
		if r.Status != want {
			t.Errorf("%s: status %08X, want %08X", name, r.Status, want)
		}

		if r.NoMessages != (name == "e38") {
			t.Errorf("%s: NoMessages = %v", name, r.NoMessages)
		}
	}
}

// TestVMSListingFiles writes the whole listing of each compilation of the
// probe and compares it with VMS's file: the page headings, where each page
// ends, the lines, and the summary. The times, the compiler's name, and the
// command line are taken from VMS's file. The lines of the known
// differences are VMS's.
func TestVMSListingFiles(t *testing.T) {
	t.Parallel()

	cases := compileCases()
	cases = append(cases,
		compileCase{sources: []string{"ma"}, listing: "c03.lis"},
		compileCase{sources: []string{"ma"}, listing: "c09.lis"},
		compileCase{sources: []string{"ma"}, listing: "ma_ns.lis"},
		compileCase{sources: []string{"ma"}, listing: "ma_fn.lis"},
	)

	for _, c := range cases {
		t.Run(strings.TrimSuffix(c.listing, ".lis"), func(t *testing.T) {
			t.Parallel()

			data, err := os.ReadFile(filepath.Join(probeDir, "vax", c.listing))
			if err != nil {
				t.Fatal(err)
			}

			want := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")

			// The first heading has the time of the compilation, and
			// each heading's second line has its source's date and
			// specification.
			stamp := func(s string) time.Time {
				s = s[:4] + strings.ToLower(s[4:6]) + s[6:]

				at, err := time.Parse("_2-Jan-2006 15:04:05", s)
				if err != nil {
					t.Fatal(err)
				}

				return at
			}

			sources := probeSources(t, c.sources...)
			n := 0

			for i, line := range want {
				if strings.HasPrefix(line, "\f") && n < len(sources) {
					second := want[i+1]
					if spec := strings.TrimSpace(second[83:]); spec == sources[n].Spec {
						sources[n].Revised = stamp(second[61:81])
						n++
					}
				}
			}

			if n != len(sources) {
				t.Fatalf("the listing has headings for %d of the %d sources", n, len(sources))
			}

			r := Compile(sources)

			got := r.Listing(ListingOptions{
				Processor: "Message T02-12",
				Compiled:  stamp(want[0][62:82]),
				Command:   want[len(want)-1],
			})

			differences := knownDifferences[c.listing]

			for i := 0; i < len(got) || i < len(want); i++ {
				g, w := "", ""
				if i < len(got) {
					g = got[i]
				}

				if i < len(want) {
					w = want[i]
				}

				if g != w && (g == "" || differences[w] != g) {
					t.Errorf("line %d of the listing:\n got %q\nwant %q", i+1, g, w)
				}
			}
		})
	}
}

// TestTerminal checks what the command shows at the terminal against the
// probe's capture of VMS's (cases E32, E38, and E39).
func TestTerminal(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"ma": nil,
		"e32": {
			"                                      4 \t.SEVERITY\tBOGUS",
			"%MESSAGE-F-SYNTAX, error parsing 'BOGUS'",
			"                                      5 GOOD\t<a good message after the question>",
			"%MESSAGE-E-NOSEVER, severity unspecified, ERROR used",
			"",
			"There were 2 errors, 0 warnings, and 0 informational messages issued.",
		},
		"e38": {
			"%MESSAGE-E-NOMSGS, no messages defined",
			"",
			"There were 0 errors, 0 warnings, and 0 informational messages issued.",
		},
		"e39": {
			"                                      9 \t.FACILITY\tMSGH,1010 /PREFIX=H_",
			"%MESSAGE-E-CONFFAC, facility definition conflicts with previous definition",
			"",
			"There were 1 error, 0 warnings, and 0 informational messages issued.",
		},
	}

	for name, want := range tests {
		got := Compile(probeSources(t, name)).Terminal()
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}
}
