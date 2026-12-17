package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The API fake, the fake-ssh generator, the tmux wrap literal and the shared
// Entry-path assertions this suite uses live in helpers_test.go.

func TestVMExitNeverKills(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)

	if err := vmRun(nil, strings.NewReader(""), os.Stdout, os.Stderr); err != nil {
		t.Fatal(err)
	}
	assertNoVMDeleted(t, fs, "leaving an entered vm")
	logged := readLog(t, logPath)
	assertSSHCommonOptions(t, logged, "vm123")
	assertTokenInChildEnvOnly(t, logged)
}

func TestVMKeepWarnsObsoleteAndNeverKills(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fakeSSH(t)
	var stderr bytes.Buffer

	if err := vmRun([]string{"--keep"}, strings.NewReader(""), os.Stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(stderr.String(), "obsolete"); n != 1 {
		t.Fatalf("want exactly one --keep deprecation notice on stderr, got %d in %q", n, stderr.String())
	}
	if !strings.Contains(stderr.String(), "--keep — VMs no longer die on exit") {
		t.Fatalf("the notice's detail names the flag and the consequence, VMs in the glossary's capitalization, got %q", stderr.String())
	}
	if strings.Contains(stderr.String(), "vms no longer die on exit") {
		t.Fatalf("lowercase vms is the stale fragment, got %q", stderr.String())
	}
	assertNoVMDeleted(t, fs, "--keep")
}

func TestVMExitCodeNeverKills(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	fakeSSH(t)
	t.Setenv("FAKE_SSH_EXIT", "255") // Ctrl-C / dropped link: ssh dies badly

	err := vmRun(nil, strings.NewReader(""), os.Stdout, io.Discard)
	var ee *exitError
	if !errors.As(err, &ee) || ee.code != 255 {
		t.Fatalf("want exit 255 propagated, got %v", err)
	}
	assertNoVMDeleted(t, fs, "ssh exiting 255")
}

func TestVMInteractiveEntryRunsTmuxWrap(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)
	fakeTTY(t)

	if err := vmRun(nil, strings.NewReader(""), os.Stdout, os.Stderr); err != nil {
		t.Fatal(err)
	}
	lines := argLines(readLog(t, logPath))
	if len(lines) != 1 {
		t.Fatalf("want exactly one ssh call, got %d", len(lines))
	}
	line := lines[0]
	if !strings.Contains(line, "-t user@vm123 "+TmuxWrapCmd) || !strings.HasSuffix(line, TmuxWrapCmd) {
		t.Fatalf("tmux wrap not the remote command of the interactive ssh: %s", line)
	}
}

func TestVMSSHArgsForwarded(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)

	err := vmRun([]string{"-L", "8080:localhost:80", "--keep"}, strings.NewReader(""), os.Stdout, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	logged := readLog(t, logPath)
	if !strings.Contains(logged, "ARGS -o ProxyCommand=") ||
		!strings.Contains(logged, "-L 8080:localhost:80 user@vm123") {
		t.Fatalf("user ssh args not forwarded before destination: %s", logged)
	}
}

func TestVMUserRemoteCommandStaysUnwrapped(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)

	err := vmRun([]string{"--", "uptime"}, strings.NewReader(""), os.Stdout, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	line := argLines(readLog(t, logPath))[0]
	if strings.Contains(line, "tmux") || !strings.HasSuffix(line, "uptime user@vm123") {
		t.Fatalf("user remote command was wrapped: %s", line)
	}
}

func TestVMSSHOptionArgsStillWrap(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)
	fakeTTY(t)

	err := vmRun([]string{"-L", "8080:localhost:80"}, strings.NewReader(""), os.Stdout, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	line := argLines(readLog(t, logPath))[0]
	// an option's value is not a remote command: port forwarding with no
	// command still lands in the tmux session
	if !strings.Contains(line, "-L 8080:localhost:80 user@vm123 "+TmuxWrapCmd) {
		t.Fatalf("option-only ssh args lost the tmux wrap: %s", line)
	}
}

// TestVMSSHGrammarAnsweredInOneWalk pins the grammar's combined story from
// one walk of the customer's ssh args — see ADR-0002.
func TestVMSSHGrammarAnsweredInOneWalk(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)
	fakeTTY(t)
	var stderr bytes.Buffer

	err := vmRun([]string{"--keep", "-L", "8080:localhost:80", "--", "uptime"},
		strings.NewReader(""), os.Stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(stderr.String(), "obsolete"); n != 1 {
		t.Fatalf("the swallow answers saw-keep with one notice, got %d in %q", n, stderr.String())
	}
	line := argLines(readLog(t, logPath))[0]
	if strings.Contains(line, "keep") {
		t.Fatalf("--keep is swallowed, never forwarded to ssh: %s", line)
	}
	if !strings.Contains(line, "-L 8080:localhost:80 uptime user@vm123") ||
		!strings.HasSuffix(line, "uptime user@vm123") {
		t.Fatalf("the forwarded args reach ssh verbatim before the destination: %s", line)
	}
	if strings.Contains(line, "tmux") || strings.Contains(line, " -t ") {
		t.Fatalf("the bare token is the user's command, so the wrap stands down: %s", line)
	}
}

// TestScanSSHArgs pins the ssh argv grammar's one walk, case by case: a
// single pass over the customer's args must answer the args forwarded
// verbatim to ssh, whether the deprecated --keep was swallowed, and where
// a user-supplied remote command starts — the three answers every entry
// path consumes. The option letters are read off sshOptsWithArg itself, so
// a grammar change — a new option-with-value letter, long options — is one
// edit in the scanner and this table follows it.
func TestScanSSHArgs(t *testing.T) {
	for _, r := range sshOptsWithArg {
		in := []string{"-" + string(r), "value", "uptime"}
		got := scanSSHArgs(in)
		if got.sawKeep || !got.remoteCmd || !slices.Equal(got.args, in) {
			t.Fatalf("-%c: want %q forwarded with a remote command and no keep, got %+v", r, in, got)
		}
	}

	for _, tc := range []struct {
		name              string
		in                []string
		wantArgs          []string
		wantKeep, wantCmd bool
	}{
		{"no args", nil, nil, false, false},
		{"keep is swallowed, long form", []string{"--keep"}, nil, true, false},
		{"keep is swallowed, short form", []string{"-keep"}, nil, true, false},
		{"keep between an option and its value is swallowed blind",
			[]string{"-L", "--keep", "8080:localhost:80"},
			[]string{"-L", "8080:localhost:80"}, true, false},
		{"keep after the command is still swallowed",
			[]string{"uptime", "--keep"}, []string{"uptime"}, true, true},
		{"double dash ends the swallow",
			[]string{"--", "--keep"}, []string{"--keep"}, false, false},
		{"double dash hands the rest to ssh",
			[]string{"--keep", "--", "uptime"}, []string{"uptime"}, true, true},
		{"unknown option letter is a plain flag",
			[]string{"-Z", "uptime"}, []string{"-Z", "uptime"}, false, true},
		{"a lone dash is a bare token",
			[]string{"-"}, []string{"-"}, false, true},
		{"a trailing option never finds its value",
			[]string{"-L"}, []string{"-L"}, false, false},
	} {
		got := scanSSHArgs(tc.in)
		if !slices.Equal(got.args, tc.wantArgs) || got.sawKeep != tc.wantKeep || got.remoteCmd != tc.wantCmd {
			t.Fatalf("%s: scanSSHArgs(%q) = %+v, want args %q keep=%v cmd=%v",
				tc.name, tc.in, got, tc.wantArgs, tc.wantKeep, tc.wantCmd)
		}
	}
}

func TestVMPipedStdinNeverWraps(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)
	t.Cleanup(func() { stdinIsInteractive = defaultStdinIsInteractive })
	stdinIsInteractive = func() bool { return false } // `echo cmd | zert vm`

	if err := vmRun(nil, strings.NewReader("echo hi\n"), os.Stdout, os.Stderr); err != nil {
		t.Fatal(err)
	}
	line := argLines(readLog(t, logPath))[0]
	if strings.Contains(line, "tmux") || strings.Contains(line, " -t ") ||
		!strings.HasSuffix(line, "user@vm123") {
		t.Fatalf("piped stdin was wrapped in tmux: %s", line)
	}
}

func TestVMPubkeyBootstrap(t *testing.T) {
	fs := newFakeServer(t)
	home := setupHome(t, fs.URL)
	fs.mu.Lock()
	fs.pubkey = nil
	fs.mu.Unlock()
	fakeSSH(t)

	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatal(err)
	}
	pub := "ssh-ed25519 AAAATESTKEY bob@laptop"
	if err := os.WriteFile(filepath.Join(sshDir, "id_ed25519.pub"), []byte(pub+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := vmRun([]string{"--keep"}, strings.NewReader(""), os.Stdout, os.Stderr); err != nil {
		t.Fatal(err)
	}
	fs.mu.Lock()
	uploaded := fs.keyUploaded
	fs.mu.Unlock()
	if uploaded != pub {
		t.Fatalf("pubkey not uploaded: %q", uploaded)
	}
}

func TestVMTokenExpiredNoCreate(t *testing.T) {
	var created bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			created = true
		}
		http.Error(w, `{"detail":"invalid or expired token"}`, 401)
	}))
	defer ts.Close()
	setupHome(t, ts.URL)

	err := vmRun([]string{"--keep"}, strings.NewReader(""), os.Stdout, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "run `zert login`") {
		t.Fatalf("want run-zert-login error, got %v", err)
	}
	if created {
		t.Fatal("VM created despite 401")
	}
}

// The ensure contract — the twice-answered machine, the expired-row
// wording, the 502 retry shape, the refusals, the running-state and id
// guards — is the door module's and is pinned once in door_test.go, at
// askMachine's interface. This suite keeps what is the vm path's own:
// the entry behavior, the no-ssh spawn guards and the pubkey bootstrap.

// TestVMSleeperHearsTheWakeStory pins the entry path's rendering of the
// door's woken outcome.
func TestVMSleeperHearsTheWakeStory(t *testing.T) {
	fs := newFakeServer(t)
	fs.asleep = []string{"vms"}
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)
	var stderr bytes.Buffer

	if err := vmRun(nil, strings.NewReader(""), os.Stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if got := stderr.String(); !strings.Contains(got, "waking") || strings.Contains(got, "entering") {
		t.Fatalf("a sleeper must be told the wake, never entering, got %q", got)
	}
	assertSSHCommonOptions(t, readLog(t, logPath), "vms")
	assertNoVMDeleted(t, fs, "an entry that wakes a sleeper")
}

// TestVMLiveMachineIsAnsweredAndEntered pins the entry path's rendering
// of the door's answered-as-is outcome: the entering verb row, then the
// ready line as the outcome row — the machine named and ready as the
// bold fact, the lease as the dim " · " aside.
func TestVMLiveMachineIsAnsweredAndEntered(t *testing.T) {
	fs := newFakeServer(t)
	fs.live = []string{"vmlive"}
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)
	var stderr bytes.Buffer

	if err := vmRun(nil, strings.NewReader(""), os.Stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	story := stderr.String()
	if !strings.Contains(story, "entering") || !strings.Contains(story, "your VM") {
		t.Fatalf("a live machine must be told entering your VM, got %q", story)
	}
	if strings.Contains(story, "placing") || strings.Contains(story, "waking") {
		t.Fatalf("a live machine is neither placed nor woken, got %q", story)
	}
	if !strings.Contains(story, "vmlive ready") || !strings.Contains(story, "lease") || !timeLeftRE.MatchString(story) {
		t.Fatalf("the ready line must be the outcome row with the lease, got %q", story)
	}
	assertSSHCommonOptions(t, readLog(t, logPath), "vmlive")
	if asks, placed := fs.ensureCounts(); asks != 1 || len(placed) != 0 {
		t.Fatalf("a found machine is one ask that places nothing, got %d asks, placed %v", asks, placed)
	}
	assertNoVMDeleted(t, fs, "an entry into a found machine")
}

// TestVMNothingPlacesTheFirstMachine pins the entry path's rendering of
// the door's placed outcome.
func TestVMNothingPlacesTheFirstMachine(t *testing.T) {
	fs := newFakeServer(t) // nothing listed: the ask places the one machine
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)
	var stderr bytes.Buffer

	if err := vmRun(nil, strings.NewReader(""), os.Stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	story := stderr.String()
	if !strings.Contains(story, "placing") {
		t.Fatalf("a customer with nothing must be told placing, got %q", story)
	}
	if strings.Contains(story, "entering") {
		t.Fatalf("a customer with nothing owns no machine to enter, got %q", story)
	}
	assertSSHCommonOptions(t, readLog(t, logPath), "vm123")
	if asks, placed := fs.ensureCounts(); asks != 1 || len(placed) != 1 || placed[0] != "vm123" {
		t.Fatalf("one ask must place the one machine, got %d asks, placed %v", asks, placed)
	}
	assertNoVMDeleted(t, fs, "an entry into a placed machine")
}

// TestVMExpiredRowIsToldPlacing pins the entry path's rendering of the
// door's placed outcome for an unanswerable row.
func TestVMExpiredRowIsToldPlacing(t *testing.T) {
	fs := newFakeServer(t)
	fs.expired = []string{"vmdead"}
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)
	var stderr bytes.Buffer

	if err := vmRun(nil, strings.NewReader(""), os.Stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	story := stderr.String()
	if !strings.Contains(story, "placing") {
		t.Fatalf("an expired row must be told placing, got %q", story)
	}
	if strings.Contains(story, "entering") || strings.Contains(story, "waking") {
		t.Fatalf("a story the door cannot back must never be told, got %q", story)
	}
	if strings.Contains(story, "vmdead") {
		t.Fatalf("the unanswerable row's id is not the Customer's machine, got %q", story)
	}
	assertSSHCommonOptions(t, readLog(t, logPath), "vm123")
	if asks, placed := fs.ensureCounts(); asks != 1 || len(placed) != 1 || placed[0] != "vm123" {
		t.Fatalf("the ask must place a new machine, got %d asks, placed %v", asks, placed)
	}
	assertNoVMDeleted(t, fs, "an entry that places past an unanswerable row")
}

// TestVMReadyLineIsTheOutcomeRow pins the entry outcome's own wording:
// the machine named and ready as the outcome row's fact, the lease and
// the time left on it as the " · "-joined aside — the lease is never
// spoken as an expiry (GLOSSARY: lease; ADR-0004's wording law's
// sibling — the clock never words the outcome).
func TestVMReadyLineIsTheOutcomeRow(t *testing.T) {
	fs := newFakeServer(t) // nothing listed: the ask places the one machine
	setupHome(t, fs.URL)
	fakeSSH(t)
	var stderr bytes.Buffer

	if err := vmRun(nil, strings.NewReader(""), os.Stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	story := stderr.String()
	if !strings.Contains(story, "vm123 ready") {
		t.Fatalf("the ready line must name the machine ready, got %q", story)
	}
	if !strings.Contains(story, "lease") || !timeLeftRE.MatchString(story) {
		t.Fatalf("the ready line must carry the lease and the time left on it, got %q", story)
	}
	if strings.Contains(story, "expires in") {
		t.Fatalf("the ready line never speaks the clock as an expiry, got %q", story)
	}
}

func TestVMNoSpawnOnMaliciousID(t *testing.T) {
	fs := newFakeServer(t)
	setupHome(t, fs.URL)
	logPath := fakeSSH(t)
	fs.create = func(w http.ResponseWriter, _ int) {
		w.WriteHeader(201)
		io.WriteString(w, `{"sandbox_id":"x; touch /tmp/pwned","state":"running"}`)
	}
	if err := vmRun([]string{"--keep"}, strings.NewReader(""), os.Stdout, io.Discard); err == nil {
		t.Fatal("expected error from malicious id")
	}
	assertNoSSHSpawned(t, logPath, "an invalid vm id")
}

func countPrefix(entries []string, prefix string) []string {
	var got []string
	for _, kv := range entries {
		if strings.HasPrefix(kv, prefix) {
			got = append(got, kv)
		}
	}
	return got
}

func TestChildEnv(t *testing.T) {
	base := []string{"PATH=/bin", "ZERT_HOST=http://old", "ZERT_TUNNEL_TOKEN=old", "OTHER=1"}
	got := childEnv(base, "tok", "https://new")

	if h := countPrefix(got, "ZERT_HOST="); len(h) != 1 || h[0] != "ZERT_HOST=https://new" {
		t.Fatalf("ZERT_HOST entries = %v, want exactly [ZERT_HOST=https://new]", h)
	}
	if tk := countPrefix(got, "ZERT_TUNNEL_TOKEN="); len(tk) != 1 || tk[0] != "ZERT_TUNNEL_TOKEN=tok" {
		t.Fatalf("ZERT_TUNNEL_TOKEN entries = %v, want exactly [ZERT_TUNNEL_TOKEN=tok]", tk)
	}
	for _, kv := range got {
		if kv == "ZERT_HOST=http://old" || kv == "ZERT_TUNNEL_TOKEN=old" {
			t.Fatalf("stale value not removed: %s", kv)
		}
	}
	joined := strings.Join(got, "\n")
	if !strings.Contains(joined, "PATH=/bin") || !strings.Contains(joined, "OTHER=1") {
		t.Fatalf("unrelated entries dropped: %v", got)
	}
}

func TestEnsurePubkeyEmptyKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sshDir, "id_ed25519.pub"), []byte("   \n"), 0644); err != nil {
		t.Fatal(err)
	}
	err := ensurePubkey(api{}, &meInfo{}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("want empty-key error, got %v", err)
	}
}

func TestEnsurePubkeyRejectsNonKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sshDir, "id_ed25519.pub"), []byte("garbage data\n"), 0644); err != nil {
		t.Fatal(err)
	}
	err := ensurePubkey(api{}, &meInfo{}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "not an ssh public key") {
		t.Fatalf("want not-an-ssh-key error, got %v", err)
	}
}
