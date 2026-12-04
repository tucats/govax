package dclshell

import (
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET COMMAND and the process's command table (docs/planning/PHASE-142 -
// DCL API support.md, Decision 9 and subtask 9).
//
// On VMS each process has a copy of the system's command table, which SET
// COMMAND changes. govax's process keeps the system's grammar, shared by
// every process, and over it a table of its own (commandTable): the verbs
// SET COMMAND added from command definition files, each with the grammar
// ParseCLD made of its file, and the system's verbs it deleted. A command's
// verb is matched among both, by DCL's rule (dcl.MatchVerbName), and the
// command parsed by the table its verb is in; a verb of the process's own
// replaces a system verb of its name. A subprocess starts with the
// system's table, not its parent's, as VMS 7.1's did (the probe's C13A);
// the table goes with the process.

// commandTable is a process's own verbs over the system's.
type commandTable struct {
	// verbs are the verbs (and synonyms) SET COMMAND added, each with the
	// grammar of the file that defined it.
	verbs map[string]*dcl.Grammar

	// deleted are the system's verbs SET COMMAND/DELETE took away.
	deleted map[string]bool
}

// names are the verbs a command may name: the process's own, and the
// system's it hasn't deleted or replaced.
func (t *commandTable) names(system *dcl.Grammar) []string {
	names := make([]string, 0, len(t.verbs))

	for name := range t.verbs {
		names = append(names, name)
	}

	all, _ := system.Verbs()
	for _, name := range all {
		if _, own := t.verbs[name]; !own && !t.deleted[name] {
			names = append(names, name)
		}
	}

	return names
}

// commandGrammar is the grammar that parses line: the system's, unless
// the process has verbs of its own, when line's verb is matched among
// them and the system's (opts.Verb then names it) and its table's grammar
// returned.
func (c *Interpreter) commandGrammar(line string, opts *dcl.ParseOptions) (*dcl.Grammar, error) {
	t := c.commands
	if t == nil {
		return c.Grammar, nil
	}

	token, _ := readCommandVerb(strings.TrimLeft(line, " \t"))

	name, err := dcl.MatchVerbName(t.names(c.Grammar), strings.ToUpper(token))
	if err != nil {
		return nil, err
	}

	opts.Verb = name

	if g, own := t.verbs[name]; own {
		return g, nil
	}

	return c.Grammar, nil
}

// cduInhibit is STS$M_INHIB_MSG, which SET COMMAND's statuses have: CDU
// wrote its messages (VMS 7.1: %X10118009 for success).
const cduInhibit = 0x10000000

// ReadCommandDefinitions reads SET COMMAND's files: dclcmd.Context's, which
// the console, which makes the Context, gives SetCommand.
type ReadCommandDefinitions func(dclcmd.CommandDefinitionOptions) (dclcmd.CommandDefinitions, error)

// SetCommand is SET COMMAND [file[,...]], its files read by read: with /DELETE=(verb,...) it
// deletes those verbs from the process's table; else it reads the files
// (dclcmd.ReadCommandDefinitions) and adds or replaces their verbs
// (/REPLACE, the default), or with /NOOUTPUT only checks them, or with
// /OBJECT[=file] makes an object module of the first file's table for a
// program (dclcmd's setcommandobj.go), a verb with IMAGE and no ROUTINE
// being %CDU-E-ROUTREQ there (VMS 7.1's C08). /LISTING
// writes a listing. /TABLE and /OUTPUT naming a file, which edit a table
// image on VMS, are refused (the author, 2026-12-03): govax's command
// tables are the process's, and a command for every process is
// CONSOLE.DCL's verb with /image=. /REPLACE with /DELETE is DCL's
// CONFLICT, as on VMS 7.1 (C11).
func (c *Interpreter) SetCommand(r *dcl.Result, read ReadCommandDefinitions) error {
	for _, q := range []string{"TABLE", "OUTPUT"} {
		if r.Present(q) && !r.Negated(q) && r.String(q) != "" {
			return vmserrors.New(vmserrors.CLI_CMDTABLEFILE, q)
		}
	}

	object := r.Present("OBJECT") && !r.Negated("OBJECT")

	if object && r.Present("REPLACE") && !r.Negated("REPLACE") {
		return vmserrors.NewSegment(vmserrors.CLI_CONFLICT, "OBJECT")
	}

	if r.Present("DELETE") {
		// The segment is the one VMS 7.1 named: DELETE with /REPLACE
		// (C11), LISTING with /LISTING (round 2's R34).
		for _, q := range []string{"REPLACE", "LISTING", "OBJECT"} {
			if r.Present(q) && !r.Negated(q) {
				segment := "DELETE"
				if q == "LISTING" {
					segment = q
				}

				return vmserrors.NewSegment(vmserrors.CLI_CONFLICT, segment)
			}
		}

		return c.deleteCommands(r.List("DELETE"))
	}

	files := r.List("FILES")
	if len(files) == 0 {
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	defs, err := read(dclcmd.CommandDefinitionOptions{
		Files:       files,
		CommandLine: r.Line(),
		Listing:     r.Present("LISTING") && !r.Negated("LISTING"),
		ListingFile: r.String("LISTING"),
		Object:      object,
		ObjectFile:  r.String("OBJECT"),
	})
	if err != nil {
		return err
	}

	// /OBJECT makes a table for a program, and changes the process's not.
	if !r.Negated("OUTPUT") && !object {
		for _, table := range defs.Tables {
			c.addCommands(table.Grammar)
		}
	}

	return c.cduStatus(defs.Status)
}

// addCommands adds g's verbs, and their synonyms, to the process's table,
// each replacing one there of its name, or the system's.
func (c *Interpreter) addCommands(g *dcl.Grammar) {
	t := c.table()

	names, _ := g.Verbs()
	for _, name := range names {
		t.verbs[name] = g
		delete(t.deleted, name)
	}
}

// deleteCommands is SET COMMAND/DELETE=(verb,...): each name, a verb or a
// synonym, is taken out of the process's table, a system verb too (VMS
// allows it; the author, 2026-12-03). A name the table doesn't have is
// %CDU-W-NOSUCHVERB, the others still deleted (VMS 7.1's C07).
func (c *Interpreter) deleteCommands(names []string) error {
	t := c.table()
	status := uint32(vmsdef.CDUSuccess)
	system, _ := c.Grammar.Verbs()

	for _, name := range names {
		name = strings.ToUpper(strings.TrimSpace(name))

		switch {
		case t.verbs[name] != nil:
			delete(t.verbs, name)
		case !t.deleted[name] && containsName(system, name):
			t.deleted[name] = true
		default:
			c.Printf("%%CDU-W-NOSUCHVERB, %s\n", strings.Replace(vmsdef.CDUMessages["NOSUCHVERB"], "!AS", name, 1))

			status = vmsdef.CDUNoSuchVerb
		}
	}

	return c.cduStatus(status)
}

func containsName(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}

	return false
}

// table is the process's command table, made empty the first time.
func (c *Interpreter) table() *commandTable {
	if c.commands == nil {
		c.commands = &commandTable{verbs: map[string]*dcl.Grammar{}, deleted: map[string]bool{}}
	}

	return c.commands
}

// cduStatus ends SET COMMAND with status, CDU's: its messages are written,
// so $STATUS has STS$M_INHIB_MSG.
func (c *Interpreter) cduStatus(status uint32) error {
	status |= cduInhibit
	c.SetCommandStatus(status, nil)

	if status&1 == 0 {
		return c.statusFailure(status)
	}

	return nil
}
