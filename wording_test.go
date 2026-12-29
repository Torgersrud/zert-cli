package main

import (
	"errors"
	"fmt"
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

// TestTheSetupWayForwardsWording pins the Setup act's way-forwards at
// the home the letter keeps them (ADR-0001: every customer-facing
// truth two paths share is spelled once here): the terminal Entry
// every degraded handover offers — one spelling on the terminal
// (setup_fast.go's refusals) and on the pages — and the quota way
// forward the door's own couplet words at the terminal.
func TestTheSetupWayForwardsWording(t *testing.T) {
	if got, want := setupEntryWay, "You can still get in from the terminal: zert vm."; got != want {
		t.Fatalf("the terminal-Entry way forward = %q, want %q", got, want)
	}
	if got, want := setupQuotaWay, "In your terminal, zert ls lists your VMs and zert kill all frees a slot. Then start zert setup again."; got != want {
		t.Fatalf("the quota way forward = %q, want %q", got, want)
	}
}

// TestTheSetupTerminalRefusalsWording pins the act's own terminal
// refusals (setup.go's two bare facts, shaped as the family's
// refusals): the act that could not start points at the fallback the
// terminal already prints (the usage block, `zert help`), the pages
// that died mid-act at the act again — which resumes. Neither path is
// stageable in a suite (a loopback listen on an ephemeral port does
// not refuse; a bound server does not die), so the constructors' own
// bytes are the pin, the discipline the funnel's undrivable decisions
// already use.
func TestTheSetupTerminalRefusalsWording(t *testing.T) {
	if got, want := errSetupNoPage.fact, "Setup could not open its page on this computer"; got != want {
		t.Fatalf("the no-page fact = %q, want %q", got, want)
	}
	if got, want := errSetupNoPage.way, "you can still use the terminal — `zert help` names its commands"; got != want {
		t.Fatalf("the no-page way forward = %q, want %q", got, want)
	}
	if got, want := errSetupNoServe.fact, "Setup could not serve its page"; got != want {
		t.Fatalf("the no-serve fact = %q, want %q", got, want)
	}
	if got, want := errSetupNoServe.way, "run `zert setup` again — it picks up where this left off"; got != want {
		t.Fatalf("the no-serve way forward = %q, want %q", got, want)
	}
	// both render through the family's one funnel shape: the couplet
	if got, want := errCouplet(errSetupNoPage),
		"Setup could not open its page on this computer\n  you can still use the terminal — `zert help` names its commands"; got != want {
		t.Fatalf("the no-page refusal renders as the couplet, got %q, want %q", got, want)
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

// TestTheRefusalsMessageAndItsRenderingShareTheLayout guards the one
// home the couplet's layout lives in (coupletLayout, wording.go):
// the plain error message and the colored couplet both build on it,
// so the fragments a pipe prints and the fragments a TTY prints
// cannot drift apart — same words, same two-line shape (ADR-0006's
// one-wording-in-both-modes, layout included).
func TestTheRefusalsMessageAndItsRenderingShareTheLayout(t *testing.T) {
	withNoColor(t, false)
	if got, want := ansiRE.ReplaceAllString(errCouplet(errSessionExpired), ""), errSessionExpired.Error(); got != want {
		t.Fatalf("the couplet and the message must share the layout: stripped %q, message %q", got, want)
	}
	withNoColor(t, true)
	if got, want := errCouplet(errInvalidVMID), errInvalidVMID.Error(); got != want {
		t.Fatalf("the fact-only couplet shares it too: %q, message %q", got, want)
	}
}

// TestTheFunnelDoesNotRerenderTheRefusalTheDoorAlreadyPrinted pins the
// funnel's one recognition rule (main's error path, which os.Exits and
// cannot be driven from a test — this is its decision, tested): the
// quota refusal already rendered through the caller's writer — the
// couplet, the listing label, the ruled table — so its error returns
// typed and the funnel carries the exit without a second rendering,
// keeping the fact on the Customer's screen exactly once. A wording
// refusal and a plain error are still the funnel's to render.
func TestTheFunnelDoesNotRerenderTheRefusalTheDoorAlreadyPrinted(t *testing.T) {
	quota := &renderedRefusal{fact: "quota reached (1 live VM)"}
	if !alreadyRendered(quota) {
		t.Fatalf("the rendered refusal must be recognized, got %v", quota)
	}
	if !alreadyRendered(fmt.Errorf("ask failed: %w", quota)) {
		t.Fatalf("recognition must survive wrapping — the error travels through returning callers")
	}
	for _, err := range []error{errSessionExpired, errors.New("wire trouble")} {
		if alreadyRendered(err) {
			t.Fatalf("a refusal still to render must not be recognized, got %T", err)
		}
	}
}
