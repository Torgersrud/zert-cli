package main

import (
	"errors"
	"testing"
)

// The cross-command wordings, pinned as fragments, once each at the
// constructor that owns them (wording.go): the fact and the way
// forward are the wording now — the couplet (style.go) renders the two
// fragments, it never re-words them. Every path that hits one of
// these truths speaks the constructor's fragments, so these pins are
// the only places a suite spells one out in full — the behavior tests
// assert fragments at their own seams (the close-code relay, the kill
// and tunnel refusals, the ssh invocation).

func TestSessionExpiredWording(t *testing.T) {
	if got, want := errSessionExpired.fact, "session expired"; got != want {
		t.Fatalf("session-expired fact = %q, want %q", got, want)
	}
	if got, want := errSessionExpired.way, "run `zert login`"; got != want {
		t.Fatalf("session-expired way forward = %q, want %q", got, want)
	}
}

func TestVMGoneWording(t *testing.T) {
	if got, want := errVMGone.fact, "your VM is gone"; got != want {
		t.Fatalf("vm-gone fact = %q, want %q", got, want)
	}
	if got, want := errVMGone.way, "`zert vm` places a new one"; got != want {
		t.Fatalf("vm-gone way forward = %q, want %q", got, want)
	}
}

func TestInvalidVMIDWording(t *testing.T) {
	if got, want := errInvalidVMID.fact, "invalid VM id"; got != want {
		t.Fatalf("invalid-id fact = %q, want %q", got, want)
	}
	if errInvalidVMID.way != "" {
		t.Fatalf("the id guard names no way forward, got %q", errInvalidVMID.way)
	}
}

func TestUnusualListingWording(t *testing.T) {
	if got, want := errUnusualListing.fact, "your machine listing is unusual"; got != want {
		t.Fatalf("unusual-listing fact = %q, want %q", got, want)
	}
	if got, want := errUnusualListing.way, "`zert ls` shows what the server says"; got != want {
		t.Fatalf("unusual-listing way forward = %q, want %q", got, want)
	}
}

func TestSeveralMachinesNoCopyWording(t *testing.T) {
	if got, want := errSeveralMachinesNoCopy.fact,
		"several machines are listed — refusing to copy to or from one you did not choose"; got != want {
		t.Fatalf("copy-refusal fact = %q, want %q", got, want)
	}
	if got, want := errSeveralMachinesNoCopy.way, "`zert ls` shows what the server says"; got != want {
		t.Fatalf("copy-refusal way forward = %q, want %q", got, want)
	}
}

func TestNotLoggedInWording(t *testing.T) {
	if got, want := errNotLoggedIn.fact, "not logged in"; got != want {
		t.Fatalf("not-logged-in fact = %q, want %q", got, want)
	}
	if got, want := errNotLoggedIn.way, "run `zert login`"; got != want {
		t.Fatalf("not-logged-in way forward = %q, want %q", got, want)
	}
}

// TestTheListingAnomaliesShareOneTail pins the shared tail's one home:
// the unusual listing and the copy refusal point at the same `zert ls`
// truth, spelled once (verbatim-once-at-the-constructor) — a second
// spelling is a wording drift waiting to happen.
func TestTheListingAnomaliesShareOneTail(t *testing.T) {
	if errUnusualListing.way != errSeveralMachinesNoCopy.way {
		t.Fatalf("the listing anomalies must share the tail, got %q and %q",
			errUnusualListing.way, errSeveralMachinesNoCopy.way)
	}
}

// TestErrCoupletRendersAnyError pins the split every refusal funnel
// uses: a refusal renders its own two fragments, any other error is a
// bare fact. The funnels themselves os.Exit and cannot be driven from
// a test; this is their rendering, tested.
func TestErrCoupletRendersAnyError(t *testing.T) {
	withNoColor(t, true)
	if got, want := errCouplet(errSessionExpired), "session expired\n  run `zert login`"; got != want {
		t.Fatalf("a refusal renders its own fragments, got %q, want %q", got, want)
	}
	if got, want := errCouplet(errors.New("wire trouble")), "wire trouble"; got != want {
		t.Fatalf("a plain error is the bare fact, got %q, want %q", got, want)
	}
}
