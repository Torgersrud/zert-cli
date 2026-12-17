package main

import (
	"errors"
	"sort"
	"strings"
	"testing"
)

func TestKillRejectsTraversalID(t *testing.T) {
	// validation runs before requireLogin, so no creds are needed here
	if err := cmdKill([]string{"../me"}); err == nil || !strings.Contains(err.Error(), "invalid VM id") {
		t.Fatalf("want invalid-vm-id error, got %v", err)
	}
}

func TestKillMultipleRejectsAnyBadID(t *testing.T) {
	if err := cmdKill([]string{"vm1", "../me"}); err == nil || !strings.Contains(err.Error(), "invalid VM id") {
		t.Fatalf("want invalid-vm-id error, got %v", err)
	}
}

func TestKillEmptyArgumentIsUsage(t *testing.T) {
	if err := cmdKill([]string{""}); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("an empty argument must be the usage error, not an id to validate, got %v", err)
	}
}

func TestKillBareKillsTheMachine(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1", "vm2"}
	fs.asleep = []string{"vm3"}
	fs.mu.Unlock()

	if err := cmdKill(nil); err != nil {
		t.Fatal(err)
	}
	want := []string{"vm1", "vm2", "vm3"}
	if got := deletedIDs(t, fs); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("deleted %v, want %v", got, want)
	}
}

func deletedIDs(t *testing.T, fs *fakeServer) []string {
	t.Helper()
	fs.mu.Lock()
	defer fs.mu.Unlock()
	got := append([]string(nil), fs.deleted...)
	sort.Strings(got)
	return got
}

func TestKillAllDeletesEveryVM(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1", "vm2", "vm3"}
	fs.mu.Unlock()

	if err := cmdKill([]string{"all"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"vm1", "vm2", "vm3"}
	if got := deletedIDs(t, fs); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("deleted %v, want %v", got, want)
	}
}

func TestKillStarIsRejected(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1"}
	fs.mu.Unlock()

	if err := cmdKill([]string{"*"}); err == nil {
		t.Fatal("want error for '*', got nil")
	}
	if got := deletedIDs(t, fs); len(got) != 0 {
		t.Fatalf("deleted %v, want none", got)
	}
}

func TestKillAllEmptyIsNoop(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)

	if err := cmdKill([]string{"all"}); err != nil {
		t.Fatal(err)
	}
	if got := deletedIDs(t, fs); len(got) != 0 {
		t.Fatalf("no vms must mean no DELETEs, got %v", got)
	}
}

func TestKillAllContinuesAfterFailure(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1", "vm2"}
	fs.deleteFail = map[string]int{"vm2": 500}
	fs.mu.Unlock()

	err := cmdKill([]string{"all"})
	var ee *exitError
	if !errors.As(err, &ee) || ee.code != 1 {
		t.Fatalf("want exit 1 on partial failure, got %v", err)
	}
	// the summary speaks the glossary's VM (the note's ruling), never
	// the stale lowercase fragment
	if !strings.Contains(err.Error(), "VMs not killed") {
		t.Fatalf("the partial-failure summary names VMs, got %v", err)
	}
	if strings.Contains(err.Error(), "vms not killed") {
		t.Fatalf("lowercase vms is the stale fragment, got %v", err)
	}
	got := deletedIDs(t, fs)
	sort.Strings(got)
	if len(got) != 2 || got[0] != "vm1" || got[1] != "vm2" {
		t.Fatalf("every id must be attempted, got %v", got)
	}
}

func TestKillMultipleExplicitIDs(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)

	if err := cmdKill([]string{"vm1", "vm2"}); err != nil {
		t.Fatal(err)
	}
	got := deletedIDs(t, fs)
	if len(got) != 2 || got[0] != "vm1" || got[1] != "vm2" {
		t.Fatalf("deleted %v, want [vm1 vm2]", got)
	}
}

func TestKillAllPassesStderr(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1"}
	fs.deleteFail = map[string]int{"vm1": 401}
	fs.mu.Unlock()

	withNoColor(t, false) // the couplet's colors are part of this pin
	var buf strings.Builder
	err := killIDs(api{host: fs.URL}, &buf, []string{"vm1"})
	if err == nil {
		t.Fatal("want error from failing kill")
	}
	got := buf.String()
	if !strings.Contains(got, "session expired") {
		t.Fatalf("want mapped 401 message on stderr, got %q", got)
	}
	if !strings.Contains(got, "\x1b[31;1mkill vm1 failed: session expired") {
		t.Fatalf("the per-id failure is the couplet: the fact red and bold, got %q", got)
	}
	if !strings.Contains(got, "\x1b[2m  run `zert login`") {
		t.Fatalf("the refusal's way forward must ride the couplet's dim line, got %q", got)
	}
}

// TestKillOutcomeRowsAreBoldEvents pins kill's half of the verb column:
// each ended machine answers as the bold landed verb, on the
// parameterized writer the failure lines already use — the per-id
// story is one stream, so no pipe can take half of it away (the
// siblings' pattern; the outcome is an answer to the caller's writer,
// not a global print).
func TestKillOutcomeRowsAreBoldEvents(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1"}
	fs.mu.Unlock()

	var out strings.Builder
	var leaked string
	stdout := captureStdout(t, func() {
		if err := killIDs(api{host: fs.URL}, &out, []string{"vm1"}); err != nil {
			t.Fatal(err)
		}
	})
	leaked = stdout
	if !strings.Contains(out.String(), "killed") || !strings.Contains(out.String(), "vm1") {
		t.Fatalf("the outcome must name the ended machine on the caller's writer, got %q", out.String())
	}
	if leaked != "" {
		t.Fatalf("kill's printing belongs to the parameterized writer, stdout got %q", leaked)
	}
}

// TestKillOutcomeIsTheSameFragmentsPiped is the fold-in's diff
// verification on kill's outcome row, as the prototype did it by hand:
// the row piped (NoColor on, what a pipe or NO_COLOR makes of it) must
// be the color-forced rendering's identical fragments, attributes
// stripped — one wording everywhere, no restyling for plain mode. An
// outcome carries no clock, so two renders cannot drift apart.
func TestKillOutcomeIsTheSameFragmentsPiped(t *testing.T) {
	run := func() string {
		fs := newFakeServer(t)
		setupHome(t, fs.URL)
		fs.mu.Lock()
		fs.live = []string{"vm1"}
		fs.mu.Unlock()
		var out strings.Builder
		if err := killIDs(api{host: fs.URL}, &out, []string{"vm1"}); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	withNoColor(t, false)
	colored := run()
	withNoColor(t, true)
	piped := run()
	if got, want := ansiRE.ReplaceAllString(colored, ""), piped; got != want {
		t.Fatalf("piped fragments must be the TTY's: stripped %q, piped %q", got, want)
	}
	if !strings.Contains(colored, "\x1b[") {
		t.Fatalf("the TTY rendering must carry color, got %q", colored)
	}
}

// TestKillNoVMsNoteIsTheDimAnswer pins the empty-listing answer: the
// dim note, joining kill's human surface on stderr, in the glossary's
// capitalization — lowercase "vms" is the stale fragment that must
// never come back (GLOSSARY: VM — say it everywhere).
func TestKillNoVMsNoteIsTheDimAnswer(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	withNoColor(t, true)

	note := captureStderr(t, func() {
		if err := cmdKill([]string{"all"}); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(note, "no VMs to kill") {
		t.Fatalf("the empty listing answers with the dim note, got %q", note)
	}
	stdout := captureStdout(t, func() {
		if err := cmdKill([]string{"all"}); err != nil {
			t.Fatal(err)
		}
	})
	if strings.Contains(stdout, "no VMs to kill") || strings.Contains(stdout, "no vms to kill") {
		t.Fatalf("the note has left stdout — kill's human surface is one stream, got %q", stdout)
	}
}
