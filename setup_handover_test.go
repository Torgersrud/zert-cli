package main

// The handover step's suite (#54, spec #47/ADR-0007): the flow's done
// state — the gate pre-checked once through the stable-name entry, the
// Desktop launched at the stable name, the act ended with the agent
// window open. The same seam as every step's: the loopback page
// server, driven the way the pages drive it, with the gate's ssh and
// the Desktop itself as stub executables that record their argv (the
// fake-ssh family's shape) and the build served by the test HTTP
// server. Observables only — the words a page renders, the argv the
// stubs recorded, whether the flow finished — never the wizard's
// internals.

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// thePinnedAgentAnswer is what a VM serving the tested pair's pinned
// agent answers the probe: the version the pin names and both serve
// flags the Desktop's connect gate requires — the fake's own
// statement of the pair, from the server template's own record, not a
// read of the wizard's pins.
const thePinnedAgentAnswer = "hermes-agent v0.23.5 (a428f5344f77)\n" +
	"  --ssh-session-token-file PATH\n" +
	"  --ssh-owner-nonce NONCE\n"

// probeSSHScript is the ssh the gate pre-check rides: the fake-ssh
// family's shape at the sshPath seam — argv and the tunnel-token
// environment recorded, the probe's answer spoken on stdout from
// $FAKE_PROBE_ANSWER, the exit from $FAKE_PROBE_EXIT. The shared env
// builder points the seam here with the pinned agent's own answer, so
// every composed drive that ends at the handover flows through a
// healthy VM; a test flips the pair to word the degraded paths.
const probeSSHScript = `#!/bin/sh
printf '%s\n' "ARGS $*" >> "$FAKE_PROBE_LOG"
printf '%s\n' "TOKEN $ZERT_TUNNEL_TOKEN" >> "$FAKE_PROBE_LOG"
printf '%s\n' "$FAKE_PROBE_ANSWER"
exit "${FAKE_PROBE_EXIT:-0}"
`

// desktopStubScript is the agent's app as the suite runs it: a stub
// executable — the fake-ssh family's shape — sitting at the build's
// own install location, recording the argv it was launched with (its
// own path included, so the launch pin reads where the real build
// would sit and what it was handed).
const desktopStubScript = `#!/bin/sh
printf '%s\n' "ARGS $0 $*" >> "${FAKE_DESKTOP_LOG:?}"
`

// preInstallABrokenBuild fakes the laptop whose pinned build is
// present at the install location but will not run — bytes the OS
// cannot start, without the mode to try: the shape a broken download
// or a damaged disk leaves. The handover's launch is the step that
// finds it.
func preInstallABrokenBuild(t *testing.T) {
	t.Helper()
	dir := theAppHomeOn(runtime.GOOS, os.Getenv("HOME"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := theBuildName("0.22.0", runtime.GOOS)
	if err := os.WriteFile(filepath.Join(dir, name), []byte("not a program"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// awaitDesktopArgv waits, bounded, for the agent's app's stub to have
// recorded its argv — the launch's child is async to the page that
// handed it over — and returns the recorded argv lines.
func awaitDesktopArgv(t *testing.T) []string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(os.Getenv("FAKE_DESKTOP_LOG")); err == nil {
			if lines := argLines(string(b)); len(lines) > 0 {
				return lines
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the agent's app was never launched")
	return nil
}

// assertNothingLaunched pins the negative half of the launch law: a
// degraded handover never starts the agent's app. The stub creates its
// log on its first run, so a missing log means no child was ever
// started — the fake-ssh family's own shape (assertNoSSHSpawned).
func assertNothingLaunched(t *testing.T, why string) {
	t.Helper()
	if _, err := os.Stat(os.Getenv("FAKE_DESKTOP_LOG")); err == nil {
		t.Fatalf("%s:\n%s", why, readLog(t, os.Getenv("FAKE_DESKTOP_LOG")))
	}
}

// TestTheHandoverPrechecksTheGateOnceThenLaunchesTheDesktopAtTheStableName
// pins the done state's happy path (#54, #47's stories 20–21): before
// the launch the gate is pre-checked exactly once, through the
// stable-name entry — the destination is the one word the ssh
// configuration carries, never a raw id, and the probe is the
// Desktop's own connect gate, the agent's version answer and its
// serve answer — and the Desktop is then launched exactly once, from
// its own install location, pointed at the same stable name, with
// nothing token-shaped anywhere in the probe's or the Desktop's argv
// or environment. The flow ends with the launch: the agent window is
// the done state.
func TestTheHandoverPrechecksTheGateOnceThenLaunchesTheDesktopAtTheStableName(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	requests, _ := stubBuildHost(t, serveTheBuild)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	submitForm(t, pageURL, "/authenticate", theCustomerPair())
	ask := submitForm(t, pageURL, "/ready", nil) // the ensure step's landed button carries the flow to the install offer
	if !strings.Contains(ask, "Install the app") {
		t.Fatalf("the drive must reach the install offer, got:\n%s", ask)
	}
	closing := submitForm(t, pageURL, "/desktop", nil)
	if !strings.Contains(closing, "The agent's app is opening") {
		t.Fatalf("a finished install must hand the flow to the agent's app, got:\n%s", closing)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the launch must end the flow, got %v", err)
	}

	// the pre-check: once, through the stable name, the Desktop's own
	// gate probes, no id, no token
	probeLog := readLog(t, os.Getenv("FAKE_PROBE_LOG"))
	probeCalls := argLines(probeLog)
	if got, want := len(probeCalls), 1; got != want {
		t.Fatalf("the gate is pre-checked once per handover, got %d calls: %v", got, probeCalls)
	}
	if !strings.HasPrefix(probeCalls[0], "ARGS "+stableName+" ") {
		t.Fatalf("the pre-check must ride the stable-name entry — the destination is the stable name, got %q", probeCalls[0])
	}
	for _, want := range []string{"--version", "serve --help"} {
		if !strings.Contains(probeCalls[0], want) {
			t.Fatalf("the pre-check is the Desktop's own connect gate — the probe must ask %s, got %q", want, probeCalls[0])
		}
	}
	if strings.Contains(probeCalls[0], "vm123") {
		t.Fatalf("no raw id rides the pre-check: %q", probeCalls[0])
	}
	for _, line := range strings.Split(probeLog, "\n") {
		if strings.Contains(line, testToken) {
			t.Fatalf("nothing token-shaped rides the pre-check's child, not argv, not the environment, got %q", line)
		}
	}

	// the launch: the installed build itself, pointed at the stable
	// name. The argv is the test's own statement of the seam's shape —
	// the artifact at its install location, the target flag, the
	// stable name — and the two laws hold whichever shape is right:
	// the stable name is the target, and no token rides the argv.
	launches := awaitDesktopArgv(t)
	if got, want := len(launches), 1; got != want {
		t.Fatalf("the Desktop launches once, got %d: %v", got, launches)
	}
	artifact := filepath.Join(theAppHomeOn(runtime.GOOS, os.Getenv("HOME")), theBuildName("0.22.0", runtime.GOOS))
	if got, want := launches[0], "ARGS "+artifact+" --connect "+stableName; got != want {
		t.Fatalf("the Desktop is launched from its install location, pointed at the stable name, got %q, want %q", got, want)
	}
	if got := requests(); len(got) != 1 {
		t.Fatalf("the install asked the build host exactly once, got %v", got)
	}
}

// TestTheDoneStateIsTheAgentWindowNoCompletionScreen pins the done
// state's shape (#54, #47's story 21): the act's last page is the one
// closing line that points at the agent's window — no completion
// screen, no leftover step to press, no placeholder tail — and the
// wizard ends while the window opens.
func TestTheDoneStateIsTheAgentWindowNoCompletionScreen(t *testing.T) {
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	submitForm(t, pageURL, "/continue", nil)

	closing := submitForm(t, pageURL, "/ready", nil)
	if !strings.Contains(closing, "The agent's app is opening — its window is the end of Setup. You can close this page.") {
		t.Fatalf("the act's last page points at the agent's window, got:\n%s", closing)
	}
	for _, banned := range []string{"<form", "<button", "That's as far as this version", "omplete"} {
		if strings.Contains(closing, banned) {
			t.Fatalf("the done state is the agent window itself — no completion screen, no leftover step, but %q renders in\n%s", banned, closing)
		}
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the wizard ends with the launch, got %v", err)
	}
}

// TestAnAgentMissingOrOutOfDateIsSaidBeforeTheDesktopCanFail pins the
// pre-check's whole point (#54, #47's story 26): a VM whose agent is
// missing or out of date is said in the family's plain words before
// the Desktop can fail cryptically — the fact, the terminal Entry,
// the retry — the Desktop is never launched, the flow stays open, and
// the retry, once the agent answers the pin, finishes the act.
func TestAnAgentMissingOrOutOfDateIsSaidBeforeTheDesktopCanFail(t *testing.T) {
	for name, answer := range map[string]string{
		"no agent at all":                  "",
		"an out-of-date agent":             "hermes-agent v0.23.4 (a428f5344f777ccafe389c79d5b09384abef1437)\n  --ssh-session-token-file PATH\n  --ssh-owner-nonce NONCE\n",
		"an agent without the serve flags": "hermes-agent v0.23.5 (a428f5344f777ccafe389c79d5b09384abef1437)\n",
	} {
		t.Run(name, func(t *testing.T) {
			openerLog, _, fs := fakeSetupEnvWithDoor(t)
			preInstallThePinnedBuild(t)
			if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
				t.Fatal(err)
			}
			t.Setenv("FAKE_PROBE_ANSWER", answer)
			done := runWizard(t, io.Discard)
			pageURL := openerArg(t, openerLog, 1)
			submitForm(t, pageURL, "/continue", nil)

			refused := submitForm(t, pageURL, "/ready", nil)
			for _, want := range []string{
				"The agent on your VM is missing or out of date.",
				"You can still get in from the terminal: zert vm.",
				`<form method="post" action="/ready">`,
				"<button type=\"submit\">Try again</button>",
			} {
				if !strings.Contains(refused, want) {
					t.Fatalf("%s must be said before the Desktop can fail — the page must carry %q, got:\n%s", name, want, refused)
				}
			}
			assertNothingLaunched(t, "a refused gate never launches the Desktop")
			select {
			case err := <-done:
				t.Fatalf("a refused gate must keep the flow open, got %v", err)
			case <-time.After(300 * time.Millisecond):
			}

			// the retry: the agent answers the pin, the pre-check asks
			// again, and the act finishes
			t.Setenv("FAKE_PROBE_ANSWER", thePinnedAgentAnswer)
			if retry := submitForm(t, pageURL, "/ready", nil); !strings.Contains(retry, "The agent's app is opening") {
				t.Fatalf("the retry must finish the act once the agent answers the pin, got:\n%s", retry)
			}
			if err := awaitDone(t, done); err != nil {
				t.Fatalf("the retried handover must end the flow, got %v", err)
			}
			if got := len(argLines(readLog(t, os.Getenv("FAKE_PROBE_LOG")))); got != 2 {
				t.Fatalf("each attempt pre-checks once — two attempts, two probes, got %d", got)
			}
		})
	}
}

// TestAnUnreachableVMIsNeverSilenceAndOffersTheTerminalEntry pins the
// unreachable half of the no-silence law (#54/#47, ADR-0007): a
// machine the pre-check cannot reach is said plainly — as the
// machine, never as a broken agent, for an unreachable machine has
// refused nothing — with the terminal Entry and the retry, nothing
// launched, the flow open; the retry, once the machine answers,
// finishes the act.
func TestAnUnreachableVMIsNeverSilenceAndOffersTheTerminalEntry(t *testing.T) {
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_PROBE_EXIT", "1")
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	submitForm(t, pageURL, "/continue", nil)

	unreachable := submitForm(t, pageURL, "/ready", nil)
	for _, want := range []string{
		"zert couldn't reach your VM to check on its agent.",
		"You can still get in from the terminal: zert vm.",
		"<button type=\"submit\">Try again</button>",
	} {
		if !strings.Contains(unreachable, want) {
			t.Fatalf("an unreachable machine is said with the way in — the page must carry %q, got:\n%s", want, unreachable)
		}
	}
	if strings.Contains(unreachable, "missing or out of date") {
		t.Fatalf("an unreachable machine has refused nothing — the gate's fact must not render, got:\n%s", unreachable)
	}
	assertNothingLaunched(t, "an unreachable machine never launches the Desktop")
	select {
	case err := <-done:
		t.Fatalf("an unreachable machine must keep the flow open, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	t.Setenv("FAKE_PROBE_EXIT", "0")
	if retry := submitForm(t, pageURL, "/ready", nil); !strings.Contains(retry, "The agent's app is opening") {
		t.Fatalf("the retry must finish the act once the machine answers, got:\n%s", retry)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the retried handover must end the flow, got %v", err)
	}
}

// TestADesktopThatWillNotOpenIsSaidAndTheReinstallFixesIt pins the
// launch's degraded path (#54/#47, ADR-0007): a Desktop that is broken
// at launch — the gate passed, the machine is fine, the app will not
// open — is said plainly with the terminal Entry and the retry, and
// the retry rides the install step, which owns putting the app on the
// computer: a fresh install replaces the broken one and the act
// finishes.
func TestADesktopThatWillNotOpenIsSaidAndTheReinstallFixesIt(t *testing.T) {
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	requests, _ := stubBuildHost(t, serveTheBuild)
	preInstallABrokenBuild(t)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	submitForm(t, pageURL, "/continue", nil)

	broken := submitForm(t, pageURL, "/ready", nil)
	for _, want := range []string{
		"zert couldn't open the agent's app.",
		"You can still get in from the terminal: zert vm.",
		`<form method="post" action="/desktop">`,
		"<button type=\"submit\">Try again</button>",
	} {
		if !strings.Contains(broken, want) {
			t.Fatalf("a Desktop that will not open is said with the way in — the page must carry %q, got:\n%s", want, broken)
		}
	}
	assertNothingLaunched(t, "a Desktop that will not open was not launched")
	select {
	case err := <-done:
		t.Fatalf("a Desktop that will not open must keep the flow open, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	retry := submitForm(t, pageURL, "/desktop", nil) // the retry rides the install step
	if !strings.Contains(retry, "The agent's app is opening") {
		t.Fatalf("the reinstalled Desktop must finish the act, got:\n%s", retry)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the reinstalled Desktop must end the flow, got %v", err)
	}
	if got, want := len(requests()), 1; got != want {
		t.Fatalf("the retry re-installs the app once, got %d asks", got)
	}
}
