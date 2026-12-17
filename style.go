package main

import (
	"fmt"
	"strings"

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
// The D decision's reasoning lives in ADR-0006 (folded in by #40–#44
// from the prototype-output-styles verdict, d38d581).

var (
	green   = color.New(color.FgGreen)
	cyan    = color.New(color.FgCyan)
	dim     = color.New(color.Faint)
	bold    = color.New(color.Bold)
	yellow  = color.New(color.FgYellow)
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

// fieldState colors the field block's state word by what it names
// (prototype d38d581): a machine running is green, one asleep or
// being made cyan, no machine and a word this build has never seen
// dim — the dim is the honesty that admits them. The field-block
// sibling of the ruled table's stateWord: it colors only the words
// status's state row emits, so it cannot smuggle a death word past
// ADR-0004, and the mapping is pinned table-driven at the module.
func fieldState(word string) string {
	c := dim
	switch word {
	case "running":
		c = green
	case "asleep", "creating":
		c = cyan
	}
	return c.Sprint(word)
}

// dimNote renders a fragment the style dims: a note beside an answer
// (status's notes), an answer that is itself an aside (kill's empty
// answer), a label on what follows (the quota listing's "your VMs:").
// The dim is the style's one decision; the words are the caller's
// (ADR-0001, ADR-0006: no call site colors a string).
func dimNote(fragment string) string {
	return dim.Sprint(fragment)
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
// d38d581). An outcome with no aside stands as the bare bold fact —
// the confirmed logout has nothing to join (prototype d38d581's bare
// "logged out").
func outcomeRow(outcome, detail string) string {
	if detail == "" {
		return bold.Sprint(outcome)
	}
	return bold.Sprint(outcome) + dim.Sprint(" · "+detail)
}

// stateWord colors a ruled-table row's state word by what it names
// (prototype d38d581): a machine with clock left is green, one asleep
// or being made cyan, a row that answers nothing dim. The word is
// padded to its column width before the coloring — pad-then-color.
// Which word a row carries is expiryLabel's law (ADR-0004: the word
// names the row's answer, never a machine's end); the color that word
// wears is the table's.
func stateWord(word string) string {
	c := green
	switch word {
	case "asleep", "creating":
		c = cyan
	case "unanswerable":
		c = dim
	}
	return c.Sprint(fmt.Sprintf("%-16s", word))
}

// The ruled table (zert ls and the quota listing): dim header, a dim
// rule under it, one row per machine. The column widths are the
// table's own; the words in the cells are the listing's vocabulary,
// the state word's law included (ADR-0004).

// tableHeader renders the ruled table's dim header, every column
// padded to its width before the dimming (pad-then-color).
func tableHeader() string {
	return dim.Sprint(fmt.Sprintf("%-10s  %-6s  %-16s  %s", "ID", "LIVE", "EXPIRES", "CREATING"))
}

// tableRule renders the dim rule under the header: one ─ run per
// column, the header's own widths.
func tableRule() string {
	return dim.Sprint(strings.Repeat("─", 10) + "  " + strings.Repeat("─", 6) + "  " +
		strings.Repeat("─", 16) + "  " + strings.Repeat("─", 8))
}

// tableRow renders one ruled-table row: the raw id, the Live flag, the
// state word colored by what it names, the creating flag — every
// column padded as a bare string before any coloring (pad-then-color).
func tableRow(id string, live bool, state string, creating bool) string {
	return fmt.Sprintf("%-10s  %-6v  %s  %v", id, live, stateWord(state), creating)
}

// warningRow renders the verb column's warning: the same pad-then-color
// shape, the verb yellowed because a warning is neither in flight nor
// landed — the verb names the kind of row it is (the unencrypted
// connection, the obsolete flag), and the detail says the rest. No
// shout prefix; the column carries the kind (prototype d38d581).
func warningRow(verb, detail string) string {
	return fmt.Sprintf("%s %s", yellow.Sprint(fmt.Sprintf("%-10s", verb)), detail)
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

// usageRow renders one line of the usage block inverted: a command
// line is its command bold and its prose dim, every other line is
// prose, dim throughout — C's inversion, which D reuses unchanged
// (prototype d38d581). The command is found by the line's own shape —
// a `zert …` line whose alignment gap separates command from prose —
// and the gap is reprinted, so plain mode reprints the block's bytes
// exactly.
func usageRow(line string) string {
	trimmed := strings.TrimLeft(line, " ")
	indent := line[:len(line)-len(trimmed)]
	if strings.HasPrefix(trimmed, "zert") {
		parts := strings.SplitN(trimmed, "  ", 2)
		if len(parts) == 2 {
			return indent + bold.Sprint(parts[0]) + dim.Sprint("  "+parts[1])
		}
	}
	return dim.Sprint(line)
}
