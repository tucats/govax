package sema

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/source"
)

// argForm is what may follow an I/O option's keyword.
type argForm int

// The forms of an I/O option.
const (
	noArg       argForm = iota // INPUT, PAGE: nothing
	oneArg                     // FILE(F), KEY(K): one expression in parentheses
	optionalArg                // SKIP or SKIP(n)
	listArg                    // LIST(...), EDIT(...)(...), OPTIONS(...), ENVIRONMENT(...): the parser's
)

// ioOptions are the options each I/O statement takes, with their forms
// (A.2; checked by checkOptions): PUT's and GET's from Figures 17-1 and 17-2, OPEN's from 16.1.2
// (Table 16-1's attributes and LINESIZE, PAGESIZE, TITLE), CLOSE's from
// 16.1.3, and the record statements' from 18.1.1 to 18.1.4. What each
// means, and what ENVIRONMENT and OPTIONS hold, are Phases 128 and 129's.
var ioOptions = map[string]map[string]argForm{
	"PUT": {
		"FILE": oneArg, "STRING": oneArg, "SKIP": optionalArg, "PAGE": noArg,
		"LINE": oneArg, "LIST": listArg, "EDIT": listArg, "OPTIONS": listArg,
	},
	"GET": {
		"FILE": oneArg, "STRING": oneArg, "SKIP": optionalArg,
		"LIST": listArg, "EDIT": listArg, "OPTIONS": listArg,
	},
	"OPEN": {
		"FILE": oneArg, "DIRECT": noArg, "ENVIRONMENT": listArg, "ENV": listArg,
		"INPUT": noArg, "KEYED": noArg, "LINESIZE": oneArg, "OUTPUT": noArg,
		"PAGESIZE": oneArg, "PRINT": noArg, "RECORD": noArg, "SEQUENTIAL": noArg,
		"SEQ": noArg, "STREAM": noArg, "TITLE": oneArg, "UPDATE": noArg,
	},
	"CLOSE": {"FILE": oneArg, "ENVIRONMENT": listArg, "ENV": listArg},
	"READ": {
		"FILE": oneArg, "INTO": oneArg, "SET": oneArg, "KEY": oneArg,
		"KEYTO": oneArg, "OPTIONS": listArg,
	},
	"WRITE":   {"FILE": oneArg, "FROM": oneArg, "KEYFROM": oneArg, "OPTIONS": listArg},
	"REWRITE": {"FILE": oneArg, "FROM": oneArg, "KEY": oneArg, "OPTIONS": listArg},
	"DELETE":  {"FILE": oneArg, "KEY": oneArg, "OPTIONS": listArg},
}

// fileRequired are the statements that must name their file: OPEN and
// CLOSE (16.1.2, 16.1.3) and the record statements (18.1). GET and PUT
// default to SYSIN and SYSPRINT.
var fileRequired = map[string]bool{
	"OPEN": true, "CLOSE": true, "READ": true, "WRITE": true, "REWRITE": true, "DELETE": true,
}

// optionSpelling gives the abbreviations their full names, so that
// ENV(...) and ENVIRONMENT(...) are one option given twice.
var optionSpelling = map[string]string{"ENV": "ENVIRONMENT", "SEQ": "SEQUENTIAL"}

// checkOptions checks an I/O statement's options: each one the statement
// takes (BADOPTION), with its form (NOARG, ONEARG), given once
// (DUPOPTION); and FILE, where the statement must have it (NOFILE). It
// reports whether all was well.
func (a *analyzer) checkOptions(stmt string, pos source.Pos, options []*ast.Option) bool {
	ok := true
	seen := map[string]bool{}
	table := ioOptions[stmt]

	for _, o := range options {
		form, known := table[o.Name]
		if !known {
			a.report("BADOPTION", o.Pos, o.Name, stmt)

			ok = false

			continue
		}

		name := o.Name
		if full, short := optionSpelling[name]; short {
			name = full
		}

		if seen[name] {
			a.report("DUPOPTION", o.Pos, o.Name, stmt)

			ok = false
		}

		seen[name] = true

		switch {
		case form == noArg && o.Parens:
			a.report("NOARG", o.Pos, o.Name)

			ok = false
		case form == oneArg && o.Arg() == nil,
			form == optionalArg && o.Parens && o.Arg() == nil:
			a.report("ONEARG", o.Pos, o.Name)

			ok = false
		}
	}

	if fileRequired[stmt] && !seen["FILE"] {
		a.report("NOFILE", pos, stmt)

		ok = false
	}

	return ok
}

// ioStatement checks a GET, OPEN, CLOSE, or record I/O statement's options,
// then reports the statement as not implemented: their code is Phases 128
// and 129's.
func (a *analyzer) ioStatement(s ast.Stmt) {
	name := statementName(s)

	var options []*ast.Option

	switch s := s.(type) {
	case *ast.Get:
		options = s.Options
	case *ast.Open:
		options = s.Options
	case *ast.Close:
		options = s.Options
	case *ast.RecordIO:
		options = s.Options
	}

	if a.checkOptions(name, s.Base().Pos, options) {
		a.fileOption(options)
	}

	a.notImpl(s.Base().Pos, "the "+name+" statement")
}

// onStatement checks an ON statement's on-unit, which may be "any single
// unlabeled statement except DECLARE, DO, END, ENTRY, FORMAT, IF, ON,
// PROCEDURE, RETURN, or SELECT", or an unlabeled begin block (15.1); the
// parser has already refused those no action may be. Then it reports the
// statement as not implemented (Phase 127's).
func (a *analyzer) onStatement(s *ast.On) {
	if s.Unit != nil {
		switch u := s.Unit.(type) {
		case *ast.Do, *ast.If, *ast.On, *ast.Return, *ast.Select:
			a.report("BADACTION", u.Base().Pos, diag.Article(statementName(u)), "an ON statement")
		}
	}

	a.notImpl(s.Pos, "the ON statement")
}

// statementName is a statement's keyword, as messages name it.
func statementName(s ast.Stmt) string {
	switch s := s.(type) {
	case *ast.Assign:
		return "assignment"
	case *ast.Declare:
		return "DECLARE"
	case *ast.If:
		return "IF"
	case *ast.Do:
		return "DO"
	case *ast.Put:
		return "PUT"
	case *ast.Get:
		return "GET"
	case *ast.Open:
		return "OPEN"
	case *ast.Close:
		return "CLOSE"
	case *ast.RecordIO:
		return s.Keyword
	case *ast.Return:
		return "RETURN"
	case *ast.Stop:
		return "STOP"
	case *ast.Select:
		return "SELECT"
	case *ast.Entry:
		return "ENTRY"
	case *ast.Call:
		return "CALL"
	case *ast.Goto:
		return "GOTO"
	case *ast.Leave:
		return "LEAVE"
	case *ast.Allocate:
		return "ALLOCATE"
	case *ast.Free:
		return "FREE"
	case *ast.On:
		return "ON"
	case *ast.Revert:
		return "REVERT"
	case *ast.Signal:
		return "SIGNAL"
	case *ast.Format:
		return "FORMAT"
	case *ast.BlockStmt:
		if s.Block.Kind == ast.Begin {
			return "BEGIN"
		}

		return "PROCEDURE"
	case *ast.Null:
		return "null"
	}

	return "this"
}
