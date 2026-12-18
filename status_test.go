package main

import (
	"regexp"
	"strings"
	"testing"
)

// timeLeftRE pins that a running machine's answer carries a duration, without
// depending on the exact second the test ran.
var timeLeftRE = regexp.MustCompile(`[0-9]+(h[0-9]+m[0-9]+s|m[0-9]+s|s) left`)

func TestStatusRunningWithTimeLeft(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1"}
	fs.mu.Unlock()

	out := captureStdout(t, func() {
		if err := cmdStatus(nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "running") {
		t.Fatalf("status must say running, got %q", out)
	}
	if !strings.Contains(out, "lease") {
		t.Fatalf("status must name the lease the time is on, got %q", out)
	}
	if !timeLeftRE.MatchString(out) {
		t.Fatalf("status must say the time left, got %q", out)
	}
	if strings.Contains(out, "vm1") {
		t.Fatalf("raw ids have no place on the customer surface, got %q", out)
	}
}

func TestStatusNoMachinePointsAtVM(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)

	out := captureStdout(t, func() {
		if err := cmdStatus(nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "none") {
		t.Fatalf("status must say there is no machine, got %q", out)
	}
	if !strings.Contains(out, "zert vm") {
		t.Fatalf("status must point at the command that makes one, got %q", out)
	}
}

func TestStatusCreating(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.creating = []string{"vm1"}
	fs.mu.Unlock()

	out := captureStdout(t, func() {
		if err := cmdStatus(nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "creating") {
		t.Fatalf("status must say the machine is creating, got %q", out)
	}
	if !strings.Contains(out, "ask again in a moment") {
		t.Fatalf("status must say when to ask again, got %q", out)
	}
	if strings.Contains(out, "running") {
		t.Fatalf("a machine mid-create is not running yet, got %q", out)
	}
}

func TestStatusUnknownStateWordDoesNotCrashOrLie(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	// a row that is none of the states this zert knows: not live, not
	// asleep, not creating — what a future server's new state word looks
	// like to this build
	fs.mu.Lock()
	fs.expired = []string{"vm1"}
	fs.mu.Unlock()

	out := captureStdout(t, func() {
		if err := cmdStatus(nil); err != nil {
			t.Fatalf("an unknown state word must not fail the command: %v", err)
		}
	})
	if !strings.Contains(out, "unknown to this zert") {
		t.Fatalf("status must admit the state is unknown, got %q", out)
	}
	if !strings.Contains(out, "zert ls") {
		t.Fatalf("status must point at the technical listing, got %q", out)
	}
	if strings.Contains(out, "expired") {
		t.Fatalf("an unknown state is never called expired, got %q", out)
	}
	if strings.Contains(out, "none") {
		t.Fatalf("a machine in an unknown state still exists, got %q", out)
	}
	for _, known := range []string{"running", "asleep", "creating"} {
		if strings.Contains(out, known) {
			t.Fatalf("an unknown state must not be named a known one (%s), got %q", known, out)
		}
	}
}

// TestStatusSeveralRowsAdmitsUnusual pins that a several-row listing is
// admitted as unusual with a pointer at `zert ls`, never read as one
// row's state — see ADR-0001.
func TestStatusSeveralRowsAdmitsUnusual(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1", "vm2"}
	fs.mu.Unlock()

	out := captureStdout(t, func() {
		if err := cmdStatus(nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "unusual") {
		t.Fatalf("a several-row listing must be called unusual, got %q", out)
	}
	if !strings.Contains(out, "zert ls") {
		t.Fatalf("an unusual listing must point at zert ls, got %q", out)
	}
	if !strings.Contains(out, "unusual\n  ") {
		t.Fatalf("the refusal is the couplet: the fact, then the way forward indented below, got %q", out)
	}
	if strings.Contains(out, "running") || strings.Contains(out, "asleep") {
		t.Fatalf("status must not name a state read off one arbitrary row, got %q", out)
	}
	if strings.Contains(out, "vm1") || strings.Contains(out, "vm2") {
		t.Fatalf("raw ids have no place on the customer surface, got %q", out)
	}
}

// TestStatusSeveralUnanswerableRowsAdmitsUnusual pins that several
// unanswerable rows are still admitted as unusual, never "none" —
// see ADR-0001.
func TestStatusSeveralUnanswerableRowsAdmitsUnusual(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.expired = []string{"vmA", "vmB"}
	fs.mu.Unlock()

	out := captureStdout(t, func() {
		if err := cmdStatus(nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "unusual") || !strings.Contains(out, "zert ls") {
		t.Fatalf("several unanswerable rows are still an unusual listing on this command, got %q", out)
	}
	if strings.Contains(out, "none") {
		t.Fatalf("a multi-row listing is never \"none\", got %q", out)
	}
}

// TestStatusOneAnswerableRowAmongUnanswerable pins that the one
// answerable row among unanswerable ones is the machine status reports
// — see ADR-0001.
func TestStatusOneAnswerableRowAmongUnanswerable(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vmlive"}
	fs.expired = []string{"vmdead"}
	fs.mu.Unlock()

	out := captureStdout(t, func() {
		if err := cmdStatus(nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "running") || !timeLeftRE.MatchString(out) {
		t.Fatalf("the one answerable row is the machine, got %q", out)
	}
	if strings.Contains(out, "vmdead") {
		t.Fatalf("raw ids have no place on the customer surface, got %q", out)
	}
}

// TestStatusFieldBlockIsTheSameFragmentsPiped is the fold-in's diff
// verification, as the prototype did it by hand: the field block piped
// (NoColor on, what a pipe or NO_COLOR makes of it) must be the
// color-forced rendering's identical fragments, attributes stripped —
// one wording everywhere, no restyling for plain mode. The sleeper is
// the diffed state because it carries no clock, so two renders cannot
// drift apart by a second.
func TestStatusFieldBlockIsTheSameFragmentsPiped(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.asleep = []string{"vm1"}
	fs.mu.Unlock()

	run := func() string {
		return captureStdout(t, func() {
			if err := cmdStatus(nil); err != nil {
				t.Fatal(err)
			}
		})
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

// TestStatusRefusalIsTheCouplet is the refusal's share of the piped-
// vs-TTY diff: the several-row refusal renders through the couplet —
// red bold fact, dim indented way — and a pipe prints the identical
// fragments, no second rendering.
func TestStatusRefusalIsTheCouplet(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.live = []string{"vm1", "vm2"}
	fs.mu.Unlock()

	run := func() string {
		return captureStdout(t, func() {
			if err := cmdStatus(nil); err != nil {
				t.Fatal(err)
			}
		})
	}
	withNoColor(t, false)
	colored := run()
	withNoColor(t, true)
	piped := run()
	if !strings.Contains(colored, "\x1b[31;1m") {
		t.Fatalf("the refusal's fact must carry the couplet's red, got %q", colored)
	}
	if got, want := ansiRE.ReplaceAllString(colored, ""), piped; got != want {
		t.Fatalf("piped fragments must be the TTY's: stripped %q, piped %q", got, want)
	}
}

func TestUsageNamesStatusAndStateWords(t *testing.T) {
	out := captureStderr(t, usage)
	if !strings.Contains(out, "zert status") {
		t.Fatalf("usage must name the status command, got %q", out)
	}
	if !strings.Contains(out, "asleep") {
		t.Fatalf("usage must name the asleep state word, got %q", out)
	}
	if !strings.Contains(out, "zert ls") {
		t.Fatalf("usage must keep naming the technical listing, got %q", out)
	}
}

func TestStatusSleepingSaysAsleep(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.asleep = []string{"vm1"}
	fs.mu.Unlock()

	out := captureStdout(t, func() {
		if err := cmdStatus(nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "asleep") {
		t.Fatalf("status must say asleep, got %q", out)
	}
	if !strings.Contains(out, "wakes on connect") {
		t.Fatalf("status must say how a sleeper comes back, got %q", out)
	}
	if !strings.Contains(out, "just as you left it") {
		t.Fatalf("status must say the sleeper keeps what you left, got %q", out)
	}
	if strings.Contains(out, "running") {
		t.Fatalf("a sleeper is Live but not running — never told running with the clock it does not have, got %q", out)
	}
	if strings.Contains(out, "expired") {
		t.Fatalf("a sleeping machine is never expired, got %q", out)
	}
	if strings.Contains(out, "none") {
		t.Fatalf("a sleeping machine is still your machine, got %q", out)
	}
	if strings.Contains(out, "vm1") {
		t.Fatalf("raw ids have no place on the customer surface, got %q", out)
	}
}
