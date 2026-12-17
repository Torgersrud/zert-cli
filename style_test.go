package main

import (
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

// TestCoupletWithoutAWayForwardIsTheFactAlone: a refusal that names no
// way forward renders one line — no empty dim line follows the fact.
func TestCoupletWithoutAWayForwardIsTheFactAlone(t *testing.T) {
	withNoColor(t, true)
	if got, want := couplet("invalid VM id", ""), "invalid VM id"; got != want {
		t.Fatalf("fact-only couplet = %q, want %q", got, want)
	}
}
