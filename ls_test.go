package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// ls is the raw-id escape hatch: the one surface where a sandbox id may
// appear, and the honest technical view of every state the server reports.
func TestLSSleepingIsNotExpired(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.asleep = []string{"vm1"}
	fs.mu.Unlock()

	out := captureStdout(t, func() {
		if err := cmdLS(nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "asleep") {
		t.Fatalf("ls must render a sleeping machine as asleep, got %q", out)
	}
	if strings.Contains(out, "expired") {
		t.Fatalf("a sleeping machine is never expired, got %q", out)
	}
	if !strings.Contains(out, "vm1") {
		t.Fatalf("the technical listing keeps the raw id, got %q", out)
	}
}

// TestLSInvalidIDSpeaksTheDoorsSpelling pins the one spelling of the
// id-guard truth: the listing's malformed-row refusal says "invalid
// VM id" exactly as the door's ensure guard and wording.go's
// errInvalidVMID do (GLOSSARY.md: VM everywhere; one wording per
// truth) — the lowercase "vm" was a second spelling waiting to drift.
func TestLSInvalidIDSpeaksTheDoorsSpelling(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, `[{"sandbox_id":"not a valid id","expires_at":9999999999,"live":true}]`)
	}))
	defer ts.Close()

	_, err := listVMs(api{host: ts.URL})
	if err == nil {
		t.Fatal("a row whose id the guard refuses must refuse the listing")
	}
	if !strings.Contains(err.Error(), "invalid VM id") {
		t.Fatalf("the listing guard must speak the door's spelling, got %q", err)
	}
	if strings.Contains(err.Error(), "invalid vm id") {
		t.Fatalf("the lowercase spelling is the drift this pin exists to kill, got %q", err)
	}
}

// TestLSRendersTheRuledTable pins the D table at ls's own seam: the
// dim ruled header, the rule beneath it, the state word the row's
// answer names — and ADR-0004's law unchanged: a sleeper is asleep,
// never expired. The raw id stays: ls is the raw-id escape hatch.
func TestLSRendersTheRuledTable(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.asleep = []string{"vm1"}
	fs.mu.Unlock()

	out := captureStdout(t, func() {
		if err := cmdLS(nil); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{"ID", "LIVE", "EXPIRES", "CREATING", "─", "vm1", "asleep", "true"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the ruled table must carry %q, got %q", want, out)
		}
	}
	if strings.Contains(out, "expired") {
		t.Fatalf("a sleeping machine is never expired, got %q", out)
	}
}

// TestLSTableIsTheSameFragmentsPiped is the fold-in's diff
// verification, as the prototype did it by hand: the table piped
// (NoColor on, what a pipe or NO_COLOR makes of it) must be the
// color-forced rendering's identical fragments, attributes stripped —
// one wording everywhere, no restyling for plain mode. The sleeper is
// the diffed row because it carries no clock, so two renders cannot
// drift apart by a second.
func TestLSTableIsTheSameFragmentsPiped(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.asleep = []string{"vm1"}
	fs.mu.Unlock()

	run := func() string {
		return captureStdout(t, func() {
			if err := cmdLS(nil); err != nil {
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
	// the state word wears the table's color at this seam too: the
	// sleeper's own word, cyan because it names a sleeper
	if !strings.Contains(colored, "\x1b[36masleep") {
		t.Fatalf("the sleeper's state word must be cyan, got %q", colored)
	}
}
