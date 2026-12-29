package main

// The Setup flow's handover step (#54, spec #47/ADR-0007): the act's
// done state is the agent window itself — "no 'setup complete'
// screen, nothing left to launch" — so this, the flow's last step,
// ends the act by launching the agent's app already pointed at the
// Customer's machine. Before the launch it pre-checks the capability
// gate once: the same two probes the Desktop's connect gate runs on
// every connect — the VM's agent present and serving at the pinned
// version, the tested pair setup_desktop.go's pins name — so a
// missing or out-of-date agent is said in the family's words before
// the Desktop can fail cryptically. The Desktop owns the gate on
// every connect; Setup pre-checks it once. Every degraded path — the
// gate's refusal, a Desktop that will not open, a machine that cannot
// be reached — words its fact plainly with the terminal Entry offered
// and the retry on the page: never silence, never a dead end.

import (
	"bytes"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
)

// gateProbe is the remote command the pre-check runs through the
// stable-name entry: the Desktop's own connect gate — the agent's
// version answer and its serve answer, both serve flags the Desktop
// requires — with the agent resolved the way the Desktop resolves it
// (command -v first, then the Template's own launcher path, then the
// source install's venv). The probe always exits 0: a machine that
// answered is never worded unreachable — an agent that is missing
// answers nothing, and the check below says so in the family's words.
const gateProbe = `h="$(command -v hermes 2>/dev/null)"; ` +
	`[ -n "$h" ] || h="$HOME/.local/bin/hermes"; ` +
	`[ -x "$h" ] || h="$HOME/.hermes/hermes-agent/venv/bin/hermes"; ` +
	`"$h" --version 2>/dev/null; "$h" serve --help 2>/dev/null; true`

// gatePrecheck is the one pre-check (#54: the Desktop owns the gate on
// every connect; Setup pre-checks it once): the probe rides ssh to the
// stable name — never a raw id — and the answer decides. reached says
// whether the machine answered at all; ok says whether it is serving
// the tested pair's pinned agent. No token travels with the probe, not
// in argv and not in the child's environment: the way in is the entry
// the entry step wrote (#51), whose own tunnel child reads the stored
// credentials itself, exactly as it does for a Customer in a terminal.
func gatePrecheck() (reached, ok bool) {
	var out bytes.Buffer
	cmd := exec.Command(sshPath, stableName, gateProbe)
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return false, false
	}
	return true, gateAnswered(out.String())
}

// gateAnswered says whether the probe's answer is the tested pair's
// own: the pinned agent version and both serve flags the Desktop's
// connect gate requires on every connect. The version is read as the
// pin's digits — the agent's own --version spelling of the pin is
// upstream's, not ours, and the digits are what both spellings share.
func gateAnswered(answer string) bool {
	return strings.Contains(answer, strings.TrimPrefix(agentVersion, "v")) &&
		strings.Contains(answer, "--ssh-session-token-file") &&
		strings.Contains(answer, "--ssh-owner-nonce")
}

// desktopLaunchArgs is the argv the agent's app is handed its
// connection target in — the stable name, never a session token. The
// upstream build's own target-taking flag is not published anywhere:
// its connections resolve from the app's own saved registry and the
// ssh configuration it reads, and its deep links carry only open and
// plugin routes — so the shape lives here, at this one seam, and the
// two laws the suite pins hold whichever shape is right: the target is
// the stable name, and nothing token-shaped rides the argv. Verifying
// the real flag is a pairing act on both sides of the tested pair.
func desktopLaunchArgs(target string) []string {
	return []string{"--connect", target}
}

// desktopLaunchPath is the installed build's own executable on this
// computer: the artifact itself where an AppImage runs from where it
// sits, the bundle's inner binary on a Mac — a bundle is a folder, not
// a program, and a DMG is a disk image, not an app; the launch points
// at what the OS can start.
func desktopLaunchPath(dir string) string {
	if desktopOS == "darwin" {
		return filepath.Join(dir, desktopAppName, "Contents", "MacOS", strings.TrimSuffix(desktopAppName, ".app"))
	}
	return filepath.Join(dir, desktopArtifactName())
}

// launchDesktop starts the installed agent's app pointed at the stable
// name. The wizard does not wait: the Desktop outlives the act — its
// window is the done state, and the wizard ends while it opens. A
// Desktop that is broken or missing at launch fails here, its own
// reason machine-speak the family bans, so it never renders.
func launchDesktop() error {
	dir, err := desktopInstallDir()
	if err != nil {
		return err
	}
	cmd := exec.Command(desktopLaunchPath(dir), desktopLaunchArgs(stableName)...)
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	return cmd.Start()
}

// handoverResult is how the handover ended — the one answer both
// spellings of the act render (the wizard's pages, the already-set-up
// laptop's terminal, #55), so the step's truths are spelled once
// (setup_pages.go) and only the rendering belongs to each surface.
type handoverResult int

const (
	// handoverOpened: the Desktop launched at the stable name — the
	// agent's window is the done state.
	handoverOpened handoverResult = iota

	// handoverVMUnreachable: the machine never answered the pre-check —
	// an unreachable machine has refused nothing.
	handoverVMUnreachable

	// handoverAgentOutOfDate: the machine answered, the agent on it did
	// not serve the tested pair's pin.
	handoverAgentOutOfDate

	// handoverAppWouldNotOpen: the gate passed, the app would not open.
	handoverAppWouldNotOpen
)

// handover is the act's one ending (#54): the gate pre-checked once,
// then the Desktop launched at the stable name. Every spelling of the
// act ends through it — the wizard's last step renders the outcome as
// pages, the already-set-up laptop's fast path (#55) renders it on the
// terminal — the act is one act either way.
func handover() handoverResult {
	reached, ok := gatePrecheck()
	if !reached {
		return handoverVMUnreachable
	}
	if !ok {
		return handoverAgentOutOfDate
	}
	if err := launchDesktop(); err != nil {
		return handoverAppWouldNotOpen
	}
	return handoverOpened
}

// handoverStep is the flow's done state (#54) — the wizard's rendering
// of the handover: the gate pre-check once, then the Desktop launched
// at the stable name, then the act ends — success is the agent window
// itself, no completion screen. A degraded path words its fact with the
// terminal Entry offered and the retry on the page: the gate's refusal
// and the unreachable machine re-check through /ready (the machine is
// ensured; the steps that follow the ensure ask run again), a Desktop
// that would not open retries through /desktop (the install step owns
// putting the app on the computer, and a fresh install replaces a
// broken one). Never silence, never a dead end.
func (w *wizard) handoverStep(rw http.ResponseWriter) {
	switch handover() {
	case handoverVMUnreachable:
		renderPage(rw, setupHandoverFailedPage(setupHandoverUnreachable, "/ready"))
	case handoverAgentOutOfDate:
		renderPage(rw, setupHandoverFailedPage(setupHandoverGateRefused, "/ready"))
	case handoverAppWouldNotOpen:
		renderPage(rw, setupHandoverFailedPage(setupHandoverWouldNotOpen, "/desktop"))
	case handoverOpened:
		renderPage(rw, setupHandoverDonePage())
		w.stepComplete()
	}
}
