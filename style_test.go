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
