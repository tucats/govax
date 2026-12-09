package dclcmd

import (
	"fmt"
	"path"
	"strings"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET COMMAND/OBJECT (docs/planning/PHASE-142 - DCL API support.md,
// Decision 8 and subtask 10): a command definition file made into an
// object module a program links, its table for CLI$DCL_PARSE.
//
// A table VMS's CDU makes is DCL's own layout, which no manual describes;
// govax's is its own. Its module is named by the file's MODULE (else the
// object file's name, else the definition file's), and so is the global
// symbol that addresses the table, in a program section CLI$TABLES of VMS
// 7.1's attributes (the probe's B.1: PIC, USR, CON, REL, LCL, NOSHR,
// NOEXE, RD, NOWRT, NOVEC, longword aligned). The table is:
//
//	.ASCII	/GOVAXCLD/	the header's text, which CLI$DCL_PARSE checks
//	.LONG	1		the format's version
//	.LONG	n		the number of routines
//	.LONG	length		the text's length
//	.ADDRESS r1,...,rn	the ROUTINE clauses' routines, each once, in the
//				order the definitions first give them
//				(dcl.CLDTable.Routines): references LINK
//				resolves, as VMS's tables' were (B.1)
//	(text)			the definitions as dcl.NormalizeCLD keeps them
//
// CLI$DCL_PARSE parses the text with the CLD reader and finds a verb's
// routine by its name's place among the routines. Text keeps the table
// readable with DUMP, and the reader one.

// cldTableVersion is the table format's version.
const cldTableVersion = 1

// cldTableMagic is the table header's text.
const cldTableMagic = "GOVAXCLD"

// cldTablePsect is the program section a table is in, with VMS 7.1's
// attributes.
const cldTablePsect = "CLI$TABLES, PIC,USR,CON,REL,LCL,NOSHR,NOEXE,RD,NOWRT,NOVEC,LONG"

// CommandTableMACRO is the MACRO source of table's object module: its
// module and global symbol named module, its text the normalized
// definitions.
func CommandTableMACRO(table *dcl.CLDTable, module, text string) []string {
	lines := []string{
		"\t.TITLE\t" + module,
	}

	if ident, ok := delimited(table.Ident); ok && table.Ident != "" {
		lines = append(lines, "\t.IDENT\t"+ident)
	}

	lines = append(lines,
		"\t.DISABLE TRACEBACK",
		"\t.PSECT\t"+cldTablePsect,
		module+"::",
		"\t.ASCII\t/"+cldTableMagic+"/",
		fmt.Sprintf("\t.LONG\t%d\t\t\t; the format's version", cldTableVersion),
		fmt.Sprintf("\t.LONG\t%d\t\t\t; routines", len(table.Routines)),
		fmt.Sprintf("\t.LONG\t%d\t\t\t; the text's length", len(text)),
	)

	for _, r := range table.Routines {
		lines = append(lines, "\t.EXTRN\t"+r, "\t.ADDRESS "+r)
	}

	// The text, a line at a time, each with its line end.
	for i, line := range strings.Split(text, "\n") {
		if text, ok := delimited(line); ok && line != "" {
			lines = append(lines, "\t.ASCII\t"+text)
		} else if line != "" {
			lines = append(lines, "\t.BYTE\t"+byteList(line))
		}

		if i < strings.Count(text, "\n") {
			lines = append(lines, "\t.BYTE\t10")
		}
	}

	return append(lines, "\t.END")
}

// delimited is s as a MACRO string, between delimiters it doesn't hold;
// false when it holds them all.
func delimited(s string) (string, bool) {
	for _, d := range `/"|!#%&+=?@^~` {
		if !strings.ContainsRune(s, d) {
			return string(d) + s + string(d), true
		}
	}

	return "", false
}

// byteList is s as a .BYTE directive's operands.
func byteList(s string) string {
	parts := make([]string, len(s))
	for i := range s {
		parts[i] = fmt.Sprintf("%d", s[i])
	}

	return strings.Join(parts, ",")
}

// tableModuleName is the module and symbol name a table takes: the file's
// MODULE, else the object file's name, else the definition file's
// (the CDU manual, MODULE).
func tableModuleName(table *dcl.CLDTable, object, source rms.FileLocation) string {
	if table.Module != "" {
		return table.Module
	}

	for _, loc := range []rms.FileLocation{object, source} {
		if name := fileName(loc.Name); name != "" {
			return name
		}
	}

	return "CLD"
}

// fileName is a specification's file name alone, uppercase.
func fileName(spec string) string {
	if i := strings.LastIndexAny(spec, "]>:/\\"); i >= 0 {
		spec = spec[i+1:]
	}

	spec = path.Base(spec)
	if i := strings.IndexAny(spec, ".;"); i >= 0 {
		spec = spec[:i]
	}

	return strings.ToUpper(spec)
}

// writeCommandTableObject writes table, read from source whose normalized
// text is text, as an object module to objectFile (or source's name with
// the type .OBJ).
func (c *Context) writeCommandTableObject(table *dcl.CLDTable, text, objectFile string, source rms.FileLocation) error {
	objLoc, err := outputLocation(c.ContainerSession, objectFile, source, "OBJ")
	if err != nil {
		return FileFailure(err, objectFile)
	}

	module := tableModuleName(table, objLoc, source)

	a, problems := c.assembleCompiled(CommandTableMACRO(table, module, text), false)
	if len(problems) > 0 {
		return vmserrors.Wrap(vmserrors.GOVAX_INTERNAL, problems[0], "SET COMMAND/OBJECT")
	}

	return c.writeObjectModule(a, objLoc, asm.ObjectOptions{Language: cduName()})
}
