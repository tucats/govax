package console

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// The PL/I end-to-end harness (docs/planning/PHASE-120 - PLI first
// light.md, subtask 9; PHASE-119's Decision 20): each testdata/pli/name.pli
// is compiled by PLI, assembled by MACRO, linked by LINK against
// PLIGRTL, and run, and what it prints is compared with name.out, the
// expected terminal output followed by SHOW SYMBOL's line for $STATUS. PLI,
// MACRO, and LINK must say nothing, but for PLI's warnings in name.msg, a
// program's that converts implicitly (12.4.3). The expected output is worked by hand
// from the manual's rules and the phase docs' choices, never copied from a
// run. A file of another type in the directory (name.inc, a file a
// program's %INCLUDE names) is copied to the volume before any program
// runs. A program that reads the terminal has name.in, the lines typed;
// one that writes files has name.type, the files TYPE shows after it runs
// (Phase 128).
//
// A program a trap ends (FIXEDOVERFLOW, until Phase 127's conditions) has
// VMS's catch-all message and traceback in its output; their addresses
// aren't compared (maskCodeAddresses).
//
// The test terminal is 80 columns wide, so that is SYSPRINT's line size
// here.

// pliPrograms is the harness's directory.
var pliPrograms = filepath.Join("..", "..", "testdata", "pli")

// pliPagingPrograms are the programs also run with paging on (Decision 20:
// both paging modes for a subset).
var pliPagingPrograms = []string{"arealloc", "areas", "args", "arith", "arrays", "begins", "bitcvt", "bits", "bitsets", "builtin", "calendar", "chars", "conds", "control", "convert", "convfns", "decimal", "defined", "doarith", "doforms", "dynarray", "entries", "errcodes", "euclid", "evaluate", "finish", "floats", "funcs", "gotos", "heap", "initial", "layout", "ledger", "loops", "mathfns", "nonlocal", "numeric", "oncode", "onfaults", "overflow", "pictures", "pointers", "powers", "procs", "recurse", "refer", "referarr", "report", "scaled", "squares", "statics", "stock", "storfns", "strcvt", "strfns", "structs", "textproc", "treeheap", "varying"}

// pliKernels are the optimizer's kernels (docs/planning/PHASE-131 - PLI
// optimizer.md, Part A): small programs that spend their instructions in
// their own loops, as the corpus's programs don't, so that what /OPTIMIZE
// gains on them means something. Their expected output was computed
// outside govax. Phase 205's add what those don't show: words, floating
// values, parameters, static data, and stream output.
var pliKernels = []string{
	filepath.Join("..", "..", "testdata", "opt131", "kernels"),
	filepath.Join("..", "..", "testdata", "opt205", "kernels"),
}

// TestPLIPrograms runs the PL/I corpus, and the optimizer's kernels, in
// shards of corpusShardSize programs, each shard a subtest in a process of
// its own, so the shards run in parallel and no one subtest runs long (the
// 30-second rule, checked by tools/testtimes). Each shard runs its programs
// with paging off, and those in pliPagingPrograms with paging on, and each
// both ways, /NOOPTIMIZE and /OPTIMIZE (optimizerModes), each loader and
// mode on a console of its own. A program must print its .out both ways.
func TestPLIPrograms(t *testing.T) {
	testproc.Parallel(t)

	sources, err := filepath.Glob(filepath.Join(pliPrograms, "*.pli"))
	if err != nil || len(sources) == 0 {
		t.Fatalf("no programs in %s (%v)", pliPrograms, err)
	}

	for _, dir := range pliKernels {
		kernels, err := filepath.Glob(filepath.Join(dir, "*.pli"))
		if err != nil || len(kernels) == 0 {
			t.Fatalf("no kernels in %s (%v)", dir, err)
		}

		sources = append(sources, kernels...)
	}

	slices.SortFunc(sources, func(a, b string) int {
		return strings.Compare(filepath.Base(a), filepath.Base(b))
	})

	for shard := range slices.Chunk(sources, corpusShardSize) {
		first := strings.TrimSuffix(filepath.Base(shard[0]), ".pli")
		last := strings.TrimSuffix(filepath.Base(shard[len(shard)-1]), ".pli")

		t.Run(first+"-"+last, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			eachLoader(t, func(t *testing.T, paging bool) {
				runPLIShardBothWays(t, shard, paging)
			})
		})
	}
}

// runPLIShardBothWays runs a shard's programs in each of optimizerModes,
// and holds each program's output with /OPTIMIZE to its output without,
// logging what /OPTIMIZE gained (go test -v shows it).
func runPLIShardBothWays(t *testing.T, sources []string, paging bool) {
	t.Helper()

	printed := map[string]string{}
	counts := map[string]runCounts{}

	for _, mode := range optimizerModes {
		t.Run(mode.name, func(t *testing.T) {
			runPLIShard(t, sources, paging, mode.qualifier, func(t *testing.T, name, got string, cost runCounts) {
				before, ok := printed[name]
				if !ok {
					printed[name], counts[name] = got, cost

					return
				}

				if maskCodeAddresses(got) != maskCodeAddresses(before) {
					t.Errorf("RUN %s printed, with /OPTIMIZE:\n%s\nand without it:\n%s", strings.ToUpper(name), got, before)
				}

				logGain(t, name, counts[name], cost)
			})
		})
	}
}

// runPLIShard compiles (with PLI's qualifiers as given), assembles, links,
// and runs each source on one console, with paging as given, and hands
// what each program printed and what its run cost to ran.
func runPLIShard(t *testing.T, sources []string, paging bool, qualifiers string, ran func(t *testing.T, name, got string, cost runCounts)) {
	t.Helper()

	d, c, buf := shareFindConsole(t, paging)

	copyPLIIncludes(t, c, pliPrograms)

	for _, source := range sources {
		name := strings.TrimSuffix(filepath.Base(source), ".pli")
		if paging && !slices.Contains(pliPagingPrograms, name) {
			continue
		}

		t.Run(name, func(t *testing.T) {
			text, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}

			want, err := os.ReadFile(strings.TrimSuffix(source, ".pli") + ".out")
			if err != nil {
				t.Fatal(err)
			}

			upper := strings.ToUpper(name)
			deleteFilesAfter(t, d, upper)

			if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + upper + ".PLI"},
				rms.TextRecords, splitSource(string(text))); err != nil {
				t.Fatal(err)
			}

			// A program that converts between numbers and strings
			// implicitly has the warnings PLI must give in name.msg
			// (12.4.3); any other must compile without a word.
			messages, err := os.ReadFile(strings.TrimSuffix(source, ".pli") + ".msg")
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}

			buf.Reset()

			// PLI writes the object itself (its MACRO assembled in the
			// same command, which must say nothing of it), and LINK links
			// it.
			for _, command := range []string{"PLI" + qualifiers + " ", "LINK "} {
				shareFindRun(t, d, command+upper)

				expected := ""
				if strings.HasPrefix(command, "PLI") {
					expected = string(messages)
				}

				if out := buf.String(); out != expected {
					t.Fatalf("%s%s said:\n%s\nwant:\n%s", command, upper, out, expected)
				}

				buf.Reset()
			}

			// A program that reads the terminal has name.in, the lines
			// typed (Phase 128).
			input, err := os.ReadFile(strings.TrimSuffix(source, ".pli") + ".in")
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}

			c.In = strings.NewReader(string(input))

			// A program that uses an indexed file has name.fdl, which
			// CREATE/FDL makes the file from (its FILE NAME names it)
			// before the program runs: PL/I can't make one (Phase 129).
			// It is written to the volume here, as the source is, since
			// the files named for the program go after each run.
			if fdl, err := os.ReadFile(strings.TrimSuffix(source, ".pli") + ".fdl"); err == nil {
				if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + upper + ".FDL"},
					rms.TextRecords, splitSource(string(fdl))); err != nil {
					t.Fatal(err)
				}

				shareFindRun(t, d, "CREATE/FDL="+upper)

				if out := buf.String(); out != "" {
					t.Fatalf("CREATE/FDL=%s said:\n%s", upper, out)
				}
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}

			got, cost := countedRun(t, d, c, buf, upper)

			// A program that writes files has name.type, the files TYPE
			// shows after it runs, each line a file, their text after the
			// program's own output (Phase 128).
			got += typePLIFiles(t, d, buf, strings.TrimSuffix(source, ".pli")+".type")

			// A program ended by a trap shows where its code is, in the
			// message and the traceback, which moves whenever the code
			// generator changes; that isn't what the corpus checks.
			if maskCodeAddresses(got) != maskCodeAddresses(string(want)) {
				t.Errorf("RUN %s printed:\n%s\nwant:\n%s", upper, got, want)
			}

			ran(t, name, got, cost)
		})
	}
}

// typePLIFiles TYPEs each file named in list, a file of names one to a
// line, and returns what TYPE wrote; nothing if there is no list.
func typePLIFiles(t *testing.T, d *Dispatcher, buf *bytes.Buffer, list string) string {
	t.Helper()

	names, err := os.ReadFile(list)
	if os.IsNotExist(err) {
		return ""
	}

	if err != nil {
		t.Fatal(err)
	}

	var out strings.Builder

	for _, name := range strings.Fields(string(names)) {
		buf.Reset()

		if err := d.Dispatch("TYPE " + name); err != nil && !vmserrors.MessageInhibited(err) {
			fmt.Fprintf(buf, "%%%s\n", err)
		}

		out.WriteString(buf.String())
	}

	buf.Reset()

	return out.String()
}

// copyPLIIncludes copies every file of dir (testdata/pli or one of its
// directories) that isn't a program, an expected output, or the harness's
// own to the volume's [000000], where a program's %INCLUDE finds it beside
// the program.
func copyPLIIncludes(t *testing.T, c *Console, dir string) {
	t.Helper()

	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range files {
		switch filepath.Ext(file.Name()) {
		case ".pli", ".out", ".msg", ".in", ".type", ".fdl", ".md", ".txt", "":
			continue
		}

		if strings.HasPrefix(file.Name(), ".") {
			continue
		}

		text, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil {
			t.Fatal(err)
		}

		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + strings.ToUpper(file.Name())},
			rms.TextRecords, splitSource(string(text))); err != nil {
			t.Fatal(err)
		}
	}
}

// TestPLIModules runs testdata/pli/modules: programs of several
// compilations, a directory each (name/name.pli the main program, every
// other .pli file a compilation of its own), which share EXTERNAL and
// GLOBALDEF variables, or call each other, a .mar's MACRO and a .for's
// FORTRAN among them. Each source is compiled and assembled alone, then
// linked once per line of links.txt (the modules in that order, the image
// named for the directory), and every link must print name.out, as
// testdata/fortran/modules does for FORTRAN.
func TestPLIModules(t *testing.T) {
	testproc.Parallel(t)

	programs, err := filepath.Glob(filepath.Join(pliPrograms, "modules", "*"))
	if err != nil || len(programs) == 0 {
		t.Fatalf("no programs in %s (%v)", pliPrograms, err)
	}

	slices.Sort(programs)

	eachLoader(t, func(t *testing.T, paging bool) {
		if testproc.Isolate(t) {
			return
		}

		// Each way of compiling the PL/I modules on a console of its own
		// (optimizerModes); every link must print name.out both ways.
		for _, mode := range optimizerModes {
			t.Run(mode.name, func(t *testing.T) {
				d, c, buf := shareFindConsole(t, paging)

				for _, program := range programs {
					name := filepath.Base(program)

					t.Run(name, func(t *testing.T) {
						runPLIModule(t, d, c, buf, program, name, mode.qualifier)
					})
				}
			})
		}
	})
}

// runPLIModule builds and runs one of TestPLIModules's programs on a
// console.
func runPLIModule(t *testing.T, d *Dispatcher, c *Console, buf *bytes.Buffer, program, name, qualifiers string) {
	t.Helper()

	want, err := os.ReadFile(filepath.Join(program, name+".out"))
	if err != nil {
		t.Fatal(err)
	}

	links, err := os.ReadFile(filepath.Join(program, "links.txt"))
	if err != nil {
		t.Fatal(err)
	}

	sources, err := filepath.Glob(filepath.Join(program, "*.*"))
	if err != nil || len(sources) == 0 {
		t.Fatalf("no sources in %s (%v)", program, err)
	}

	// Each source is built by its language's commands: a .pli compiled
	// by PLI to its object, a .for by FORTRAN to its object, a .mar
	// assembled.
	builds := map[string][]string{".pli": {"PLI" + qualifiers + " "}, ".for": {"FORTRAN "}, ".mar": {"MACRO "}}

	type module struct {
		name     string
		commands []string
	}

	var modules []module

	for _, source := range sources {
		ext := filepath.Ext(source)

		commands, ok := builds[ext]
		if !ok {
			continue
		}

		text, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}

		upper := strings.ToUpper(strings.TrimSuffix(filepath.Base(source), ext))
		deleteFilesAfter(t, d, upper)

		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + upper + strings.ToUpper(ext)},
			rms.TextRecords, splitSource(string(text))); err != nil {
			t.Fatal(err)
		}

		modules = append(modules, module{upper, commands})
	}

	buf.Reset()

	for _, m := range modules {
		for _, command := range m.commands {
			shareFindRun(t, d, command+m.name)

			if out := buf.String(); out != "" {
				t.Fatalf("%s%s said:\n%s", command, m.name, out)
			}
		}
	}

	// library.txt, if there is one, makes object libraries of the
	// modules before any link: each line a library's name, then the
	// modules it holds (a FORTRAN library the program links with
	// LINK's /LIBRARY, Phase 130).
	if libraries, err := os.ReadFile(filepath.Join(program, "library.txt")); err == nil {
		for _, line := range strings.Split(string(libraries), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}

			deleteFilesAfter(t, d, fields[0])
			shareFindRun(t, d, "LIBRARY/CREATE "+fields[0]+" "+strings.Join(fields[1:], ","))

			if out := buf.String(); out != "" {
				t.Fatalf("LIBRARY/CREATE %s said:\n%s", fields[0], out)
			}
		}
	}

	image := strings.ToUpper(name)

	for _, order := range strings.Fields(string(links)) {
		shareFindRun(t, d, "LINK/EXECUTABLE="+image+" "+order)

		if out := buf.String(); out != "" {
			t.Fatalf("LINK %s said:\n%s", order, out)
		}

		if got := shareRun(t, d, buf, image); got != string(want) {
			t.Errorf("after LINK %s, RUN %s printed:\n%s\nwant:\n%s", order, image, got, want)
		}
	}
}

// pliPagingVariants are the programs of testdata/pli/variants whose builds
// also run with paging on: those that compute in every floating format.
var pliPagingVariants = []string{"formats", "numfmts"}

// TestPLIVariants runs testdata/pli/variants: programs built in variants,
// each line of builds.txt one build (a program, the file of what it should
// print, and PLI's qualifiers, /VARIANT's among them). A build's expected
// file is what PLI says (a variant may be reported by %INFORM or %WARN)
// followed by what RUN prints; MACRO and LINK must say nothing. Every
// build runs with paging off, and those of pliPagingVariants with paging
// on too, each loader on a console of its own. Each build is a subtest
// named by its line number in builds.txt.
func TestPLIVariants(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir := filepath.Join(pliPrograms, "variants")

	builds, err := os.ReadFile(filepath.Join(dir, "builds.txt"))
	if err != nil {
		t.Fatal(err)
	}

	eachLoader(t, func(t *testing.T, paging bool) {
		d, c, buf := shareFindConsole(t, paging)

		copyPLIIncludes(t, c, dir)

		for number, line := range strings.Split(string(builds), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
				continue
			}

			if len(fields) < 2 {
				t.Fatalf("builds.txt line %d: want a program and an output file: %q", number+1, line)
			}

			program, expected := fields[0], fields[1]
			qualifiers := strings.Join(fields[2:], " ")

			if paging && !slices.Contains(pliPagingVariants, program) {
				continue
			}

			t.Run(fmt.Sprintf("%s-%d", program, number+1), func(t *testing.T) {
				runPLIVariant(t, d, c, buf, dir, program, expected, qualifiers)
			})
		}
	})
}

// runPLIVariant builds one of TestPLIVariants's programs with PLI's
// qualifiers and holds what PLI and RUN print to the expected file.
func runPLIVariant(t *testing.T, d *Dispatcher, c *Console, buf *bytes.Buffer, dir, program, expected, qualifiers string) {
	t.Helper()

	text, err := os.ReadFile(filepath.Join(dir, program+".pli"))
	if err != nil {
		t.Fatal(err)
	}

	want, err := os.ReadFile(filepath.Join(dir, expected))
	if err != nil {
		t.Fatal(err)
	}

	upper := strings.ToUpper(program)
	deleteFilesAfter(t, d, upper)

	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + upper + ".PLI"},
		rms.TextRecords, splitSource(string(text))); err != nil {
		t.Fatal(err)
	}

	// A build whose PLI warns ends with a status, shown as cmd/govax
	// shows it.
	buf.Reset()

	if err := d.Dispatch("PLI" + qualifiers + " " + upper); err != nil && !vmserrors.MessageInhibited(err) {
		fmt.Fprintf(buf, "%%%s\n", err)
	}

	compiled := buf.String()

	for _, command := range []string{"LINK "} {
		buf.Reset()
		shareFindRun(t, d, command+upper)

		if out := buf.String(); out != "" {
			t.Fatalf("PLI%s, then %s%s said:\n%s", qualifiers, command, upper, out)
		}
	}

	if got := compiled + shareRun(t, d, buf, upper); got != string(want) {
		t.Errorf("PLI%s %s, then RUN, printed:\n%s\nwant:\n%s", qualifiers, upper, got, want)
	}
}
