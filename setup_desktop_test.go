package main

// The Desktop-install step's suite (#53, spec #47/ADR-0007): the same
// seam as the flow's other steps — the loopback page server, driven
// exactly the way the pages drive it. The Desktop build is served by a
// test HTTP server (the fake vocabulary's named fake for this step),
// the laptop is temp HOME/XDG, and the pins are byte-pinned against
// independent records: the server template's own pin and upstream's
// release record. Observables only — the words a page renders, the
// file that exists afterwards at the app's install location, the
// requests the build host recorded, whether the flow finished — never
// the wizard's internals.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// theBuildName is the sealed upstream Desktop bundle's artifact name —
// the test's own statement of the pin, from upstream's release record
// (the stable-builds index of the bundle's release tag; not a read of
// the wizard's): a Mac gets the Apple-Silicon DMG — upstream builds no
// Intel-Mac bundle — everything else the x86_64 AppImage.
func theBuildName(version, goos string) string {
	if goos == "darwin" {
		return "HermesBundled-" + version + "-mac-arm64.dmg"
	}
	return "HermesBundled-" + version + "-linux-x86_64.AppImage"
}

// theAppHomeOn is where the step puts the agent's app — the test's own
// statement of the platform contract: the Applications folder on a Mac
// (a per-user install needs no administrator), the executables dir
// elsewhere, where an AppImage runs from where it sits.
func theAppHomeOn(goos, home string) string {
	if goos == "darwin" {
		return filepath.Join(home, "Applications")
	}
	return filepath.Join(home, ".local", "bin")
}

// preInstallThePinnedBuild fakes the laptop that already has the
// pinned Desktop build at its install location — the state a resumed
// act resumes through, and the state the shared suite's drives need to
// carry a finished sign-in past this step to the flow's end. The
// build is the handover suite's stub executable (#54), so the drive
// continues through the launch as a real installed build would. On
// the Mac (the platform seam answers darwin) the installed build is
// the DMG's own app bundle, not the artifact file.
func preInstallThePinnedBuild(t *testing.T) {
	t.Helper()
	if desktopOS == "darwin" {
		preInstallThePinnedAppBundle(t)
		return
	}
	dir := theAppHomeOn(runtime.GOOS, os.Getenv("HOME"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := theBuildName("0.22.0", runtime.GOOS)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(desktopStubScript), 0o755); err != nil {
		t.Fatal(err)
	}
}

// theAppBundle is the app bundle the pinned DMG carries — the test's
// own statement of the Mac's install shape, from upstream's release
// record (the bundle inside the sealed image), not a read of the
// wizard's.
const theAppBundle = "HermesBundled.app"

// theBundleVersionRecord is the app bundle's own statement of its
// build — the record the installed-version check reads on a Mac, the
// test's own shape of it.
func theBundleVersionRecord(build string) string {
	return "<plist><string>" + build + "</string></plist>\n"
}

// preInstallThePinnedAppBundle fakes the Mac that already has the
// pinned build installed: the DMG's own bundle at the install
// location, its version record the pin's, the runnable stub (the
// handover suite's) inside — the state a resumed act resumes through.
func preInstallThePinnedAppBundle(t *testing.T) {
	t.Helper()
	dir := theAppHomeOn("darwin", os.Getenv("HOME"))
	app := filepath.Join(dir, theAppBundle)
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(theBundleVersionRecord("0.22.0")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "MacOS", "HermesBundled"), []byte(desktopStubScript), 0o755); err != nil {
		t.Fatal(err)
	}
}

// fakeMounterScript is the Mac's disk-image mounter as the suite runs
// it: a stub executable at the mount seam — argv recorded, the mount
// it is asked for staged with what a real image carries (the app
// bundle, its version record the pin's, the runnable app inside) —
// and $FAKE_MOUNT_FAIL refusing the mount the way a damaged image or
// a busy disk does.
const fakeMounterScript = `#!/bin/sh
printf '%s\n' "ARGS $*" >> "$FAKE_MOUNT_LOG"
if [ "${FAKE_MOUNT_FAIL:-}" = 1 ]; then
  exit 1
fi
if [ "$1" = attach ]; then
  app="$3/HermesBundled.app"
  mkdir -p "$app/Contents/MacOS"
  printf '<plist><string>0.22.0</string></plist>\n' > "$app/Contents/Info.plist"
  cp "${FAKE_DESKTOP_APP:?}" "$app/Contents/MacOS/HermesBundled"
  chmod +x "$app/Contents/MacOS/HermesBundled"
fi
exit 0
`

// fakeCopyScript is the Mac's bundle copy as the suite runs it: a stub
// at the copy seam — argv recorded, the copy done for real, so the
// bundle landing at the install location is the flow's own doing.
const fakeCopyScript = `#!/bin/sh
printf '%s\n' "ARGS $*" >> "$FAKE_MOUNT_LOG"
exec cp -R "$2" "$3"
`

// forceTheMacInstall makes the suite's laptop a Mac for this step: the
// platform seam answers darwin, and the install's two commands — the
// mount and the copy — are stub executables recording their argv (the
// fake-ssh family's shape, the way sshPath and setupOpener are
// faked). The mount's bundle carries the runnable stub the handover
// launches, so a drive that installs carries on to the flow's end
// exactly as a real Mac would. It returns the mount log's path: a
// missing log is itself the pin that no mount ever happened.
func forceTheMacInstall(t *testing.T) string {
	t.Helper()
	t.Cleanup(func() { desktopOS = runtime.GOOS })
	desktopOS = "darwin"
	mountLog := filepath.Join(t.TempDir(), "mount.log")
	t.Setenv("FAKE_MOUNT_LOG", mountLog)
	t.Setenv("FAKE_DESKTOP_APP", fakeStubExec(t, "the-app", desktopStubScript))
	t.Cleanup(func() { hdiutilPath, cpPath = "hdiutil", "cp" })
	hdiutilPath = fakeStubExec(t, "fake-hdiutil", fakeMounterScript)
	cpPath = fakeStubExec(t, "fake-cp", fakeCopyScript)
	return mountLog
}

// TestTheMacMountsThePinnedBundleAndPutsTheAppAtTheInstallLocation pins
// the Mac's install (#53, the fence ADR-0007 draws around the
// *bundle* — the install itself is the act's): the pinned DMG is asked
// for at its pinned address, mounted at a temp mount dir, its app
// bundle copied to the install location, and the mount detached — the
// app is what lands, never the disk image, so the handover's launch
// points at a program (the bundle's inner binary at the stable name)
// and the act ends at the agent's window.
func TestTheMacMountsThePinnedBundleAndPutsTheAppAtTheInstallLocation(t *testing.T) {
	mountLog := forceTheMacInstall(t)
	openerLog, _ := fakeSetupEnv(t)
	requests, _ := stubBuildHost(t, serveTheBuild)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	submitForm(t, pageURL, "/authenticate", theCustomerPair())
	if ask := submitForm(t, pageURL, "/ready", nil); !strings.Contains(ask, "Install the app") {
		t.Fatalf("the Mac must meet the install offer, got:\n%s", ask)
	}
	if closing := submitForm(t, pageURL, "/desktop", nil); !strings.Contains(closing, "The agent's app is opening") {
		t.Fatalf("a finished Mac install must hand the flow to the agent's app, got:\n%s", closing)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the Mac install must finish the flow, got %v", err)
	}

	// the pinned DMG, asked for at its pinned address once
	wantPath := []string{"/releases/tag/rc.3-v0.22.0/" + theBuildName("0.22.0", "darwin")}
	if got := requests(); !reflect.DeepEqual(got, wantPath) {
		t.Fatalf("the Mac must ask the build host exactly once, for the pinned DMG's own address, got %v", got)
	}

	// the mount, the copy, the detach — the install's own commands, in
	// order, at the temp mount dir
	calls := argLines(readLog(t, mountLog))
	if got, want := len(calls), 3; got != want {
		t.Fatalf("the install mounts, copies and detaches, got %d commands: %v", got, calls)
	}
	attach, theCopy, detach := calls[0], calls[1], calls[2]
	// attach -mountpoint <mount> -nobrowse <the pinned DMG>
	f := strings.Fields(strings.TrimPrefix(attach, "ARGS "))
	if len(f) != 5 || f[0] != "attach" || f[1] != "-mountpoint" || f[3] != "-nobrowse" {
		t.Fatalf("the mount must attach the downloaded DMG at its own mount dir, got %q", attach)
	}
	mount, dmg := f[2], f[4]
	if want := theBuildName("0.22.0", "darwin"); !strings.HasSuffix(dmg, want) {
		t.Fatalf("the mounted image must be the pinned DMG, want %q in %q", want, dmg)
	}
	target := filepath.Join(theAppHomeOn("darwin", os.Getenv("HOME")), theAppBundle)
	if got, want := theCopy, "ARGS -R "+filepath.Join(mount, theAppBundle)+" "+target; got != want {
		t.Fatalf("the copy must put the mounted bundle at the install location, got %q, want %q", got, want)
	}
	if got, want := detach, "ARGS detach "+mount; got != want {
		t.Fatalf("the mount must detach after the copy, got %q, want %q", got, want)
	}

	// the app landed: the bundle at the install location, its version
	// record the pin's, a runnable binary inside
	plist, err := os.ReadFile(filepath.Join(target, "Contents", "Info.plist"))
	if err != nil {
		t.Fatalf("the bundle must land at the install location: %v", err)
	}
	if got, want := string(plist), theBundleVersionRecord("0.22.0"); got != want {
		t.Fatalf("the installed bundle's version record must be the pin's, got %q, want %q", got, want)
	}
	// one Desktop on the computer
	entries, err := os.ReadDir(theAppHomeOn("darwin", os.Getenv("HOME")))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{theAppBundle}; !reflect.DeepEqual(names, want) {
		t.Fatalf("one Desktop on the computer, got %v", names)
	}
	// the launch: the bundle's own inner binary, pointed at the stable
	// name — never the disk image
	launches := awaitDesktopArgv(t)
	if got, want := len(launches), 1; got != want {
		t.Fatalf("the Desktop launches once, got %d: %v", got, launches)
	}
	inner := filepath.Join(target, "Contents", "MacOS", "HermesBundled")
	if got, want := launches[0], "ARGS "+inner+" --connect "+stableName; got != want {
		t.Fatalf("the Mac's launch points at the bundle's own binary, got %q, want %q", got, want)
	}
}

// TestTheMacsInstalledAppBundleIsWhatResumeFinds pins the Mac's half of
// the resume law (#53/#55): the installed-version check finds the
// installed app bundle — version record and all — so a Mac that
// already has the pinned build skips the step: no download, no mount,
// and the act still ends at the agent's window.
func TestTheMacsInstalledAppBundleIsWhatResumeFinds(t *testing.T) {
	mountLog := forceTheMacInstall(t)
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	requests, _ := stubBuildHost(t, serveTheBuild)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	preInstallThePinnedBuild(t) // the Mac's shape: the installed bundle
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	submitForm(t, pageURL, "/continue", nil)
	ready := submitForm(t, pageURL, "/ready", nil)
	if strings.Contains(ready, "Install the app") {
		t.Fatalf("a Mac with the pinned bundle installed must skip the install step, got:\n%s", ready)
	}
	if !strings.Contains(ready, "The agent's app is opening") {
		t.Fatalf("the skipped step must run the flow's end — the handover's closing line, got:\n%s", ready)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the skipped step must finish the flow, got %v", err)
	}
	if got := requests(); len(got) != 0 {
		t.Fatalf("an installed bundle must never be re-downloaded, got %v", got)
	}
	if _, err := os.Stat(mountLog); err == nil {
		t.Fatalf("an installed bundle is never mounted again:\n%s", readLog(t, mountLog))
	}
	// and the launch still points at the bundle's own binary
	launches := awaitDesktopArgv(t)
	target := filepath.Join(theAppHomeOn("darwin", os.Getenv("HOME")), theAppBundle)
	if got, want := launches[0], "ARGS "+filepath.Join(target, "Contents", "MacOS", "HermesBundled")+" --connect "+stableName; got != want {
		t.Fatalf("the Mac's launch points at the bundle's own binary, got %q, want %q", got, want)
	}
}

// TestTheMacsOlderBundleDoesNotCountAndIsReplacedByThePinnedOne pins
// the installed-version check and the one-Desktop law on the Mac
// (#53/#55): an older build's bundle at the install location is not
// the pinned build — its own version record says so — so the step
// runs, and the pinned bundle replaces it whole.
func TestTheMacsOlderBundleDoesNotCountAndIsReplacedByThePinnedOne(t *testing.T) {
	forceTheMacInstall(t)
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	requests, _ := stubBuildHost(t, serveTheBuild)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	// an older build's bundle: present, runnable-looking, its own
	// version record one build behind the pin
	dir := theAppHomeOn("darwin", os.Getenv("HOME"))
	app := filepath.Join(dir, theAppBundle)
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(theBundleVersionRecord("0.21.0")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "MacOS", "HermesBundled"), []byte("the old build"), 0o755); err != nil {
		t.Fatal(err)
	}
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	submitForm(t, pageURL, "/continue", nil)
	ask := submitForm(t, pageURL, "/ready", nil)
	if !strings.Contains(ask, "Install the app") {
		t.Fatalf("an older bundle is not the pinned build — the step must run, got:\n%s", ask)
	}
	if got := submitForm(t, pageURL, "/desktop", nil); !strings.Contains(got, "The agent's app is opening") {
		t.Fatalf("the install must hand the flow to the agent's app, got:\n%s", got)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the install must finish the flow, got %v", err)
	}

	// one Desktop, and its record is the pin's
	plist, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil || string(plist) != theBundleVersionRecord("0.22.0") {
		t.Fatalf("the pinned bundle must replace the older one whole, got %q (%v)", string(plist), err)
	}
	bin, err := os.ReadFile(filepath.Join(app, "Contents", "MacOS", "HermesBundled"))
	if err != nil || string(bin) != desktopStubScript {
		t.Fatalf("the pinned bundle's binary must replace the older one, got %q (%v)", string(bin), err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{theAppBundle}; !reflect.DeepEqual(names, want) {
		t.Fatalf("one Desktop on the computer, got %v", names)
	}
	if got := requests(); len(got) != 1 {
		t.Fatalf("the pinned DMG is downloaded once, got %v", got)
	}
}

// TestAMountThatFailsSpeaksPlainWordsAndTheRetryInstalls pins the
// Mac's no-dead-end law (#53, #47's story 28's sibling): a mount that
// refuses — a damaged image, a busy disk — is the machine's own
// trouble, so it speaks its own plain words (never the download's
// network-blaming sentence, never the mounter's own words), the retry
// is right on the page, nothing half-installs, and the retry finishes
// the act once the mount works.
func TestAMountThatFailsSpeaksPlainWordsAndTheRetryInstalls(t *testing.T) {
	forceTheMacInstall(t)
	t.Setenv("FAKE_MOUNT_FAIL", "1")
	openerLog, _ := fakeSetupEnv(t)
	_, _ = stubBuildHost(t, serveTheBuild) // the download answers; the mount refuses
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	submitForm(t, pageURL, "/authenticate", theCustomerPair())
	submitForm(t, pageURL, "/ready", nil)

	failed := submitForm(t, pageURL, "/desktop", nil)
	for _, want := range []string{
		"Installing the agent's app didn't work — try again.",
		"<button type=\"submit\">Try again</button>",
	} {
		if !strings.Contains(failed, want) {
			t.Fatalf("a refused mount must carry %q, got:\n%s", want, failed)
		}
	}
	// the machine's trouble, in the family's words: never the
	// download's sentence, never the mount's own name or the image's
	for _, banned := range []string{
		"check this computer's internet connection",
		"hdiutil", "mount", "dmg", "HermesBundled",
	} {
		if strings.Contains(failed, banned) {
			t.Fatalf("a refused mount speaks the family's words, never %q, got:\n%s", banned, failed)
		}
	}
	select {
	case err := <-done:
		t.Fatalf("a refused mount must not end the flow, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	// and nothing half-installed: no bundle at the install location
	if _, err := os.Stat(filepath.Join(theAppHomeOn("darwin", os.Getenv("HOME")), theAppBundle)); err == nil {
		t.Fatalf("a refused mount installs nothing — no bundle may land, got one at %s", theAppBundle)
	}

	t.Setenv("FAKE_MOUNT_FAIL", "")
	retry := submitForm(t, pageURL, "/desktop", nil)
	if !strings.Contains(retry, "The agent's app is opening") {
		t.Fatalf("the retry must install the app and hand the flow over once the mount works, got:\n%s", retry)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the retried install must finish the flow, got %v", err)
	}
}

// serveTheBuild is the build host's healthy answer: the pinned build —
// a program that runs, the shape a real installer has.
func serveTheBuild(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte(desktopStubScript))
}

// refuseTheBuild is the build host's refusal — the shape a proxy or an
// odd network answers with.
func refuseTheBuild(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "unavailable", http.StatusServiceUnavailable)
}

// stubBuildHost serves the Desktop build the way upstream's artifact
// host does — the test HTTP server this step's fake vocabulary names —
// recording every path the wizard asked for. rewrite swaps the answer
// mid-test, which is how the retry pin turns a refusal into a success.
func stubBuildHost(t *testing.T, answer http.HandlerFunc) (requests func() []string, rewrite func(http.HandlerFunc)) {
	t.Helper()
	var mu sync.Mutex
	var paths []string
	handler := answer
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		next := handler
		mu.Unlock()
		next(w, r)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { desktopAssets = hermesAssets })
	desktopAssets = srv.URL
	return func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), paths...)
		}, func(h http.HandlerFunc) {
			mu.Lock()
			defer mu.Unlock()
			handler = h
		}
}

// TestTheAgentPinMirrorsTheTemplatesPin pins the lockstep law
// client-side (#53/#47): the wizard's pin is the server template's own
// record — the backend's HERMES_VERSION and HERMES_COMMIT, the tested
// pair the VM's agent and the Desktop move in — so bumping either side
// is a release act on both sides, and this pin is what makes a
// one-sided bump fail loudly.
func TestTheAgentPinMirrorsTheTemplatesPin(t *testing.T) {
	if got, want := agentVersion, "v0.23.5"; got != want {
		t.Fatalf("the agent pin = %q, want the template's HERMES_VERSION %q", got, want)
	}
	if got, want := agentCommit, "a428f5344f777ccafe389c79d5b09384abef1437"; got != want {
		t.Fatalf("the agent commit pin = %q, want the template's HERMES_COMMIT %q", got, want)
	}
}

// TestSigningInLandsOnTheInstallOfferAndTheInstallPutsThePinnedBuildOnTheComputer
// pins the step's happy path (#53, #47's story 19): a finished sign-in
// lands on the offer — the agent's app in the family's words, one
// button — the flow stays open until the button is used, and the
// button downloads the pinned build from its pinned address and leaves
// it at the app's install location.
func TestSigningInLandsOnTheInstallOfferAndTheInstallPutsThePinnedBuildOnTheComputer(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	requests, _ := stubBuildHost(t, serveTheBuild)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	submitForm(t, pageURL, "/authenticate", theCustomerPair())
	ask := submitForm(t, pageURL, "/ready", nil) // the ensure step's landed button carries the flow to the offer
	for _, want := range []string{
		"Now zert installs the agent's app on this computer — this can take a few minutes.",
		`<form method="post" action="/desktop">`,
		"<button type=\"submit\">Install the app</button>",
	} {
		if !strings.Contains(ask, want) {
			t.Fatalf("the install offer must carry %s, got:\n%s", want, ask)
		}
	}
	select {
	case err := <-done:
		t.Fatalf("the flow must not end before the app is installed, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	donePage := submitForm(t, pageURL, "/desktop", nil)
	if !strings.Contains(donePage, "The agent's app is opening") {
		t.Fatalf("a finished install must hand the flow to the agent's app, got:\n%s", donePage)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the installed app must finish the flow, got %v", err)
	}

	// the pinned build, asked for at its pinned address once, left at
	// the install location
	wantPath := []string{"/releases/tag/rc.3-v0.22.0/" + theBuildName("0.22.0", runtime.GOOS)}
	if got := requests(); !reflect.DeepEqual(got, wantPath) {
		t.Fatalf("the wizard must ask the build host exactly once, for the pinned build's own address, got %v", got)
	}
	b, err := os.ReadFile(filepath.Join(theAppHomeOn(runtime.GOOS, os.Getenv("HOME")), theBuildName("0.22.0", runtime.GOOS)))
	if err != nil {
		t.Fatalf("the pinned build must be at the app's install location: %v", err)
	}
	if got, want := string(b), desktopStubScript; got != want {
		t.Fatalf("the installed file must be the downloaded build, got %q, want %q", got, want)
	}
}

// TestARefusedDownloadSpeaksPlainlyAndTheRetryInstallsTheApp pins the
// no-dead-end law (#53, #47's story 28): a download the network refuses
// — the proxy, the odd network — speaks plain words with the retry
// right on the page, the flow stays open, and the retry installs the
// app once the network lets it.
func TestARefusedDownloadSpeaksPlainlyAndTheRetryInstallsTheApp(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	requests, rewrite := stubBuildHost(t, refuseTheBuild)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	submitForm(t, pageURL, "/authenticate", theCustomerPair())

	failed := submitForm(t, pageURL, "/desktop", nil)
	for _, want := range []string{
		"The download didn't work — check this computer's internet connection, then try again.",
		"<button type=\"submit\">Try again</button>",
	} {
		if !strings.Contains(failed, want) {
			t.Fatalf("a refused download must carry %s, got:\n%s", want, failed)
		}
	}
	select {
	case err := <-done:
		t.Fatalf("a refused download must not end the flow, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	rewrite(serveTheBuild)
	retry := submitForm(t, pageURL, "/desktop", nil)
	if !strings.Contains(retry, "The agent's app is opening") {
		t.Fatalf("the retry must install the app and hand the flow over when the network lets it, got:\n%s", retry)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the retried install must finish the flow, got %v", err)
	}
	if got, want := len(requests()), 2; got != want {
		t.Fatalf("the wizard must ask twice — the failed attempt and the retry — got %d asks", got)
	}
}

// TestAnUnreachableNetworkKeepsOfferingTheRetry pins the other half of
// the no-dead-end law: a network that cannot be reached at all speaks
// the same plain words, and the retry stays on the page — attempt
// after attempt, never a dead end.
func TestAnUnreachableNetworkKeepsOfferingTheRetry(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	// an address nothing answers: the odd network's own shape
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := dead.URL
	dead.Close()
	t.Cleanup(func() { desktopAssets = hermesAssets })
	desktopAssets = deadURL
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	submitForm(t, pageURL, "/authenticate", theCustomerPair())

	for attempt := 1; attempt <= 2; attempt++ {
		failed := submitForm(t, pageURL, "/desktop", nil)
		if !strings.Contains(failed, "The download didn't work") ||
			!strings.Contains(failed, "<button type=\"submit\">Try again</button>") {
			t.Fatalf("attempt %d must keep speaking the failure and offering the retry, got:\n%s", attempt, failed)
		}
	}
	select {
	case err := <-done:
		t.Fatalf("an unreachable network must not end the flow, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}
}

// TestThePinnedBuildAlreadyOnTheComputerSkipsTheStep pins the resume
// law (#53, #47's stories 34–35): a laptop that already has the pinned
// Desktop build installed never re-downloads it — the step completes
// at once and the build host is never asked.
func TestThePinnedBuildAlreadyOnTheComputerSkipsTheStep(t *testing.T) {
	openerLog, _, fs := fakeSetupEnvWithDoor(t) // the composed flow reads the account before the install offer (#50)
	requests, _ := stubBuildHost(t, serveTheBuild)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	preInstallThePinnedBuild(t)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	landed := submitForm(t, pageURL, "/continue", nil)
	if strings.Contains(landed, "Install the app") {
		t.Fatalf("a laptop with the pinned build installed must skip the install step, got:\n%s", landed)
	}
	if !strings.Contains(landed, "Logged in as bob@example.com.") {
		t.Fatalf("the continue-as must land on the ensure step's page, got:\n%s", landed)
	}
	ready := submitForm(t, pageURL, "/ready", nil) // the ensure step's landed button carries the flow on
	if strings.Contains(ready, "Install the app") {
		t.Fatalf("a laptop with the pinned build installed must skip the install step, got:\n%s", ready)
	}
	if !strings.Contains(ready, "The agent's app is opening") {
		t.Fatalf("the skipped step must run the flow's end — the handover's closing line, got:\n%s", ready)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the skipped step must finish the flow, got %v", err)
	}
	if got := requests(); len(got) != 0 {
		t.Fatalf("an installed build must never be re-downloaded, got %v", got)
	}
}

// TestAnOlderBuildDoesNotCountAndIsReplacedByThePinnedOne pins the
// installed-version check and the one-Desktop law (#53, #47's story
// 35): an older build at the install location is not the pinned build
// — the step runs — and the pinned build replaces it, leaving exactly
// one Desktop on the computer.
func TestAnOlderBuildDoesNotCountAndIsReplacedByThePinnedOne(t *testing.T) {
	openerLog, _, fs := fakeSetupEnvWithDoor(t) // the composed flow reads the account before the install offer (#50)
	_, _ = stubBuildHost(t, serveTheBuild)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	dir := theAppHomeOn(runtime.GOOS, os.Getenv("HOME"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, theBuildName("0.21.0", runtime.GOOS)), []byte("the old build"), 0o755); err != nil {
		t.Fatal(err)
	}
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	ask := submitForm(t, pageURL, "/continue", nil)
	if !strings.Contains(ask, "Your VM is ready.") {
		t.Fatalf("the continue-as must land on the ensure step's page, got:\n%s", ask)
	}
	ask = submitForm(t, pageURL, "/ready", nil) // the ensure step's landed button carries the flow to the offer
	if !strings.Contains(ask, "Install the app") {
		t.Fatalf("an older build is not the pinned build — the step must run, got:\n%s", ask)
	}
	if got := submitForm(t, pageURL, "/desktop", nil); !strings.Contains(got, "The agent's app is opening") {
		t.Fatalf("the install must hand the flow to the agent's app, got:\n%s", got)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the install must finish the flow, got %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{theBuildName("0.22.0", runtime.GOOS)}; !reflect.DeepEqual(names, want) {
		t.Fatalf("the pinned build must replace the older one — one Desktop on the computer, got %v", names)
	}
}

// TestAnAbandonedInstallStepResumesAtItsOffer pins the step's own
// resumability (#53, #47's story 34): a Customer who signs in and
// walks away at the offer resumes a fresh act at the offer — never at
// the password form, never mid-download — and nothing downloads while
// they are away.
func TestAnAbandonedInstallStepResumesAtItsOffer(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	requests, _ := stubBuildHost(t, serveTheBuild)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	// act one: the sign-in finishes, the Customer walks away at the offer
	submitForm(t, pageURL, "/authenticate", theCustomerPair())
	ask := submitForm(t, pageURL, "/ready", nil) // the ensure step's landed button carries the flow to the offer
	if !strings.Contains(ask, "Install the app") {
		t.Fatalf("the first act must land on the install offer, got:\n%s", ask)
	}
	select {
	case err := <-done:
		t.Fatalf("walking away at the offer must not end the flow, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	// act two: a fresh act resumes at the offer, past the password ask
	runWizard(t, io.Discard)
	resumedPageURL := openerArg(t, openerLog, 2)
	submitForm(t, resumedPageURL, "/continue", nil)
	resumed := submitForm(t, resumedPageURL, "/ready", nil) // carry past the ensure step (#52)
	if !strings.Contains(resumed, "Install the app") {
		t.Fatalf("the resumed act must land on the install offer, got:\n%s", resumed)
	}
	if got := requests(); len(got) != 0 {
		t.Fatalf("nothing may download while the Customer is away, got %v", got)
	}
}

// desktopStepPages drives the step's whole corpus — the offer, the
// refused download, the handover's closing line the finished install
// lands on (#54), and the act that resumes past the step — for the
// wording and structure pins.
func desktopStepPages(t *testing.T) map[string]string {
	t.Helper()
	pages := map[string]string{}
	openerLog, _ := fakeSetupEnv(t)
	_, rewrite := stubBuildHost(t, refuseTheBuild)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	submitForm(t, pageURL, "/authenticate", theCustomerPair())
	pages["offer"] = submitForm(t, pageURL, "/ready", nil) // the ensure step's landed button carries the flow to the offer
	pages["refused download"] = submitForm(t, pageURL, "/desktop", nil)
	rewrite(serveTheBuild)
	pages["handed over"] = submitForm(t, pageURL, "/desktop", nil)
	awaitDone(t, done)
	// the laptop now has the pinned build: the next act resumes past
	// the step
	runWizard(t, io.Discard)
	resumedPageURL := openerArg(t, openerLog, 2)
	submitForm(t, resumedPageURL, "/continue", nil)
	pages["resumed past the step"] = submitForm(t, resumedPageURL, "/ready", nil)
	return pages
}

// TestTheDesktopStepPagesSpeakNoImplementationNames pins the
// plain-words law carried through this step (#53/#47, ADR-0007): no
// page the step renders speaks an implementation name, a machine word,
// or a raw address — the agent's app, never the Desktop's own name.
func TestTheDesktopStepPagesSpeakNoImplementationNames(t *testing.T) {
	pages := desktopStepPages(t)
	for name, page := range pages {
		for _, banned := range []string{
			"hermes", "keygen", "ssh", "sandbox", "token", "stdin", "argv",
			"wizard", "onboarding", "installer", "loopback", "http",
		} {
			if strings.Contains(page, banned) {
				t.Fatalf("the %s page speaks %q — the family's law is plain words", name, banned)
			}
		}
	}
	// the step's own pages word the Desktop as the agent's app — the
	// Customer's words, never the implementation's own name
	for _, name := range []string{"offer", "refused download", "handed over", "resumed past the step"} {
		if !strings.Contains(pages[name], "agent's app") {
			t.Fatalf("the %s page must word the Desktop as the agent's app", name)
		}
	}
}

// TestTheDesktopStepPagesAreKeyboardScreenReaderAndSmallScreenWorkable
// pins the family's structure contract for this step (#53): every page
// carries exactly one main landmark and one heading a screen reader
// can walk, the viewport lets small screens reflow, and the keyboard's
// focus is shown.
func TestTheDesktopStepPagesAreKeyboardScreenReaderAndSmallScreenWorkable(t *testing.T) {
	for name, page := range desktopStepPages(t) {
		if strings.Count(page, "<main>") != 1 || strings.Count(page, "<h1>") != 1 {
			t.Fatalf("the %s page must carry exactly one main landmark and one heading", name)
		}
		if !strings.Contains(page, `<meta name="viewport"`) {
			t.Fatalf("the %s page must let small screens reflow", name)
		}
		if !strings.Contains(page, ":focus-visible") {
			t.Fatalf("the %s page must show the keyboard's focus", name)
		}
	}
}
