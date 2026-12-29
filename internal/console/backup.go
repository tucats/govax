package console

import (
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// backupCommand is the BACKUP command r parsed, line its text
// (console.dcl's BACKUP: the command qualifiers on the verb, the others
// on the specifier they follow). A command giving two of the input's
// date kinds, or two of the output's /NEW_VERSION, /OVERLAY, and
// /REPLACE, is BADQUALIFIERCOMBO: the grammar's DISALLOW knows only the
// verb's own qualifiers. What VMS says of them is unconfirmed.
func backupCommand(r *dcl.Result, line string) (dclcmd.BackupCommand, error) {
	in, out := "INPUT", "OUTPUT"

	inputs := r.List(in)

	// BACKUP/LIST/JOURNAL has no input (the grammar's /unless=journal).
	first := ""
	if len(inputs) > 0 {
		first = inputs[0]
	}

	cmd := dclcmd.BackupCommand{
		Command: line,
		Input: dclcmd.BackupSpecifier{
			Text:    first,
			Host:    r.ParamPresent(in, "HOST"),
			SaveSet: r.ParamPresent(in, "SAVE_SET") && !r.ParamNegated(in, "SAVE_SET"),
			Label:   r.ParamList(in, "LABEL"),
			Rewind:  r.ParamPresent(in, "REWIND") && !r.ParamNegated(in, "REWIND"),
		},
		Inputs: inputs,

		List:        r.Present("LIST") && !r.Negated("LIST") && !r.Defaulted("LIST"),
		ListFile:    r.String("LIST"),
		Full:        r.Present("FULL") && !r.Negated("FULL"),
		Brief:       r.Present("BRIEF") && !r.Negated("BRIEF") && !(r.Present("FULL") && !r.Negated("FULL")),
		Log:         r.Present("LOG") && !r.Negated("LOG"),
		Compare:     r.Present("COMPARE") && !r.Negated("COMPARE"),
		Record:      r.Present("RECORD") && !r.Negated("RECORD"),
		Image:       r.Present("IMAGE") && !r.Negated("IMAGE"),
		Incremental: r.Present("INCREMENTAL") && !r.Negated("INCREMENTAL"),
		Physical:    r.Present("PHYSICAL") && !r.Negated("PHYSICAL"),
		Truncate: r.Present("TRUNCATE") && !r.Negated("TRUNCATE") ||
			r.ParamPresent(out, "TRUNCATE") && !r.ParamNegated(out, "TRUNCATE"),
		Volume:       r.Present("VOLUME"),
		NoInitialize: r.Negated("INITIALIZE") || r.ParamNegated(out, "INITIALIZE"),
		Verify:       r.Present("VERIFY") && !r.Negated("VERIFY"),
		Confirm:      r.Present("CONFIRM") && !r.Negated("CONFIRM"),
		Delete:       r.Present("DELETE") && !r.Negated("DELETE"),

		Journal:     r.Present("JOURNAL") && !r.Negated("JOURNAL") && !r.Defaulted("JOURNAL"),
		JournalFile: r.String("JOURNAL"),

		Interchange: r.Present("INTERCHANGE") && !r.Negated("INTERCHANGE"),
		ReleaseTape: r.Present("RELEASE_TAPE"),
		NoAssist:    r.Negated("ASSIST"),
		ExactOrder:  r.ParamPresent(out, "EXACT_ORDER") && !r.ParamNegated(out, "EXACT_ORDER"),
		BufferCount: r.Present("BUFFER_COUNT"),

		CheckCRC: r.ParamPresent(in, "CRC") && !r.ParamNegated(in, "CRC"),
		Select:   backupSelect(r, in),

		WriteCRC: r.ParamPresent(out, "CRC") && !r.ParamNegated(out, "CRC"),
		Comment:  backupComment(r, out),

		Protection: r.ParamList(out, "PROTECTION"),
	}

	for _, kw := range r.List("IGNORE") {
		switch kw {
		case "NOBACKUP":
			cmd.IgnoreNoBackup = true
		case "INTERLOCK":
			cmd.IgnoreInterlock = true
		case "LABEL_PROCESSING":
			cmd.IgnoreLabel = true
		}
	}

	if r.Present(out) {
		cmd.Output = &dclcmd.BackupSpecifier{
			Text:    r.String(out),
			Host:    r.ParamPresent(out, "HOST"),
			SaveSet: r.ParamPresent(out, "SAVE_SET") && !r.ParamNegated(out, "SAVE_SET"),
			Label:   r.ParamList(out, "LABEL"),
			Rewind:  r.ParamPresent(out, "REWIND") && !r.ParamNegated(out, "REWIND"),
		}
	}

	cmd.OutputOwner = paramOwner(r, out, "BY_OWNER")
	if cmd.OutputOwner == nil {
		cmd.OutputOwner = paramOwner(r, out, "OWNER_UIC")
	}

	if cmd.OutputOwner == nil && r.Present("OWNER_UIC") && !r.Defaulted("OWNER_UIC") && !r.Negated("OWNER_UIC") {
		owner := r.String("OWNER_UIC")
		cmd.OutputOwner = &owner
	}

	if r.ParamPresent(out, "TAPE_EXPIRATION") {
		cmd.TapeExpiration = r.ParamString(out, "TAPE_EXPIRATION")
	}

	if r.ParamPresent(out, "DENSITY") {
		cmd.Density = r.ParamString(out, "DENSITY")
	}

	for _, size := range []struct {
		name string
		to   **int
	}{{"BLOCK_SIZE", &cmd.BlockSize}, {"GROUP_SIZE", &cmd.GroupSize}} {
		if r.ParamPresent(out, size.name) {
			n := int(r.ParamInt(out, size.name))
			*size.to = &n
		}
	}

	// The input file-selection qualifiers, BACKUP's default date
	// /MODIFIED (the manual's /SINCE).
	selection, err := selectionQualifiers(backupSelectionScope(r, in), rms.DateModified)
	if err != nil {
		return cmd, err
	}

	cmd.Selection = selection

	existing, err := oneOf(r, out, []string{"", "NEW_VERSION", "OVERLAY", "REPLACE"})
	if err != nil {
		return cmd, err
	}

	cmd.Existing = dclcmd.BackupExisting(existing)

	return cmd, nil
}

// paramOwner is the qualifier name (/BY_OWNER, or the output's
// /OWNER_UIC) on param: nil when it isn't given, else its value (""
// when it has none).
func paramOwner(r *dcl.Result, param, name string) *string {
	if !r.ParamPresent(param, name) || r.ParamDefaulted(param, name) || r.ParamNegated(param, name) {
		return nil
	}

	owner := r.ParamString(param, name)

	return &owner
}

// oneOf is the index in names of the one qualifier of param given, 0
// when none is (names[0] is the default, "" for none), or
// BADQUALIFIERCOMBO for two.
func oneOf(r *dcl.Result, param string, names []string) (int, error) {
	chosen, found := 0, false

	for i, name := range names {
		if name == "" || !r.ParamPresent(param, name) || r.ParamNegated(param, name) {
			continue
		}

		if found {
			return 0, vmserrors.New(vmserrors.CLI_BADQUALIFIERCOMBO, "/"+names[chosen], "/"+name)
		}

		chosen, found = i, true
	}

	return chosen, nil
}

// backupSelect is /SELECT's specifications, after the input or, without
// them there, after the verb.
func backupSelect(r *dcl.Result, in string) []string {
	if r.ParamPresent(in, "SELECT") {
		return r.ParamList(in, "SELECT")
	}

	return nonEmpty(r.List("SELECT"))
}

// backupSelectionScope is where the input's file selection qualifiers
// are: after the input, or, when it gives none of /EXCLUDE, /SINCE, and
// /BEFORE, after the verb, where a journal's listing, which has no
// input, gives them (testdata/inc202's J01).
func backupSelectionScope(r *dcl.Result, in string) qualifierScope {
	for _, name := range []string{"EXCLUDE", "SINCE", "BEFORE"} {
		if r.ParamPresent(in, name) {
			return paramScope(r, in)
		}
	}

	for _, name := range []string{"EXCLUDE", "SINCE", "BEFORE"} {
		if r.Present(name) {
			return verbScope(r)
		}
	}

	return paramScope(r, in)
}

// backupComment is /COMMENT's text, from the output's qualifier or the
// command's: VMS takes it in either place (testdata/bck196's F20), the
// output's winning when both are given (unconfirmed).
func backupComment(r *dcl.Result, out string) string {
	if r.ParamPresent(out, "COMMENT") {
		return r.ParamString(out, "COMMENT")
	}

	return r.String("COMMENT")
}
