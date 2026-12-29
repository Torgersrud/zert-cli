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

// TestTheZertPrefixIsRetired pins the fold-in's retirement (#41): no
// rendering carries the `zert` or `zert tunnel` prefix (with its
// colon), and (#44) no warning shouts its WARNING prefix — the
// couplet's red fact is the first thing the Customer reads, the
// command's name adds nothing a shell prompt has not already said,
// and the verb column's yellow row names the warning's kind. The scan
// reads the package's own source, so a reintroduced prefix anywhere
// fails here instead of in review — the anywhere-invariant, not the
// one login_test also pins on the rendered warning itself; the
// literals are assembled from halves so this pin is not itself an
// occurrence.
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
		for _, prefix := range []string{"zert" + ":", "zert tunnel" + ":", "WARNING" + ":"} {
			if strings.Contains(string(src), prefix) {
				t.Fatalf("%s still renders the %q prefix", f.Name(), prefix)
			}
		}
	}
}

// TestBareNonInteractiveKeepsTheUsageBytes pins the dispatcher's
// contract with scripts (#49/#47): bare `zert` with no terminal on
// stdin keeps answering exactly the pinned usage bytes and exiting 2 —
// the interactive half is the only half that changed.
func TestBareNonInteractiveKeepsTheUsageBytes(t *testing.T) {
	t.Cleanup(func() { stdinIsInteractive = defaultStdinIsInteractive })
	stdinIsInteractive = func() bool { return false }
	withNoColor(t, true)
	var err error
	out := captureStderr(t, func() { err = bareZert() })
	if out != usageText {
		t.Fatalf("non-interactive bare zert must print the pinned usage bytes, got %q, want %q", out, usageText)
	}
	wantExitCode(t, err, 2)
}

// TestBareInteractiveStartsSetup pins the one-act-two-spellings
// decision (#49/#47): bare `zert` on a terminal is the Setup flow
// itself — the same pages on loopback, the same engine behind the
// ask — not a usage answer.
func TestBareInteractiveStartsSetup(t *testing.T) {
	fakeTTY(t)
	fs := newFakeServer(t)
	t.Setenv("ZERT_HOST", fs.URL) // the sign-in's stored host is the door the ensure step asks
	openerLog, _ := fakeSetupEnv(t)
	preInstallThePinnedBuild(t)
	errCh := make(chan error, 1)
	go func() { errCh <- bareZert() }()
	pageURL := openerArg(t, openerLog, 1)

	if body := fetchPage(t, pageURL); !strings.Contains(body, "<h1>Set up zert</h1>") {
		t.Fatalf("bare interactive zert must open the Setup page, got:\n%s", body)
	}
	if body := submitForm(t, pageURL, "/authenticate", theCustomerPair()); !strings.Contains(body, "Logged in as pat@example.com.") {
		t.Fatalf("the bare spelling must drive the same ask, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step to the flow's end
	if err := awaitDone(t, errCh); err != nil {
		t.Fatalf("bare interactive zert ended with %v", err)
	}
}
