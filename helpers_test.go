package main

// Shared test scaffolding for every path that runs ssh against a vm: the
// interactive Entry (`zert vm` and the post-copy entry of `zert <path>`),
// upload's copy stream, and `zert extract`.
//
// Nothing here opens a new seam. Every test drives a command runner
// (vmRun/uploadRun/extractRun) with injectable stdio against the
// two seams the production code already has: the API through the in-process
// fake below plus the credentials setupHome writes, and the ssh binary
// through the sshPath package var. What a test may observe is what a caller
// of a runner observes — the argv and child environment the fake ssh
// recorded, the HTTP calls the API fake recorded, and the bytes that
// streamed through the pipes — never how the command was assembled.
//
// The assertions at the bottom are the rules all these paths share: the same
// ssh option block and destination, the token in the child's environment and
// nowhere in argv, and no path ever ending a vm's life (the product's
// ~/dev/docs/adr ADR-0002, "the connection never ends a vm's life"). Each
// exists exactly once here, so a drift on one path fails the suite.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// --- the API fake -------------------------------------------------------

type fakeServer struct {
	*httptest.Server
	mu          sync.Mutex
	deleted     []string
	keyUploaded string
	// keyUploads is every public key line POST /v1/me/key heard, in
	// order — the reading half for the Setup flow's resume pin, which
	// must tell a skipped registration (no new line) from a repeated
	// one. keyPostFail, when set, is the status the endpoint refuses
	// with — the Setup suite's refused-registration page. keyPostDead,
	// when set, is the wire the transport loses: the endpoint closes
	// the connection without an answer — the Setup suite's
	// register-failure page, whose machine reason must never render.
	keyUploads  []string
	keyPostFail int
	keyPostDead bool
	pubkey      *string        // what /v1/me reports
	live        []string       // sandbox ids reported as live by GET /v1/vm
	asleep      []string       // ids reported as asleep on the real wire: live=true (Live includes Asleep), asleep=true, no clock (the door answers expires_at null)
	creating    []string       // ids reported as mid-create: live=false, creating=true
	expired     []string       // sandbox ids reported as not live by GET /v1/vm
	deleteFail  map[string]int // id -> status code for failing DELETEs
	create      func(w http.ResponseWriter, tries int)
	// POST /v1/vm is the door's ensure call, and the fake models its
	// contract: ensureAsks counts every ask, and placed records only the
	// asks that placed a machine — a customer who already has one gets it
	// answered, so a second ask places nothing (backend ensure contract —
	// Torgersrud/zert-backend#121).
	ensureAsks int
	placed     []string
	// the door's relay route, recorded the same way: tunnelPaths is every
	// WS path the relay answered — which id was dialled — and tunnelAuth
	// is the authorization header the dial carried, where the token must
	// ride and nowhere else.
	tunnelPaths []string
	tunnelAuth  string
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	fs := &fakeServer{pubkey: strptr("ssh-ed25519 AAAAC3 serverkey bob")}
	var muCreateMu sync.Mutex
	creates := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/me", func(w http.ResponseWriter, r *http.Request) {
		fs.mu.Lock()
		pub := fs.pubkey
		fs.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{
			"email": "bob@example.com", "ssh_pubkey": pub, "quota": 1,
		})
	})
	mux.HandleFunc("/v1/me/key", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		fs.mu.Lock()
		fs.keyUploaded = body["pubkey"]
		fs.keyUploads = append(fs.keyUploads, body["pubkey"])
		code := fs.keyPostFail
		dead := fs.keyPostDead
		fs.mu.Unlock()
		if dead {
			// the transport's own failure shape: a connection that
			// closes before any answer — the client reads a raw
			// network error, the words a page must refuse
			hj, ok := w.(http.Hijacker)
			if ok {
				if conn, _, err := hj.Hijack(); err == nil {
					conn.Close()
					return
				}
			}
			panic(http.ErrAbortHandler)
		}
		if code != 0 {
			http.Error(w, `{"detail":"the server did not accept this computer's key"}`, code)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	})
	mux.HandleFunc("/v1/vm", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			muCreateMu.Lock()
			creates++
			n := creates
			muCreateMu.Unlock()
			fs.mu.Lock()
			fs.ensureAsks++
			fs.mu.Unlock()
			if fs.create != nil {
				fs.create(w, n)
				return
			}
			// the default answer is ensure: the customer's machine is
			// answered when one exists — a live one as it is, an Asleep
			// one woken to running under its own id, which the next
			// listing states — and one is placed only when none does
			fs.mu.Lock()
			id := ""
			switch {
			case len(fs.live) > 0:
				id = fs.live[0]
			case len(fs.asleep) > 0:
				id = fs.asleep[0]
				fs.asleep = append([]string(nil), fs.asleep[1:]...)
				fs.live = append(fs.live, id)
			case len(fs.placed) > 0:
				id = fs.placed[0]
			default:
				fs.placed = append(fs.placed, "vm123")
				id = "vm123"
			}
			fs.mu.Unlock()
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(map[string]any{
				"sandbox_id": id, "expires_at": json.Number("9999999999"),
				"state": "running",
			})
			return
		}
		fs.mu.Lock()
		var rows []map[string]any
		for _, id := range fs.live {
			rows = append(rows, map[string]any{
				"sandbox_id": id, "expires_at": 9999999999.0, "live": true,
			})
		}
		for _, id := range fs.placed {
			rows = append(rows, map[string]any{
				"sandbox_id": id, "expires_at": 9999999999.0, "live": true,
			})
		}
		// sleep-model rows on the real wire (public.py list_vm, pinned
		// byte for byte by the backend's own test_api.py): an Asleep row
		// is listed as itself — never "no VMs" — answers live=true,
		// because Live includes Asleep, and carries no deadline, so a
		// reader must take its state from the flag, never from the clock
		for _, id := range fs.asleep {
			rows = append(rows, map[string]any{
				"sandbox_id": id, "expires_at": nil, "live": true,
				"creating": false, "asleep": true,
			})
		}
		for _, id := range fs.creating {
			rows = append(rows, map[string]any{
				"sandbox_id": id, "expires_at": 9999999999.0, "live": false, "creating": true,
			})
		}
		for _, id := range fs.expired {
			rows = append(rows, map[string]any{
				"sandbox_id": id, "expires_at": 1.0, "live": false,
			})
		}
		fs.mu.Unlock()
		if rows == nil {
			rows = []map[string]any{}
		}
		json.NewEncoder(w).Encode(rows)
	})
	mux.HandleFunc("/v1/vm/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/v1/vm/")
		fs.mu.Lock()
		fs.deleted = append(fs.deleted, id)
		code := fs.deleteFail[id]
		fs.mu.Unlock()
		if code != 0 {
			http.Error(w, `{"detail":"kill refused"}`, code)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"killed": "vm123"})
	})
	mux.HandleFunc("/v1/tunnel/", func(w http.ResponseWriter, r *http.Request) {
		fs.mu.Lock()
		fs.tunnelPaths = append(fs.tunnelPaths, r.URL.Path)
		fs.tunnelAuth = r.Header.Get("authorization")
		fs.mu.Unlock()
		wsconn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		// one echoed frame, then the relay closes: enough to prove the
		// byte path moved, exactly the stubTunnelServer shape
		ctx := context.Background()
		_, data, rerr := wsconn.Read(ctx)
		if rerr != nil {
			return
		}
		wsconn.Write(ctx, websocket.MessageBinary, data)
		wsconn.Close(websocket.StatusNormalClosure, "")
	})
	fs.Server = httptest.NewServer(mux)
	t.Cleanup(fs.Close)
	return fs
}

// ensureCounts reads the fake's ensure bookkeeping in one locked pass:
// every ask the door heard, and the placements among them. Every test that
// asserts on the ask reads it through here, so the locking exists once.
func (fs *fakeServer) ensureCounts() (asks int, placed []string) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return fs.ensureAsks, append([]string(nil), fs.placed...)
}

// keyPosts reads the fake's key-register bookkeeping in one locked
// pass: every public key line the account's key endpoint heard, in
// order.
func (fs *fakeServer) keyPosts() []string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return append([]string(nil), fs.keyUploads...)
}

// TestFakeSpeaksTheSleepersWire pins the fake's sleeper row to the
// backend's own wire truth (~/dev/tests/test_api.py pins the same row
// byte for byte): a sleeper answers live=true with no deadline — Live
// includes Asleep — and a fake that answers live=false again would hide
// a status-or-copy bug behind a sleeper the real door never sends.
func TestFakeSpeaksTheSleepersWire(t *testing.T) {
	fs := newFakeServer(t)
	fs.asleep = []string{"vms"}

	resp, err := http.Get(fs.URL + "/v1/vm")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var rows []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("want the sleeper's one row, got %v", rows)
	}
	want := map[string]any{
		"sandbox_id": "vms", "expires_at": nil, "live": true,
		"creating": false, "asleep": true,
	}
	if !reflect.DeepEqual(rows[0], want) {
		t.Fatalf("the fake must speak the backend's sleeper row, got %v, want %v", rows[0], want)
	}
}

func strptr(s string) *string { return &s }

// testToken is the session token every fake login stores, and therefore the
// string the token assertions look for.
const testToken = "tok-9"

// setupHome points HOME/XDG at temp dirs and stores credentials for the fake API.
func setupHome(t *testing.T, host string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	if err := saveCredentials(&Credentials{Host: host, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	return home
}

// --- the fake-ssh generator family --------------------------------------

// The data directions the fake ssh needs, one per kind of vm ssh invocation:
// an interactive Entry carries nothing worth keeping, the upload copy stream
// is a tar.gz the tests unpack afterwards, and extract plays a prepared
// tar.gz back on the stdout the CLI untars.
const (
	streamSwallowStdin = "cat > /dev/null"
	streamRecordStdin  = `cat > "$FAKE_SSH_STDIN"`
	streamReplayStdout = `cat "$FAKE_SSH_STDOUT"`
	// streamExitRightAway reads none of its stdin: it ends the copy's far
	// side at once, the shape of a remote command that wants no input —
	// a child that closes the stream's start early and ends clean.
	streamExitRightAway = "true"
)

// streamBlockUntilSignal is the shape of a long copy the user interrupts: no
// data moves, the fake ssh arms traps for the terminal's signals, reports
// READY once they can be taken, and whichever signal arrives is recorded
// before it exits with ssh's own 128+signum convention. Undisturbed for ~5s
// it ends like an ordinary finished copy, so a test whose signal goes
// unforwarded fails on its assertion instead of hanging.
const streamBlockUntilSignal = `trap 'printf "SIGNAL SIGINT\n" >> "$FAKE_SSH_LOG"; exit 130' INT
trap 'printf "SIGNAL SIGTERM\n" >> "$FAKE_SSH_LOG"; exit 143' TERM
printf "READY\n" >> "$FAKE_SSH_LOG"
n=0
while [ "$n" -lt 50 ]; do sleep 0.1; n=$((n+1)); done`

// fakeSSHScript installs the one fake ssh every path runs: it records argv
// and the tunnel token env of every call, moves the data stream as stream
// says, and exits with the code in FAKE_SSH_EXIT. It returns the log it
// appends to. The three wrappers below differ only in the stream direction —
// exactly the difference between the Entry, the copy and the extract stream.
func fakeSSHScript(t *testing.T, stream string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-ssh")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"ARGS $*\" >> \"$FAKE_SSH_LOG\"\n" +
		"printf '%s\\n' \"TOKEN $ZERT_TUNNEL_TOKEN\" >> \"$FAKE_SSH_LOG\"\n" +
		stream + "\n" +
		"exit ${FAKE_SSH_EXIT:-0}\n"
	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(t.TempDir(), "ssh.log")
	t.Setenv("FAKE_SSH_LOG", logPath)
	t.Cleanup(func() { sshPath = "ssh" })
	sshPath = path
	return logPath
}

// fakeSSH is an interactive Entry's ssh: it records argv + tunnel token env,
// swallows stdin, and exits with the code from FAKE_SSH_EXIT.
func fakeSSH(t *testing.T) string {
	t.Helper()
	return fakeSSHScript(t, streamSwallowStdin)
}

// fakeSSHRecordingStdin is fakeSSH plus it stores ssh's full stdin (the
// tar.gz stream) at the returned path.
func fakeSSHRecordingStdin(t *testing.T) (logPath, stdinPath string) {
	t.Helper()
	stdinPath = filepath.Join(t.TempDir(), "stdin.tar.gz")
	t.Setenv("FAKE_SSH_STDIN", stdinPath)
	return fakeSSHScript(t, streamRecordStdin), stdinPath
}

// fakeSSHStreamingStdout is fakeSSH with the data direction flipped: instead
// of swallowing stdin it replays the file at $FAKE_SSH_STDOUT (a prepared
// tar.gz) on stdout, which is the pipe the CLI untars. The caller must set
// FAKE_SSH_STDOUT before calling.
func fakeSSHStreamingStdout(t *testing.T) string {
	t.Helper()
	return fakeSSHScript(t, streamReplayStdout)
}

// fakeSSHBlockingUntilSignal is fakeSSH as a copy long enough to interrupt:
// it streams nothing and waits, only ending when a forwarded signal reaches
// it (recorded as a SIGNAL line) or its ~5s is up. The signal test's fake.
func fakeSSHBlockingUntilSignal(t *testing.T) string {
	t.Helper()
	return fakeSSHScript(t, streamBlockUntilSignal)
}

// awaitFakeSSHReady blocks until the blocking fake ssh has logged READY —
// i.e. its signal traps are armed — so a test raises its signal only once the
// child could actually take it. Bounded: a fake that never started up fails
// this test rather than hanging the suite.
func awaitFakeSSHReady(t *testing.T, logPath string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(logPath); err == nil && strings.Contains(string(b), "READY") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("fake ssh never reported its signal traps armed")
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// argLines returns the recorded argv of each ssh call, in call order.
func argLines(logged string) []string {
	var out []string
	for _, line := range strings.Split(logged, "\n") {
		if strings.HasPrefix(line, "ARGS ") {
			out = append(out, line)
		}
	}
	return out
}

// --- the assertions every vm ssh path shares ----------------------------

// assertSSHCommonOptions pins the option block every vm ssh invocation puts
// together the same way: the self-exec ProxyCommand that dials this vm
// through the tunnel, accept-new host keys, the keepalive pair, and the
// user@<id> destination. The ProxyCommand check is prefix-anchored on purpose
// — it is the first option on every path, so an assembly that no longer
// starts with it is caught here too.
func assertSSHCommonOptions(t *testing.T, logged, vmID string) {
	t.Helper()
	if !strings.Contains(logged, "ARGS -o ProxyCommand=") || !strings.Contains(logged, "tunnel "+vmID) {
		t.Fatalf("ProxyCommand for %s missing from ssh argv: %s", vmID, logged)
	}
	if !strings.Contains(logged, "-o StrictHostKeyChecking=accept-new") {
		t.Fatalf("ssh host-key policy missing: %s", logged)
	}
	assertSSHKeepalive(t, logged)
	if !strings.Contains(logged, "user@"+vmID) {
		t.Fatalf("ssh destination missing: %s", logged)
	}
}

// assertSSHKeepalive pins the keepalive pair, so no path's session drops
// sooner than another's.
func assertSSHKeepalive(t *testing.T, logged string) {
	t.Helper()
	if !strings.Contains(logged, "-o ServerAliveInterval=30") || !strings.Contains(logged, "-o ServerAliveCountMax=4") {
		t.Fatalf("ssh keepalive options missing: %s", logged)
	}
}

// assertTokenInChildEnvOnly states the security rule once: the session token
// reaches the tunnel child through the ZERT_TUNNEL_TOKEN environment and
// never through argv, where it would land in process listings and logs. The
// fake ssh records the environment value as a TOKEN line and each call's
// argv as ARGS lines, so checking both halves pins the whole rule.
func assertTokenInChildEnvOnly(t *testing.T, logged string) {
	t.Helper()
	if !strings.Contains(logged, "TOKEN "+testToken) {
		t.Fatalf("token not passed via ZERT_TUNNEL_TOKEN env: %s", logged)
	}
	for _, line := range strings.Split(logged, "\n") {
		if strings.HasPrefix(line, "ARGS") && strings.Contains(line, testToken) {
			t.Fatalf("token leaked into ssh argv: %s", line)
		}
	}
}

// assertNoVMDeleted pins that no ssh path Ends a vm's life — see
// ADR-0004. why names the path, so a failure says which one drifted.
func assertNoVMDeleted(t *testing.T, fs *fakeServer, why string) {
	t.Helper()
	fs.mu.Lock()
	deleted := fs.deleted
	fs.mu.Unlock()
	if len(deleted) != 0 {
		t.Fatalf("%s must never kill the vm, got deletes %v", why, deleted)
	}
}

// assertNoSSHSpawned pins that a command refused before ssh really stopped
// there: the fake ssh creates its log on the first call, so a missing log
// means no child was ever started.
func assertNoSSHSpawned(t *testing.T, logPath, why string) {
	t.Helper()
	if _, err := os.Stat(logPath); err == nil {
		t.Fatalf("ssh spawned despite %s", why)
	}
}

// --- misc shared fixtures ------------------------------------------------

// fakeTTY makes stdinIsInteractive report a terminal — a test binary's
// stdin never is one — so the interactive paths can pin their tmux wrap.
func fakeTTY(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { stdinIsInteractive = defaultStdinIsInteractive })
	stdinIsInteractive = func() bool { return true }
}

// tempDirNamed returns a fresh, predictably named directory — the local side
// of an upload, where the name is part of the tar stream.
func tempDirNamed(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// captureOutput runs fn with the standard stream dst points at redirected
// to a pipe and returns what was written — the reading half for every
// command that hardwires os.Stdout or os.Stderr: the status/ls renderings,
// the machine-readable stream a GUI reads off the hidden engine, and the
// tunnel's close-code notices.
func captureOutput(t *testing.T, dst **os.File, fn func()) string {
	t.Helper()
	old := *dst
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	*dst = w
	fn()
	w.Close()
	*dst = old
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// captureStdout returns what fn wrote to os.Stdout.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	return captureOutput(t, &os.Stdout, fn)
}

// captureStderr returns what fn wrote to os.Stderr.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	return captureOutput(t, &os.Stderr, fn)
}
