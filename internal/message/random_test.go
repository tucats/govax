package message_test

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// randomCases is how many cases TestMessageRandom214 makes.
const randomCases = 60

// TestMessageRandom214 holds the whole path of a message, from its
// source to $GETMSG, to a model
// (docs/planning/PHASE-214 - message utility.md, "Testing").
//
// Each case makes message source files at random, within the language's
// limits, and puts them where a process finds messages: linked into the
// program, linked into a shareable image that the program uses, behind a
// message pointer, and in the process message file. MESSAGE compiles
// them, LINK links them, and a MACRO program asks $GETMSG for every
// value that the sources define, and for some that they don't, each
// with a severity and control bits of its own. The model is the list of
// the generated definitions, searched in VMS's order. It knows nothing
// of the compiler, the linker, or the section's format.
//
// A case is its number: case n comes from the seed n, so a failure names
// the case that reproduces it. GOVAX_MSG_SEED=n starts at case n, and
// GOVAX_MSG_RANDOM=n makes n cases instead of randomCases.
func TestMessageRandom214(t *testing.T) {
	t.Parallel()

	count, first := randomCases, 1

	if n, err := strconv.Atoi(os.Getenv("GOVAX_MSG_RANDOM")); err == nil {
		count = n
	}

	if n, err := strconv.Atoi(os.Getenv("GOVAX_MSG_SEED")); err == nil {
		first = n
	}

	r := newRandomRun(t)
	modules, lookups, found, cut := 0, 0, 0, 0

	// How much the run covered, for a reader of "go test -v".
	defer func() {
		t.Logf("%d cases from %d: %d modules, %d lookups, %d of them found in a module, %d cut short by the buffer",
			count, first, modules, lookups, found, cut)
	}()

	for seed := first; seed < first+count; seed++ {
		c := randomCase(seed)
		got := r.run(c)

		modules += len(c.modules)
		lookups += len(c.lookups)

		if len(got) != len(c.lookups) {
			t.Fatalf("case %d: the program printed %d lines for %d lookups:\n%s\n%s",
				seed, len(got), len(c.lookups), strings.Join(got, "\n"), c.describe())
		}

		for i, value := range c.lookups {
			want, inModule := c.model(value)
			if inModule {
				found++
			}

			if strings.HasPrefix(want, fmt.Sprintf("%08X ", ssBufferOvf)) {
				cut++
			}

			if got[i] != want {
				t.Fatalf("case %d, lookup %d, value %08X:\n got %q\nwant %q\n%s", seed, i+1, value, got[i], want, c.describe())
			}
		}
	}
}

// A randomMessage is one generated definition: the model's entry.
type randomMessage struct {
	// code is the message's value without its severity and control
	// bits: the facility, the facility-specific bit, and the number.
	code uint32

	// facility is the name of the message's facility in its module, and
	// ident and text are the message's own.
	facility, ident, text string

	// fao and user are /FAO_COUNT and /USER_VALUE.
	fao, user int
}

// A randomModule is one generated source file and what it defines, in
// the order of the source.
type randomModule struct {
	name     string
	source   []string
	messages []randomMessage
}

// The places where a case puts a module.
const (
	placeMain    = iota // linked into the program
	placePointer        // a message file that a pointer in the program names
	placeShared         // linked into the shareable image
	placeProcess        // in the process message file
)

// A randomCaseData is one case: its modules, the place of each, and the
// values to look up.
type randomCaseData struct {
	seed    int
	modules []randomModule
	places  []int
	lookups []uint32
}

// The facilities and numbers of a case come from small pools, so that
// modules often define the same value and the search order matters. The
// last facility is the system's GOVAX: a module's message there stands
// before the system's own.
var (
	randomFacilities = []int{1001, 1002, 1003, 2047}
	randomSeverities = []string{"WARNING", "SUCCESS", "ERROR", "INFORMATIONAL", "SEVERE", "FATAL"}
)

// customer is the bit of a value's facility field that marks a
// customer's facility, and specific the bit of a facility's own message.
const (
	customer = 0x0800_0000
	specific = 0x8000
)

// randomName is a name of n characters as the language has them: a
// letter, then letters, digits, "$", and "_".
func randomName(r *rand.Rand, n int) string {
	const letters, rest = "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789$_"

	b := []byte{letters[r.Intn(len(letters))]}
	for len(b) < n {
		b = append(b, rest[r.Intn(len(rest))])
	}

	return string(b)
}

// randomText is a message's text: printable characters without the
// delimiter that closes it, with no space at either end. One text in
// twenty is long, up to the language's 255 characters.
func randomText(r *rand.Rand, closing byte) string {
	n := 1 + r.Intn(60)
	if r.Intn(20) == 0 {
		n = 200 + r.Intn(56)
	}

	b := make([]byte, n)
	for i := range b {
		for {
			ch := byte(' ' + r.Intn(95))
			if ch == closing || (ch == ' ' && (i == 0 || i == n-1)) {
				continue
			}

			b[i] = ch

			break
		}
	}

	return string(b)
}

// randomModuleSource makes module number k of a case: one to three
// facilities, each with a few messages. facilities are the facility
// names that the case has used.
//
// A facility's name is the case's own. A module defines the symbol
// name$_FACILITY for each of its facilities, and govax's LINK refuses two
// modules that define one symbol. What VMS's LINK does with them is
// unconfirmed (the phase doc's log, subtask 12).
func randomModuleSource(r *rand.Rand, k int, facilities map[string]bool) randomModule {
	m := randomModule{name: fmt.Sprintf("RM%d", k)}
	line := func(format string, args ...any) { m.source = append(m.source, fmt.Sprintf(format, args...)) }

	line("\t.TITLE\t%s a module of TestMessageRandom214", m.name)

	// A module's facilities have numbers of their own: two definitions
	// of one value in one source file are an error.
	numbers := r.Perm(len(randomFacilities))[:1+r.Intn(3)]

	for f, pick := range numbers {
		number := randomFacilities[pick]
		facility := randomName(r, 1+r.Intn(9))
		for facilities[facility] {
			facility = randomName(r, 1+r.Intn(9))
		}

		facilities[facility] = true

		// The prefix makes the module's symbols its own, so that two
		// modules of one image define no symbol twice.
		line("\t.FACILITY\t%s,%d /PREFIX=%s%c_", facility, number, m.name, 'A'+f)

		severity := ""
		if r.Intn(4) != 0 {
			severity = randomSeverities[r.Intn(len(randomSeverities))]
			line("\t.SEVERITY\t%s", severity)
		}

		used := map[string]bool{}

		next := 1
		if r.Intn(2) == 0 {
			next = 1 + r.Intn(6)
			line("\t.BASE\t%d", next)
		}

		for range 1 + r.Intn(5) {
			if r.Intn(8) == 0 {
				next += 1 + r.Intn(3)
				line("\t.BASE\t%d", next)
			}

			msg := randomMessage{
				code:     customer | uint32(number)<<16 | specific | uint32(next)<<3,
				facility: facility,
			}

			// A facility's messages have names of their own: a name
			// defined twice is an error of the language.
			name := randomName(r, 1+r.Intn(20))
			for used[name] {
				name = randomName(r, 1+r.Intn(20))
			}

			used[name] = true
			msg.ident = name

			var quals string

			if r.Intn(4) == 0 {
				msg.fao = r.Intn(255)
				quals += fmt.Sprintf("/FAO_COUNT=%d", msg.fao)
			}

			if r.Intn(4) == 0 {
				msg.user = r.Intn(256)
				quals += fmt.Sprintf("/USER_VALUE=%d", msg.user)
			}

			if r.Intn(5) == 0 {
				msg.ident = randomName(r, 1+r.Intn(20))
				quals += "/IDENTIFICATION=" + msg.ident
			}

			// With no .SEVERITY in effect a message names its own.
			if severity == "" || r.Intn(6) == 0 {
				quals += "/" + randomSeverities[r.Intn(len(randomSeverities))]
			}

			// The section keeps 15 characters of the identification.
			if len(msg.ident) > 15 {
				msg.ident = msg.ident[:15]
			}

			open, closing := byte('<'), byte('>')
			if r.Intn(3) == 0 {
				open, closing = '"', '"'
			}

			msg.text = randomText(r, closing)

			// The language takes names and keywords in either case, and
			// a comment may end the line.
			if r.Intn(4) == 0 {
				name, quals = strings.ToLower(name), strings.ToLower(quals)
			}

			comment := ""
			if r.Intn(6) == 0 {
				comment = "\t! " + randomText(r, 0)
			}

			// The qualifiers stand before the text or after it.
			if r.Intn(2) == 0 {
				line("%s%s\t%c%s%c%s", name, quals, open, msg.text, closing, comment)
			} else {
				line("%s\t%c%s%c%s%s", name, open, msg.text, closing, quals, comment)
			}

			m.messages = append(m.messages, msg)
			next++
		}
	}

	line("\t.END")

	return m
}

// randomCase makes case seed.
func randomCase(seed int) *randomCaseData {
	r := rand.New(rand.NewSource(int64(seed)))
	c := &randomCaseData{seed: seed}

	facilities := map[string]bool{}

	add := func(place int) {
		c.modules = append(c.modules, randomModuleSource(r, len(c.modules)+1, facilities))
		c.places = append(c.places, place)
	}

	// The program's own modules, some behind a pointer.
	for range r.Intn(3) {
		if r.Intn(3) == 0 {
			add(placePointer)
		} else {
			add(placeMain)
		}
	}

	if r.Intn(3) == 0 {
		add(placeShared)
	}

	if r.Intn(2) == 0 {
		for range 1 + r.Intn(2) {
			add(placeProcess)
		}
	}

	// Every value that a module defines, once, with a severity and
	// control bits of the lookup's own.
	seen := map[uint32]bool{}

	for _, m := range c.modules {
		for _, msg := range m.messages {
			if !seen[msg.code] {
				seen[msg.code] = true

				c.lookups = append(c.lookups, msg.code|uint32(r.Intn(8))|uint32(r.Intn(16))<<28)
			}
		}
	}

	// Values that no module defines: a number that a facility of the
	// pool lacks, and a facility that no module has. The pool's last
	// facility is left out: 2047 with the customer's bit is govax's own
	// facility, GOVAX, whose messages the system has.
	for range 4 {
		number := randomFacilities[r.Intn(len(randomFacilities)-1)]
		if r.Intn(4) == 0 {
			number = 1500 + r.Intn(100)
		}

		code := customer | uint32(number)<<16 | specific | uint32(1+r.Intn(40))<<3
		if !seen[code] {
			seen[code] = true

			c.lookups = append(c.lookups, code|uint32(r.Intn(8)))
		}
	}

	r.Shuffle(len(c.lookups), func(i, j int) { c.lookups[i], c.lookups[j] = c.lookups[j], c.lookups[i] })

	return c
}

// order returns the case's modules in the order that $GETMSG searches
// them: the program's own message modules, as they were linked; then the
// files of the program's pointers, as those were linked; then the
// shareable image's; then the process message file's.
//
// The program's messages come before its pointers' files whatever the
// order of the LINK command. A message module's program sections are
// read-only and a pointer module's are writable, so the linker puts them
// in two image sections, each with a message vector of its own, the
// read-only one first (docs/planning/MESSAGE-FORMAT.md, section 5.2).
// That VMS searches the two vectors in the image's order is unconfirmed.
func (c *randomCaseData) order() []randomModule {
	var list []randomModule

	for _, place := range []int{placeMain, placePointer, placeShared, placeProcess} {
		for i, m := range c.modules {
			if c.places[i] == place {
				list = append(list, m)
			}
		}
	}

	return list
}

// randomBuffer is the size of the program's buffer for a message.
const randomBuffer = 256

// The statuses of $GETMSG.
const (
	ssNormal    = 0x001
	ssBufferOvf = 0x601
	ssMsgNotFnd = 0x621
)

// model returns the line that the program prints for a lookup of value,
// "status outadr message", and whether a module has the message.
//
// The first module of the search order that defines the value's
// facility and number answers, with its own name for the facility. The
// severity is the looked-up value's. A message that the buffer can't
// hold is cut short, with SS$_BUFFEROVF. A value that no module defines
// is no message of the system's either, since its facility is a
// customer's: SS$_MSGNOTFND, and a line that says so.
func (c *randomCaseData) model(value uint32) (string, bool) {
	severity := "WSEIF???"[value&7 : value&7+1]

	for _, m := range c.order() {
		for _, msg := range m.messages {
			if msg.code != value&0x0FFFFFF8 {
				continue
			}

			line := "%" + msg.facility + "-" + severity + "-" + msg.ident + ", " + msg.text
			status := ssNormal

			if len(line) > randomBuffer {
				line, status = line[:randomBuffer], ssBufferOvf
			}

			return fmt.Sprintf("%08X %08X %s", status, msg.fao<<8|msg.user<<16, line), true
		}
	}

	return fmt.Sprintf("%08X %08X %%NONAME-%s-NOMSG, Message number %08X", ssMsgNotFnd, 0, severity, value), false
}

// describe is the case in full, for a failure's report.
func (c *randomCaseData) describe() string {
	var b strings.Builder

	places := []string{"in the program", "behind a pointer", "in the shareable image", "in the process message file"}

	for i, m := range c.modules {
		fmt.Fprintf(&b, "--- %s, %s:\n%s\n", m.name, places[c.places[i]], strings.Join(m.source, "\n"))
	}

	return b.String()
}

// randomProgram is the program that looks the values up. The module
// TABLE gives it COUNT values at VALUES. For each it prints $GETMSG's
// status, the longword that $GETMSG stored at OUTADR, and the message,
// with all four of its fields. With SHARED defined it first calls the
// shareable image's routine, so that the image is one of its own.
const randomProgram = `	.TITLE	RNDGET	TestMessageRandom214's program
	.PSECT	DATA,NOEXE,WRT,LONG
BUF:	.BLKB	256
BUFD:	.LONG	256
	.ADDRESS BUF
LEN:	.LONG	0
OUT:	.LONG	0
LINE:	.BLKB	320
LINED:	.LONG	320
	.ADDRESS LINE
OUTD:	.LONG	0
	.ADDRESS LINE
CTRL:	.ASCID	/!XL !XL !AD/
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	START,^M<R6,R7,R8>
	.IF DEFINED SHARED
	CALLS	#0,G^RNDS_NOP
	.ENDC
	MOVAL	G^VALUES,R6
	MOVL	G^COUNT,R7
	BEQL	30$
10$:	MOVL	(R6)+,R8
	CLRL	OUT
	CLRL	LEN
	$GETMSG_S MSGID=R8,MSGLEN=LEN,BUFADR=BUFD,FLAGS=#15,OUTADR=OUT
	$FAO_S	CTRSTR=CTRL,OUTLEN=OUTD,OUTBUF=LINED,P1=R0,P2=OUT,P3=LEN,P4=#BUF
	PUSHAQ	OUTD
	CALLS	#1,G^LIB$PUT_OUTPUT
	SOBGTR	R7,10$
30$:	MOVL	#1,R0
	RET
	.END	START
`

// randomShared is the code of the shareable image: a transfer vector of
// one entry and its routine, which returns 1.
const randomShared = `	.TITLE	RNDS	TestMessageRandom214's shareable image
	.PSECT	$$RNDS_VECTOR,EXE,NOWRT,PIC,SHR,GBL,PAGE
	.TRANSFER RNDS_NOP
	.MASK	RNDS_NOP
	JMP	L^RNDS_NOP+2
	.PSECT	RNDS_CODE,EXE,NOWRT,PIC,SHR,LONG
	.ENTRY	RNDS_NOP,^M<>
	MOVL	#1,R0
	RET
	.END
`

// A randomRun is a system that runs the cases, with the program's two
// object modules and the shareable image's code assembled once.
type randomRun struct {
	t      *testing.T
	system *consoletest.System
}

// newRandomRun makes the system and assembles what every case uses.
func newRandomRun(t *testing.T) *randomRun {
	t.Helper()

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "SET DEFAULT SYS$SYSDEVICE:[TEST]")

	lines := func(text string) []string { return strings.Split(strings.TrimSuffix(text, "\n"), "\n") }

	s.WriteText("[TEST]RNDGET.MAR", lines(randomProgram)...)
	s.WriteText("[TEST]RNDGETS.MAR", lines("SHARED = 1\n"+randomProgram)...)
	s.WriteText("[TEST]RNDS.MAR", lines(randomShared)...)

	s.Quietly(
		"MACRO/OBJECT=RNDGET.PRG RNDGET",
		"MACRO/OBJECT=RNDGETS.PRG RNDGETS",
		"MACRO/OBJECT=RNDS.PRG RNDS",
		"DEFINE RNDSHR SYS$SYSDEVICE:[TEST]RNDSHR.EXE",
	)

	return &randomRun{t: t, system: s}
}

// run builds case c and runs the program, and returns the program's
// lines.
func (r *randomRun) run(c *randomCaseData) []string {
	r.t.Helper()

	s := r.system

	quiet := func(command string) {
		r.t.Helper()

		if out := s.Run(command); out != "" {
			r.t.Fatalf("case %d: %s printed:\n%s\n%s", c.seed, command, out, c.describe())
		}
	}

	// The values, as a module.
	table := []string{"\t.TITLE\tTABLE", "\t.PSECT\tTABLE,NOEXE,NOWRT,LONG", fmt.Sprintf("COUNT::\t.LONG\t%d", len(c.lookups)), "VALUES::"}
	for _, v := range c.lookups {
		table = append(table, fmt.Sprintf("\t.LONG\t^X%08X", v))
	}

	s.WriteText("[TEST]TABLE.MAR", append(table, "\t.END")...)
	quiet("MACRO TABLE")

	var (
		program  = []string{"RNDGET.PRG", "TABLE"}
		shared   []string
		process  []string
		pointers []string
	)

	for i, m := range c.modules {
		s.WriteText("[TEST]"+m.name+".MSG", m.source...)

		switch c.places[i] {
		case placeMain:
			quiet("MESSAGE " + m.name)
			program = append(program, m.name)

		case placePointer:
			// The text alone is the message file, in SYS$MESSAGE, where
			// a pointer with a name only is looked for. The pointer's
			// module has the symbols.
			file := m.name + "TEXT"

			quiet("MESSAGE/NOSYMBOLS/OBJECT=" + file + " " + m.name)
			quiet("LINK/SHAREABLE=SYS$MESSAGE:" + file + " " + file)
			quiet("MESSAGE/FILE_NAME=" + file + " " + m.name)

			program = append(program, m.name)
			pointers = append(pointers, "SYS$MESSAGE:"+file+".EXE;*")

		case placeShared:
			quiet("MESSAGE " + m.name)
			shared = append(shared, m.name)

		case placeProcess:
			quiet("MESSAGE " + m.name)
			process = append(process, m.name)
		}
	}

	if len(shared) > 0 {
		s.WriteText("[TEST]RNDSHR.OPT",
			"CLUSTER=RNDS_VECTOR,,,RNDS.PRG", strings.Join(shared, ".OBJ,")+".OBJ", "GSMATCH=LEQUAL,1,0")
		s.WriteText("[TEST]RND.OPT", "RNDSHR.EXE/SHAREABLE")
		quiet("LINK/SHAREABLE=RNDSHR RNDSHR.OPT/OPTIONS")

		program[0] = "RNDGETS.PRG"
		program = append(program, "RND.OPT/OPTIONS")
	}

	quiet("LINK/EXECUTABLE=RND " + strings.Join(program, ","))

	if len(process) > 0 {
		quiet("LINK/SHAREABLE=RNDPF " + strings.Join(process, ","))
		quiet("SET MESSAGE RNDPF")
	}

	out := strings.TrimSuffix(s.Run("RUN RND"), "\n")

	if len(process) > 0 {
		quiet("SET MESSAGE/DELETE")
	}

	// The system's volume is small: make room for the next case.
	quiet("DELETE *.OBJ;*,*.EXE;*,TABLE.MAR;*")

	if len(c.modules) > 0 {
		quiet("DELETE *.MSG;*")
	}

	if len(shared) > 0 {
		quiet("DELETE *.OPT;*")
	}

	for _, file := range pointers {
		quiet("DELETE " + file)
	}

	if out == "" {
		return nil
	}

	return strings.Split(out, "\n")
}
