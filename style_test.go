package main

import (
	"fmt"
	"os"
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

// TestOutcomeRowWithoutAnAsideIsTheBareBoldFact pins the confirmed
// logout's shape: an outcome with nothing to join keeps no " · " — the
// aside is optional and the fact stands alone (prototype d38d581's
// bare "logged out").
func TestOutcomeRowWithoutAnAsideIsTheBareBoldFact(t *testing.T) {
	withNoColor(t, false)
	colored := outcomeRow("logged out", "")
	if got, want := colored, "\x1b[1mlogged out\x1b[22m"; got != want {
		t.Fatalf("an outcome with no aside is the bare bold fact, got %q, want %q", got, want)
	}
	withNoColor(t, true)
	if got, want := outcomeRow("logged out", ""), "logged out"; got != want {
		t.Fatalf("plain no-aside outcome = %q, want %q", got, want)
	}
}

// TestWarningRowPadsThenColors pins the warning's place in the verb
// column: the same pad-then-color shape, the verb yellowed instead of
// dimmed or bolded — a warning is neither in flight nor landed, it
// names the kind of row it is. The verb is padded to 10 as a bare
// string and only then colored; padding a colored string counts the
// ANSI escape bytes, and every column after it collapses.
func TestWarningRowPadsThenColors(t *testing.T) {
	withNoColor(t, false)
	colored := warningRow("warning", "sending credentials over an unencrypted connection")
	if !strings.Contains(colored, "\x1b[") {
		t.Fatalf("color must be on for the pad-then-color pin, got %q", colored)
	}
	if got, want := ansiRE.ReplaceAllString(colored, ""), "warning    sending credentials over an unencrypted connection"; got != want {
		t.Fatalf("colored row stripped of attributes = %q, want %q — the padding must not count ANSI bytes", got, want)
	}
}

// TestWarningRowPlainFallbackIsTheSameFragments pins the TTY/plain rule
// for the warning row: NoColor turns Sprint into a pass-through, so a
// pipe prints the identical fragment bytes — one wording everywhere,
// no second plain rendering and no mode-dependent wording.
func TestWarningRowPlainFallbackIsTheSameFragments(t *testing.T) {
	withNoColor(t, false)
	colored := warningRow("obsolete", "--keep — VMs no longer die on exit")
	withNoColor(t, true)
	plain := warningRow("obsolete", "--keep — VMs no longer die on exit")
	if got, want := ansiRE.ReplaceAllString(colored, ""), plain; got != want {
		t.Fatalf("the pipe must print the TTY's fragments: stripped %q, plain %q", got, want)
	}
	if got, want := plain, "obsolete   --keep — VMs no longer die on exit"; got != want {
		t.Fatalf("plain warning row = %q, want %q", got, want)
	}
}

// TestUsageRowInvertsCommandAndProse pins C's inversion, which D
// reuses unchanged (prototype d38d581): a command line renders its
// command bold and its prose dim, every other line is prose — dim
// throughout. The stripped bytes are the line's own, so the block's
// alignment survives the inversion.
func TestUsageRowInvertsCommandAndProse(t *testing.T) {
	withNoColor(t, false)
	cmd := "  zert login [--stdin]        authenticate (GUIs: the --stdin contract is in the README)"
	colored := usageRow(cmd)
	if !strings.HasPrefix(colored, "  \x1b[1mzert login [--stdin]") {
		t.Fatalf("the command is the bold half, got %q", colored)
	}
	if !strings.Contains(colored, "\x1b[2m        authenticate") {
		t.Fatalf("the prose is the dim half, got %q", colored)
	}
	if got, want := ansiRE.ReplaceAllString(colored, ""), cmd; got != want {
		t.Fatalf("the inversion changes no bytes: stripped %q, want %q", got, want)
	}
	prose := "zert — your hosted vm, from the command line"
	if got := usageRow(prose); !strings.HasPrefix(got, "\x1b[2m"+prose) {
		t.Fatalf("a prose line dims throughout, got %q", got)
	}
}

// TestUsageRowPlainFallbackIsTheSameFragments pins the TTY/plain rule
// for the inverted block: NoColor turns Sprint into a pass-through, so
// a pipe reprints the block's own bytes — one wording everywhere, no
// second plain rendering and no mode-dependent wording.
func TestUsageRowPlainFallbackIsTheSameFragments(t *testing.T) {
	withNoColor(t, true)
	for _, line := range strings.Split(strings.TrimRight(usageText, "\n"), "\n") {
		if got := usageRow(line); got != line {
			t.Fatalf("plain mode must reprint the block's bytes: %q became %q", line, got)
		}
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

// TestFieldStateColorsByWhatItNames pins the field block's state-word
// mapping, the sibling of the ruled table's stateWord: a machine
// running is green, one asleep or being made cyan, no machine and a
// word this build has never seen dim — the dim is the honesty that
// admits them (ADR-0004: a state word names the row's answer, never a
// machine's end). fieldState colors only the words status's state row
// emits, so the mapping is closed and pinned table-driven here, once,
// at the module that owns the coloring.
func TestFieldStateColorsByWhatItNames(t *testing.T) {
	withNoColor(t, false)
	for _, tc := range []struct {
		word string
		open string // the escape the word's color opens with
	}{
		{"running", "\x1b[32m"},
		{"asleep", "\x1b[36m"},
		{"creating", "\x1b[36m"},
		{"none", "\x1b[2m"},
		{"unknown to this zert", "\x1b[2m"},
	} {
		got := fieldState(tc.word)
		if !strings.HasPrefix(got, tc.open) {
			t.Fatalf("the state word %q must open with %q, got %q", tc.word, tc.open, got)
		}
		if stripped, want := ansiRE.ReplaceAllString(got, ""), tc.word; stripped != want {
			t.Fatalf("the state word %q carries no other bytes, stripped %q, want %q", tc.word, stripped, want)
		}
	}
}

// TestNoCallSiteColorsItsOwnString pins ADR-0006's law at the source:
// no call site pads or colors a string — every coloring composes in
// this module, so a fragment's color is decided once, beside its
// shape. The scan reads the package's non-test source for the
// palette and the library itself (any of the seven markers is a call
// site coloring on its own); this suite's own pins color deliberately
// and the module is the home being guarded, so both stay out of the
// scan. Self-armed the way TestTheZertPrefixIsRetired is: the scan
// file is test source, so its literals scan nothing.
func TestNoCallSiteColorsItsOwnString(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") ||
			strings.HasSuffix(f.Name(), "_test.go") || f.Name() == "style.go" {
			continue
		}
		src, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{"green.", "cyan.", "dim.", "bold.", "yellow.", "redBold.", "color."} {
			if strings.Contains(string(src), marker) {
				t.Fatalf("%s colors a string at its own call site (%s) — the coloring lives in style.go (ADR-0006)", f.Name(), marker)
			}
		}
	}
}

// TestJoinAsidesJoinsWithTheOutcomeRowsSeparator freezes the aside
// separator's bytes at its one home: the join the call sites compose
// with and the outcome row's dim tail are the same " · " (asideSep,
// style.go) — a second spelling of the separator is the drift this
// pin exists to kill.
func TestJoinAsidesJoinsWithTheOutcomeRowsSeparator(t *testing.T) {
	if got, want := joinAsides("logged in", "bob@example.com"), "logged in · bob@example.com"; got != want {
		t.Fatalf("joinAsides = %q, want %q", got, want)
	}
	withNoColor(t, true)
	if got, want := outcomeRow("logged in", "bob@example.com"), "logged in · bob@example.com"; got != want {
		t.Fatalf("the outcome row joins with the same separator, got %q, want %q", got, want)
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
