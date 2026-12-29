package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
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

// desktopOS is the laptop's platform as the install step answers it:
// the artifact names, the install location, the install shape and the
// installed-version check all follow it. A seam (defaulting to the
// real one) so the suite can drive the Mac's install on any runner —
// the same reason sshPath is a seam.
var desktopOS = runtime.GOOS

// hdiutilPath is the Mac's disk-image mounter, and cpPath the copy
// that puts the mounted bundle at the install location — seams the
// suite points at stub executables that record their argv, the way
// sshPath and setupOpener are pointed.
var (
	hdiutilPath = "hdiutil"
	cpPath      = "cp"
)

// desktopAppName is the app bundle the pinned DMG carries — the Mac's
// installed build: the bundle lands whole at the install location, and
// its own inner binary is what launches. The DMG's artifact name is
// only the download's.
const desktopAppName = "HermesBundled.app"

// desktopArtifactName is the pinned build's name on this computer: the
// build version in the filename is the installed-version check — a
// different build at the install location is not this pin.
func desktopArtifactName() string {
	if desktopOS == "darwin" {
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
	if desktopOS == "darwin" {
		return filepath.Join(home, "Applications"), nil
	}
	return filepath.Join(home, ".local", "bin"), nil
}

// desktopInstalledName is the installed build's own name on this
// computer: the bundle on a Mac, the artifact itself elsewhere.
func desktopInstalledName() string {
	if desktopOS == "darwin" {
		return desktopAppName
	}
	return desktopArtifactName()
}

// desktopIsInstalled answers whether the pinned build is already at
// its install location — the step's resume check. The build version
// in the artifact's filename is the record the check reads elsewhere;
// on a Mac the bundle's own version record is — a different build at
// the install location is not this pin, on either platform.
func desktopIsInstalled() bool {
	dir, err := desktopInstallDir()
	if err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, desktopInstalledName())); err != nil {
		return false
	}
	if desktopOS != "darwin" {
		return true
	}
	plist, err := os.ReadFile(filepath.Join(dir, desktopAppName, "Contents", "Info.plist"))
	return err == nil && strings.Contains(string(plist), desktopBuild)
}

// downloadFailure marks the errors the download itself earned, so the
// page can word them as the network's own trouble; the install's own
// failures — the mount, the copy — speak their own sentence.
type downloadFailure struct{ err error }

func (e *downloadFailure) Error() string { return e.err.Error() }
func (e *downloadFailure) Unwrap() error { return e.err }

// downloadDesktopBuild fetches the pinned build's bytes into w — the
// one download both install shapes share, landed whole or not at all
// (the caller's temp never becomes the install on a short copy).
func downloadDesktopBuild(ctx context.Context, w io.Writer) error {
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
	_, err = io.Copy(w, resp.Body)
	return err
}

// desktopInstall downloads the pinned build and puts it at the install
// location. ctx is the page request's own context: a Customer who
// closes the page cancels the download. The build lands whole or not
// at all — a half-written file is never installed — and the pinned
// build replaces any older one at the location, so one Desktop is on
// the computer. The Mac mounts the downloaded image and copies its
// bundle; anything else runs the artifact from where it sits.
func desktopInstall(ctx context.Context) error {
	dir, err := desktopInstallDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if desktopOS == "darwin" {
		return desktopInstallDMG(ctx, dir)
	}
	return desktopInstallAppImage(ctx, dir)
}

// desktopInstallAppImage is the install everywhere the build runs from
// where it sits: the download lands as a temp file in the install dir,
// then rides the rename into place — whole, executable, alone.
func desktopInstallAppImage(ctx context.Context, dir string) error {
	tmp, err := os.CreateTemp(dir, ".zert-setup-download-*")
	if err != nil {
		return err
	}
	downloadErr := downloadDesktopBuild(ctx, tmp)
	closeErr := tmp.Close()
	if downloadErr != nil {
		os.Remove(tmp.Name())
		return &downloadFailure{downloadErr}
	}
	if closeErr != nil {
		os.Remove(tmp.Name())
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

// desktopInstallDMG is the Mac's install: the pinned build downloads
// as its own DMG into a temp dir, the image mounts at a temp mount
// dir, the bundle it carries is copied to the install location, and
// the mount detaches — the app is what lands, never the disk image,
// so the handover's launch points at a program. The copy replaces
// whatever bundle was there (a merge could leave two builds' bytes in
// one bundle), and a mount that refuses fails the install whole:
// nothing half-installs, and the page's retry runs the step again.
func desktopInstallDMG(ctx context.Context, dir string) error {
	tmp, err := os.MkdirTemp("", "zert-setup-")
	if err != nil {
		return err
	}
	dmgPath := filepath.Join(tmp, desktopArtifactName())
	dmg, err := os.Create(dmgPath)
	if err != nil {
		os.RemoveAll(tmp)
		return err
	}
	downloadErr := downloadDesktopBuild(ctx, dmg)
	closeErr := dmg.Close()
	if downloadErr != nil || closeErr != nil {
		os.RemoveAll(tmp)
		if downloadErr != nil {
			return &downloadFailure{downloadErr}
		}
		return closeErr
	}
	mount, err := os.MkdirTemp(tmp, "mounted-")
	if err != nil {
		os.RemoveAll(tmp)
		return err
	}
	// the image mounts quietly, at the temp mount dir — never onto the
	// Customer's Desktop or into Finder
	if err := exec.Command(hdiutilPath, "attach", "-mountpoint", mount, "-nobrowse", dmgPath).Run(); err != nil {
		os.RemoveAll(tmp) // nothing mounted: the tree is ours to remove
		return err
	}
	// the bundle lands whole or not at all, then the mount detaches
	// before any cleanup may touch the temp tree
	target := filepath.Join(dir, desktopAppName)
	os.RemoveAll(target)
	copyErr := exec.Command(cpPath, "-R", filepath.Join(mount, desktopAppName), target).Run()
	detachErr := exec.Command(hdiutilPath, "detach", mount).Run()
	if detachErr != nil {
		// the mount may still be live — its tree is not ours to remove;
		// the failure is said, and the retry mounts again
		return detachErr
	}
	os.RemoveAll(tmp)
	return copyErr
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
// never a dead end; the install's own failures (a mount that refuses,
// a copy that cannot land) speak their own sentence, never the
// network's. A finished install hands the flow to the handover
// (#54): the app is on the computer, so the gate is pre-checked and
// the Desktop launched — the done state is the agent window itself.
func (w *wizard) installDesktop(rw http.ResponseWriter, r *http.Request) {
	if err := desktopInstall(r.Context()); err != nil {
		notice := setupDesktopInstallFailed
		var d *downloadFailure
		if errors.As(err, &d) {
			notice = setupDesktopFailed
		}
		renderPage(rw, setupDesktopPage(notice))
		return
	}
	w.handoverStep(rw)
}
