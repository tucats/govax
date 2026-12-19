// Command gen writes internal/pli/sysdef's services_generated.go: each
// system service's arguments, as VSI's OpenVMS System Services Reference
// Manual describes them, for the PL/I modules that declare the services
// (docs/planning/PHASE-130 - PLI and VMS.md, A.5).
//
// The manual's text is a local file, not part of this repository, so
// building govax doesn't run gen. Run it by hand from the repository root
// when the table needs remaking:
//
//	go run ./internal/pli/sysdef/gen -vsi ~/Documents/"Technical Doc"/VMS
//
// It reads, from the directory -vsi names, VSI-system-services-1.txt and
// VSI-system-services-2.txt, the manual saved as text. Each service there
// has a "Format" line,
//
//	SYS$ASSIGN devnam ,chan ,[acmode] ,[mbxnam] ,[flags]
//
// its arguments in order, those in brackets optional, and an "Arguments"
// part with a block per argument: its name, then "OpenVMS Usage:",
// "Type:", "Access:", and "Mechanism:", each followed by a line holding
// the value. gen keeps those five things and nothing of the manual's
// prose.
//
// Two more sources trim what VSI says to what VMS 7.3 had. The services
// are those in govax's system service vector (vmsdef.P1VectorTable),
// less its data cells, spare entries, and second halves, and those VMS
// puts in shareable images (vmsdef.ImageServices). And where
// govax's own MACRO library (internal/bootdata/files/starlet.mar, written
// from DIGITAL's manuals and real MACRO's output) has a $name_S macro,
// a service's arguments are cut to the macro's count: an argument VSI
// added after VMS 7.3 (a flags longword at the end, most often) isn't one
// a VAX program can pass. A test holds the table to the macros' argument
// names.
//
// A service in the vector that VSI doesn't document is listed on the
// standard error; sysdef's overrides supply the ones a program may want
// ($TRNLOG, $CRELOG, $DELLOG, $CANWAK, and RMS's).
//
// gen also reads, from the same directory, "VSI OpenVMS RTL Library
// (LIB$) Manual.txt", whose routines are laid out the same way with a
// "Returns" block after the format (a usage block, "None.", or a
// sentence saying the routine doesn't return), and writes
// routines_generated.go: each LIB$ routine govax's LIBRTL provides
// (librtl.Routines), with what it returns and its arguments.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/librtl"
	"github.com/tucats/govax/internal/vmsdef"
)

// arg is one argument of a service: what the generated table holds.
type arg struct {
	name, usage, typ, access, mechanism string
	optional, repeats                   bool
}

func main() {
	vsi := flag.String("vsi", "", "the directory holding VSI's system services and LIB$ texts")
	macros := flag.String("macros", "internal/bootdata/files/starlet.mar", "govax's MACRO library source")
	out := flag.String("o", "internal/pli/sysdef/services_generated.go", "the services' file to write")
	libOut := flag.String("lib-o", "internal/pli/sysdef/routines_generated.go", "the LIB$ routines' file to write")

	flag.Parse()

	if *vsi == "" {
		fmt.Fprintln(os.Stderr, "gen: -vsi DIR is required")
		os.Exit(2)
	}

	if err := writeServices(*vsi, *macros, *out); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}

	if err := writeRoutines(filepath.Join(*vsi, "VSI OpenVMS RTL Library (LIB$) Manual.txt"), *libOut); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

// manual is what gen reads from a manual: each routine's arguments, and
// what each returns (a usage of "" for nothing).
type manual struct {
	args    map[string][]arg
	returns map[string]arg
}

// writeServices writes the system services' table.
func writeServices(dir, macros, out string) error {
	m := manual{args: map[string][]arg{}, returns: map[string]arg{}}

	for _, name := range []string{"VSI-system-services-1.txt", "VSI-system-services-2.txt"} {
		if err := readManual(filepath.Join(dir, name), m); err != nil {
			return err
		}
	}

	fillDetails(m.args)

	macroArgs, err := readMacros(macros)
	if err != nil {
		return err
	}

	// The services: the vector's, less what no program calls by name, and
	// those VMS puts in shareable images (SECURESHR's, $MOUNT, $DISMOU).
	var candidates []string

	for _, e := range vmsdef.P1VectorTable {
		if e.DataCell() || e.Jmp || strings.Contains(e.Name, "SPARE") || strings.Contains(e.Name, "DUMMY") ||
			regexp.MustCompile(`_[0-9]$`).MatchString(e.Name) {
			continue
		}

		candidates = append(candidates, e.Name)
	}

	candidates = append(candidates, vmsdef.ImageServiceNames()...)

	var names []string

	for _, name := range candidates {
		if _, ok := m.args[name]; !ok {
			fmt.Fprintln(os.Stderr, "gen: not in the manual:", name)

			continue
		}

		if cut, ok := macroArgs[name]; ok && len(m.args[name]) > len(cut) {
			m.args[name] = m.args[name][:len(cut)]
		}

		names = append(names, name)
	}

	var b strings.Builder

	b.WriteString("// Code generated by internal/pli/sysdef/gen from VSI's System Services\n")
	b.WriteString("// Reference Manual and govax's starlet.mar; DO NOT EDIT.\n\n")
	b.WriteString("package sysdef\n\n")
	b.WriteString("// generatedServices are the system services' arguments (gen's doc).\n")
	b.WriteString("var generatedServices = []Service{\n")
	writeEntries(&b, names, m, false)
	b.WriteString("}\n")

	return writeSource(out, b.String(), len(names), "services")
}

// writeRoutines writes the LIB$ routines' table.
func writeRoutines(path, out string) error {
	m := manual{args: map[string][]arg{}, returns: map[string]arg{}}

	if err := readManual(path, m); err != nil {
		return err
	}

	var names []string

	for _, r := range librtl.Routines {
		if !strings.HasPrefix(r.Name, "LIB$") {
			continue
		}

		if _, ok := m.args[r.Name]; !ok {
			fmt.Fprintln(os.Stderr, "gen: not in the LIB$ manual:", r.Name)

			continue
		}

		names = append(names, r.Name)
	}

	var b strings.Builder

	b.WriteString("// Code generated by internal/pli/sysdef/gen from VSI's OpenVMS RTL\n")
	b.WriteString("// Library (LIB$) Manual; DO NOT EDIT.\n\n")
	b.WriteString("package sysdef\n\n")
	b.WriteString("// generatedRoutines are the LIB$ routines' arguments and values (gen's doc).\n")
	b.WriteString("var generatedRoutines = []Routine{\n")
	writeEntries(&b, names, m, true)
	b.WriteString("}\n")

	return writeSource(out, b.String(), len(names), "routines")
}

// writeEntries writes each named entry of a table: a Service, or with
// returns a Routine, which has what it returns too.
func writeEntries(b *strings.Builder, names []string, m manual, returns bool) {
	sort.Strings(names)

	for _, name := range names {
		fmt.Fprintf(b, "{Name: %q, ", name)

		if r := m.returns[name]; returns && r.usage != "" {
			fmt.Fprintf(b, "Returns: ServiceArg{Usage: %q, Type: %q, Access: %q, Mechanism: %q}, ", r.usage, r.typ, r.access, r.mechanism)
		}

		b.WriteString("Args: []ServiceArg{\n")

		for _, a := range m.args[name] {
			if a.mechanism == "" {
				fmt.Fprintf(os.Stderr, "gen: %s's %s has no description\n", name, a.name)
			}

			fmt.Fprintf(b, "{Name: %q, Usage: %q, Type: %q, Access: %q, Mechanism: %q", a.name, a.usage, a.typ, a.access, a.mechanism)

			if a.optional {
				b.WriteString(", Optional: true")
			}

			if a.repeats {
				b.WriteString(", Repeats: true")
			}

			b.WriteString("},\n")
		}

		b.WriteString("}},\n")
	}
}

// writeSource formats Go source and writes it to a file.
func writeSource(out, text string, count int, what string) error {
	src, err := format.Source([]byte(text))
	if err != nil {
		return err
	}

	if err := os.WriteFile(out, src, 0o644); err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "gen: %d %s written to %s\n", count, what, out)

	return nil
}

// fillDetails completes the arguments whose blocks the manual doesn't
// repeat: a service ending in W (SYS$GETJPIW), whose description refers
// to the service without it, takes that one's argument of the same name,
// and $QIO's P2 to P6 take P1's ("varies").
func fillDetails(services map[string][]arg) {
	for name, args := range services {
		base := services[strings.TrimSuffix(name, "W")]

		for i := range args {
			a := &args[i]
			if a.usage != "" {
				continue
			}

			for _, b := range base {
				if b.name == a.name && b.usage != "" {
					a.usage, a.typ, a.access, a.mechanism = b.usage, b.typ, b.access, b.mechanism
				}
			}

			if a.usage == "" && regexp.MustCompile(`^p[2-6]$`).MatchString(a.name) {
				for _, b := range args {
					if b.name == "p1" {
						a.usage, a.typ, a.access, a.mechanism = b.usage, b.typ, b.access, b.mechanism
					}
				}
			}
		}
	}

}

// The lines that end a service's format and its arguments.
var formatEnds = map[string]bool{
	"C Prototype": true, "Arguments": true, "Argument": true, "Returns": true, "Returned": true, "Description": true, "": true,
}

// readManual adds each service or routine the manual's text describes to
// m, by its name (SYS$ASSIGN, LIB$GET_INPUT). One described twice keeps
// its first.
func readManual(path string, m manual) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var lines []string

	sc := bufio.NewScanner(strings.NewReader(string(data)))
	sc.Buffer(make([]byte, 1<<20), 1<<20)

	for sc.Scan() {
		lines = append(lines, strings.TrimSpace(strings.ReplaceAll(sc.Text(), " ", " ")))
	}

	for i := 0; i < len(lines); i++ {
		if lines[i] != "Format" {
			continue
		}

		j := i + 1

		// A format may give several services (SYS$FAO and SYS$FAOL), each
		// on a line of its own, continued on lines that begin with an
		// argument, a bracket, or a comma. Anything else ends it: a LIB$
		// routine's "Corresponding JSB Entry Point", a note, "Returns".
		var formats []string
		for ; j < len(lines) && !formatEnds[lines[j]]; j++ {
			switch {
			case formatName.MatchString(lines[j]) || len(formats) == 0:
				formats = append(formats, lines[j])
			case strings.ContainsAny(lines[j][:1], "[,abcdefghijklmnopqrstuvwxyz"):
				formats[len(formats)-1] += " " + lines[j]
			default:
				formats = append(formats, "") // ends the format
			}

			if formats[len(formats)-1] == "" {
				formats = formats[:len(formats)-1]

				break
			}
		}

		// The argument blocks run to the next service's format. (A
		// service's Description can't end them: an argument's own
		// prose may have a table whose heading is "Description".)
		k := j
		for k < len(lines) && lines[k] != "Format" {
			k++
		}

		// The arguments' blocks follow "Arguments" (or "Argument"); a
		// usage block before that heading is what a routine returns,
		// under "Returns" or "Returned" or no heading at all. A routine
		// that returns nothing says so in words ("None.").
		args := j
		for args < k && lines[args] != "Arguments" && lines[args] != "Argument" {
			args++
		}

		if args == k {
			args = j
		}

		var returned arg

		for u := j; u+7 < args; u++ {
			if strings.EqualFold(lines[u], "OpenVMS usage:") {
				returned = arg{usage: lines[u+1], typ: lines[u+3], access: lines[u+5], mechanism: lines[u+7]}

				break
			}
		}

		blocks := argumentBlocks(lines[args:k])

		for _, text := range formats {
			name, args, ok := parseFormat(text)
			if !ok {
				continue
			}

			if _, seen := m.args[name]; seen {
				continue
			}

			for n := range args {
				blk, found := blocks[args[n].name]
				if !found {
					// A format may write a name in the plural that its
					// block writes in the singular (defaulted-fields).
					blk, found = blocks[strings.TrimSuffix(args[n].name, "s")]
				}

				if found {
					args[n].usage, args[n].typ, args[n].access, args[n].mechanism = blk.usage, blk.typ, blk.access, blk.mechanism
				}
			}

			m.args[name] = args
			m.returns[name] = returned
		}

		i = j - 1
	}

	return nil
}

// formatName is a format line's service or routine name; VSI's text
// sometimes loses a service's leading S (YS$FORGET_RM).
var formatName = regexp.MustCompile(`^(S?YS|LIB)\$([A-Z0-9_]+)\b(.*)$`)

// argWord is a format line argument's name, which may be hyphenated
// (new-dir-addr).
var argWord = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_]*(-[A-Za-z0-9_]+)*`)

// parseFormat reads a format line: the service's name and its arguments,
// each optional if written inside brackets (as [acmode], or nested, as
// [,outlen [,outbuf]]); [p1]...[pn] is one argument that may be repeated.
func parseFormat(line string) (string, []arg, bool) {
	m := formatName.FindStringSubmatch(line)
	if m == nil {
		return "", nil, false
	}

	facility := "SYS$"
	if m[1] == "LIB" {
		facility = "LIB$"
	}

	name := facility + m[2]
	rest := m[3]

	var args []arg

	depth := 0

	for i := 0; i < len(rest); {
		switch c := rest[i]; {
		case c == '[':
			depth++
			i++
		case c == ']':
			depth--
			i++
		case strings.HasPrefix(rest[i:], "..."):
			if len(args) > 0 {
				args[len(args)-1].repeats = true
			}

			i += 3
		default:
			word := argWord.FindString(rest[i:])
			if word == "" || !strings.HasPrefix(rest[i:], word) {
				i++

				continue
			}

			if len(args) == 0 || !args[len(args)-1].repeats {
				args = append(args, arg{name: strings.ToLower(word), optional: depth > 0})
			}

			i += len(word)
		}
	}

	return name, args, true
}

// block is one argument's description: its usage, type, access, and
// mechanism.
type block struct {
	usage, typ, access, mechanism string
}

// blockLabels are an argument block's labels, in order.
var blockLabels = []string{"OpenVMS Usage:", "Type:", "Access:", "Mechanism:"}

// isLabel reports whether a line is one of blockLabels.
func isLabel(line string) bool {
	for _, l := range blockLabels {
		if strings.EqualFold(line, l) {
			return true
		}
	}

	return false
}

// argumentBlocks finds the argument blocks in a service's lines: a name
// followed by "OpenVMS Usage:" (or "usage:") and its value, then "Type:",
// "Access:", and "Mechanism:", each followed by its value. The text
// sometimes drops a label, or leaves a value blank; a label missing
// leaves its value empty, and so does one followed by another label.
func argumentBlocks(lines []string) map[string]block {
	blocks := map[string]block{}

	for i := 0; i+2 < len(lines); i++ {
		if !isLabel(lines[i+1]) || isLabel(lines[i]) {
			continue
		}

		var values [4]string

		at := i + 1

		for n, label := range blockLabels {
			if at >= len(lines) || !strings.EqualFold(lines[at], label) {
				continue
			}

			at++

			if at < len(lines) && !isLabel(lines[at]) {
				values[n] = strings.Join(strings.Fields(lines[at]), " ")
				at++
			}
		}

		blk := block{usage: values[0], typ: values[1], access: values[2], mechanism: values[3]}

		for _, word := range argWord.FindAllString(lines[i], -1) {
			name := strings.ToLower(word)
			if _, seen := blocks[name]; !seen {
				blocks[name] = blk
			}
		}

		i = at - 1
	}

	return blocks
}

// macroLine is a $name_S macro's definition.
var macroLine = regexp.MustCompile(`^\s*\.MACRO\s+\$([A-Z0-9_]+)_S\b(.*)$`)

// readMacros reads govax's MACRO library source for its $name_S macros'
// arguments, by service (SYS$ASSIGN), a continued line (ending in -)
// joined to the next.
func readMacros(path string) (map[string][]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	macros := map[string][]string{}
	lines := strings.Split(string(data), "\n")

	for i := 0; i < len(lines); i++ {
		m := macroLine.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}

		text := strings.TrimSpace(m[2])
		for strings.HasSuffix(text, "-") && i+1 < len(lines) {
			i++
			text = strings.TrimSuffix(text, "-") + strings.TrimSpace(lines[i])
		}

		var args []string

		for piece := range strings.SplitSeq(text, ",") {
			if name, _, _ := strings.Cut(strings.TrimSpace(piece), "="); name != "" {
				args = append(args, name)
			}
		}

		macros["SYS$"+m[1]] = args
	}

	return macros, nil
}
