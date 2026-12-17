package main

import "testing"

// The cross-command wordings, pinned verbatim and once each at the
// constructor that owns them (wording.go). Every path that hits one of
// these truths speaks the constructor's message, so these pins are the
// only places a suite spells a wording out in full — the behavior tests
// assert fragments at their own seams (the close-code relay, the kill and
// tunnel refusals, the ssh invocation).

func TestSessionExpiredWording(t *testing.T) {
	if got, want := errSessionExpired.Error(), "session expired — run `zert login`"; got != want {
		t.Fatalf("session-expired wording = %q, want %q", got, want)
	}
}

func TestVMGoneWording(t *testing.T) {
	if got, want := errVMGone.Error(), "your vm is gone — `zert vm` places a new one"; got != want {
		t.Fatalf("vm-gone wording = %q, want %q", got, want)
	}
}

func TestInvalidVMIDWording(t *testing.T) {
	if got, want := errInvalidVMID.Error(), "invalid vm id"; got != want {
		t.Fatalf("invalid-id wording = %q, want %q", got, want)
	}
}

func TestSeveralMachinesNoCopyWording(t *testing.T) {
	if got, want := errSeveralMachinesNoCopy.Error(),
		"several machines are listed — refusing to copy to or from one you did not choose; `zert ls` shows what the server says"; got != want {
		t.Fatalf("copy-refusal wording = %q, want %q", got, want)
	}
}
