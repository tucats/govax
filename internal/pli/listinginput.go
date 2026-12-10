package pli

import (
	"fmt"
	"strings"
	"time"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/listing"
	"github.com/tucats/govax/internal/pli/prep"
)

// listingInput gathers what the listing shows from what the passes that
// ran left: tree is nil if the preprocessor stopped the compilation.
func listingInput(opts Options, files []File, module string, pre *prep.Output, tree *ast.File,
	messages []diag.Message, stats statistics,
) listing.Input {
	name := module
	if tree != nil && len(tree.Procedures) > 0 && tree.Procedures[0].Label != "" {
		name = tree.Procedures[0].Label
	}

	revised := map[string]time.Time{}
	for _, f := range files {
		revised[f.Spec] = f.Revised
	}

	return listing.Input{
		Lines:       pre.Lines,
		Marks:       pre.Marks,
		Controls:    pre.Controls,
		Tokens:      pre.Tokens,
		Levels:      listing.Levels(tree),
		Messages:    messages,
		Show:        opts.Show,
		Procedure:   name,
		Ident:       listing.Ident(tree),
		Revised:     revised,
		Statistics:  stats.lines(len(pre.Lines)),
		CommandLine: opts.CommandLine,
		Version:     opts.Version,
		Compiled:    opts.Compiled,
		PageLines:   opts.PageLines,
	}
}

// statistics are /SHOW=STATISTICS's figures: each pass's time and what it
// made. The 1983 manual's Figure A-3 shows each pass's I/O, page faults,
// and CPU time, which a Go program can't count for itself; govax shows the
// time and what each pass made instead, then, as the figure does, the
// lines compiled and the rate.
type statistics struct {
	// last is when the pass before ended, and passes each pass's line.
	last   time.Time
	total  time.Duration
	passes []passFigures
}

// passFigures are one pass's.
type passFigures struct {
	name, made string
	took       time.Duration
}

// pass records a pass that has just ended and what it made. A nil
// statistics records nothing (a test lowering a program by itself).
func (s *statistics) pass(name, format string, args ...any) {
	if s == nil {
		return
	}

	now := time.Now()
	took := now.Sub(s.last)
	s.last = now
	s.total += took
	s.passes = append(s.passes, passFigures{name: name, made: fmt.Sprintf(format, args...), took: took})
}

// lines are the statistics as the listing's lines.
func (s statistics) lines(compiled int) []string {
	out := []string{
		"COMPILER STATISTICS",
		"",
		fmt.Sprintf("  %-20s %12s  %s", "Pass", "Elapsed", "Made"),
	}

	for _, p := range s.passes {
		out = append(out, fmt.Sprintf("  %-20s %12s  %s", p.name, seconds(p.took), p.made))
	}

	out = append(out, fmt.Sprintf("  %-20s %12s", "Total", seconds(s.total)), "")

	rate := ""
	if minutes := s.total.Minutes(); minutes > 0 {
		rate = fmt.Sprintf(" at %.0f lines per minute", float64(compiled)/minutes)
	}

	return append(out, fmt.Sprintf("  %d lines compiled%s.", compiled, rate))
}

// seconds is a duration as the statistics show it: 0.012 seconds as
// 00:00:00.01, as VMS shows an elapsed time.
func seconds(d time.Duration) string {
	cs := d.Milliseconds() / 10
	if d > 0 && cs == 0 {
		cs = 1
	}

	return fmt.Sprintf("%02d:%02d:%02d.%02d", cs/360000, cs/6000%60, cs/100%60, cs%100)
}

// irBlocks counts a program's basic blocks.
func irBlocks(prog *ir.Program) int {
	n := 0
	for _, r := range prog.Routines {
		n += len(r.Blocks)
	}

	return n
}

// countInstructions counts the MACRO lines that are instructions (or macro
// calls): those with an opcode that isn't a directive, a comment, or a
// label alone.
func countInstructions(lines []string) int {
	n := 0

	for _, line := range lines {
		text, _, _ := strings.Cut(line, ";")
		if i := strings.LastIndex(text, ":"); i >= 0 && !strings.ContainsAny(text[:i], " \t(") {
			text = text[i+1:]
		}

		if fields := strings.Fields(text); len(fields) > 0 && !strings.HasPrefix(fields[0], ".") &&
			!strings.Contains(fields[0], "=") && (len(fields) < 2 || !strings.HasPrefix(fields[1], "=")) {
			n++
		}
	}

	return n
}
