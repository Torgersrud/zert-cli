package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

func stubLogin(t *testing.T, status int, body any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/login" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(body)
	}))
}

func overridePrompts(t *testing.T, email, password string) {
	t.Helper()
	oldLine, oldSecret := promptLine, promptSecret
	promptLine = func(string) (string, error) { return email, nil }
	promptSecret = func(string) (string, error) { return password, nil }
	t.Cleanup(func() { promptLine, promptSecret = oldLine, oldSecret })
}

func TestLoginSuccessSavesCredentials(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts := stubLogin(t, 200, map[string]any{"token": "tok-abc", "ssh_pubkey": nil})
	defer ts.Close()
	overridePrompts(t, "bob@example.com", "hunter2")

	if err := cmdLogin([]string{"--host", ts.URL}); err != nil {
		t.Fatal(err)
	}
	c, err := loadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if c.Token != "tok-abc" || c.Email != "bob@example.com" || c.Host != ts.URL {
		t.Fatalf("saved credentials wrong: %+v", *c)
	}
}

func TestLoginBadPassword(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts := stubLogin(t, 401, map[string]string{"detail": "invalid credentials"})
	defer ts.Close()
	overridePrompts(t, "bob@example.com", "wrong")

	err := cmdLogin([]string{"--host", ts.URL})
	if err == nil || !strings.Contains(err.Error(), "invalid credentials") {
		t.Fatalf("want invalid-credentials error, got %v", err)
	}
	if _, err := loadCredentials(); err == nil {
		t.Fatal("credentials saved despite failed login")
	}
}

func TestLoginHostPrecedence(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts := stubLogin(t, 200, map[string]any{"token": "tok-abc"})
	defer ts.Close()
	overridePrompts(t, "bob@example.com", "x")
	t.Setenv("ZERT_HOST", ts.URL)

	if err := cmdLogin(nil); err != nil {
		t.Fatal(err)
	}
	c, _ := loadCredentials()
	if c.Host != ts.URL {
		t.Fatalf("ZERT_HOST not honored: %s", c.Host)
	}
}

func TestLoginRejectsInsecureHostBeforeNetwork(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	overridePrompts(t, "bob@example.com", "x")

	// no server needed: checkHost must fail before any dial
	if err := cmdLogin([]string{"--host", "http://example.com"}); err == nil {
		t.Fatal("expected error for non-loopback http host")
	}
	if _, err := loadCredentials(); err == nil {
		t.Fatal("credentials saved despite rejected host")
	}
}

// --- the baked default's place in the host chain (#48) --------------------
//
// The binary carries its server, so the chain is: the --host flag, then
// $ZERT_HOST, then stored credentials, then the baked default. The flag
// and the env var stay hidden dev/ops escapes — no customer-facing
// words point at them — and a logged-in Customer's stored host still
// wins over the baked one. Each test below pins one link of that order,
// driving cmdLogin from the outside with the suite's stub servers: the
// baked default is pointed at a stub (the seam httpClient already is),
// and the loser of each link is a recording stub that must stay uncalled.

// TestLoginWithNothingReachesTheBakedHost pins the fresh-laptop fact the
// ticket is: no --host, no $ZERT_HOST, no stored credentials — the login
// reaches the baked default instead of refusing with "no server".
func TestLoginWithNothingReachesTheBakedHost(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ZERT_HOST", "")
	ts := stubLogin(t, 200, map[string]any{"token": "tok-abc", "ssh_pubkey": nil})
	defer ts.Close()
	overridePrompts(t, "bob@example.com", "hunter2")
	oldHost := defaultHost
	defaultHost = ts.URL
	t.Cleanup(func() { defaultHost = oldHost })

	if err := cmdLogin(nil); err != nil {
		t.Fatalf("a fresh laptop must reach the baked host, got %v", err)
	}
	c, err := loadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if c.Host != ts.URL {
		t.Fatalf("login must land on the baked default, saved %q", c.Host)
	}
}

// TestLoginStoredHostWinsOverTheBakedOne pins the chain's third link
// ahead of its fourth: a logged-in Customer's stored host is the one the
// next login reaches, and the baked default must not displace it — the
// recording stub playing the baked server must stay uncalled.
func TestLoginStoredHostWinsOverTheBakedOne(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ZERT_HOST", "")
	stored := stubLogin(t, 200, map[string]any{"token": "tok-stored"})
	defer stored.Close()
	baked, bakedRec := stubLoginRecording(t, 200, map[string]any{"token": "tok-baked"})
	if err := saveCredentials(&Credentials{Host: stored.URL, Email: "bob@example.com", Token: "stale"}); err != nil {
		t.Fatal(err)
	}
	overridePrompts(t, "bob@example.com", "hunter2")
	oldHost := defaultHost
	defaultHost = baked.URL
	t.Cleanup(func() { defaultHost = oldHost })

	if err := cmdLogin(nil); err != nil {
		t.Fatal(err)
	}
	if _, _, calls := bakedRec.seen(); calls != 0 {
		t.Fatalf("the baked default must not displace the stored host: %d calls", calls)
	}
	c, err := loadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if c.Host != stored.URL {
		t.Fatalf("the stored host must win, saved %q", c.Host)
	}
}

// TestLoginFlagBeatsEnvHost pins the chain's first link: an explicit
// --host wins over $ZERT_HOST — both keep working as the hidden dev/ops
// escapes they are, in the order they've had.
func TestLoginFlagBeatsEnvHost(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	flagged := stubLogin(t, 200, map[string]any{"token": "tok-abc"})
	defer flagged.Close()
	env, envRec := stubLoginRecording(t, 200, map[string]any{"token": "tok-env"})
	t.Setenv("ZERT_HOST", env.URL)
	overridePrompts(t, "bob@example.com", "hunter2")

	if err := cmdLogin([]string{"--host", flagged.URL}); err != nil {
		t.Fatal(err)
	}
	if _, _, calls := envRec.seen(); calls != 0 {
		t.Fatalf("the flag must outrank the env var: %d calls", calls)
	}
	c, err := loadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if c.Host != flagged.URL {
		t.Fatalf("the flag's host must win, saved %q", c.Host)
	}
}

// TestLoginEnvBeatsStoredHost pins the chain's second link: $ZERT_HOST
// wins over the stored credentials' host, the dev/ops escape doing its
// job ahead of whatever a previous login stored.
func TestLoginEnvBeatsStoredHost(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	env := stubLogin(t, 200, map[string]any{"token": "tok-env"})
	defer env.Close()
	stored, storedRec := stubLoginRecording(t, 200, map[string]any{"token": "tok-stored"})
	if err := saveCredentials(&Credentials{Host: stored.URL, Email: "bob@example.com", Token: "stale"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZERT_HOST", env.URL)
	overridePrompts(t, "bob@example.com", "hunter2")

	if err := cmdLogin(nil); err != nil {
		t.Fatal(err)
	}
	if _, _, calls := storedRec.seen(); calls != 0 {
		t.Fatalf("the env var must outrank the stored host: %d calls", calls)
	}
	c, err := loadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if c.Host != env.URL {
		t.Fatalf("the env var's host must win, saved %q", c.Host)
	}
}

func TestMeSessionExpiredMapping(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"detail":"invalid or expired token"}`, 401)
	}))
	defer ts.Close()
	_, err := getMe(api{host: ts.URL, token: "stale"})
	// the exact wording is pinned once in wording_test.go; this test pins
	// the mapping: a server 401 becomes the session-expired error
	if err == nil || !strings.Contains(err.Error(), "session expired") {
		t.Fatalf("want session-expired message, got %v", err)
	}
}

// --- `zert login --stdin` — the GUI's non-interactive mode -----------------
//
// The stdin contract is spelled at its canonical homes (login.go:45-50,
// README:105-110); the tests below pin it from the outside only: argv
// in, stdin in, stdout/stderr/credentials-file out, and the wire.

// loginRecord is what the fake login server saw: the credential pair that
// reached the wire and how many times it was asked.
type loginRecord struct {
	mu       sync.Mutex
	email    string
	password string
	calls    int
}

func (r *loginRecord) seen() (email, password string, calls int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.email, r.password, r.calls
}

// stubLoginRecording is stubLogin plus it records the request body, so a
// test can pin that stdin's contents — and never argv — became the wire's
// credential pair.
func stubLoginRecording(t *testing.T, status int, body any) (*httptest.Server, *loginRecord) {
	t.Helper()
	rec := &loginRecord{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/login" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		var sent map[string]string
		json.NewDecoder(r.Body).Decode(&sent)
		rec.mu.Lock()
		rec.calls++
		rec.email, rec.password = sent["email"], sent["password"]
		rec.mu.Unlock()
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(ts.Close)
	return ts, rec
}

// feedStdin replaces os.Stdin with input — the pipe a GUI writes the
// credential pair to.
func feedStdin(t *testing.T, input string) {
	t.Helper()
	old := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(input); err != nil {
		t.Fatal(err)
	}
	w.Close()
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = old })
}

// forbidPrompts arms the interactive prompters to fail the test: stdin mode
// must never scrape a prompt.
func forbidPrompts(t *testing.T) {
	t.Helper()
	oldLine, oldSecret := promptLine, promptSecret
	promptLine = func(string) (string, error) {
		t.Error("stdin mode prompted for the email")
		return "", nil
	}
	promptSecret = func(string) (string, error) {
		t.Error("stdin mode prompted for the password")
		return "", nil
	}
	t.Cleanup(func() { promptLine, promptSecret = oldLine, oldSecret })
}

// wantExitCode asserts err carries the exit status the GUI branches on.
func wantExitCode(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatalf("want exit status %d, got success", code)
	}
	var ee *exitError
	if !errors.As(err, &ee) {
		t.Fatalf("want exit status %d, got plain error %v", code, err)
	}
	if ee.code != code {
		t.Fatalf("want exit status %d, got %d (%v)", code, ee.code, err)
	}
}

func TestLoginStdinSuccessPrintsOKAndSavesCredentials(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts, rec := stubLoginRecording(t, 200, map[string]any{"token": "tok-abc", "ssh_pubkey": nil})
	feedStdin(t, "bob@example.com\nhunter2\n")
	forbidPrompts(t)

	var err error
	out := captureStdout(t, func() { err = cmdLogin([]string{"--stdin", "--host", ts.URL}) })
	if err != nil {
		t.Fatal(err)
	}
	if out != "ok\n" {
		t.Fatalf("stdin mode's stdout is the GUI's contract: want %q, got %q", "ok\n", out)
	}
	email, password, _ := rec.seen()
	if email != "bob@example.com" || password != "hunter2" {
		t.Fatalf("stdin's pair never reached the wire: server saw email=%q password=%q", email, password)
	}
	c, err := loadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if c.Token != "tok-abc" || c.Email != "bob@example.com" || c.Host != ts.URL {
		t.Fatalf("saved credentials wrong: %+v", *c)
	}
}

func TestLoginStdinAcceptsCRLFLines(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts, rec := stubLoginRecording(t, 200, map[string]any{"token": "tok-abc"})
	feedStdin(t, "bob@example.com\r\nhunter2\r\n")

	var err error
	out := captureStdout(t, func() { err = cmdLogin([]string{"--stdin", "--host", ts.URL}) })
	if err != nil {
		t.Fatal(err)
	}
	if out != "ok\n" {
		t.Fatalf("want %q, got %q", "ok\n", out)
	}
	_, password, _ := rec.seen()
	if password != "hunter2" {
		t.Fatalf("CRLF line ending leaked into the password: %q", password)
	}
}

// TestLoginStdinRefusesArgvCredentials pins the ticket's security rule:
// there is no way to hand --stdin mode credentials as arguments, so nothing
// can appear in `ps` output. A stray positional is refused before the
// server is ever dialed.
func TestLoginStdinRefusesArgvCredentials(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts, rec := stubLoginRecording(t, 200, map[string]any{"token": "tok-abc"})
	feedStdin(t, "bob@example.com\nhunter2\n")

	var err error
	out := captureStdout(t, func() {
		err = cmdLogin([]string{"--stdin", "--host", ts.URL, "bob@example.com", "hunter2"})
	})
	wantExitCode(t, err, 4)
	if !strings.Contains(err.Error(), "never argv") {
		t.Fatalf("refusal must name the rule, got %v", err)
	}
	if !strings.HasPrefix(out, "error: ") {
		t.Fatalf("stdin mode's failures are machine-readable too, got stdout %q", out)
	}
	if _, _, calls := rec.seen(); calls != 0 {
		t.Fatalf("server dialed despite argv credentials: %d calls", calls)
	}
	if _, err := loadCredentials(); err == nil {
		t.Fatal("credentials saved despite refused login")
	}
}

// The outcome words: each server answer a GUI must tell apart gets its own
// machine-readable line on stdout and its own exit status. 401 is wrong
// credentials, 403 the server's word for an account that is not fully
// provisioned — the two the ticket says must never collapse into one.
func TestLoginStdinBadCredentialsAnswer(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts, _ := stubLoginRecording(t, 401, map[string]string{"detail": "invalid credentials"})
	feedStdin(t, "bob@example.com\nwrong\n")

	var err error
	out := captureStdout(t, func() { err = cmdLogin([]string{"--stdin", "--host", ts.URL}) })
	wantExitCode(t, err, 1)
	if out != "bad-credentials\n" {
		t.Fatalf("want %q, got %q", "bad-credentials\n", out)
	}
	if _, err := loadCredentials(); err == nil {
		t.Fatal("credentials saved despite failed login")
	}
}

func TestLoginStdinUnprovisionedAccountAnswer(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts, _ := stubLoginRecording(t, 403, map[string]string{"detail": "account disabled"})
	feedStdin(t, "bob@example.com\nhunter2\n")

	var err error
	out := captureStdout(t, func() { err = cmdLogin([]string{"--stdin", "--host", ts.URL}) })
	wantExitCode(t, err, 2)
	if out != "unprovisioned\n" {
		t.Fatalf("want %q, got %q — wrong credentials and an unprovisioned account must answer differently", "unprovisioned\n", out)
	}
	if _, err := loadCredentials(); err == nil {
		t.Fatal("credentials saved despite failed login")
	}
}

func TestLoginStdinRateLimitedAnswer(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts, _ := stubLoginRecording(t, 429, map[string]string{"detail": "too many attempts, retry later"})
	feedStdin(t, "bob@example.com\nhunter2\n")

	var err error
	out := captureStdout(t, func() { err = cmdLogin([]string{"--stdin", "--host", ts.URL}) })
	wantExitCode(t, err, 3)
	if out != "rate-limited\n" {
		t.Fatalf("want %q, got %q", "rate-limited\n", out)
	}
}

func TestLoginStdinUnreachableServerErrorAnswer(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts, _ := stubLoginRecording(t, 200, map[string]any{"token": "tok-abc"})
	ts.Close() // the GUI's next branch: nothing answered
	feedStdin(t, "bob@example.com\nhunter2\n")

	var err error
	out := captureStdout(t, func() { err = cmdLogin([]string{"--stdin", "--host", ts.URL}) })
	wantExitCode(t, err, 4)
	if !strings.HasPrefix(out, "error: ") {
		t.Fatalf("want an error: <reason> line, got %q", out)
	}
	if _, err := loadCredentials(); err == nil {
		t.Fatal("credentials saved despite failed login")
	}
}

func TestLoginStdinWantsTwoLines(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts, rec := stubLoginRecording(t, 200, map[string]any{"token": "tok-abc"})
	feedStdin(t, "bob@example.com\n") // password line missing

	var err error
	out := captureStdout(t, func() { err = cmdLogin([]string{"--stdin", "--host", ts.URL}) })
	wantExitCode(t, err, 4)
	if !strings.Contains(err.Error(), "two lines") {
		t.Fatalf("input-format error must name the format, got %v", err)
	}
	if !strings.HasPrefix(out, "error: ") {
		t.Fatalf("stdin mode's failures are machine-readable too, got stdout %q", out)
	}
	if _, _, calls := rec.seen(); calls != 0 {
		t.Fatalf("server dialed despite malformed stdin: %d calls", calls)
	}
}

// TestLoginSuccessIsTheOutcomeRow pins the interactive outcome's D
// shape: the bold "logged in" fact, the account and the host as the
// dim " · "-joined asides — the "logged in as … (…)" sentence is
// gone. The row rides stderr like the prompts and the warning;
// --stdin's stdout contract (pinned above) is untouched.
func TestLoginSuccessIsTheOutcomeRow(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts := stubLogin(t, 200, map[string]any{"token": "tok-abc", "ssh_pubkey": nil})
	defer ts.Close()
	overridePrompts(t, "bob@example.com", "hunter2")
	withNoColor(t, true)

	msg := captureStderr(t, func() {
		if err := cmdLogin([]string{"--host", ts.URL}); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{"logged in", "bob@example.com", ts.URL} {
		if !strings.Contains(msg, want) {
			t.Fatalf("the outcome row keeps the account and the host as asides, want %q, got %q", want, msg)
		}
	}
	if strings.Contains(msg, "logged in as") {
		t.Fatalf("the outcome row replaced the old sentence, got %q", msg)
	}
}

// TestLoginRenderingIsTheSameFragmentsPiped is the fold-in's diff
// verification on login's rows, as the prototype did it by hand: the
// warning and the outcome piped (NoColor on, what a pipe or NO_COLOR
// makes of them) must be the color-forced rendering's identical
// fragments, attributes stripped — one wording everywhere, no
// restyling for plain mode. The insecure happy-path login renders
// both the yellow warning row and the outcome row, and neither
// carries a clock, so two renders cannot drift apart.
func TestLoginRenderingIsTheSameFragmentsPiped(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts := stubLogin(t, 200, map[string]any{"token": "tok-abc", "ssh_pubkey": nil})
	defer ts.Close()
	run := func() string {
		overridePrompts(t, "bob@example.com", "hunter2")
		return captureStderr(t, func() {
			if err := cmdLogin([]string{"--host", ts.URL, "--insecure"}); err != nil {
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

// TestLoginInsecureWarnsInClear pins the unencrypted-connection
// warning's D shape: the verb column's yellow row — no warning shout
// and no zert-prefixed line, the column's verb names the kind of row
// it is (prototype d38d581). The warning rides stderr; stdout keeps
// only --stdin's machine words, which the suite above pins untouched.
func TestLoginInsecureWarnsInClear(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts := stubLogin(t, 200, map[string]any{"token": "tok-abc", "ssh_pubkey": nil})
	defer ts.Close()
	overridePrompts(t, "bob@example.com", "hunter2")
	withNoColor(t, true)

	msg := captureStderr(t, func() {
		if err := cmdLogin([]string{"--host", ts.URL, "--insecure"}); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{"warning", "sending credentials over an unencrypted connection"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("the warning is the verb column's row, want %q, got %q", want, msg)
		}
	}
	// assembled from halves so this negative is not itself an
	// occurrence TestTheZertPrefixIsRetired would flag
	for _, stale := range []string{"WARNING" + ":", "zert" + ":"} {
		if strings.Contains(msg, stale) {
			t.Fatalf("the warning carries no %q prefix — the column names the row, got %q", stale, msg)
		}
	}
}

// TestLoginInteractiveAccountDisabledKeepsVocabulary pins that the new 403
// branch changed nothing for humans at a terminal: the same apiError
// vocabulary, no exitError, so `zert login` keeps its single exit status
// for every refused login.
func TestLoginInteractiveAccountDisabledKeepsVocabulary(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts := stubLogin(t, 403, map[string]string{"detail": "account disabled"})
	defer ts.Close()
	overridePrompts(t, "bob@example.com", "hunter2")

	err := cmdLogin([]string{"--host", ts.URL})
	if err == nil || !strings.Contains(err.Error(), "account disabled") {
		t.Fatalf("want account-disabled error, got %v", err)
	}
	var ee *exitError
	if errors.As(err, &ee) {
		t.Fatalf("interactive refusals carry no exit status of their own, got %d", ee.code)
	}
	if _, err := loadCredentials(); err == nil {
		t.Fatal("credentials saved despite failed login")
	}
}

// TestUsageKeepsStdinLoginDiscoverable pins the mode's presence where a
// GUI author starts: the bare answer names `zert login` and its --stdin
// flag and points at the README, while the machine-readable contract —
// the two-line format, the never-argv rule, the outcome words — is
// behavior-pinned by the stdin suite below and documented in the README
// the answer names.
func TestUsageKeepsStdinLoginDiscoverable(t *testing.T) {
	out := captureStderr(t, usage)
	for _, want := range []string{"zert login", "--stdin", "README"} {
		if !strings.Contains(out, want) {
			t.Errorf("usage must keep --stdin login discoverable: %q missing from it", want)
		}
	}
}
