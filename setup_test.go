package main

// The Setup flow's own suite (#49, the tracer bullet of the one-act
// spec #47): every test drives the flow over its one seam — the
// loopback page server the browser talks to — exactly the way the
// pages drive it. The fakes follow the repo's existing vocabulary: the
// system opener and the login engine are stub executables that record
// their argv and stdin (the fake-ssh family), the door the key step
// speaks to in-process is the shared fakeServer (#50), and the
// laptop's filesystem is temp HOME/XDG dirs (the credentials suite's
// pattern). What a test may observe is what the browser and the
// terminal observe: the words a page renders, the files that exist
// afterwards, the argv and stdin a fake child recorded, the key lines
// the fake door heard, and whether the flow finished — never wizard
// internals.

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// loginEngineScript is the fake login engine: it records the argv it
// was spawned with and the credential pair that arrived on its stdin
// (never argv), prints the outcome word the real engine prints
// ($FAKE_LOGIN_WORD, `ok` by default) and exits with the matching
// status ($FAKE_LOGIN_EXIT) — and on `ok` it models the engine's
// persist-on-ok contract, storing the pair's email under a token the
// way `zert login --stdin` stores it, which is what makes an abandoned
// wizard resume past the step. $FAKE_LOGIN_CORRUPT models the store
// that went unreadable as the engine finished: the ok that lands on a
// credentials file no reader can parse — the mid-act credential
// trouble the key step must answer with a page, never a dead tab.
const loginEngineScript = `#!/bin/sh
printf '%s\n' "ARGS $*" >> "$FAKE_LOGIN_LOG"
IFS= read -r email
IFS= read -r password
printf 'EMAIL %s\n' "$email" >> "$FAKE_LOGIN_LOG"
printf 'PASSWORD %s\n' "$password" >> "$FAKE_LOGIN_LOG"
word="${FAKE_LOGIN_WORD:-ok}"
printf '%s\n' "$word"
if [ "$word" = ok ] && [ -z "${FAKE_LOGIN_CORRUPT:-}" ]; then
	mkdir -p "${XDG_CONFIG_HOME:?}/zert"
	printf 'host = %s\nemail = %s\ntoken = %s\n' "${ZERT_HOST:-https://demo.zert.no}" "$email" "${FAKE_LOGIN_TOKEN:-tok-setup}" > "${XDG_CONFIG_HOME:?}/zert/credentials"
fi
if [ "$word" = ok ] && [ -n "${FAKE_LOGIN_CORRUPT:-}" ]; then
	mkdir -p "${XDG_CONFIG_HOME:?}/zert"
	printf 'not a credentials file at all\n' > "${XDG_CONFIG_HOME:?}/zert/credentials"
fi
exit "${FAKE_LOGIN_EXIT:-0}"
`

// fakeStubExec installs a stub executable — the fake-ssh shape: a
// /bin/sh script at a temp path a seam points at — and returns its
// path.
func fakeStubExec(t *testing.T, name, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	return path
}

// fakeSetupEnv fakes the laptop the flow runs on: temp HOME/XDG (the
// credentials suite's pattern), the stub opener, and the stub login
// engine at the wizard's own-binary seam. It returns the two logs the
// stubs append to, the reading halves for the argv and stdin pins.
func fakeSetupEnv(t *testing.T) (openerLog, loginLog string) {
	t.Helper()
	openerLog, loginLog, _ = fakeSetupEnvWithDoor(t)
	return openerLog, loginLog
}

// asyncChildLogDir is a temp dir for a log an unwaited child appends
// to. The Desktop's launch does not wait — the app outlives the act
// (#54's law) — so the stub's one write can land while the test's
// cleanup is already removing the tree: an append recreates its log
// file mid-removal, the shape behind the suite's occasional
// "unlinkat: directory not empty" on full-suite runs (the unwaited
// child is the Desktop's stub alone; every other stub child — the
// opener, the login engine, the probe's ssh — is waited). The removal
// retries, bounded: the child's writes are done in milliseconds, and
// the retry turns the race into a beat of patience instead of a
// flaked test.
func asyncChildLogDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "zert-unwaited-child-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for attempt := 0; ; attempt++ {
			err := os.RemoveAll(dir)
			if err == nil {
				return
			}
			if attempt >= 100 { // ~2s of 20ms beats, then the leak is said, not hidden
				t.Errorf("the unwaited child's log dir %s never settled: %v", dir, err)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	return dir
}

// fakeSetupEnvWithDoor is fakeSetupEnv plus the fake door the key step
// speaks to in-process (#50): newFakeServer serves the account the
// step reads (/v1/me) and the key-register engine's endpoint
// (/v1/me/key), and $ZERT_HOST — the host chain's second link, which
// the login engine owns — points the stored credentials at it, so the
// whole flow rides the same chain the real one does. The handover's
// two children (#54) are faked here too, so every composed drive that
// ends at the flow's end flows through them: the gate pre-check's ssh
// (the handover suite's answering stub, at the sshPath seam) and the
// agent's app itself (the argv log the installed stub records).
func fakeSetupEnvWithDoor(t *testing.T) (openerLog, loginLog string, fs *fakeServer) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	openerLog = filepath.Join(t.TempDir(), "opener.log")
	t.Setenv("FAKE_OPENER_LOG", openerLog)
	t.Cleanup(func() { setupOpener = defaultOpener() })
	setupOpener = fakeStubExec(t, "fake-opener", "#!/bin/sh\n"+
		"printf '%s\\n' \"ARGS $*\" >> \"$FAKE_OPENER_LOG\"\n")
	loginLog = filepath.Join(t.TempDir(), "login.log")
	t.Setenv("FAKE_LOGIN_LOG", loginLog)
	selfBinPath := fakeStubExec(t, "fake-login", loginEngineScript)
	t.Cleanup(func() { selfBin = func() (string, error) { return os.Executable() } })
	selfBin = func() (string, error) { return selfBinPath, nil }
	t.Setenv("FAKE_PROBE_LOG", filepath.Join(t.TempDir(), "probe.log"))
	t.Setenv("FAKE_PROBE_ANSWER", thePinnedAgentAnswer)
	probePath := fakeStubExec(t, "fake-probe-ssh", probeSSHScript)
	t.Cleanup(func() { sshPath = "ssh" })
	sshPath = probePath
	t.Setenv("FAKE_DESKTOP_LOG", filepath.Join(asyncChildLogDir(t), "desktop.log"))
	fs = newFakeServer(t)
	t.Setenv("ZERT_HOST", fs.URL)
	return openerLog, loginLog, fs
}

// runWizard runs the flow's runner with a context the test owns — the
// cleanup cancels it, so a test that never finishes the flow leaks no
// server — and returns the channel setupRun's exit arrives on.
func runWizard(t *testing.T, stderr io.Writer) <-chan error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	errCh := make(chan error, 1)
	go func() { errCh <- setupRun(ctx, nil, stderr) }()
	return errCh
}

// openerArg waits, bounded, for the opener's nth ask — the browser is
// opened within seconds, or the flow failed and the test fails instead
// of hanging — and returns the address it was asked to open.
func openerArg(t *testing.T, openerLog string, n int) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(openerLog); err == nil {
			asks := argLines(string(b))
			if len(asks) >= n {
				return strings.TrimPrefix(asks[n-1], "ARGS ")
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the system browser was never asked to open the Setup page (ask %d)", n)
	return ""
}

// awaitDone waits, bounded, for the flow to finish and returns
// setupRun's error.
func awaitDone(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("the Setup flow never finished")
		return nil
	}
}

// lockedBuffer is an io.Writer the test can read while the flow's
// goroutine writes — the reading half for the one terminal line Setup
// prints.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (w *lockedBuffer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *lockedBuffer) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// awaitNote waits, bounded, for the terminal's one line.
func awaitNote(t *testing.T, stderr *lockedBuffer) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if s := stderr.String(); s != "" {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the terminal note never printed")
	return ""
}

// fetchPage drives the flow's seam the way the browser's address bar
// does.
func fetchPage(t *testing.T, pageURL string) string {
	t.Helper()
	resp, err := http.Get(pageURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the page at %s answered %d", pageURL, resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// submitForm drives the seam the way the page's form does: the values
// in a POST body over loopback — never in a URL.
func submitForm(t *testing.T, pageURL, path string, form url.Values) string {
	t.Helper()
	formURL := strings.TrimSuffix(pageURL, "/") + path
	resp, err := http.PostForm(formURL, form)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the form at %s answered %d", formURL, resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// theCustomerPair is the credential pair the suite submits — the
// values the stdin and argv pins look for.
func theCustomerPair() url.Values {
	return url.Values{"email": {"pat@example.com"}, "password": {"hunter2-secret"}}
}

// TestSetupOpensTheBrowserOnLoopbackAndSaysTheTerminalCanClose pins
// the flow's first promise (#49): the pages bind loopback alone, the
// system browser is asked to open their address exactly once and
// within seconds, and the terminal's one line says it can be closed —
// the family's words, nothing else.
func TestSetupOpensTheBrowserOnLoopbackAndSaysTheTerminalCanClose(t *testing.T) {
	withNoColor(t, true)
	openerLog, _ := fakeSetupEnv(t)
	var stderr lockedBuffer
	runWizard(t, &stderr)

	// the opener log may lag the ask by a poll cycle — wait for it
	pageURL := openerArg(t, openerLog, 1)
	u, err := url.Parse(pageURL)
	if err != nil {
		t.Fatalf("the opener's address does not parse: %v", err)
	}
	if ip := net.ParseIP(u.Hostname()); ip == nil || !ip.IsLoopback() {
		t.Fatalf("the pages must bind loopback alone, got %q", u.Hostname())
	}
	if got, want := awaitNote(t, &stderr), "Setup has opened in your browser — you can close this window.\n"; got != want {
		t.Fatalf("the terminal note = %q, want %q", got, want)
	}
	if asks := argLines(readLog(t, openerLog)); len(asks) != 1 {
		t.Fatalf("the browser is asked once, got %d asks: %v", len(asks), asks)
	}
}

// TestTheAskSitsInTheBrowserNotTheTerminal pins where credentials are
// asked (#49/#47): the front page carries the email-and-password form
// — the family's words, a plain sentence, the pair posted to the
// flow's own server — and the terminal stays silent apart from the
// note that it can be closed.
func TestTheAskSitsInTheBrowserNotTheTerminal(t *testing.T) {
	withNoColor(t, true)
	openerLog, _ := fakeSetupEnv(t)
	var stderr lockedBuffer
	runWizard(t, &stderr)
	pageURL := openerArg(t, openerLog, 1)

	body := fetchPage(t, pageURL)
	for _, want := range []string{
		"<h1>Set up zert</h1>",
		`<form method="post" action="/authenticate">`,
		`<label for="email">Email</label>`,
		`<input id="email" name="email" type="email"`,
		`<label for="password">Password</label>`,
		`<input id="password" name="password" type="password"`,
		"<button type=\"submit\">Log in</button>",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("the ask page must carry %s, got:\n%s", want, body)
		}
	}
	if got, want := awaitNote(t, &stderr), "Setup has opened in your browser — you can close this window.\n"; got != want {
		t.Fatalf("the terminal asked for nothing — its one line = %q, want %q", got, want)
	}
}

// TestTheCredentialsReachTheEngineByStdinNeverArgv pins the wire law
// (#49/#47): the page's pair goes to the login engine's stdin — the
// engine invoked exactly as the README's GUI contract spells it — and
// nothing credential-shaped rides argv or any URL.
func TestTheCredentialsReachTheEngineByStdinNeverArgv(t *testing.T) {
	openerLog, loginLog := fakeSetupEnv(t)
	preInstallThePinnedBuild(t)
	runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	body := submitForm(t, pageURL, "/authenticate", theCustomerPair())
	if !strings.Contains(body, "Logged in as pat@example.com.") {
		t.Fatalf("an ok outcome must land on the logged-in page, got:\n%s", body)
	}
	logged := readLog(t, loginLog)
	if got, want := argLines(logged), []string{"ARGS login --stdin"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the engine is spawned once, exactly as the GUI contract spells it, got %v", got)
	}
	for _, line := range argLines(logged) {
		if strings.Contains(line, "pat@example.com") || strings.Contains(line, "hunter2-secret") {
			t.Fatalf("nothing credential-shaped may ride argv: %s", line)
		}
	}
	for _, want := range []string{"EMAIL pat@example.com\n", "PASSWORD hunter2-secret\n"} {
		if !strings.Contains(logged, want) {
			t.Fatalf("the pair must reach the engine's stdin, want %q in:\n%s", want, logged)
		}
	}
}

// TestTheFourOutcomeWordsRenderAsPlainSentences pins the authenticate
// step's every answer (#49): each machine-readable outcome word the
// engine speaks renders as its own plain sentence — ok continues the
// flow and finishes it, bad credentials say so and offer the retry,
// unprovisioned stops with the way forward and no retry, rate-limited
// asks to wait — and the word is obeyed whatever exit status mirrors
// it.
func TestTheFourOutcomeWordsRenderAsPlainSentences(t *testing.T) {
	for _, tc := range []struct {
		word     string
		exit     int
		wants    []string
		form     bool // a form stays on the page (the retry, or the ensure step's continue)
		finishes bool // the flow ends
	}{
		{"ok", 0, []string{"Logged in as pat@example.com.", "Your VM is ready."}, true, true},
		{"bad-credentials", 1, []string{"That password doesn't match this account."}, true, false},
		{"unprovisioned", 2, []string{"Your account isn't fully set up.", "Contact whoever invited you"}, false, false},
		{"rate-limited", 3, []string{"Too many attempts", "wait a minute"}, true, false},
	} {
		t.Run(tc.word, func(t *testing.T) {
			openerLog, _ := fakeSetupEnv(t)
			preInstallThePinnedBuild(t) // the ok outcome carries past the install step (#53)
			t.Setenv("FAKE_LOGIN_WORD", tc.word)
			t.Setenv("FAKE_LOGIN_EXIT", strconv.Itoa(tc.exit))
			done := runWizard(t, io.Discard)
			pageURL := openerArg(t, openerLog, 1)

			body := submitForm(t, pageURL, "/authenticate", theCustomerPair())
			for _, want := range tc.wants {
				if !strings.Contains(body, want) {
					t.Fatalf("the %s outcome must say %q, got:\n%s", tc.word, want, body)
				}
			}
			if strings.Contains(body, "<form") != tc.form {
				t.Fatalf("the %s outcome must offer a retry form = %v, got:\n%s", tc.word, tc.form, body)
			}
			if tc.finishes {
				// the ok outcome lands on the ensure step's page; its
				// button carries the flow past it to the handover —
				// the act's closing line (#54)
				if ready := submitForm(t, pageURL, "/ready", nil); !strings.Contains(ready, "The agent's app is opening") {
					t.Fatalf("the ok outcome must carry past the ensure step to the handover, got:\n%s", ready)
				}
				if err := awaitDone(t, done); err != nil {
					t.Fatalf("the ok outcome must finish the flow, got %v", err)
				}
			}
		})
	}
}

// TestTheStoredAccountIsOfferedContinueAs pins the returning
// Customer's entry (#49): an account already on this computer is
// shown on entry with continue-as-this-account, and the switch to a
// different account is one link away.
func TestTheStoredAccountIsOfferedContinueAs(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	if err := saveCredentials(&Credentials{Host: "https://zert.example.com", Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	body := fetchPage(t, pageURL)
	for _, want := range []string{
		"Logged in as bob@example.com.",
		"Continue as bob@example.com",
		`href="/signin"`,
		"Use a different account",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("the stored account's entry must carry %s, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, `name="password"`) {
		t.Fatalf("a stored account is not asked for a password on entry, got:\n%s", body)
	}
}

// TestSwitchingAccountReachesTheAsk pins the switch path (#49): the
// link lands on the ask even though an account is stored — switching
// is signing in as someone else, and a successful sign-in stores the
// new account over the old.
func TestSwitchingAccountReachesTheAsk(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	if err := saveCredentials(&Credentials{Host: "https://zert.example.com", Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	body := fetchPage(t, strings.TrimSuffix(pageURL, "/")+"/signin")
	if !strings.Contains(body, `name="password"`) {
		t.Fatalf("the switch path must reach the ask, got:\n%s", body)
	}
	if strings.Contains(body, "Continue as") {
		t.Fatalf("the ask is not the stored account's offer, got:\n%s", body)
	}
}

// TestContinuingAsTheStoredAccountContinuesTheFlow pins the offer's
// primary half (#49): continuing as the stored account needs no
// password — the flow picks up the stored account and finishes.
func TestContinuingAsTheStoredAccountContinuesTheFlow(t *testing.T) {
	openerLog, loginLog, fs := fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t) // the continue-as drive carries past the install step (#53)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	body := submitForm(t, pageURL, "/continue", nil)
	if !strings.Contains(body, "Logged in as bob@example.com.") {
		t.Fatalf("continuing must land on the logged-in page, got:\n%s", body)
	}
	if ready := submitForm(t, pageURL, "/ready", nil); !strings.Contains(ready, "The agent's app is opening") {
		t.Fatalf("continuing as the stored account must carry past the ensure step to the handover, got:\n%s", ready)
	}
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("continuing as the stored account must finish the flow, got %v", err)
	}
	if _, err := os.Stat(loginLog); err == nil {
		t.Fatalf("a stored account must not re-drive the login engine:\n%s", readLog(t, loginLog))
	}
}

// TestAnAbandonedWizardResumesPastAuthentication pins the flow's
// resumability (#49/#47): a sign-in that finished persists, so the
// next act on the same laptop starts past the ask — at the stored
// account's continue-as offer, never at the password form.
func TestAnAbandonedWizardResumesPastAuthentication(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	preInstallThePinnedBuild(t)
	// act one: the sign-in finishes, the flow ends there — the
	// Customer closed the page and abandoned the rest
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	if body := submitForm(t, pageURL, "/authenticate", theCustomerPair()); !strings.Contains(body, "Logged in as pat@example.com.") {
		t.Fatalf("the sign-in must land on the logged-in page, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step — the Customer abandoned the rest
	awaitDone(t, done)
	// act two: a fresh act on the same laptop resumes past the ask
	runWizard(t, io.Discard)
	body := fetchPage(t, openerArg(t, openerLog, 2))
	if !strings.Contains(body, "Continue as pat@example.com") {
		t.Fatalf("a finished sign-in must resume as the stored account, got:\n%s", body)
	}
	if strings.Contains(body, `name="password"`) {
		t.Fatalf("a resumed flow never re-asks for the password, got:\n%s", body)
	}
}

// TestTheEnginesOwnFailureRendersPlainAndKeepsTheAskOpen pins the
// outcome the engine words itself (error: <reason>, the fifth word
// the README records): the sentence is the family's, the engine's
// reason rides beside it, and the ask stays open — a failure the
// engine did not classify never ends the flow.
func TestTheEnginesOwnFailureRendersPlainAndKeepsTheAskOpen(t *testing.T) {
	openerLog, _ := fakeSetupEnv(t)
	t.Setenv("FAKE_LOGIN_WORD", "error: the server did not answer")
	t.Setenv("FAKE_LOGIN_EXIT", "4")
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	body := submitForm(t, pageURL, "/authenticate", theCustomerPair())
	if !strings.Contains(body, "Logging in didn't work: the server did not answer.") {
		t.Fatalf("the engine's own failure must render plain, got:\n%s", body)
	}
	if !strings.Contains(body, "<form") {
		t.Fatalf("the engine's own failure must keep the ask open, got:\n%s", body)
	}
	select {
	case err := <-done:
		t.Fatalf("an unclassified failure must not end the flow, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}
}

// TestTheEmptyAskIsRefusedPlainly pins the boundary: a POST with an
// empty half of the pair never reaches the engine — the page says
// what is missing, in the family's words, and asks again.
func TestTheEmptyAskIsRefusedPlainly(t *testing.T) {
	openerLog, loginLog := fakeSetupEnv(t)
	runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	body := submitForm(t, pageURL, "/authenticate", url.Values{"email": {""}, "password": {""}})
	if !strings.Contains(body, "Enter both your email and your password.") {
		t.Fatalf("the empty pair must be refused in the family's words, got:\n%s", body)
	}
	if !strings.Contains(body, "<form") {
		t.Fatalf("the empty pair is a retry, not a dead end, got:\n%s", body)
	}
	if _, err := os.Stat(loginLog); err == nil {
		t.Fatalf("the engine must not be spawned for an empty pair:\n%s", readLog(t, loginLog))
	}
}

// setupFlowPages drives one laptop through every page the flow can
// render — the ask and each outcome on a fresh act, the key step's
// every answer on the acts that follow (a finished step ends the
// flow, so each answer needs its own act), the stored account's pages
// on the act that resumes, the ensure step's waits and refusals and
// the handover step's degraded pages on their own acts — the family's
// whole corpus for the wording and structure pins.
func setupFlowPages(t *testing.T) map[string]string {
	t.Helper()
	pages := map[string]string{}
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t) // the ok and continue-as drives carry past the install step (#53)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	pages["ask"] = fetchPage(t, pageURL)
	for _, outcome := range []string{"bad-credentials", "unprovisioned", "rate-limited", "error: the server did not answer"} {
		t.Setenv("FAKE_LOGIN_WORD", outcome)
		pages[outcome] = submitForm(t, pageURL, "/authenticate", theCustomerPair())
	}
	t.Setenv("FAKE_LOGIN_WORD", "ok")
	// the account holds another laptop's key (the fake's default), so
	// the sign-in registers this computer's key and says the old
	// laptop was signed out
	pages["ok"] = submitForm(t, pageURL, "/authenticate", theCustomerPair())
	// the ok drive lands on the ensure step's page; the button carries
	// the flow past it to the flow's end
	pages["ready"] = submitForm(t, pageURL, "/ready", nil)
	awaitDone(t, done)
	// the key step's other answers, each on its own act: a fresh
	// account (no key to displace), a refused registration (the flow
	// stays open, so no awaitDone), and the resumed act's skip
	fs.pubkey = nil
	done = runWizard(t, io.Discard)
	pages["key fresh"] = submitForm(t, openerArg(t, openerLog, 2), "/continue", nil)
	submitForm(t, openerArg(t, openerLog, 2), "/ready", nil) // carry past the ensure step (#52)
	awaitDone(t, done)
	fs.keyPostFail = 400
	done = runWizard(t, io.Discard)
	pages["key refused"] = submitForm(t, openerArg(t, openerLog, 3), "/continue", nil)
	fs.keyPostFail = 0
	fs.pubkey = strptr(theStoredPubKeyLine(t))
	// the laptop is one leg short of set-up (#55) — the managed entry
	// went stale — so this act still opens the wizard: the page it pins
	// is the key step's skip, which needs every other leg standing, and
	// the act itself repairs the entry on its way to the flow's end
	staleTheManagedEntry(t)
	done = runWizard(t, io.Discard)
	pages["key already"] = submitForm(t, openerArg(t, openerLog, 4), "/continue", nil)
	submitForm(t, openerArg(t, openerLog, 4), "/ready", nil) // carry past the ensure step (#52)
	awaitDone(t, done)
	// the resumed act: the stored account's entry, its switch path,
	// and the page continuing as it lands on. The act above left the
	// laptop set up (#55 — the fake now answers this laptop's key, the
	// entry is current, the app installed), so the wizard meets it
	// only after one leg goes stale again.
	staleTheManagedEntry(t)
	done = runWizard(t, io.Discard)
	pageURL = openerArg(t, openerLog, 5)
	pages["stored account"] = fetchPage(t, pageURL)
	pages["switch"] = fetchPage(t, strings.TrimSuffix(pageURL, "/")+"/signin")
	pages["continue as"] = submitForm(t, pageURL, "/continue", nil)
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step to the flow's end
	awaitDone(t, done)
	// the ensure step's own pages (#52), each machine standing its own
	// act on a fresh door fake — the resume above already carries the
	// answered-as-is wait (the fake holds the machine act one placed);
	// here are the woken wait and the two refusals. The refusals never
	// finish their acts, so their wizards run until the test's cleanup
	// cancels them.
	openerAsk := 5
	for name, act := range map[string]func(fs *fakeServer){
		"ensure woken": func(fs *fakeServer) { fs.asleep = []string{"vmsleep"} },
		"quota": func(fs *fakeServer) {
			fs.live = []string{"vmtaken"}
			fs.create = fakeQuotaRefusal
		},
		"ensure failed": func(fs *fakeServer) { fs.create = fakeUnansweredAsk },
	} {
		fs := newFakeServer(t)
		act(fs)
		if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
			t.Fatal(err)
		}
		runWizard(t, io.Discard)
		openerAsk++
		pages[name] = submitForm(t, openerArg(t, openerLog, openerAsk), "/continue", nil)
	}
	// and the step's refusal when it never opens — no account to ask
	// with on the retry path: the whole-page variant of the failed ask
	if err := deleteCredentials(); err != nil {
		t.Fatal(err)
	}
	runWizard(t, io.Discard)
	openerAsk++
	pages["ensure without an account"] = submitForm(t, openerArg(t, openerLog, openerAsk), "/ensure", nil)
	// the entry step's broken outcome (#51): a laptop whose ssh
	// configuration refuses the write — the config path is a
	// directory — meets the fact, the terminal way in, and the retry
	// (the account-less act above took the stored account, so this
	// act stores it again — the shared door's)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(os.Getenv("HOME"), ".ssh", "config")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(os.Getenv("HOME"), ".ssh", "config"), 0o700); err != nil {
		t.Fatal(err)
	}
	runWizard(t, io.Discard)
	openerAsk++
	pages["the way in not prepared"] = submitForm(t, openerArg(t, openerLog, openerAsk), "/continue", nil)
	// the handover step's degraded pages (#54), each machine standing
	// its own act: an agent that answers out of date, a machine that
	// cannot be reached, a Desktop that will not open. The refusals
	// never finish their acts, so their wizards run until the test's
	// cleanup cancels them; the closing line is the corpus's "ready"
	// page above (the good path's own act).
	t.Setenv("FAKE_PROBE_ANSWER", "hermes-agent v0.23.4 (a428f5344f77)\n  --ssh-session-token-file PATH\n  --ssh-owner-nonce NONCE\n")
	runWizard(t, io.Discard)
	openerAsk++
	pages["agent out of date"] = submitForm(t, openerArg(t, openerLog, openerAsk), "/ready", nil)
	t.Setenv("FAKE_PROBE_ANSWER", thePinnedAgentAnswer)
	t.Setenv("FAKE_PROBE_EXIT", "1")
	runWizard(t, io.Discard)
	openerAsk++
	pages["machine unreachable"] = submitForm(t, openerArg(t, openerLog, openerAsk), "/ready", nil)
	t.Setenv("FAKE_PROBE_EXIT", "0")
	preInstallABrokenBuild(t)
	runWizard(t, io.Discard)
	openerAsk++
	pages["agent's app would not open"] = submitForm(t, openerArg(t, openerLog, openerAsk), "/ready", nil)
	// the key step's machine-reason refusals (#50's wording law, the
	// ensure step's own discipline): a door that cannot be reached, and
	// a key wire the transport loses mid-act — each renders the
	// family's fact alone, for the network's own reason names the full
	// address, and no raw address renders on any page
	dead := newFakeServer(t)
	deadURL := dead.URL
	dead.Close()
	if err := saveCredentials(&Credentials{Host: deadURL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	runWizard(t, io.Discard)
	openerAsk++
	pages["key door unreachable"] = submitForm(t, openerArg(t, openerLog, openerAsk), "/continue", nil)
	fs.pubkey = strptr("ssh-ed25519 AAAATheOldLaptopsKey old-laptop")
	fs.keyPostDead = true
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	runWizard(t, io.Discard)
	openerAsk++
	pages["key register unreachable"] = submitForm(t, openerArg(t, openerLog, openerAsk), "/continue", nil)
	return pages
}

// TestThePageFamilySpeaksNoImplementationNames pins the plain-words
// law carried to the browser whole (#49/#47, ADR-0007): no page the
// flow renders speaks an implementation name, a machine word, or a
// raw address — the scanned pages are the flow's whole corpus.
func TestThePageFamilySpeaksNoImplementationNames(t *testing.T) {
	for name, page := range setupFlowPages(t) {
		for _, banned := range []string{
			"hermes", "keygen", "ssh", "sandbox", "token", "stdin", "argv",
			"wizard", "onboarding", "installer", "loopback", "http",
			"vm123", "vmlive", "vmsleep", "vmtaken",
		} {
			if strings.Contains(page, banned) {
				t.Fatalf("the %s page speaks %q — the family's law is plain words", name, banned)
			}
		}
	}
}

// labelForRE finds the label-to-input wiring in a rendered page.
var labelForRE = regexp.MustCompile(`<label for="([^"]*)">`)

// TestEveryPageIsKeyboardScreenReaderAndSmallScreenWorkable pins the
// family's structure contract (#49): every page carries exactly one
// main landmark and one heading a screen reader can walk, every label
// is wired to the input it names, the viewport lets small screens
// reflow, and the keyboard's focus is shown — on every page, not just
// the first.
func TestEveryPageIsKeyboardScreenReaderAndSmallScreenWorkable(t *testing.T) {
	for name, page := range setupFlowPages(t) {
		if strings.Count(page, "<main>") != 1 || strings.Count(page, "<h1>") != 1 {
			t.Fatalf("the %s page must carry exactly one main landmark and one heading", name)
		}
		if !strings.Contains(page, `<meta name="viewport"`) {
			t.Fatalf("the %s page must let small screens reflow", name)
		}
		if !strings.Contains(page, ":focus-visible") {
			t.Fatalf("the %s page must show the keyboard's focus", name)
		}
		for _, m := range labelForRE.FindAllStringSubmatch(page, -1) {
			if !strings.Contains(page, `id="`+m[1]+`"`) {
				t.Fatalf("the %s page's label for %q names no input", name, m[1])
			}
		}
	}
}
