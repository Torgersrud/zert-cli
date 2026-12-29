package main

// The stable-name entry step's suite (#51, spec #47/ADR-0007): the
// wizard writes the ssh configuration entry the Customer's `ssh zert`
// dials — the managed block Setup owns — and the tests pin it through
// the flow's one seam, exactly the way the pages drive it. The
// observables are the family's: the page a step answers with, the
// files that exist on the laptop afterwards (temp HOME/XDG, the
// credentials suite's pattern), and whether the flow finished —
// never how the block was assembled.

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// wantEntryBlock is the entry the step must write, spelled literally:
// the stable-name stanza the CLI's own paths already dial — the CLI's
// own path as the ProxyCommand (the shell-quoted spelling sandbox_test
// pins), the stable name as its destination, the guest user and the
// options every vm invocation shares — fenced by Setup's markers. The
// literals are the spec's (#51); a drift in any of them fails here.
func wantEntryBlock(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return "# zert setup: the lines below are Setup's — running Setup again replaces them\n" +
		"Host zert\n" +
		"  User user\n" +
		"  ProxyCommand='" + self + "' tunnel me\n" +
		"  StrictHostKeyChecking accept-new\n" +
		"  ServerAliveInterval 30\n" +
		"  ServerAliveCountMax 4\n" +
		"# zert setup: Setup's lines end here\n"
}

// theSSHConfig reads the laptop's ssh configuration — the file the
// step's observables live in — and fails the test when it does not
// exist.
func theSSHConfig(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".ssh", "config"))
	if err != nil {
		t.Fatalf("the ssh configuration must exist after the step: %v", err)
	}
	return string(b)
}

// oneManagedBlock reports whether content carries exactly one managed
// block — one begin marker, one end marker, in order — and returns it.
func oneManagedBlock(t *testing.T, content, why string) string {
	t.Helper()
	begin := "# zert setup: the lines below are Setup's — running Setup again replaces them"
	end := "# zert setup: Setup's lines end here"
	if got := strings.Count(content, begin); got != 1 {
		t.Fatalf("%s: exactly one begin marker, got %d:\n%s", why, got, content)
	}
	if got := strings.Count(content, end); got != 1 {
		t.Fatalf("%s: exactly one end marker, got %d:\n%s", why, got, content)
	}
	i := strings.Index(content, begin)
	j := strings.Index(content, end)
	if j < i {
		t.Fatalf("%s: the markers sit in order, got:\n%s", why, content)
	}
	return content[i : j+len(end)]
}

// TestTheStableNameEntryIsWrittenAsSetupOwnsIt pins the step's first
// promise (#51/#47): a fresh laptop — no ssh folder, no configuration
// — gets the entry written for it, so `ssh zert` enters the Customer's
// VM through the stable name; the block is the whole file (nothing
// else was there), fenced by Setup's markers, and the folder and the
// file are private to the Customer.
func TestTheStableNameEntryIsWrittenAsSetupOwnsIt(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	preInstallThePinnedBuild(t) // the flow's end now carries past the Desktop-install step (#53)
	fakeDoor(t)                 // and past the ensure step (#52)
	sshDir := filepath.Join(os.Getenv("HOME"), ".ssh")
	if _, err := os.Stat(sshDir); !os.IsNotExist(err) {
		t.Fatalf("the fresh laptop starts with no ssh folder, got %v", err)
	}
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	if body := submitForm(t, pageURL, "/authenticate", theCustomerPair()); !strings.Contains(body, "Logged in as pat@example.com.") {
		t.Fatalf("the sign-in must land on the logged-in page, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the entry step must complete the flow, got %v", err)
	}

	if got, want := theSSHConfig(t), wantEntryBlock(t); got != want {
		t.Fatalf("the entry is the whole file on a fresh laptop:\ngot:\n%s\nwant:\n%s", got, want)
	}
	if info, err := os.Stat(sshDir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("the ssh folder is the Customer's alone (0700), got %v %v", info, err)
	}
	config := filepath.Join(sshDir, "config")
	if info, err := os.Stat(config); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the configuration is the Customer's alone (0600), got %v %v", info, err)
	}
}

// TestHandLinesStayByteForByteWhenTheBlockIsNew pins the block's
// promise to the hand-writer (#51/#47): on a laptop whose ssh
// configuration never carried the markers — including one who
// hand-wrote their own `zert` stanza, the fallback Setup never touches
// or detects — every hand-written byte survives exactly, and the block
// lands at the file's end as a new part, not a rewrite.
func TestHandLinesStayByteForByteWhenTheBlockIsNew(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	preInstallThePinnedBuild(t) // the flow's end now carries past the Desktop-install step (#53)
	fakeDoor(t)                 // and past the ensure step (#52)
	handWritten := "Host zert\n" +
		"  ProxyCommand /usr/local/bin/zert tunnel me\n" +
		"\n" +
		"Host *\n" +
		"  AddKeysToAgent yes" // no last newline: the Customer's bytes, kept
	if err := os.MkdirAll(filepath.Join(os.Getenv("HOME"), ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), ".ssh", "config"), []byte(handWritten), 0o600); err != nil {
		t.Fatal(err)
	}
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	if body := submitForm(t, pageURL, "/authenticate", theCustomerPair()); !strings.Contains(body, "Logged in as pat@example.com.") {
		t.Fatalf("the sign-in must land on the logged-in page, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	awaitDone(t, done)

	// every hand-written byte first, byte for byte, then the block
	if got, want := theSSHConfig(t), handWritten+"\n"+wantEntryBlock(t); got != want {
		t.Fatalf("the hand-written lines stay byte for byte and the block lands after them:\ngot:\n%s\nwant:\n%s", got, want)
	}
	oneManagedBlock(t, theSSHConfig(t), "a new block joins hand-written lines")
}

// TestSetupReplacesItsBlockWholeAndTouchesNothingElse pins the
// re-run's contract (#51/#47): a managed block that went stale — a
// hand edit inside the markers, an older Setup's spelling — is
// replaced whole, everything it said goes, and every byte outside the
// markers survives exactly: the lines before, and the lines after,
// whoever wrote them.
func TestSetupReplacesItsBlockWholeAndTouchesNothingElse(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	preInstallThePinnedBuild(t) // the flow's end now carries past the Desktop-install step (#53)
	fs := fakeDoor(t)           // and past the ensure step (#52)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	begin := "# zert setup: the lines below are Setup's — running Setup again replaces them"
	end := "# zert setup: Setup's lines end here"
	handBefore := "Host laptop-of-mine\n  User bob\n\n# a hand comment\n"
	staleBlock := begin + "\n" +
		"Host zert\n" +
		"  User someone-else\n" +
		"  ProxyCommand /an/old/zert tunnel me\n" +
		end + "\n"
	handAfter := "\nHost another\n  HostName example.net" // no last newline: kept
	if err := os.MkdirAll(filepath.Join(os.Getenv("HOME"), ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), ".ssh", "config"), []byte(handBefore+staleBlock+handAfter), 0o600); err != nil {
		t.Fatal(err)
	}
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	if body := submitForm(t, pageURL, "/continue", nil); !strings.Contains(body, "Logged in as bob@example.com.") {
		t.Fatalf("continuing as the stored account must land on the logged-in page, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	awaitDone(t, done)

	if got, want := theSSHConfig(t), handBefore+wantEntryBlock(t)+handAfter; got != want {
		t.Fatalf("the stale block is replaced whole and nothing outside the markers moves:\ngot:\n%s\nwant:\n%s", got, want)
	}
	block := oneManagedBlock(t, theSSHConfig(t), "a re-run leaves one block")
	if got, want := block, strings.TrimSuffix(wantEntryBlock(t), "\n"); got != want {
		t.Fatalf("the replaced block is exactly what Setup writes:\ngot:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(theSSHConfig(t), "someone-else") || strings.Contains(theSSHConfig(t), "/an/old/zert") {
		t.Fatalf("the stale block's every line goes, got:\n%s", theSSHConfig(t))
	}
}

// TestExactlyOneManagedBlockAfterTwoRuns pins the act's idempotency
// through the flow (#51/#47): Setup run twice on the same laptop —
// the full act, sign-in and all — leaves exactly one managed block,
// the current one, and the flow completes both times.
func TestExactlyOneManagedBlockAfterTwoRuns(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	preInstallThePinnedBuild(t) // the flow's end now carries past the Desktop-install step (#53)
	fakeDoor(t)                 // and past the ensure step (#52)
	// act one: the whole flow on a fresh laptop
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	if body := submitForm(t, pageURL, "/authenticate", theCustomerPair()); !strings.Contains(body, "Logged in as pat@example.com.") {
		t.Fatalf("act one must land on the logged-in page, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	awaitDone(t, done)
	// act two: the whole flow again, on the same laptop
	done = runWizard(t, io.Discard)
	pageURL = openerArg(t, openerLog, 2)
	if body := submitForm(t, pageURL, "/continue", nil); !strings.Contains(body, "Logged in as pat@example.com.") {
		t.Fatalf("act two must land on the logged-in page, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	awaitDone(t, done)

	if got, want := theSSHConfig(t), wantEntryBlock(t); got != want {
		t.Fatalf("two runs leave exactly the one current block:\ngot:\n%s\nwant:\n%s", got, want)
	}
	oneManagedBlock(t, theSSHConfig(t), "two whole runs")
}

// TestTheUnwritableWayInIsSaidPlainlyAndTheRetryWorks pins the broken
// step's law (#51/#47, ADR-0007): a laptop that refuses the write —
// here a configuration that cannot even be read — is told so in the
// family's words with the terminal Entry offered as the way in that
// still works, the flow does not end pretending success, and the
// retry, once the laptop is fixed, finishes the step.
func TestTheUnwritableWayInIsSaidPlainlyAndTheRetryWorks(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	preInstallThePinnedBuild(t) // the retry carries the flow past the Desktop-install step (#53)
	fs := fakeDoor(t)           // and past the ensure step (#52)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	// the laptop's ssh folder holds a configuration that refuses
	// both read and write: the path is a directory
	sshDir := filepath.Join(os.Getenv("HOME"), ".ssh")
	if err := os.MkdirAll(filepath.Join(sshDir, "config"), 0o700); err != nil {
		t.Fatal(err)
	}
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	body := submitForm(t, pageURL, "/continue", nil)
	for _, want := range []string{
		"zert couldn't prepare the way into your machine.",
		"You can still get in from the terminal: zert vm.",
		">Try again<",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("the broken step must say %q, got:\n%s", want, body)
		}
	}
	select {
	case err := <-done:
		t.Fatalf("a broken step must not end the flow, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	// the laptop is fixed; the retry finishes the step
	if err := os.Remove(filepath.Join(sshDir, "config")); err != nil {
		t.Fatal(err)
	}
	body = submitForm(t, pageURL, "/continue", nil)
	if !strings.Contains(body, "Logged in as bob@example.com.") {
		t.Fatalf("the retry must land on the logged-in page, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the retry must finish the flow, got %v", err)
	}
	if got, want := theSSHConfig(t), wantEntryBlock(t); got != want {
		t.Fatalf("the retry writes the entry:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

// TestAResumedSetupSkipsTheEntryStepWhenItIsCurrent pins the step's
// resume half (#51/#47): a block that already says what Setup would
// write is not written again — the second act completes without
// touching the file (its moment of last change is the first act's),
// so an abandoned Setup never redoes a finished step.
func TestAResumedSetupSkipsTheEntryStepWhenItIsCurrent(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	preInstallThePinnedBuild(t) // the flow's end now carries past the Desktop-install step (#53)
	fakeDoor(t)                 // and past the ensure step (#52)
	// act one: the sign-in finishes and the entry is written
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	submitForm(t, pageURL, "/authenticate", theCustomerPair())
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	awaitDone(t, done)
	config := filepath.Join(os.Getenv("HOME"), ".ssh", "config")
	before, err := os.Stat(config)
	if err != nil {
		t.Fatal(err)
	}

	// act two: the stored account continues, the block is current —
	// the step must skip, not rewrite
	time.Sleep(10 * time.Millisecond) // a rewrite would move the moment; a skip cannot
	done = runWizard(t, io.Discard)
	pageURL = openerArg(t, openerLog, 2)
	if body := submitForm(t, pageURL, "/continue", nil); !strings.Contains(body, "Logged in as pat@example.com.") {
		t.Fatalf("the resumed act must land on the logged-in page, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("a current block must still complete the flow, got %v", err)
	}
	after, err := os.Stat(config)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("a current block is skipped, not rewritten: the file changed at %v, was %v",
			after.ModTime(), before.ModTime())
	}
	if got, want := theSSHConfig(t), wantEntryBlock(t); got != want {
		t.Fatalf("the entry stays current after a resume:\ngot:\n%s\nwant:\n%s", got, want)
	}
}
