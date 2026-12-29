package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// The Setup flow's Desktop-install step (#53, spec #47/ADR-0007): the
// wizard puts the agent Desktop — the Customer's "agent's app" — on
// this computer. The Desktop is upstream's own sealed build, pinned
// here in lockstep with the server template's pin: the VM's agent and
// the Desktop are a tested pair, so bumping either side is a release
// act on both sides. The implementation's own name lives only here,
// in these comments and the pinned addresses — never on a page (the
// glossary's Agent law: the Customer meets "the agent's app").

// The tested pair's agent pins, mirroring the server template's
// HERMES_VERSION and HERMES_COMMIT (the backend's template.py) — the
// VM's baked agent this build's Desktop was tested against. The pair
// moves in lockstep; a bump on either side that leaves these bytes
// behind fails the suite's mirror pin.
const (
	agentVersion = "v0.23.5"
	agentCommit  = "a428f5344f777ccafe389c79d5b09384abef1437"
)

// The Desktop build that pairs with that agent: the sealed upstream
// bundle of the release tag below — the build the whole v0.23.x patch
// window shipped unchanged (every v0.23.x release note says the
// Desktop "updates with the next bundled release"), staged on the
// upstream artifact host. Upstream builds no Intel-Mac bundle, and no
// stable Linux bundle exists at this pin — the Linux arm is the
// tests/CI fallback, served by the suite's build host.
const (
	desktopBuild = "0.22.0"
	desktopTag   = "rc.3-v0.22.0"
	hermesAssets = "https://hermes-assets.nousresearch.com"
)

// desktopAssets is where the pinned build downloads from — upstream's
// artifact host. A seam the suite points at its test HTTP server, the
// way sshPath points at the fake ssh.
var desktopAssets = hermesAssets

// desktopArtifactName is the pinned build's name on this computer: the
// build version in the filename is the installed-version check — a
// different build at the install location is not this pin.
func desktopArtifactName() string {
	if runtime.GOOS == "darwin" {
		return "HermesBundled-" + desktopBuild + "-mac-arm64.dmg"
	}
	return "HermesBundled-" + desktopBuild + "-linux-x86_64.AppImage"
}

// desktopArtifactURL is the pinned build's download address, in the
// shape upstream's release record stages it: the artifact host, the
// release tag's archive, the platform artifact.
func desktopArtifactURL() string {
	return desktopAssets + "/releases/tag/" + desktopTag + "/" + desktopArtifactName()
}

// desktopInstallDir is where the agent's app lives on this computer:
// the Applications folder on a Mac — a per-user install that needs no
// administrator — and the executables dir elsewhere, where an AppImage
// runs from where it sits. The suite fakes the laptop with a temp
// HOME, so this follows the test's directories on its own.
func desktopInstallDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Applications"), nil
	}
	return filepath.Join(home, ".local", "bin"), nil
}

// desktopIsInstalled answers whether the pinned build is already at
// its install location — the step's resume check.
func desktopIsInstalled() bool {
	dir, err := desktopInstallDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, desktopArtifactName()))
	return err == nil
}

// desktopInstall downloads the pinned build and puts it at the install
// location. ctx is the page request's own context: a Customer who
// closes the page cancels the download. The build lands whole or not
// at all — a half-written file is never installed — and the pinned
// build replaces any older one at the location, so one Desktop is on
// the computer.
func desktopInstall(ctx context.Context) error {
	dir, err := desktopInstallDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, desktopArtifactURL(), nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the download answered %s", resp.Status)
	}
	tmp, err := os.CreateTemp(dir, ".zert-setup-download-*")
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(tmp, resp.Body)
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(tmp.Name())
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	// an AppImage runs from where it sits; the mode rides the rename
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	name := desktopArtifactName()
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	// the pinned build replaces any older one: one Desktop
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil // the install itself landed
	}
	for _, e := range entries {
		if n := e.Name(); n != name && strings.HasPrefix(n, "HermesBundled-") {
			os.Remove(filepath.Join(dir, n))
		}
	}
	return nil
}

// desktopStep is the Desktop-install step's entry (#53): a computer
// that already has the pinned build completes the step at once —
// resuming skips the download — and a computer without it meets the
// offer. Either way the flow's last step — the handover (#54) — is
// what runs next: the gate pre-checked once, then the Desktop
// launched at the stable name, then the act ends. keyNotes are the
// key step's sentences (#50), carried onto the install offer — the
// first page a fresh sign-in lands on when the app is missing.
func (w *wizard) desktopStep(rw http.ResponseWriter, keyNotes ...string) {
	if desktopIsInstalled() {
		w.handoverStep(rw)
		return
	}
	renderPage(rw, setupDesktopPage("", keyNotes...))
}

// installDesktop is the step's one action: put the pinned build on
// this computer. A download that fails — the proxy, the odd network, a
// full disk — says so in plain words with the retry right on the page:
// never a dead end. A finished install hands the flow to the handover
// (#54): the app is on the computer, so the gate is pre-checked and
// the Desktop launched — the done state is the agent window itself.
func (w *wizard) installDesktop(rw http.ResponseWriter, r *http.Request) {
	if err := desktopInstall(r.Context()); err != nil {
		renderPage(rw, setupDesktopPage(setupDesktopFailed))
		return
	}
	w.handoverStep(rw)
}
