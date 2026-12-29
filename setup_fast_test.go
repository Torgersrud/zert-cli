package main

// The fast path's suite (#55, the Setup spec's last ticket, spec #47's
// returning half): returning is the same one act. A laptop already set
// up — every step's own persistence standing — skips the wizard
// entirely and goes straight to the handover, the one call the act ends
// through (#54). The drives ride the same seams as every Setup suite:
// the loopback page server for the act that sets the laptop up, the
// runner itself (and the dispatcher's bare spelling) for the returning
// act. The set-up state is made the honest way — by running the whole
// flow once — never by re-implementing a step's persistence in the
// test. The observables are the family's: the words the terminal
// renders, the argv the stub children recorded, the files that exist
// and their moments of last change, the exit path taken — never the
// wizard's or the engines' internals.

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// setTheLaptopUp runs the whole flow once, the honest way — the act a
// Customer's first day is, driven over the flow's own seam and ending
// at the handover's closing line. The laptop it leaves behind is set
// up: the account stored, this laptop's key made and registered, the
// stable-name entry written, the pinned Desktop installed. The fake
// door answers /v1/me with what the test staged, not with what the key
// endpoint heard, so the helper mirrors the registration the way the
// real account would: the account now holds this laptop's key.
func setTheLaptopUp(t *testing.T) (openerLog string, fs *fakeServer) {
	t.Helper()
	openerLog, _, fs = fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t) // the setting-up act carries past the install step (#53)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	if body := submitForm(t, pageURL, "/authenticate", theCustomerPair()); !strings.Contains(body, "Logged in as pat@example.com.") {
		t.Fatalf("the setting-up act must land on the logged-in page, got:\n%s", body)
	}
	if ready := submitForm(t, pageURL, "/ready", nil); !strings.Contains(ready, "The agent's app is opening") {
		t.Fatalf("the setting-up act must end at the handover, got:\n%s", ready)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the setting-up act must finish the flow, got %v", err)
	}
	awaitDesktopArgv(t) // the launch's one write lands inside the act
	fs.pubkey = strptr(theStoredPubKeyLine(t))
	return openerLog, fs
}

// wipeTheStubLogs erases the stub children's recorded calls between
// acts, so the returning act's pins count only its own. Every stub
// creates its log on its first run, so a log that stays missing after
// the wipe is itself the pin that no call was ever made — the
// fake-ssh family's own shape (assertNoSSHSpawned).
func wipeTheStubLogs(t *testing.T) {
	t.Helper()
	for _, log := range []string{
		os.Getenv("FAKE_OPENER_LOG"), os.Getenv("FAKE_LOGIN_LOG"),
		os.Getenv("FAKE_PROBE_LOG"), os.Getenv("FAKE_DESKTOP_LOG"),
	} {
		if err := os.Remove(log); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

// theReturningAct runs the act the way both its spellings do — the
// runner itself, no wizard machinery — and fails the test when the act
// does not complete: a laptop that should return straight to the
// handover but opens the wizard instead never finishes here, and the
// bounded wait turns that into the test's failure instead of a hang.
func theReturningAct(t *testing.T, stderr io.Writer) error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- setupRun(ctx, nil, stderr) }()
	select {
	case err := <-errCh:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("the returning act never completed — the wizard opened instead of the handover")
		return nil
	}
}

// staleTheManagedEntry makes the stable-name entry one leg short of
// current — a hand edit inside the markers, the shape #51's re-run pin
// breaks — so a laptop whose other legs stand still opens the wizard:
// the fast path (#55) is the conjunction of every step's own
// persistence, and one stale leg dissolves it.
func staleTheManagedEntry(t *testing.T) {
	t.Helper()
	stale := "# zert setup: the lines below are Setup's — running Setup again replaces them\n" +
		"Host zert\n" +
		"  User someone-else\n" +
		"# zert setup: Setup's lines end here\n"
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), ".ssh", "config"), []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestASetUpLaptopSkipsTheWizardAndGoesStraightToTheHandover pins the
// fast path's whole promise (#55, #47's stories 22 and 35): a laptop
// already set up running the act skips the wizard entirely — the
// browser is never asked, no page renders, the login engine is never
// spawned — and goes straight to the Desktop handover (#54's one call
// the act ends through): the gate pre-checked once through the stable
// name, the Desktop launched once at the stable name, the act's
// closing line the one thing the terminal renders.
func TestASetUpLaptopSkipsTheWizardAndGoesStraightToTheHandover(t *testing.T) {
	withNoColor(t, true)
	_, _ = setTheLaptopUp(t)
	wipeTheStubLogs(t)

	var stderr lockedBuffer
	if err := theReturningAct(t, &stderr); err != nil {
		t.Fatalf("the returning act must complete, got %v", err)
	}
	// no wizard: the browser is never asked to open a page, and the
	// ask behind every page — the login engine — is never driven
	for _, log := range []string{os.Getenv("FAKE_OPENER_LOG"), os.Getenv("FAKE_LOGIN_LOG")} {
		if _, err := os.Stat(log); err == nil {
			t.Fatalf("the returning act must not open the wizard:\n%s", readLog(t, log))
		}
	}
	// the terminal carries the act's closing line — the family's one
	// spelling of the done state, the agent's window
	if got, want := stderr.String(), "The agent's app is opening — its window is the end of Setup.\n"; got != want {
		t.Fatalf("the returning act's terminal line = %q, want %q", got, want)
	}
	// the handover ran, once each: the gate pre-checked through the
	// stable name — the Desktop's own connect-gate probes, nothing
	// token-shaped anywhere in the child — and the Desktop launched
	// from its install location at the stable name
	probeLog := readLog(t, os.Getenv("FAKE_PROBE_LOG"))
	probeCalls := argLines(probeLog)
	if got, want := len(probeCalls), 1; got != want {
		t.Fatalf("the gate is pre-checked once per returning act, got %d calls: %v", got, probeCalls)
	}
	if !strings.HasPrefix(probeCalls[0], "ARGS "+stableName+" ") {
		t.Fatalf("the pre-check must ride the stable-name entry, got %q", probeCalls[0])
	}
	if strings.Contains(probeLog, testToken) {
		t.Fatalf("nothing token-shaped rides the pre-check's child, got:\n%s", probeLog)
	}
	launches := awaitDesktopArgv(t)
	if got, want := len(launches), 1; got != want {
		t.Fatalf("the Desktop launches once, got %d: %v", got, launches)
	}
	artifact := filepath.Join(theAppHomeOn(runtime.GOOS, os.Getenv("HOME")), theBuildName("0.22.0", runtime.GOOS))
	if got, want := launches[0], "ARGS "+artifact+" --connect "+stableName; got != want {
		t.Fatalf("the Desktop is launched from its install location, pointed at the stable name, got %q, want %q", got, want)
	}
}

// TestTheReturningActsDegradedHandoverSpeaksInTheTerminal pins #54's
// degraded-path laws where the fast path has no wizard to hold open
// (#55): a returning act that degrades — the agent on the VM out of
// date, the machine unreachable, the app that will not open — is never
// silence. The fact renders in the family's one spelling with the
// terminal Entry offered as the way in, through the CLI's one funnel
// (the couplet every refusal in the family renders through, and the
// ordinary error exit it carries), nothing launches, and the browser
// never opens: a degraded return is a terminal answer.
func TestTheReturningActsDegradedHandoverSpeaksInTheTerminal(t *testing.T) {
	for name, degrade := range map[string]struct {
		stage func(t *testing.T)
		fact  string
	}{
		"the agent out of date": {
			stage: func(t *testing.T) {
				t.Setenv("FAKE_PROBE_ANSWER", "hermes-agent v0.23.4 (a428f5344f77)\n  --ssh-session-token-file PATH\n  --ssh-owner-nonce NONCE\n")
			},
			fact: "The agent on your VM is missing or out of date.",
		},
		"the machine unreachable": {
			stage: func(t *testing.T) {
				t.Setenv("FAKE_PROBE_EXIT", "1")
			},
			fact: "zert couldn't reach your VM to check on its agent.",
		},
		"the app would not open": {
			stage: func(t *testing.T) {
				preInstallABrokenBuild(t)
			},
			fact: "zert couldn't open the agent's app.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			withNoColor(t, true)
			_, _ = setTheLaptopUp(t)
			wipeTheStubLogs(t)
			degrade.stage(t)

			err := theReturningAct(t, io.Discard)
			if err == nil {
				t.Fatalf("%s must not pass silently — the fact must render", name)
			}
			if got, want := errCouplet(err), degrade.fact+"\n  "+setupEntryWay; got != want {
				t.Fatalf("%s renders through the family's one funnel:\ngot:\n%s\nwant:\n%s", name, got, want)
			}
			assertNothingLaunched(t, "a degraded return never starts the agent's app")
			if _, err := os.Stat(os.Getenv("FAKE_OPENER_LOG")); err == nil {
				t.Fatalf("a degraded return is a terminal answer — the browser must not open:\n%s", readLog(t, os.Getenv("FAKE_OPENER_LOG")))
			}
		})
	}
}

// theSetupMarkers are the moments of last change of every step's own
// persistence — the stored account, this laptop's keypair (both
// halves), the stable-name entry, the installed Desktop — the reading
// half for the resume pin: a step redone moves its moment, a step
// skipped cannot.
func theSetupMarkers(t *testing.T) map[string]time.Time {
	t.Helper()
	home := os.Getenv("HOME")
	xdg := os.Getenv("XDG_CONFIG_HOME")
	paths := map[string]string{
		"the stored account":       filepath.Join(xdg, "zert", "credentials"),
		"this laptop's key":        filepath.Join(xdg, "zert", setupKeyFile),
		"this laptop's public key": filepath.Join(xdg, "zert", setupKeyPub),
		"the stable-name entry":    filepath.Join(home, ".ssh", "config"),
		"the installed Desktop":    filepath.Join(theAppHomeOn(runtime.GOOS, home), theBuildName("0.22.0", runtime.GOOS)),
	}
	moments := map[string]time.Time{}
	for what, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("%s must exist before the resume: %v", what, err)
		}
		moments[what] = info.ModTime()
	}
	return moments
}

// theMarkersHeld pins that no marker moved: every finished step stayed
// done, untouched, through the act that resumed.
func theMarkersHeld(t *testing.T, before map[string]time.Time) {
	t.Helper()
	after := theSetupMarkers(t)
	for what, was := range before {
		if !after[what].Equal(was) {
			t.Fatalf("%s was redone — its moment moved from %v to %v", what, was, after[what])
		}
	}
}

// TestAnAbandonedActResumesWithoutRedoingAFinishedStep pins the
// resumability the fast path rides (#55, #47's story 34): an act
// abandoned with every step's persistence standing — the chain done,
// the handover degraded, the Customer walked away — resumes as the
// returning act and finishes without redoing one finished step. Each
// step's own marker proves it: the account's credentials, this
// laptop's keypair, the stable-name entry, and the installed Desktop
// keep their moments of last change; the login engine is never driven;
// nothing is registered again; and the act still ends at the agent
// window.
func TestAnAbandonedActResumesWithoutRedoingAFinishedStep(t *testing.T) {
	withNoColor(t, true)
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t)
	// act one: the whole chain runs, the handover degrades — the agent
	// answers out of date — and the Customer abandons the open flow
	t.Setenv("FAKE_PROBE_ANSWER", "hermes-agent v0.23.4 (a428f5344f77)\n  --ssh-session-token-file PATH\n  --ssh-owner-nonce NONCE\n")
	// the abandoned act: its wizard serves on until the test's cleanup
	// cancels it — the Customer walked away, no one drives it again
	_ = runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	submitForm(t, pageURL, "/authenticate", theCustomerPair())
	if refused := submitForm(t, pageURL, "/ready", nil); !strings.Contains(refused, "The agent on your VM is missing or out of date.") {
		t.Fatalf("act one must abandon at a degraded handover, got:\n%s", refused)
	}
	// every step's persistence stands; the account holds this laptop's key
	fs.pubkey = strptr(theStoredPubKeyLine(t))
	before := theSetupMarkers(t)
	if posts := fs.keyPosts(); len(posts) != 1 {
		t.Fatalf("act one must have registered once, got %q", posts)
	}

	// act two: the machine answers the pin; the returning act resumes
	// and finishes without redoing a finished step
	t.Setenv("FAKE_PROBE_ANSWER", thePinnedAgentAnswer)
	wipeTheStubLogs(t)
	time.Sleep(10 * time.Millisecond) // a redo would move the moments; a skip cannot
	var stderr lockedBuffer
	if err := theReturningAct(t, &stderr); err != nil {
		t.Fatalf("the resumed act must finish, got %v", err)
	}
	if got, want := stderr.String(), "The agent's app is opening — its window is the end of Setup.\n"; got != want {
		t.Fatalf("the resumed act's terminal line = %q, want %q", got, want)
	}
	theMarkersHeld(t, before)
	if posts := fs.keyPosts(); len(posts) != 1 {
		t.Fatalf("a resumed act must not register again, got %q", posts)
	}
	if _, err := os.Stat(os.Getenv("FAKE_LOGIN_LOG")); err == nil {
		t.Fatalf("a resumed act must never re-drive the login engine:\n%s", readLog(t, os.Getenv("FAKE_LOGIN_LOG")))
	}
	if _, err := os.Stat(os.Getenv("FAKE_OPENER_LOG")); err == nil {
		t.Fatalf("a resumed act opens no wizard — the browser is never asked:\n%s", readLog(t, os.Getenv("FAKE_OPENER_LOG")))
	}
	probeCalls := argLines(readLog(t, os.Getenv("FAKE_PROBE_LOG")))
	if got, want := len(probeCalls), 1; got != want {
		t.Fatalf("the resumed act pre-checks the gate once, got %d calls: %v", got, probeCalls)
	}
	launches := awaitDesktopArgv(t)
	if got, want := len(launches), 1; got != want {
		t.Fatalf("the resumed act launches the Desktop once, got %d: %v", got, launches)
	}
}

// TestTheWholeFlowRunTwiceLeavesExactlyOneOfEverything pins the
// idempotency through the flow's own seam (#55, #47's story 35): the
// whole act run twice against the same fakes — act one the wizard on a
// fresh laptop, the real download and all; act two the returning act
// the laptop now is — leaves the same account, the same key, exactly
// one managed ssh block, one registered key line heard by the account,
// and one installed Desktop. Repetition is safe, and it still ends at
// the agent window both times.
func TestTheWholeFlowRunTwiceLeavesExactlyOneOfEverything(t *testing.T) {
	withNoColor(t, true)
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	requests, _ := stubBuildHost(t, serveTheBuild)
	// act one: the whole flow on a fresh laptop, the real download and all
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	if body := submitForm(t, pageURL, "/authenticate", theCustomerPair()); !strings.Contains(body, "Logged in as pat@example.com.") {
		t.Fatalf("act one must land on the logged-in page, got:\n%s", body)
	}
	if ask := submitForm(t, pageURL, "/ready", nil); !strings.Contains(ask, "Install the app") {
		t.Fatalf("act one must reach the install offer, got:\n%s", ask)
	}
	if got := submitForm(t, pageURL, "/desktop", nil); !strings.Contains(got, "The agent's app is opening") {
		t.Fatalf("act one must end at the handover, got:\n%s", got)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("act one must finish the flow, got %v", err)
	}
	awaitDesktopArgv(t) // the launch's one write lands inside act one
	// what act one left, spelled: the account, this laptop's key
	line := theStoredPubKeyLine(t)
	account, err := loadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	fs.pubkey = strptr(line) // the account now holds this laptop's key

	// act two: the same act, the returning act the laptop now is
	wipeTheStubLogs(t)
	if err := theReturningAct(t, io.Discard); err != nil {
		t.Fatalf("the second act must complete, got %v", err)
	}
	awaitDesktopArgv(t) // returning ends at the agent window again

	// exactly one of everything, and it is all act one's
	if got, want := theSSHConfig(t), wantEntryBlock(t); got != want {
		t.Fatalf("two runs leave exactly the one current block:\ngot:\n%s\nwant:\n%s", got, want)
	}
	oneManagedBlock(t, theSSHConfig(t), "the whole flow twice")
	if posts := fs.keyPosts(); len(posts) != 1 || posts[0] != line {
		t.Fatalf("the account must have heard this laptop's key exactly once, got %q", posts)
	}
	if got := theStoredPubKeyLine(t); got != line {
		t.Fatalf("the same key: the stored line changed, got %q, want %q", got, line)
	}
	again, err := loadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if *again != *account {
		t.Fatalf("the same account, got %+v, want %+v", *again, *account)
	}
	entries, err := os.ReadDir(theAppHomeOn(runtime.GOOS, os.Getenv("HOME")))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{theBuildName("0.22.0", runtime.GOOS)}; !reflect.DeepEqual(names, want) {
		t.Fatalf("one Desktop on the computer, got %v", names)
	}
	if got := requests(); len(got) != 1 {
		t.Fatalf("the build is downloaded once, never again, got %v", got)
	}
}

// TestBareZertOnASetUpLaptopIsTheSameAct pins the dispatcher's half of
// the fast path (#55/#47: one act, two spellings): bare interactive
// `zert` on a laptop already set up is the returning act itself — the
// same handover, the same closing line on the terminal, the same
// launch at the stable name — not a wizard, not a usage answer.
func TestBareZertOnASetUpLaptopIsTheSameAct(t *testing.T) {
	fakeTTY(t)
	withNoColor(t, true)
	_, _ = setTheLaptopUp(t)
	wipeTheStubLogs(t)

	// the bare spelling goes through the dispatcher's own entry, whose
	// terminal is os.Stderr — the reading half every hardwired-stream
	// test uses. A laptop that wrongly opened the wizard instead never
	// finishes here; the bounded wait turns that into the failure.
	var err error
	out := captureStderr(t, func() {
		errCh := make(chan error, 1)
		go func() { errCh <- bareZert() }()
		select {
		case e := <-errCh:
			err = e
		case <-time.After(10 * time.Second):
			err = errors.New("the bare spelling never completed — the wizard opened instead of the handover")
		}
	})
	if err != nil {
		t.Fatalf("bare zert on a set-up laptop is the same act and must complete, got %v", err)
	}
	if got, want := out, "The agent's app is opening — its window is the end of Setup.\n"; got != want {
		t.Fatalf("the bare spelling's terminal line = %q, want %q", got, want)
	}
	if _, err := os.Stat(os.Getenv("FAKE_OPENER_LOG")); err == nil {
		t.Fatalf("the bare spelling must not open the wizard:\n%s", readLog(t, os.Getenv("FAKE_OPENER_LOG")))
	}
	launches := awaitDesktopArgv(t)
	artifact := filepath.Join(theAppHomeOn(runtime.GOOS, os.Getenv("HOME")), theBuildName("0.22.0", runtime.GOOS))
	if got, want := launches[0], "ARGS "+artifact+" --connect "+stableName; got != want {
		t.Fatalf("the bare spelling launches the Desktop at the stable name, got %q, want %q", got, want)
	}
}

// TestALaptopShortAnyLegStillGetsTheWizard pins the fast path's
// negative space (#55): the fast path is the conjunction of every
// step's own persistence, so a laptop short any one leg — no account
// stored, the account holding another laptop's key, a stale managed
// entry, a missing Desktop — opens the wizard exactly as a laptop that
// was never set up does. Each subtest's laptop is genuinely set up
// first, then one leg breaks, so every leg is load-bearing. (The pin
// is mutation-verified: dissolving the check, or any one leg of it,
// fails the matching subtest — the browser is never asked.)
func TestALaptopShortAnyLegStillGetsTheWizard(t *testing.T) {
	for name, breakTheLeg := range map[string]func(t *testing.T, fs *fakeServer){
		"no account stored": func(t *testing.T, _ *fakeServer) {
			if err := deleteCredentials(); err != nil {
				t.Fatal(err)
			}
		},
		"another laptop's key registered": func(t *testing.T, fs *fakeServer) {
			fs.pubkey = strptr("ssh-ed25519 AAAATheOldLaptopsKey old-laptop")
		},
		"the managed entry went stale": func(t *testing.T, _ *fakeServer) {
			staleTheManagedEntry(t)
		},
		"the agent's app is missing": func(t *testing.T, _ *fakeServer) {
			artifact := filepath.Join(theAppHomeOn(runtime.GOOS, os.Getenv("HOME")), theBuildName("0.22.0", runtime.GOOS))
			if err := os.Remove(artifact); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			openerLog, fs := setTheLaptopUp(t)
			breakTheLeg(t, fs)
			runWizard(t, io.Discard)
			openerArg(t, openerLog, 2) // the browser is asked: the wizard, exactly as today
		})
	}
}
