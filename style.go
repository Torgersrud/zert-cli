package main

import (
	"fmt"

	"github.com/fatih/color"
)

// The style module: every colored shape the CLI renders is composed
// here, from the D fold-in (prototype-output-styles, verdict d38d581).
// Two rules are load-bearing:
//
//   - pad-then-color: a string is padded to its column width before it
//     is colored. Padding a colored string counts the ANSI escape
//     bytes, and every column after it collapses.
//   - one wording, two modes: color.NoColor — set by the library for a
//     pipe, NO_COLOR or TERM=dumb — makes Sprint a pass-through, so the
//     identical fragment bytes print on a TTY and in a pipe. There is
//     no second, plain rendering and no mode-dependent wording.
//
// The D decision's reasoning lives with the fold-in tickets (#40–#44).

var (
	green   = color.New(color.FgGreen)
	cyan    = color.New(color.FgCyan)
	dim     = color.New(color.Faint)
	bold    = color.New(color.Bold)
	redBold = color.New(color.FgRed, color.Bold)
)

// fieldRow renders one field-block row: the key padded to 8, then
// dimmed (pad-then-color), a space, and the value as given — a state
// word colored by what it names, or a plain fragment. Which rows a
// block carries and what they say is the caller's rendering decision
// (ADR-0001); the shape and the coloring live here.
func fieldRow(key, value string) string {
	return fmt.Sprintf("%s %s", dim.Sprint(fmt.Sprintf("%-8s", key)), value)
}

// verbRow renders one in-flight row of the verb column: the verb padded
// to 10, then dimmed (pad-then-color), a space, and the detail as
// given. The ask is still running, so the verb is dim; which verb a
// path speaks and what its detail says is the caller's wording
// (ADR-0001); the column, the padding and the dimming live here.
func verbRow(verb, detail string) string {
	return fmt.Sprintf("%s %s", dim.Sprint(fmt.Sprintf("%-10s", verb)), detail)
}

// eventRow renders the verb column's landed outcome: the same
// pad-then-color shape, the verb bold because the thing the path was
// doing is done.
func eventRow(verb, detail string) string {
	return fmt.Sprintf("%s %s", bold.Sprint(fmt.Sprintf("%-10s", verb)), detail)
}

// outcomeRow renders a landed outcome whose detail is an aside, not
// column material: the bold outcome joined to its dim " · " detail —
// the ready line's lease, the login outcome's email (prototype
// d38d581).
func outcomeRow(outcome, detail string) string {
	return bold.Sprint(outcome) + dim.Sprint(" · "+detail)
}

// couplet renders the refusal shape: the red bold fact, then the way
// forward dimmed and indented two spaces on the line below — the
// indent joins the way before the coloring, like fieldRow's padding.
// A refusal that names no way forward renders the fact line alone.
func couplet(fact, wayForward string) string {
	if wayForward == "" {
		return redBold.Sprint(fact)
	}
	return redBold.Sprint(fact) + "\n" + dim.Sprint("  "+wayForward)
}
