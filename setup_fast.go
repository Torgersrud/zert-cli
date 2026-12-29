package main

// The Setup flow's fast path (#55, spec #47's returning half — the
// spec's last promise): returning is the same one act. A laptop
// already set up — the account stored, this laptop's key the one the
// account holds, the stable-name entry current, the pinned Desktop
// installed — skips the wizard entirely: no browser opens, no page
// renders, and the act goes straight to its end, the handover (#54,
// the one call the act ends through). Day one and every day after are
// one word (GLOSSARY's Setup: "a laptop already set up skips straight
// to the handover"; its Agent: what Setup ends at and running `zert`
// returns to).
//
// The check is the conjunction of the steps' own resume tests — the
// same per-step persistence each step already resumes through, checked
// up front — so the fast path claims nothing the wizard's steps would
// not skip anyway, and a laptop short any one leg is the wizard's to
// finish, exactly as today. Degraded handovers keep #54's laws where
// there is no wizard to hold open: never silence, the terminal Entry
// offered — the fact and the way in rendered by the CLI's one funnel,
// the couplet every refusal in the family renders through.

import (
	"fmt"
	"io"
	"os"
)

// alreadySetUp answers the fast path's one question (#55): does every
// step's own persistence already stand? The credentials the
// authenticate step stored (an account, loadCredentials' own reading),
// this laptop's dedicated key — made, and the very key the account
// holds (the key step's own resume test), the stable-name entry
// present and current (the entry step's), and the pinned Desktop at
// its install location (the install step's). Any leg that cannot be
// proven standing dissolves the fast path — the wizard opens instead,
// exactly as it does today, and its steps resume from what is stored.
func alreadySetUp() bool {
	c, err := loadCredentials()
	if err != nil || c.Email == "" {
		return false
	}
	pub, err := storedSetupPubKey()
	if err != nil {
		return false
	}
	a, err := ensureAPI()
	if err != nil {
		return false
	}
	me, err := getMe(a)
	if err != nil || me.SSHPubkey == nil || !sameRegisteredKey(*me.SSHPubkey, pub) {
		return false
	}
	path, err := sshConfigPath()
	if err != nil {
		return false
	}
	content, err := os.ReadFile(path)
	if err != nil || !sshEntryCurrent(string(content)) {
		return false
	}
	return desktopIsInstalled()
}

// setupFastPath is the act without its wizard (#55): the same handover
// the flow's last step runs, rendered on the terminal — the fast path
// has no pages. Success is the agent's window, so the terminal carries
// the family's closing line and nothing else, and the act ends. A
// degraded handover words its fact in the family's one spelling with
// the terminal Entry offered as the way in — the refusal the CLI's one
// funnel renders and exits on, never silence, and no wizard opens to
// hold the retry: a terminal Customer runs the act again, the way
// every refusal in the family is retried.
func setupFastPath(stderr io.Writer) error {
	switch handover() {
	case handoverVMUnreachable:
		return &refusal{fact: setupHandoverUnreachable, way: setupEntryWay}
	case handoverAgentOutOfDate:
		return &refusal{fact: setupHandoverGateRefused, way: setupEntryWay}
	case handoverAppWouldNotOpen:
		return &refusal{fact: setupHandoverWouldNotOpen, way: setupEntryWay}
	}
	fmt.Fprintln(stderr, dimNote(setupHandoverDone))
	return nil
}
