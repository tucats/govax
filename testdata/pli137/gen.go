//go:build ignore

// Command gen writes the PL/I program's VMS round (docs/planning/PHASE-137 - PLI
// close-out.md, subtask 1): does a PL/I program govax's compiler made run on a real
// VMS, with PLIGRTL built there from its sources? It is testdata/f90r's pattern, for
// the PL/I corpus (testdata/pli, its modules and variants, and the optimizer's
// kernels) and PCALC, the milestone program. Run it from the repository root:
//
//	go run testdata/pli137/gen.go
//
// It writes exchange.cmd (the volume, each program compiled by govax both ways),
// pli137.com (VMS's build of PLIGRTL and of each program, and its run), and
// copyout.cmd.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	dir    = "testdata/pli137"
	volume = "testdata/disks/pli137-exchange.dsk"
	device = "DUA5:" // govax's: DUA2 is the author's XFER volume, mounted at startup

	// results is where copyout.cmd puts VMS's run: vax/roundN, beside the run the
	// tests read in vax/, until it's checked.
	results = dir + "/vax/round3"

	// blocks is the volume's size, an RD54's. headers and directories are
	// INITIALIZE's /HEADERS and /DIRECTORIES: an index file with room for every
	// file govax writes and VMS's run adds (an object and an image per program,
	// the files programs write, the log), so it never needs an extension header,
	// which VMS 7.1's file system failed on (testdata/f90r/README.md); and an MFD
	// with room for every directory.
	headers     = 6000
	directories = 800
)

// modes are the ways every program is compiled, each in a directory of its own:
// optimized (the default), and not.
var modes = []struct{ suffix, qualifier string }{
	{"", ""},
	{"N", "/NOOPTIMIZE"},
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func glob(pattern string) []string {
	names, err := filepath.Glob(pattern)
	check(err)
	slices.Sort(names)

	return names
}

func read(path string) string {
	text, err := os.ReadFile(path)
	check(err)

	return string(text)
}

func exists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

// stem is a path's file name with no type, in VMS's case.
func stem(path string) string {
	return strings.ToUpper(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
}

// rtlModules are PLIGRTL's modules, in plirtl.opt's order: its lines that name an
// object.
func rtlModules() []string {
	var modules []string

	for line := range strings.SplitSeq(read("internal/plirtl/plirtl.opt"), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "!") || !strings.HasSuffix(line, ".OBJ") {
			continue
		}

		modules = append(modules, stem(line[strings.LastIndex(line, ",")+1:]))
	}

	return modules
}

// sourceType is the file type of module m's source in the library's source
// directory: ".mar" for a MACRO module, or ".msg" for the library's message
// source file, which has no .mar and which the Message utility compiles.
func sourceType(m string) string {
	if _, err := os.Stat("internal/plirtl/mar/" + strings.ToLower(m) + ".mar"); err != nil {
		return ".msg"
	}

	return ".mar"
}

// buildCommand is the command that makes module m's object module: MACRO for a
// MACRO module, and MESSAGE for the message source file.
func buildCommand(m string) string {
	if sourceType(m) == ".msg" {
		return "MESSAGE"
	}

	return "MACRO/NOLIST"
}

// copyFile is exchange.cmd's line copying a host file to the volume.
func copyFile(ex *strings.Builder, host, target string) {
	fmt.Fprintf(ex, "COPY/QUIET \"%s\"/HOST %s\n", host, target)
}

// harnessFile says whether a file of testdata/pli is the harness's (a program, what
// it prints, PLI's warnings, the lines typed, the files to TYPE, an FDL) or a
// directory's, not a file the programs read or include.
func harnessFile(path string) bool {
	switch filepath.Ext(path) {
	case ".pli", ".out", ".msg", ".in", ".type", ".fdl", ".md", ".txt", "":
		return true
	}

	return strings.HasPrefix(filepath.Base(path), ".")
}

// dataFiles are the files of testdata/pli a program reads when it runs: those named
// for it (NAME.DAT), and those its source names (RECFILE.DAT). Include files are
// read by govax's compiler, here, and aren't needed on the VAX.
func dataFiles(source string, others []string) []string {
	text := strings.ToUpper(read(source))
	name := stem(source)

	var files []string

	for _, file := range others {
		if filepath.Ext(file) == ".inc" {
			continue
		}

		if stem(file) == name || strings.Contains(text, strings.ToUpper(filepath.Base(file))) {
			files = append(files, file)
		}
	}

	return files
}

// lines is a file's words, a line's at a time, if it exists.
func lines(path string) []string {
	if !exists(path) {
		return nil
	}

	return strings.Fields(read(path))
}

func main() {
	var ex, com, out strings.Builder

	modules := rtlModules()

	fmt.Fprintf(&ex, `! EXCHANGE.CMD - builds the PL/I round's exchange volume with govax. Written by
! testdata/pli137/gen.go. Run from the repository root:
!
!     govax --profile tbprobe --system-file none console < testdata/pli137/exchange.cmd
!
INITIALIZE/CONTAINER "%[1]s" /DEVICE=RD54 /HEADERS=%[4]d /DIRECTORIES=%[5]d PLI137
MOUNT/CONTAINER="%[1]s"/WRITE %[2]s
SET DEFAULT %[2]s[000000]
COPY/QUIET "%[3]s/pli137.com"/HOST PLI137.COM
CREATE/DIRECTORY %[2]s[PLIGRTL]
COPY/QUIET "internal/plirtl/plirtl.opt"/HOST %[2]s[PLIGRTL]PLIGRTL.OPT
COPY/QUIET "%[3]s/pli137.opt"/HOST %[2]s[PLIGRTL]PLI137.OPT
CREATE/DIRECTORY %[2]s[BLK137]
COPY/QUIET "%[3]s/blk137.mar"/HOST %[2]s[BLK137]BLK137.MAR
`, volume, device, dir, headers, directories)

	for _, m := range modules {
		copyFile(&ex, "internal/plirtl/mar/"+strings.ToLower(m)+sourceType(m), device+"[PLIGRTL]"+m+strings.ToUpper(sourceType(m)))
	}

	fmt.Fprint(&com, `$ ! PLI137.COM - does a PL/I program govax's compiler made run on VMS, with PLIGRTL
$ ! built here from its sources? (docs/planning/PHASE-137 - PLI close-out.md). Written by
$ ! testdata/pli137/gen.go. There's no VAX-11 PL/I compiler here, and none is needed:
$ ! each program's .MAR files came from govax's compiler, and VMS's MACRO and LINK do
$ ! the rest.
$ !
$ ! Run it with the exchange volume mounted, its [000000] the default directory:
$ !
$ !     @PLI137/OUTPUT=PLI137.LOG
$ !
$ SET NOON
$ ROOT = F$PARSE(F$ENVIRONMENT("DEFAULT"),,,"DEVICE")
$ !
$ ! BLK137, RMS's $READ straight after $CONNECT (blk137.mar says why): a MACRO
$ ! program of its own, first, so its answer comes back whatever follows.
$ !
$ SET DEFAULT 'ROOT'[BLK137]
$ WRITE SYS$OUTPUT "==== BLK137"
$ MACRO/NOLIST BLK137
$ LINK/NOMAP BLK137
$ RUN BLK137
$ SHOW SYMBOL $STATUS
$ !
$ ! PLIGRTL, from its sources. On VMS, LINK finds LIBRTL's symbols in IMAGELIB.
$ !
$ SET DEFAULT 'ROOT'[PLIGRTL]
$ WRITE SYS$OUTPUT "==== PLIGRTL"
`)

	for _, m := range modules {
		fmt.Fprintf(&com, "$ %s %s\n$ SHOW SYMBOL $STATUS\n", buildCommand(m), m)
	}

	// A name left from an earlier run in this session would be taken for the options
	// file: LINK translates PLIGRTL, and doesn't find the image this LINK is to make.
	fmt.Fprint(&com, `$ IF F$TRNLNM("PLIGRTL") .NES. "" THEN DEASSIGN PLIGRTL
$ LINK/SHAREABLE=PLIGRTL/MAP=PLIGRTL/FULL PLIGRTL/OPTIONS
$ SHOW SYMBOL $STATUS
$ DEFINE PLIGRTL 'ROOT'[PLIGRTL]PLIGRTL.EXE
$ !
$ ! PCALC, the milestone program, both ways: every one of fcalc's scripts run in its
$ ! name's order, as TestPcalcMilestone runs them; then the files the scripts wrote,
$ ! and ONESHOT.COM, PCALC as a foreign command.
$ !
`)

	writePcalc(&ex, &com)

	fmt.Fprint(&com, `$ !
$ ! The PL/I corpus and the optimizer's kernels, each program compiled by govax both
$ ! ways, each in a directory of its own, since a program may leave files behind it.
$ !
`)

	writeCorpus(&ex, &com)
	writeModules(&ex, &com)
	writeVariants(&ex, &com)

	fmt.Fprint(&com, `$ SET DEFAULT 'ROOT'[000000]
$ WRITE SYS$OUTPUT "==== END"
$ EXIT
$ !
$ ! ONE directory image modules [files]: assembles and links a program, makes the
$ ! indexed file its FDL describes, if it has one, and runs it with what it reads, if
$ ! anything; then TYPEs the files it wrote, FILES's list, separated by commas. MACRO
$ ! and LINK should say nothing.
$ !
$ ONE: SUBROUTINE
$   SET NOON
$   WRITE SYS$OUTPUT "==== ''P1'"
$   SET DEFAULT 'ROOT'['P1']
$   MACRO/NOLIST 'P3'
$   LINK/NOMAP/EXECUTABLE='P2' 'P3','ROOT'[PLIGRTL]PLI137/OPTIONS
$   IF F$SEARCH("''P2'.FDL") .NES. "" THEN CREATE/FDL='P2'
$   IF F$SEARCH("''P2'.IN") .NES. "" THEN DEFINE/USER_MODE SYS$INPUT 'P2'.IN
$   RUN 'P2'
$   SHOW SYMBOL $STATUS
$   N = 0
$ TYPES:
$   FILE = F$ELEMENT(N, ",", P4)
$   IF FILE .EQS. "," .OR. FILE .EQS. "" THEN GOTO TYPED
$   TYPE 'FILE'
$   N = N + 1
$   GOTO TYPES
$ TYPED:
$ ENDSUBROUTINE
$ !
$ ! LINKS directory image modules orders [library members]: assembles a program of
$ ! several modules, makes the object library P5 of the modules P6, if there is one,
$ ! and links and runs it in each order, the orders separated by spaces in P4.
$ !
$ LINKS: SUBROUTINE
$   SET NOON
$   WRITE SYS$OUTPUT "==== ''P1'"
$   SET DEFAULT 'ROOT'['P1']
$   MACRO/NOLIST 'P3'
$   IF P5 .NES. "" THEN LIBRARY/CREATE 'P5' 'P6'
$   N = 0
$ ORDERS:
$   ORDER = F$ELEMENT(N, " ", P4)
$   IF ORDER .EQS. " " .OR. ORDER .EQS. "" THEN GOTO LINKED
$   LINK/NOMAP/EXECUTABLE='P2' 'ORDER','ROOT'[PLIGRTL]PLI137/OPTIONS
$   RUN 'P2'
$   SHOW SYMBOL $STATUS
$   N = N + 1
$   GOTO ORDERS
$ LINKED:
$ ENDSUBROUTINE
$ !
$ ! RECORDS file: writes each of a file's records as it is.
$ !
$ RECORDS: SUBROUTINE
$   OPEN/READ RECORDS 'P1'
$ NEXT:
$   READ/END_OF_FILE=DONE RECORDS LINE
$   WRITE SYS$OUTPUT LINE
$   GOTO NEXT
$ DONE:
$   CLOSE RECORDS
$ ENDSUBROUTINE
`)

	fmt.Fprintf(&ex, "SET DEFAULT %s[000000]\nDISMOUNT %s\nEXIT\n", device, device)

	fmt.Fprintf(&out, `! COPYOUT.CMD - copies VMS's results off the exchange volume. Written by
! testdata/pli137/gen.go. Run from the repository root, after the VAX has dismounted it:
!
!     mkdir -p %[3]s/mar %[3]s/pcalc
!     govax --profile tbprobe --system-file none console < testdata/pli137/copyout.cmd
!
MOUNT/CONTAINER="%[2]s"/NOWRITE %[1]s
COPY/QUIET %[1]s[000000]PLI137.LOG "%[3]s/pli137.log"/HOST
COPY/QUIET %[1]s[PLIGRTL]PLIGRTL.MAP "%[3]s/pligrtl.map"/HOST
COPY/QUIET/BINARY %[1]s[PLIGRTL]PLIGRTL.EXE "%[3]s/pligrtl.exe"/HOST
COPY/QUIET %[1]s[PLIGRTL]PLIGRTL.OPT "%[3]s/mar/pligrtl.opt"/HOST
`, device, volume, results)

	for _, m := range modules {
		lower := strings.ToLower(m)
		fmt.Fprintf(&out, "COPY/QUIET %s[PLIGRTL]%s.OBJ \"%s/%s.obj\"/HOST\n", device, m, results, lower)
		fmt.Fprintf(&out, "COPY/QUIET %s[PLIGRTL]%s%s \"%s/mar/%s%s\"/HOST\n", device, m, strings.ToUpper(sourceType(m)), results, lower, sourceType(m))
	}

	// PCALC's objects and image, from its optimized build, so govax's MACRO and LINK
	// can be held to VMS's on the compiler's own output.
	for _, m := range pcalcModules() {
		lower := strings.ToLower(m)
		fmt.Fprintf(&out, "COPY/QUIET %s[PCALC]%s.OBJ \"%s/pcalc/%s.obj\"/HOST\n", device, m, results, lower)
		fmt.Fprintf(&out, "COPY/QUIET %s[PCALC]%s.MAR \"%s/pcalc/%s.mar\"/HOST\n", device, m, results, lower)
	}

	fmt.Fprintf(&out, "COPY/QUIET/BINARY %s[PCALC]PCALC.EXE \"%s/pcalc/pcalc.exe\"/HOST\n", device, results)
	fmt.Fprintf(&out, "DISMOUNT %s\nEXIT\n", device)

	write := func(name, text string) {
		check(os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644))
	}

	write("exchange.cmd", ex.String())
	write("pli137.com", com.String())
	write("copyout.cmd", out.String())
}

// writeCorpus writes the corpus's part: testdata/pli's programs and the optimizer's
// kernels, their sources and include files in [PLI], each program compiled from there
// into a directory of its own for each of modes, with the files it reads.
func writeCorpus(ex, com *strings.Builder) {
	sources := append(glob("testdata/pli/*.pli"), glob("testdata/opt131/kernels/*.pli")...)
	slices.SortFunc(sources, func(a, b string) int { return strings.Compare(filepath.Base(a), filepath.Base(b)) })

	var others []string

	for _, file := range glob("testdata/pli/*") {
		if info, err := os.Stat(file); err == nil && !info.IsDir() && !harnessFile(file) {
			others = append(others, file)
		}
	}

	fmt.Fprintf(ex, "CREATE/DIRECTORY %[1]s[PLI]\nSET DEFAULT %[1]s[PLI]\n", device)

	for _, source := range sources {
		copyFile(ex, source, stem(source)+".PLI")
	}

	for _, file := range others {
		if filepath.Ext(file) == ".inc" {
			copyFile(ex, file, strings.ToUpper(filepath.Base(file)))
		}
	}

	for _, source := range sources {
		name := stem(source)
		base := strings.TrimSuffix(source, ".pli")

		// A program PLI warns of (name.msg) is compiled /NOWARNINGS here: the
		// warnings are the corpus's to check, and the volume is to be made quietly.
		quiet := ""
		if exists(base + ".msg") {
			quiet = "/NOWARNINGS/SHOW=NOTERMINAL"
		}

		// The files TYPE shows after the program runs (name.type).
		types := strings.Join(lines(base+".type"), ",")

		for _, m := range modes {
			d := name + m.suffix
			fmt.Fprintf(ex, "CREATE/DIRECTORY %[1]s[%[2]s]\n", device, d)

			for _, file := range dataFiles(source, others) {
				copyFile(ex, file, device+"["+d+"]"+strings.ToUpper(filepath.Base(file)))
			}

			for _, ext := range []string{".in", ".fdl"} {
				if exists(base + ext) {
					copyFile(ex, base+ext, device+"["+d+"]"+name+strings.ToUpper(ext))
				}
			}

			fmt.Fprintf(ex, "PLI/MACRO=%[1]s[%[2]s]%[3]s.MAR/NOOBJECT%[4]s%[5]s %[3]s\n", device, d, name, m.qualifier, quiet)

			if types != "" {
				fmt.Fprintf(com, "$ CALL ONE %s %s %s \"%s\"\n", d, name, name, types)
			} else {
				fmt.Fprintf(com, "$ CALL ONE %s %s %s\n", d, name, name)
			}
		}
	}
}

// writeModules writes the programs of several modules (testdata/pli/modules), each
// both ways in a directory of its own: the PL/I modules compiled by PLI, the FORTRAN
// ones by FORTRAN, the MACRO ones as they are; each linked in every order links.txt
// gives, after the libraries library.txt names are made.
func writeModules(ex, com *strings.Builder) {
	for _, program := range glob("testdata/pli/modules/*") {
		name := stem(program)

		var objects []string

		for _, m := range modes {
			d := "M_" + name + m.suffix
			fmt.Fprintf(ex, "CREATE/DIRECTORY %[1]s[%[2]s]\nSET DEFAULT %[1]s[%[2]s]\n", device, d)

			objects = objects[:0]

			for _, file := range glob(filepath.Join(program, "*.*")) {
				upper := stem(file)

				switch filepath.Ext(file) {
				case ".pli":
					copyFile(ex, file, upper+".PLI")
					fmt.Fprintf(ex, "PLI/MACRO/NOOBJECT%s %s\n", m.qualifier, upper)
				case ".for":
					copyFile(ex, file, upper+".FOR")
					fmt.Fprintf(ex, "FORTRAN/MACRO/NOOBJECT %s\n", upper)
				case ".mar":
					copyFile(ex, file, upper+".MAR")
				default:
					continue
				}

				objects = append(objects, upper)
			}

			// The library library.txt names, if any: its name, then its modules,
			// made before any link. LINKS makes one; the corpus has no more.
			library := ""

			if libraries := filepath.Join(program, "library.txt"); exists(libraries) {
				var made []string

				for line := range strings.SplitSeq(read(libraries), "\n") {
					if fields := strings.Fields(line); len(fields) >= 2 {
						made = append(made, fields[0]+" "+strings.Join(fields[1:], ","))
					}
				}

				if len(made) > 1 {
					check(fmt.Errorf("%s: LINKS makes one library, not %d", libraries, len(made)))
				}

				library = " " + made[0]
			}

			orders := strings.Join(lines(filepath.Join(program, "links.txt")), " ")
			fmt.Fprintf(com, "$ CALL LINKS %s %s %s \"%s\"%s\n", d, name, strings.Join(objects, ","), orders, library)
		}
	}
}

// writeVariants writes testdata/pli/variants' builds, each line of builds.txt one, in
// a directory of its own named for the program and the line (V_GREETING3), compiled
// with the line's qualifiers from [VARIANTS], where the sources and what they include
// are.
func writeVariants(ex, com *strings.Builder) {
	const vd = "testdata/pli/variants"

	fmt.Fprintf(ex, "CREATE/DIRECTORY %[1]s[VARIANTS]\nSET DEFAULT %[1]s[VARIANTS]\n", device)

	for _, file := range glob(vd + "/*") {
		if ext := filepath.Ext(file); ext != ".out" && ext != ".txt" {
			copyFile(ex, file, strings.ToUpper(filepath.Base(file)))
		}
	}

	for number, line := range strings.Split(read(vd+"/builds.txt"), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.HasPrefix(fields[0], "#") {
			continue
		}

		name := strings.ToUpper(fields[0])
		d := fmt.Sprintf("V_%s%d", name, number+1)

		// The build's messages are its expected file's to check; the volume is made
		// quietly.
		qualifiers := strings.Join(fields[2:], "") + "/NOWARNINGS/SHOW=NOTERMINAL"

		fmt.Fprintf(ex, "CREATE/DIRECTORY %[1]s[%[2]s]\n", device, d)
		fmt.Fprintf(ex, "PLI/MACRO=%[1]s[%[2]s]%[3]s.MAR/NOOBJECT%[4]s %[3]s\n", device, d, name, qualifiers)
		fmt.Fprintf(com, "$ CALL ONE %s %s %s\n", d, name, name)
	}
}

// pcalcModules are PCALC's modules in compiles.txt's order, the main program last.
func pcalcModules() []string {
	return strings.Fields(read("internal/pcalc/src/compiles.txt"))
}

// writePcalc writes PCALC's part: its sources and include files in [PCALCSRC], each
// way it is built in a directory of its own, /G_FLOAT, with fcalc's scripts and the
// files they run beside it.
func writePcalc(ex, com *strings.Builder) {
	const fc = "testdata/fcalc"

	modules := pcalcModules()
	scripts := glob(fc + "/*.in")
	files := glob(fc + "/files/*")

	var expected []string
	for _, file := range glob(fc + "/expected/*") {
		expected = append(expected, strings.ToUpper(filepath.Base(file)))
	}

	fmt.Fprintf(ex, "CREATE/DIRECTORY %[1]s[PCALCSRC]\nSET DEFAULT %[1]s[PCALCSRC]\n", device)

	for _, file := range glob("internal/pcalc/src/*") {
		if ext := filepath.Ext(file); ext == ".pli" || ext == ".inc" {
			copyFile(ex, file, strings.ToUpper(filepath.Base(file)))
		}
	}

	// The main program first in LINK's list, so the image is named for it.
	link := modules[len(modules)-1] + "," + strings.Join(modules[:len(modules)-1], ",")

	for _, m := range modes {
		d := "PCALC" + m.suffix
		fmt.Fprintf(ex, "CREATE/DIRECTORY %[1]s[%[2]s]\n", device, d)

		for _, file := range append(append(scripts, files...), fc+"/oneshot.com") {
			copyFile(ex, file, device+"["+d+"]"+strings.ToUpper(filepath.Base(file)))
		}

		for _, module := range modules {
			fmt.Fprintf(ex, "PLI/G_FLOAT/MACRO=%[1]s[%[2]s]%[3]s.MAR/NOOBJECT%[4]s %[3]s\n", device, d, module, m.qualifier)
		}

		fmt.Fprintf(com, `$ WRITE SYS$OUTPUT "==== %[1]s"
$ SET DEFAULT 'ROOT'[%[1]s]
$ MACRO/NOLIST %[2]s
$ LINK/NOMAP/EXECUTABLE=PCALC %[3]s,'ROOT'[PLIGRTL]PLI137/OPTIONS
$ SHOW SYMBOL $STATUS
`, d, strings.Join(modules, ","), link)

		for _, script := range scripts {
			name := stem(script)
			fmt.Fprintf(com, `$ WRITE SYS$OUTPUT "==== %[1]s.%[2]s"
$ DEFINE/USER_MODE SYS$INPUT %[2]s.IN
$ RUN PCALC
$ SHOW SYMBOL $STATUS
`, d, name)
		}

		// Not TYPE: the files' records are shown as they are.
		for _, file := range expected {
			fmt.Fprintf(com, "$ WRITE SYS$OUTPUT \"==== %s.%s\"\n$ CALL RECORDS %s\n", d, stem(file), file)
		}

		fmt.Fprintf(com, `$ WRITE SYS$OUTPUT "==== %[1]s.ONESHOT"
$ DEFINE CALC$IMAGE 'ROOT'[%[1]s]PCALC.EXE
$ @ONESHOT
$ SHOW SYMBOL $STATUS
$ DEASSIGN CALC$IMAGE
`, d)
	}
}
