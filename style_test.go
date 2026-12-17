package main

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/fatih/color"
)

// ansiRE strips the color attributes for the byte-identity pins: what
// remains of a colored row must be the plain row's fragments.
var ansiRE = regexp.MustCompile("\x1b\\[[0-9;]*m")

// withNoColor forces fatih/color's mode for one test. NoColor is the
// switch the library sets itself for a pipe, NO_COLOR or TERM=dumb —
// the tests pin both of its positions, not whatever stdout happened to
// be when the suite started.
func withNoColor(t *testing.T, noColor bool) {
	t.Helper()
	old := color.NoColor
	color.NoColor = noColor
	t.Cleanup(func() { color.NoColor = old })
}

// TestFieldRowPadsThenColors pins pad-then-color at the module: the key
// is padded to its column width as a bare string and only then dimmed.
// Padding a colored string counts the ANSI escape bytes, and every
// column after it collapses.
func TestFieldRowPadsThenColors(t *testing.T) {
	withNoColor(t, false)
	colored := fieldRow("state", green.Sprint("running"))
	if !strings.Contains(colored, "\x1b[") {
		t.Fatalf("color must be on for the pad-then-color pin, got %q", colored)
	}
	if got, want := ansiRE.ReplaceAllString(colored, ""), "state    running"; got != want {
		t.Fatalf("colored row stripped of attributes = %q, want %q — the padding must not count ANSI bytes", got, want)
	}
}

// TestVerbRowPadsThenColors pins the verb column's load-bearing rule at
// the module: the verb is padded to 10 as a bare string and only then
// dimmed. Padding a colored string counts the ANSI escape bytes, and
// every column after it collapses.
func TestVerbRowPadsThenColors(t *testing.T) {
	withNoColor(t, false)
	colored := verbRow("entering", "your VM")
	if !strings.Contains(colored, "\x1b[") {
		t.Fatalf("color must be on for the pad-then-color pin, got %q", colored)
	}
	if got, want := ansiRE.ReplaceAllString(colored, ""), "entering   your VM"; got != want {
		t.Fatalf("colored row stripped of attributes = %q, want %q — the padding must not count ANSI bytes", got, want)
	}
}

// TestEventRowIsTheBoldLandedVerb pins the outcome half of the verb
// column: the same pad-then-color shape, the verb bold because the
// thing the path was doing has landed.
func TestEventRowIsTheBoldLandedVerb(t *testing.T) {
	withNoColor(t, false)
	colored := eventRow("uploaded", "demo.tar · 12.3 MiB → 4.1 MiB")
	if !strings.Contains(colored, "\x1b[1m") {
		t.Fatalf("the landed verb is bold, got %q", colored)
	}
	if got, want := ansiRE.ReplaceAllString(colored, ""), "uploaded   demo.tar · 12.3 MiB → 4.1 MiB"; got != want {
		t.Fatalf("colored row stripped of attributes = %q, want %q — the padding must not count ANSI bytes", got, want)
	}
}

// TestOutcomeRowIsBoldFactDimAside pins the ready-line shape: the bold
// outcome and its dim " · "-joined aside — not the padded column,
// because the aside is not column material (prototype d38d581).
func TestOutcomeRowIsBoldFactDimAside(t *testing.T) {
	withNoColor(t, false)
	colored := outcomeRow("vm-7f3a2b91 ready", "lease 4h0m0s left")
	if !strings.HasPrefix(colored, "\x1b[1mvm-7f3a2b91 ready") {
		t.Fatalf("the outcome is the bold fact, got %q", colored)
	}
	if !strings.Contains(colored, "\x1b[2m · lease 4h0m0s left") {
		t.Fatalf("the detail is the dim aside, got %q", colored)
	}
	if got, want := ansiRE.ReplaceAllString(colored, ""), "vm-7f3a2b91 ready · lease 4h0m0s left"; got != want {
		t.Fatalf("colored row stripped of attributes = %q, want %q", got, want)
	}
}

// TestVerbColumnPlainFallbackIsTheSameFragments pins the TTY/plain rule
// for the verb column's three rows: NoColor turns Sprint into a
// pass-through, so a pipe prints the identical fragment bytes — one
// wording everywhere, no second plain rendering and no mode-dependent
// wording.
func TestVerbColumnPlainFallbackIsTheSameFragments(t *testing.T) {
	withNoColor(t, false)
	colored := []string{
		verbRow("waking", "your VM …"),
		eventRow("extracted", "3 files · 8.2 MiB → 8.4 MiB"),
		outcomeRow("vm-7f3a2b91 ready", "lease 4h0m0s left"),
	}
	withNoColor(t, true)
	plain := []string{
		verbRow("waking", "your VM …"),
		eventRow("extracted", "3 files · 8.2 MiB → 8.4 MiB"),
		outcomeRow("vm-7f3a2b91 ready", "lease 4h0m0s left"),
	}
	for i := range colored {
		if got, want := ansiRE.ReplaceAllString(colored[i], ""), plain[i]; got != want {
			t.Fatalf("the pipe must print the TTY's fragments: stripped %q, plain %q", got, want)
		}
	}
	if got, want := plain[0], "waking     your VM …"; got != want {
		t.Fatalf("plain verb row = %q, want %q", got, want)
	}
	if got, want := plain[1], "extracted  3 files · 8.2 MiB → 8.4 MiB"; got != want {
		t.Fatalf("plain event row = %q, want %q", got, want)
	}
	if got, want := plain[2], "vm-7f3a2b91 ready · lease 4h0m0s left"; got != want {
		t.Fatalf("plain outcome row = %q, want %q", got, want)
	}
}

// TestFieldRowPlainFallbackIsTheSameFragments pins the TTY/plain rule:
// NoColor turns Sprint into a pass-through, so a pipe prints the
// identical fragment bytes — one wording everywhere, no second plain
// rendering and no mode-dependent wording.
func TestFieldRowPlainFallbackIsTheSameFragments(t *testing.T) {
	withNoColor(t, false)
	colored := fieldRow("note", dim.Sprint("a dim note"))
	withNoColor(t, true)
	plain := fieldRow("note", dim.Sprint("a dim note"))
	if got, want := ansiRE.ReplaceAllString(colored, ""), plain; got != want {
		t.Fatalf("the pipe must print the TTY's fragments: stripped %q, plain %q", got, want)
	}
	if got, want := plain, "note     a dim note"; got != want {
		t.Fatalf("plain row = %q, want %q", got, want)
	}
}

// TestCoupletIsRedBoldFactThenDimWayForward pins the refusal shape at
// the module (the D couplet, prototype d_structure.go:40-46): the fact
// red and bold on the first line, the way forward dim and indented two
// spaces on the second — the indent joins the way before the coloring,
// like fieldRow's padding.
func TestCoupletIsRedBoldFactThenDimWayForward(t *testing.T) {
	withNoColor(t, false)
	got := couplet("session expired", "run `zert login`")
	lines := strings.Split(got, "\n")
	if len(lines) != 2 {
		t.Fatalf("the couplet is two lines, got %q", got)
	}
	if !strings.HasPrefix(lines[0], "\x1b[31;1m") {
		t.Fatalf("the fact is red and bold, got %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "\x1b[2m") {
		t.Fatalf("the way forward is dim, got %q", lines[1])
	}
	if want := "session expired\n  run `zert login`"; ansiRE.ReplaceAllString(got, "") != want {
		t.Fatalf("stripped couplet must be the two fragments, indented, got %q", got)
	}
}

// TestCoupletPlainFallbackIsTheSameFragments pins the couplet's share
// of the TTY/plain rule: a pipe prints the identical fragment bytes in
// the identical two-line layout — no second rendering, no mode-
// dependent wording (ADR-0001's one-wording-per-truth, modes too).
func TestCoupletPlainFallbackIsTheSameFragments(t *testing.T) {
	withNoColor(t, false)
	colored := couplet("session expired", "run `zert login`")
	withNoColor(t, true)
	plain := couplet("session expired", "run `zert login`")
	if got, want := ansiRE.ReplaceAllString(colored, ""), plain; got != want {
		t.Fatalf("the pipe must print the TTY's fragments: stripped %q, plain %q", got, want)
	}
	if got, want := plain, "session expired\n  run `zert login`"; got != want {
		t.Fatalf("plain couplet = %q, want %q", got, want)
	}
}

// TestStateWordColorsByWhatItNames pins the ruled table's state-word
// mapping (prototype d38d581): a machine with clock left is green, one
// asleep or being made cyan, a row that answers nothing dim — the word
// names the row's answer, never a machine's end (ADR-0004). The word is
// padded to its column width before the coloring — pad-then-color.
func TestStateWordColorsByWhatItNames(t *testing.T) {
	withNoColor(t, false)
	for _, tc := range []struct {
		word string
		open string // the escape the word's color opens with
	}{
		{"asleep", "\x1b[36m"},
		{"creating", "\x1b[36m"},
		{"unanswerable", "\x1b[2m"},
		{"4h0m0s left", "\x1b[32m"},
	} {
		got := stateWord(tc.word)
		if !strings.HasPrefix(got, tc.open) {
			t.Fatalf("the state word %q must open with %q, got %q", tc.word, tc.open, got)
		}
		if stripped, want := ansiRE.ReplaceAllString(got, ""), fmt.Sprintf("%-16s", tc.word); stripped != want {
			t.Fatalf("the state word %q is padded to its column before the coloring, stripped %q, want %q", tc.word, stripped, want)
		}
	}
}

// TestTableHeaderAndRuleAreDim pins the ruled table's furniture: the
// header and the rule line under it are dim, every column padded to
// its width before the dimming (pad-then-color) — one ─ run per
// column, the header's own widths (prototype d38d581).
func TestTableHeaderAndRuleAreDim(t *testing.T) {
	withNoColor(t, false)
	header, rule := tableHeader(), tableRule()
	if !strings.HasPrefix(header, "\x1b[2m") {
		t.Fatalf("the header is dim, got %q", header)
	}
	if !strings.HasPrefix(rule, "\x1b[2m") {
		t.Fatalf("the rule is dim, got %q", rule)
	}
	if got, want := ansiRE.ReplaceAllString(header, ""), "ID          LIVE    EXPIRES           CREATING"; got != want {
		t.Fatalf("header stripped of attributes = %q, want %q", got, want)
	}
	if got, want := ansiRE.ReplaceAllString(rule, ""),
		"──────────  ──────  ────────────────  ────────"; got != want {
		t.Fatalf("rule stripped of attributes = %q, want %q", got, want)
	}
}

// TestTableRowPadsThenColors pins the ruled table's load-bearing rule:
// every column is padded as a bare string before any coloring — the
// state word reaches its color already padded, so the flags after it
// stay aligned. Padding a colored string counts the ANSI escape bytes,
// and every column after it collapses.
func TestTableRowPadsThenColors(t *testing.T) {
	withNoColor(t, false)
	colored := tableRow("vm1", true, "asleep", false)
	if !strings.Contains(colored, "\x1b[") {
		t.Fatalf("color must be on for the pad-then-color pin, got %q", colored)
	}
	if got, want := ansiRE.ReplaceAllString(colored, ""), "vm1         true    asleep            false"; got != want {
		t.Fatalf("colored row stripped of attributes = %q, want %q — the padding must not count ANSI bytes", got, want)
	}
}

// TestTablePlainFallbackIsTheSameFragments pins the table's share of
// the TTY/plain rule: NoColor turns Sprint into a pass-through, so a
// pipe prints the identical fragment bytes — one wording everywhere,
// no second rendering and no mode-dependent wording.
func TestTablePlainFallbackIsTheSameFragments(t *testing.T) {
	withNoColor(t, false)
	colored := []string{tableHeader(), tableRule(), tableRow("vm1", true, "asleep", false)}
	withNoColor(t, true)
	plain := []string{tableHeader(), tableRule(), tableRow("vm1", true, "asleep", false)}
	for i := range colored {
		if got, want := ansiRE.ReplaceAllString(colored[i], ""), plain[i]; got != want {
			t.Fatalf("the pipe must print the TTY's fragments: stripped %q, plain %q", got, want)
		}
	}
	if got, want := plain[2], "vm1         true    asleep            false"; got != want {
		t.Fatalf("plain table row = %q, want %q", got, want)
	}
}

// TestCoupletWithoutAWayForwardIsTheFactAlone: a refusal that names no
// way forward renders one line — no empty dim line follows the fact.
func TestCoupletWithoutAWayForwardIsTheFactAlone(t *testing.T) {
	withNoColor(t, true)
	if got, want := couplet("invalid VM id", ""), "invalid VM id"; got != want {
		t.Fatalf("fact-only couplet = %q, want %q", got, want)
	}
}
