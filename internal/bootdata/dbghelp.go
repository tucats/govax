package bootdata

import (
	"strings"
)

// The debugger's help library, DBG$HELP.HLB, has two modules
// (docs/planning/PHASE-149 - debugger in any process.md): SYSDEBUG, the
// machine debugger's help, every command, and DEBUG, a process's
// debugger's, only the program's commands. The machine debugger is
// SYSDEBUG, and DEBUG in single-user govax; a process's debugger is
// DEBUG in a multiuser session or a subprocess.
//
// Only SYSDEBUG's help file (files/dbghelp/sysdebug.hlp) is written by
// hand. DEBUG's (files/dbghelp/debug.hlp) is made from it by "go generate"
// (mkhelp, DebugHelpFromSysDebug): the same text, its module renamed, with
// the machine's topics and qualifiers taken out, so the two can't drift
// apart. Both files are committed, since BUILDHELP.COM builds the library
// from the system volume's copies of them, and a test holds debug.hlp to
// what DebugHelpFromSysDebug makes.

// Help source files of the debugger's library.
const (
	SysDebugHelpFile = "sysdebug.hlp"
	DebugHelpFile    = "debug.hlp"
)

// SysDebugTopic is one of the machine's commands, by the debugger
// grammar's name for its syntax (internal/debugger's machineCommands),
// and the help topics that describe it, which only SYSDEBUG's help has.
// Each topic is a path of keys below the module (SET, PSL). For a
// command that is the program's but for a qualifier, Qualifier names it,
// and the topic is the Qualifiers topic whose paragraph for it ("/FAULT")
// is taken out.
type SysDebugTopic struct {
	Syntax    string
	Qualifier string
	Topics    [][]string
}

// SysDebugTopics are the machine's commands' help topics. internal/debugger's
// TestHelpModules holds this list to the debugger's own list of the
// machine's commands, so a command classed there is taken out here.
var SysDebugTopics = []SysDebugTopic{
	{Syntax: "ASM", Topics: [][]string{{"ASM"}, {"ASSEMBLE"}}},

	{Syntax: "SET_PSL", Topics: [][]string{{"SET", "PSL"}}},
	{Syntax: "SET_PTE", Topics: [][]string{{"SET", "PTE"}, {"SET", "PAGE"}}},
	{Syntax: "SET_FAULT_HISTORY", Topics: [][]string{{"SET", "FAULT"}}},
	{Syntax: "SET_VM", Topics: [][]string{{"SET", "VM"}}},
	{Syntax: "SET_BASE", Topics: [][]string{{"SET", "BASE"}}},
	{Syntax: "SET_PROCESS", Topics: [][]string{{"SET", "PROCESS"}}},
	{Syntax: "SET_QUANTUM", Topics: [][]string{{"SET", "QUANTUM"}}},

	{Syntax: "SHOW_CPU", Topics: [][]string{{"SHOW", "CPU_STATUS"}}},
	{Syntax: "SHOW_CLOCK", Topics: [][]string{{"SHOW", "CLOCK"}}},
	{Syntax: "SHOW_BASE", Topics: [][]string{{"SHOW", "BASE"}}},
	{Syntax: "SHOW_MEMORY", Topics: [][]string{{"SHOW", "MEMORY"}}},
	{Syntax: "SHOW_STRING", Topics: [][]string{{"SHOW", "STRING_POOL"}}},
	{Syntax: "SHOW_SHIM", Topics: [][]string{{"SHOW", "SHIM"}}},
	{Syntax: "SHOW_TB", Topics: [][]string{{"SHOW", "TB"}}},
	{Syntax: "SHOW_REGIONS", Topics: [][]string{{"SHOW", "REGIONS"}}},
	{Syntax: "SHOW_PAGE", Topics: [][]string{{"SHOW", "PAGE"}}},
	{Syntax: "SHOW_SCB", Topics: [][]string{{"SHOW", "SCB"}}},
	{Syntax: "SHOW_FAULT", Topics: [][]string{{"SHOW", "EXCEPTIONS"}}},
	{Syntax: "SHOW_INSTRUCTIONS", Topics: [][]string{{"SHOW", "INSTRUCTIONS"}}},
	{Syntax: "SHOW_QUANTUM", Topics: [][]string{{"SHOW", "QUANTUM"}}},
	{Syntax: "SHOW_PROCESS", Topics: [][]string{{"SHOW", "PROCESS"}}},
	{Syntax: "SHOW_ISP", Topics: [][]string{{"SHOW", "ISP"}}},
	{Syntax: "SHOW_KSP", Topics: [][]string{{"SHOW", "KSP"}}},
	{Syntax: "SHOW_ESP", Topics: [][]string{{"SHOW", "ESP"}}},
	{Syntax: "SHOW_SSP", Topics: [][]string{{"SHOW", "SSP"}}},

	{Syntax: "CANCEL_INTERRUPT", Topics: [][]string{{"CANCEL", "INTERRUPT"}}},
	{Syntax: "CANCEL_TB", Topics: [][]string{{"CANCEL", "TB"}}},
	{Syntax: "CANCEL_STRINGS", Topics: [][]string{{"CANCEL", "STRINGS"}}},
	{Syntax: "CANCEL_SYMBOL", Topics: [][]string{{"CANCEL", "SYMBOLS"}}},

	{Syntax: "SET_BREAK", Qualifier: "FAULT", Topics: [][]string{{"SET", "BREAK", "QUALIFIERS"}}},
	{Syntax: "CANCEL_BREAK", Qualifier: "FAULT", Topics: [][]string{{"CANCEL", "BREAK", "QUALIFIERS"}}},
	{Syntax: "SHOW_SYMBOL", Qualifier: "ALL", Topics: [][]string{{"SHOW", "SYMBOLS", "QUALIFIERS"}}},
	{Syntax: "SHOW_SYMBOL", Qualifier: "SYSTEM", Topics: [][]string{{"SHOW", "SYMBOLS", "QUALIFIERS"}}},
	{Syntax: "EXAMINE", Qualifier: "PTE", Topics: [][]string{{"EXAMINE", "QUALIFIERS"}}},
}

// DebugHelpFromSysDebug makes DEBUG's help file from SYSDEBUG's lines:
// the module's key line renamed DEBUG, and SysDebugTopics' topics, each
// with everything below it, and qualifier paragraphs left out.
func DebugHelpFromSysDebug(lines []string) []string {
	topics := map[string]bool{}
	qualifiers := map[string]map[string]bool{}

	for _, t := range SysDebugTopics {
		for _, path := range t.Topics {
			key := strings.ToUpper(strings.Join(path, " "))

			if t.Qualifier == "" {
				topics[key] = true

				continue
			}

			if qualifiers[key] == nil {
				qualifiers[key] = map[string]bool{}
			}

			qualifiers[key][t.Qualifier] = true
		}
	}

	var (
		out []string

		// path is the keys down to the topic the line is in, below the
		// module; skipping is set inside a topic taken out, and
		// skippingQualifier inside a qualifier's paragraph taken out.
		path              []string
		skipping          bool
		skippingQualifier bool
	)

	for _, line := range lines {
		if level, key, ok := helpKeyLine(line); ok {
			skippingQualifier = false

			if level == 1 {
				path = path[:0]
				skipping = false

				out = append(out, "1 DEBUG")

				continue
			}

			if level-2 <= len(path) {
				path = append(path[:level-2], strings.ToUpper(key))
			}

			skipping = false

			for i := range path {
				if topics[strings.Join(path[:i+1], " ")] {
					skipping = true
				}
			}
		} else if !skipping && strings.HasPrefix(line, "/") {
			// A line starting with "/" in the first column begins a
			// qualifier's paragraph in a Qualifiers topic, which runs to
			// the next one or the next key line.
			name := strings.ToUpper(strings.TrimPrefix(line, "/"))
			if end := strings.IndexAny(name, " \t=[("); end >= 0 {
				name = name[:end]
			}

			skippingQualifier = qualifiers[strings.Join(path, " ")][name]
		}

		if skipping || skippingQualifier {
			continue
		}

		out = append(out, line)
	}

	return out
}

// helpKeyLine reports whether line is a help file's key line ("2 SET"):
// a level digit in the first column, a blank, and the key.
func helpKeyLine(line string) (level int, key string, ok bool) {
	if len(line) < 3 || line[0] < '1' || line[0] > '9' || line[1] != ' ' {
		return 0, "", false
	}

	key = strings.TrimSpace(line[2:])
	if end := strings.IndexAny(key, " \t"); end >= 0 {
		key = key[:end]
	}

	return int(line[0] - '0'), key, key != ""
}
