package main

import (
	"os"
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

// TestTheZertPrefixIsRetired pins the fold-in's retirement (#41): no
// rendering carries the `zert` or `zert tunnel` prefix (with its
// colon) — the couplet's red fact is the first thing the Customer
// reads, and the command's name adds nothing a shell prompt has not
// already said. The scan reads the package's own source, so a
// reintroduced prefix fails here instead of in review; the literals
// are assembled from halves so this pin is not itself an occurrence.
func TestTheZertPrefixIsRetired(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") {
			continue
		}
		src, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, prefix := range []string{"zert" + ":", "zert tunnel" + ":"} {
			if strings.Contains(string(src), prefix) {
				t.Fatalf("%s still renders the %q prefix", f.Name(), prefix)
			}
		}
	}
}
