package sema

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/picture"
	"github.com/tucats/govax/internal/pli/source"
)


// FormatKind is a format item's kind (Table 17-1), numbered as
// PLIGRTL's PLIRTL_EDIT.MAR numbers them in a compiled format list.
type FormatKind int

// The format items, and a group of them.
const (
	FormatEnd FormatKind = iota
	FormatA
	FormatB
	FormatColumn
	FormatE
	FormatF
	FormatLine
	FormatP
	FormatPage
	FormatSkip
	FormatTab
	FormatX
	FormatGroup
	FormatGroupEnd
)

// FormatItem is one item of a GET EDIT's or PUT EDIT's format list (17.3):
// a data item (A, B, E, F, P), a control item (COLUMN, LINE, PAGE, SKIP,
// TAB, X), or a group of items, with its iteration factor. An R item is a
// group holding its FORMAT statement's items, its factor 1, so a list's
// remote items are where it names them (17.1.3).
type FormatItem struct {
	Kind FormatKind
	Name string // its keyword, for messages
	Pos  source.Pos

	// Base is a B item's bits per digit: 1 for B and B1, 2 to 4 for B2 to
	// B4.
	Base int

	// Args are its arguments, each FIXED BINARY(31), as many as were
	// written: A(w), F(w,d), COLUMN(n), ...
	Args []Expr

	// Picture is a P item's picture.
	Picture Type

	// Factor is the iteration factor, FIXED BINARY(31), nil for 1; Group
	// a group's items.
	Factor Expr
	Group  []*FormatItem
}

// formatKinds are the format items by keyword, with how many arguments
// each takes (at least, at most).
var formatKinds = map[string]struct {
	kind     FormatKind
	min, max int
}{
	"A": {FormatA, 0, 1}, "B": {FormatB, 0, 1}, "B1": {FormatB, 0, 1}, "B2": {FormatB, 0, 1},
	"B3": {FormatB, 0, 1}, "B4": {FormatB, 0, 1}, "COLUMN": {FormatColumn, 1, 1},
	"E": {FormatE, 1, 2}, "F": {FormatF, 1, 2}, "LINE": {FormatLine, 1, 1},
	"PAGE": {FormatPage, 0, 0}, "SKIP": {FormatSkip, 0, 1}, "TAB": {FormatTab, 0, 1},
	"X": {FormatX, 0, 1},
}

// formatContext is where a format list is used: a GET's or PUT's, with
// FILE or STRING. The checks of what may be used where are made for each
// use, since one FORMAT statement may serve a GET and a PUT.
type formatContext struct {
	get, str bool
}

// formatList analyzes a GET's or PUT's format list (17.3.2), each item's
// arguments, and its remote items, checking each against the statement.
func (a *analyzer) formatList(items []*ast.FormatItem, ctx formatContext) ([]*FormatItem, bool) {
	out := make([]*FormatItem, 0, len(items))
	ok := true

	for _, item := range items {
		f := a.formatItem(item, ctx, nil)
		if f == nil {
			ok = false

			continue
		}

		out = append(out, f)
	}

	return out, ok
}

// formatItem analyzes one format item (Table 17-1); remotes are the
// FORMAT statements an R item has been expanded from, for a cycle's
// message.
func (a *analyzer) formatItem(item *ast.FormatItem, ctx formatContext, remotes []*Symbol) *FormatItem {
	f := &FormatItem{Pos: item.Pos, Name: item.Name}
	ok := true

	if item.Factor != nil {
		f.Factor = a.integerValue("an iteration factor", item.Factor)
		ok = f.Factor != nil
	}

	if item.Name == "C" {
		return a.complexFormat(item, f, ctx, remotes, ok)
	}

	if item.Group != nil {
		f.Kind = FormatGroup

		for _, g := range item.Group {
			if gi := a.formatItem(g, ctx, remotes); gi != nil {
				f.Group = append(f.Group, gi)
			} else {
				ok = false
			}
		}

		return okItem(f, ok)
	}

	switch item.Name {
	case "P":
		f.Kind = FormatP

		pic, err := picture.Parse(item.Picture.Token.Value)
		if err != nil {
			a.report(err.Ident, item.Picture.Token.Pos, item.Picture.Token.Value, err.Rule)

			return nil
		}

		f.Picture = PictureOf(pic)
	case "R":
		return a.remoteFormat(item, f, ctx, remotes)
	default:
		k := formatKinds[item.Name]
		f.Kind = k.kind

		if item.Name != "B" && len(item.Name) == 2 && item.Name[0] == 'B' {
			f.Base = int(item.Name[1] - '0')
		} else if f.Kind == FormatB {
			f.Base = 1
		}

		if n := len(item.Args); n < k.min || n > k.max || item.Parens && n == 0 {
			a.report("FORMATARGS", item.Pos, item.Name, formatArgsText(k.min, k.max))

			return nil
		}

		for _, arg := range item.Args {
			v := a.integerValue(item.Name, arg)
			if v == nil {
				ok = false

				continue
			}

			f.Args = append(f.Args, v)
		}
	}

	if !ok {
		return nil
	}

	return a.checkFormatUse(f, item.Name, ctx)
}

// complexFormat analyzes IBM's C(real-item[, real-item]) (a govax
// extension, docs/planning/PHASE-136 - PLI COMPLEX.md, A.7): one F, E, or
// P item for both parts of a complex data item, or one for each. It is a
// group of two items, the one item twice or the two in order, which the
// IR's EDIT matches to a complex item's real part and then its imaginary
// part, each a real item of its own (lowerstream.go's putParts).
func (a *analyzer) complexFormat(item *ast.FormatItem, f *FormatItem, ctx formatContext, remotes []*Symbol, ok bool) *FormatItem {
	f.Kind = FormatGroup

	if n := len(item.Group); n < 1 || n > 2 {
		a.report("FORMATARGS", item.Pos, "C", formatArgsText(1, 2))

		return nil
	}

	for _, g := range item.Group {
		gi := a.formatItem(g, ctx, remotes)
		if gi == nil {
			ok = false

			continue
		}

		if gi.Factor != nil || (gi.Kind != FormatF && gi.Kind != FormatE && gi.Kind != FormatP) {
			a.report("FORMATCPLX", g.Pos, g.Name)

			ok = false

			continue
		}

		f.Group = append(f.Group, gi)
	}

	if ok && len(f.Group) == 1 {
		f.Group = append(f.Group, f.Group[0])
	}

	return okItem(f, ok)
}

// okItem is f, or nil if it wasn't analyzed well.
func okItem(f *FormatItem, ok bool) *FormatItem {
	if !ok {
		return nil
	}

	return f
}

// formatArgsText says how many arguments an item takes, for FORMATARGS.
func formatArgsText(min, max int) string {
	switch {
	case max == 0:
		return "no arguments"
	case min == max:
		return "one argument"
	case min == 0:
		return "one argument or none"
	}

	return "one or two arguments"
}

// checkFormatUse checks an item against the statement using it (17.3.1,
// Table 17-1): in a GET no output item (LINE, PAGE, TAB) and a width for A,
// B, and X; with STRING, X the only control item.
func (a *analyzer) checkFormatUse(f *FormatItem, name string, ctx formatContext) *FormatItem {
	switch {
	case ctx.get && (f.Kind == FormatLine || f.Kind == FormatPage || f.Kind == FormatTab):
		a.report("FORMATINPUT", f.Pos, name)
	case ctx.get && (f.Kind == FormatA || f.Kind == FormatB || f.Kind == FormatX) && len(f.Args) == 0:
		a.report("FORMATWIDTH", f.Pos, name)
	case ctx.str && (f.Kind == FormatColumn || f.Kind == FormatLine || f.Kind == FormatPage ||
		f.Kind == FormatSkip || f.Kind == FormatTab):
		a.report("FORMATSTRING", f.Pos, name)
	default:
		return f
	}

	return nil
}

// remoteFormat analyzes R(label) (17.1.3, Table 17-1): the label of a
// FORMAT statement of the same block (IBM's rule; the manual doesn't
// say), whose items are a group here; no R may lead back to its own
// FORMAT statement. A FORMAT statement's items are analyzed once
// (formatItems); each use checks its own rules (recheckFormat).
func (a *analyzer) remoteFormat(item *ast.FormatItem, f *FormatItem, ctx formatContext, remotes []*Symbol) *FormatItem {
	name, ok := formatArg(item).(*ast.Name)
	if !ok {
		a.report("FORMATARGS", item.Pos, "R", "one argument, a FORMAT statement's label")

		return nil
	}

	sym := a.block.names[name.Name]
	format := a.formats[sym]

	if format == nil {
		if sym == nil && a.find(name) != nil {
			a.report("FORMATBLOCK", name.Pos, name.Name)
		} else {
			a.report("NOTFORMAT", name.Pos, name.Name)
		}

		return nil
	}

	for _, r := range remotes {
		if r == sym {
			a.report("FORMATCYCLE", name.Pos, name.Name)

			return nil
		}
	}

	items, ok := a.formatItems(format, sym, remotes)
	if !ok || !a.recheckFormat(items, ctx) {
		return nil
	}

	f.Kind = FormatGroup
	f.Group = items

	return f
}

// formatItems are a FORMAT statement's items, analyzed once, where it
// stands or at the first R that names it, whichever comes first, for no
// statement in particular.
func (a *analyzer) formatItems(format *ast.Format, sym *Symbol, remotes []*Symbol) ([]*FormatItem, bool) {
	if done, ok := a.formatDone[format]; ok {
		return done.items, done.ok
	}

	items, ok := []*FormatItem(nil), true

	for _, item := range format.Items {
		if f := a.formatItem(item, formatContext{}, append(remotes, sym)); f != nil {
			items = append(items, f)
		} else {
			ok = false
		}
	}

	a.formatDone[format] = formatResult{items, ok}

	return items, ok
}

// formatResult is a FORMAT statement's analyzed items.
type formatResult struct {
	items []*FormatItem
	ok    bool
}

// recheckFormat checks a FORMAT statement's items against a statement that
// uses them (checkFormatUse), reporting each item that may not be used.
func (a *analyzer) recheckFormat(items []*FormatItem, ctx formatContext) bool {
	ok := true

	for _, f := range items {
		if f.Kind == FormatGroup {
			ok = a.recheckFormat(f.Group, ctx) && ok

			continue
		}

		ok = a.checkFormatUse(f, f.Name, ctx) != nil && ok
	}

	return ok
}

// formatArg is a format item's one argument, nil if it hasn't exactly one.
func formatArg(item *ast.FormatItem) ast.Expr {
	if len(item.Args) == 1 {
		return item.Args[0]
	}

	return nil
}

// formatStatement analyzes a FORMAT statement where it stands (17.1.3): it
// needs a label, and its items are analyzed if no R has yet. It is no
// code.
func (a *analyzer) formatStatement(s *ast.Format, label string, pos source.Pos) {
	if label == "" {
		a.report("FORMATLABEL", pos)

		return
	}

	sym := a.block.names[label]
	if a.formats[sym] == s {
		a.formatItems(s, sym, nil)
	}
}
