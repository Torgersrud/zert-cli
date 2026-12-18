package main

import (
	"strings"
	"testing"
)

// me renders the profile as the D field block (prototype d38d581): the
// same shape zert status learned — dim key padded to the block's
// column, then the value. The keys carry no colon: the shape is the
// padding. Every server-supplied value passes through sanitize before
// the block composes around it.

func TestMeIsTheFieldBlock(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)

	out := captureStdout(t, func() {
		if err := cmdMe(nil); err != nil {
			t.Fatal(err)
		}
	})
	for _, row := range []string{
		"email    bob@example.com",
		"quota    1",
		"pubkey   ssh-ed25519 AAAAC3 serverkey bob",
	} {
		if !strings.Contains(out, row) {
			t.Fatalf("the profile is the field block, must carry the row %q, got %q", row, out)
		}
	}
	for _, key := range []string{"email:", "quota:", "pubkey:"} {
		if strings.Contains(out, key) {
			t.Fatalf("the field block's key carries no colon — the shape is the padding, got %q", out)
		}
	}
}

// TestMeValuesPassThroughSanitize pins the composition order at the
// one value the fake can dirty: the pubkey is sanitized before the
// block wraps it — a control rune the server sent becomes the ?, never
// a live escape the terminal would answer (sanitize.go's law).
func TestMeValuesPassThroughSanitize(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.pubkey = strptr("ssh-ed25519 AAAAC3\rserverkey\x1b[31m bob")
	fs.mu.Unlock()

	out := captureStdout(t, func() {
		if err := cmdMe(nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "pubkey   ssh-ed25519 AAAAC3?serverkey?[31m bob") {
		t.Fatalf("the pubkey must reach the block sanitized, got %q", out)
	}
}

// TestMeFieldBlockIsTheSameFragmentsPiped is the fold-in's diff
// verification: the block piped (NoColor on, what a pipe or NO_COLOR
// makes of it) must be the color-forced rendering's identical
// fragments, attributes stripped — one wording everywhere, no
// restyling for plain mode.
func TestMeFieldBlockIsTheSameFragmentsPiped(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)

	run := func() string {
		return captureStdout(t, func() {
			if err := cmdMe(nil); err != nil {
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

// TestMeNoPubkeySaysNone pins the absent-pubkey default: a Customer
// who has not registered a key yet sees the plain word, not an empty
// value.
func TestMeNoPubkeySaysNone(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.pubkey = nil
	fs.mu.Unlock()

	out := captureStdout(t, func() {
		if err := cmdMe(nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "pubkey   none") {
		t.Fatalf("an absent pubkey must say none, got %q", out)
	}
}
