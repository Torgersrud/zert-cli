package main

import (
	"strings"
	"testing"
)

// TestUsageIsTheShortAnswer pins the shape of the bare-`zert` answer, not
// its bytes: the few commands that matter are named, the kill blurb
// teaches the bare form, the answer says where to read more — and it must
// not grow back into a dense wall of text.
func TestUsageIsTheShortAnswer(t *testing.T) {
	out := captureStderr(t, usage)
	if lines := strings.Count(out, "\n"); lines > 15 {
		t.Fatalf("the bare answer stays short — at most 15 lines, got %d:\n%s", lines, out)
	}
	for _, want := range []string{
		"zert login", "zert vm", "zert <path>", "zert extract",
		"zert status", "zert ls", "zert kill",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the bare answer must name %s, got %q", want, out)
		}
	}
	if !strings.Contains(out, "bare kill") {
		t.Fatalf("the kill blurb must teach the bare form, got %q", out)
	}
	if !strings.Contains(strings.ToLower(out), "readme") {
		t.Fatalf("the bare answer must say where to read more, got %q", out)
	}
}

// TestUsageInvertsCommandsBoldProseDim pins the inversion at the
// block's seam: every command line's command is bold and its prose
// dim, the header and read-more lines dim throughout — and the
// stripped bytes are the block's own, so the inversion colors, it
// never rewords.
func TestUsageInvertsCommandsBoldProseDim(t *testing.T) {
	withNoColor(t, false)
	out := captureStderr(t, usage)
	for _, want := range []string{"\x1b[1mzert login [--stdin]", "\x1b[1mzert vm\x1b[22m", "\x1b[1mzert kill [<id>..]"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the commands must render bold, want %s in:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "\x1b[2mzert — your hosted vm") {
		t.Fatalf("the header line dims throughout, got:\n%s", out)
	}
	if got, want := ansiRE.ReplaceAllString(out, ""), usageText; got != want {
		t.Fatalf("the inversion changes no bytes, stripped = %q, want %q", got, want)
	}
}

// TestUsagePlainReprintsTheBlocksBytes pins the inversion's plain half
// at the seam: NoColor (a pipe, NO_COLOR, TERM=dumb) makes usageRow a
// pass-through, so the piped answer is the block's own bytes.
func TestUsagePlainReprintsTheBlocksBytes(t *testing.T) {
	withNoColor(t, true)
	if out := captureStderr(t, usage); out != usageText {
		t.Fatalf("piped usage must be the block's own bytes, got %q, want %q", out, usageText)
	}
}

// TestUsageTeachesNoAttachCommand pins that usage never names the
// removed attach command — the one surface a lost Customer reads.
func TestUsageTeachesNoAttachCommand(t *testing.T) {
	out := captureStderr(t, usage)
	if strings.Contains(out, "attach") {
		t.Fatalf("usage must not name the removed attach command, got %q", out)
	}
	for _, want := range []string{"zert vm", "zert extract", "zert kill"} {
		if !strings.Contains(out, want) {
			t.Fatalf("usage must still document %s, got %q", want, out)
		}
	}
}
