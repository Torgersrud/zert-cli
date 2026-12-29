package main

// The ensure step's suite (#52, spec #47, ADR-0007): the wizard
// ensures the machine through the door's own engine — askMachine, the
// same ask every Entry makes — and the tests pin exactly what the
// ticket's contract asks: that the right ask was made (the fake
// door's own bookkeeping) and that the right words rendered per
// outcome. The door engine's behavior — the 502 retry, the refusal's
// no-retry, the outcome derivation — keeps its own suite (door_test);
// nothing here re-tests it. The drives ride the flow's one seam, the
// loopback page server, exactly the way the pages drive it: a stored
// account continues as itself, and the flow carries into the ensure
// step. fakeDoor is the suite's gift to the shared drives: the
// in-process door fake at the flow's stored host, so every drive
// whose flow now carries past this step (#51's, #53's) points its
// ask at a fake with one line.

import (
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeQuotaRefusal shapes the fake door's ensure answer into the quota
// refusal — the same 409 detail the door's own suite shapes
// (door_test's TestEnsureQuota409ShowsList).
func fakeQuotaRefusal(w http.ResponseWriter, _ int) {
	http.Error(w, `{"detail":"quota reached (1 live VM)"}`, http.StatusConflict)
}

// fakeUnansweredAsk shapes the fake door's ensure answer into an ask
// that did not answer — the 503 the door's own refusal suite shapes.
func fakeUnansweredAsk(w http.ResponseWriter, _ int) {
	http.Error(w, `{"detail":"the server did not answer"}`, http.StatusServiceUnavailable)
}

// fakeDoor points the flow's stored host at a fresh in-process door
// fake — the one-line setup for every shared drive whose flow now
// carries past the ensure step (#52), so the step's ask never leaves
// the test.
func fakeDoor(t *testing.T) *fakeServer {
	t.Helper()
	fs := newFakeServer(t)
	t.Setenv("ZERT_HOST", fs.URL)
	return fs
}

// continueAsStored drives the resumed act against the door fake: an
// account already on this laptop continues as itself and the flow
// carries into the ensure step — the drive every ensure test uses,
// with the wizard's opener and login stubs from the #49 vocabulary.
// It returns the page the step rendered, the page's address (its
// button carries the flow on), and the wizard run's exit.
func continueAsStored(t *testing.T, fs *fakeServer) (string, string, <-chan error) {
	t.Helper()
	openerLog, _ := fakeSetupEnv(t)
	preInstallThePinnedBuild(t) // the finishing drives carry past the Desktop-install step (#53)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	return submitForm(t, pageURL, "/continue", nil), pageURL, done
}

// TestHavingNoMachineGetsOnePlacedInStandingWords pins the ensure
// step's third outcome (#52/#47): a Customer with no machine gets one
// placed — the door asked once through its own engine, the wait
// saying its standing words on the page, the landed truth in the
// family's plain words, the flow completing — and no raw id anywhere
// on the page.
func TestHavingNoMachineGetsOnePlacedInStandingWords(t *testing.T) {
	fs := newFakeServer(t)
	body, pageURL, done := continueAsStored(t, fs)

	for _, want := range []string{
		"Logged in as bob@example.com.",
		"Placing a VM …",
		"Your VM is ready.",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("a Customer with no machine must read %q, got:\n%s", want, body)
		}
	}
	// the door was asked exactly once — the wizard adds no second ask
	// around the engine's own — and the ask placed the machine
	if asks, placed := fs.ensureCounts(); asks != 1 || !reflect.DeepEqual(placed, []string{"vm123"}) {
		t.Fatalf("the door must be asked once and place one machine, got %d asks, placed %v", asks, placed)
	}
	if strings.Contains(body, "vm123") {
		t.Fatalf("no raw id renders on the page, got:\n%s", body)
	}
	// the landed page's button carries the flow on, to its end
	submitForm(t, pageURL, "/ready", nil)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("an ensured machine must carry the flow on, got %v", err)
	}
}

// TestAnAsleepMachineComesBackWokenInStandingWords pins the ensure
// step's second outcome (#52/#47): a Customer whose machine is Asleep
// sees the waking wait's own standing words — and the ask wakes the
// machine rather than placing a new one.
func TestAnAsleepMachineComesBackWokenInStandingWords(t *testing.T) {
	fs := newFakeServer(t)
	fs.asleep = []string{"vmsleep"}
	body, pageURL, done := continueAsStored(t, fs)

	for _, want := range []string{"Waking your VM …", "Your VM is ready."} {
		if !strings.Contains(body, want) {
			t.Fatalf("a Customer with an Asleep machine must read %q, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Placing a VM") || strings.Contains(body, "Entering your VM") {
		t.Fatalf("the Asleep wait speaks its own standing words, got:\n%s", body)
	}
	// the door woke the sleeper — one ask, nothing placed
	if asks, placed := fs.ensureCounts(); asks != 1 || len(placed) != 0 {
		t.Fatalf("the door must be asked once and place nothing, got %d asks, placed %v", asks, placed)
	}
	if strings.Contains(body, "vmsleep") {
		t.Fatalf("no raw id renders on the page, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("a woken machine must carry the flow on, got %v", err)
	}
}

// TestARunningMachineComesBackAsItStandsInStandingWords pins the
// ensure step's first outcome (#52/#47): a Customer whose machine is
// already running sees the answered wait's own standing words — the
// ask hands the machine back as it stands, placing nothing.
func TestARunningMachineComesBackAsItStandsInStandingWords(t *testing.T) {
	fs := newFakeServer(t)
	fs.live = []string{"vmlive"}
	body, pageURL, done := continueAsStored(t, fs)

	for _, want := range []string{"Entering your VM.", "Your VM is ready."} {
		if !strings.Contains(body, want) {
			t.Fatalf("a Customer with a running machine must read %q, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Placing a VM") || strings.Contains(body, "Waking your VM") {
		t.Fatalf("the answered wait speaks its own standing words, got:\n%s", body)
	}
	if asks, placed := fs.ensureCounts(); asks != 1 || len(placed) != 0 {
		t.Fatalf("the door must be asked once and place nothing, got %d asks, placed %v", asks, placed)
	}
	if strings.Contains(body, "vmlive") {
		t.Fatalf("no raw id renders on the page, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("an answered machine must carry the flow on, got %v", err)
	}
}

// TestTheStandingWordsRenderWhileTheAskIsInFlight pins the wait law
// (#52/#47): the multi-second wait of placing or waking says what it
// is doing — the standing words reach the browser before the door's
// ask answers, so the wait never reads as a hang. The fake door holds
// the ask until the test has read the opening half of the page: if the
// words waited for the ask, no opening would ever arrive.
func TestTheStandingWordsRenderWhileTheAskIsInFlight(t *testing.T) {
	fs := newFakeServer(t)
	release := make(chan struct{})
	releaseAsk := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseAsk) // a failed pin must not leave the ask held and the shutdown waiting
	fs.create = func(w http.ResponseWriter, _ int) {
		<-release // hold the ask in flight until the page's opening is read
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"sandbox_id":"vm123","expires_at":9999999999,"state":"running"}`)
	}
	openerLog, _ := fakeSetupEnv(t)
	preInstallThePinnedBuild(t) // the finished drive carries past the Desktop-install step (#53)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.PostForm(strings.TrimSuffix(pageURL, "/")+"/continue", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	// the opening half streams: read it as it arrives, while the ask
	// is still being held in flight
	var opening strings.Builder
	chunk := make([]byte, 4096)
	for !strings.Contains(opening.String(), "Placing a VM …") {
		n, err := resp.Body.Read(chunk)
		opening.Write(chunk[:n])
		if err != nil {
			t.Fatalf("the standing words must arrive while the ask is in flight, got:\n%s", opening.String())
		}
	}
	// the ask is provably in flight now: it has arrived at the door
	// (poll for its arrival, bounded) and cannot answer while held —
	// and the standing words above were already on the page
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if asks, _ := fs.ensureCounts(); asks == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if asks, _ := fs.ensureCounts(); asks != 1 {
		t.Fatalf("the held ask must be the door's first and only one, got %d asks", asks)
	}
	releaseAsk()
	rest, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	full := opening.String() + string(rest)
	if !strings.Contains(full, "Your VM is ready.") {
		t.Fatalf("the landed truth renders once the ask answers, got:\n%s", full)
	}
	submitForm(t, pageURL, "/ready", nil) // the landed page's button carries the flow on
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("an ensured machine must carry the flow on, got %v", err)
	}
}

// TestTheQuotaRefusalRendersPlainWordsWithTheWayForward pins the ask's
// refusal (#52/#47): a Customer at their machine quota reads the fact
// and the way forward in the wizard's plain-words family — the door's
// own way forward, adapted to the page: the listing with its raw ids
// and the slot-freeing kill stay at the terminal, where the Customer
// can act on them, and the way back into the act is named. The refusal
// never ends the flow and is never retried (the door's own law).
func TestTheQuotaRefusalRendersPlainWordsWithTheWayForward(t *testing.T) {
	fs := newFakeServer(t)
	fs.live = []string{"vmtaken"} // the quota is already used
	fs.create = fakeQuotaRefusal
	body, _, done := continueAsStored(t, fs)

	// the fact is the server's own detail — the same fact the door's
	// terminal couplet renders — and the way forward is the family's
	if !strings.Contains(body, "quota reached (1 live VM)") {
		t.Fatalf("the quota refusal must state the fact, got:\n%s", body)
	}
	for _, want := range []string{"zert ls lists your VMs", "zert kill all frees a slot", "start zert setup again"} {
		if !strings.Contains(body, want) {
			t.Fatalf("the quota refusal must carry its way forward, want %q, got:\n%s", want, body)
		}
	}
	// the door's terminal rendering — the ruled listing with its raw
	// ids — has no place on the page
	for _, banned := range []string{"your VMs:", "LIVE", "vmtaken", "zert kill <id>"} {
		if strings.Contains(body, banned) {
			t.Fatalf("the page speaks the family's words, never the terminal's %q, got:\n%s", banned, body)
		}
	}
	// the refusal is final: one ask, never retried, and the flow stays
	// open — asking again is the Customer's choice
	if asks, _ := fs.ensureCounts(); asks != 1 {
		t.Fatalf("a refusal is an answer, never retried — the door's own law, got %d asks", asks)
	}
	select {
	case err := <-done:
		t.Fatalf("the quota refusal must not end the flow, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}
}

// TestAMachineUnansweredByTheDoorIsRetriedNotDeadEnds pins the
// non-quota refusal's shape (#52): an ask the door could not answer
// says so in the family's own words — never the door's own error
// reason, which can carry what the page's law forbids — and offers
// the retry, because asking again is the same question (GLOSSARY's
// Ensure). The refusal never ends the flow.
func TestAMachineUnansweredByTheDoorIsRetriedNotDeadEnds(t *testing.T) {
	fs := newFakeServer(t)
	fs.create = fakeUnansweredAsk
	body, _, done := continueAsStored(t, fs)

	if !strings.Contains(body, "Preparing your VM didn't work.") {
		t.Fatalf("an unanswered ask must say so in the family's words, got:\n%s", body)
	}
	if strings.Contains(body, "the server did not answer") {
		t.Fatalf("the door's own reason never reaches the page, got:\n%s", body)
	}
	if !strings.Contains(body, "<form") || !strings.Contains(body, "Try again") {
		t.Fatalf("an unanswered ask is a retry, not a dead end, got:\n%s", body)
	}
	select {
	case err := <-done:
		t.Fatalf("an unanswered ask must not end the flow, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}
}

// TestTheFailedAsksRetryReAsksTheDoor pins the retry the failed ask's
// page offers (#52): posting it runs the ensure step again — the door
// asked once more, the standing words rendered again — and the login
// engine is never part of the retry: the step's engine is the door.
func TestTheFailedAsksRetryReAsksTheDoor(t *testing.T) {
	fs := newFakeServer(t)
	fs.create = fakeUnansweredAsk
	openerLog, loginLog := fakeSetupEnv(t)
	if err := saveCredentials(&Credentials{Host: fs.URL, Email: "bob@example.com", Token: testToken}); err != nil {
		t.Fatal(err)
	}
	runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	failed := submitForm(t, pageURL, "/continue", nil)
	if !strings.Contains(failed, "Preparing your VM didn't work.") {
		t.Fatalf("the first ask must refuse in the family's words, got:\n%s", failed)
	}
	retried := submitForm(t, pageURL, "/ensure", nil)
	if !strings.Contains(retried, "Placing a VM …") {
		t.Fatalf("the retry must render the standing words again, got:\n%s", retried)
	}
	if !strings.Contains(retried, "Preparing your VM didn't work.") {
		t.Fatalf("a door that keeps refusing keeps the family's refusal, got:\n%s", retried)
	}
	if asks, _ := fs.ensureCounts(); asks != 2 {
		t.Fatalf("the retry asks the door once more, got %d asks", asks)
	}
	if _, err := os.Stat(loginLog); err == nil {
		t.Fatalf("the retry asks the door, never the login engine:\n%s", readLog(t, loginLog))
	}
}

// TestAContinueWithNoStoredAccountNeverReachesAnEngine pins the step's
// boundary: a continue-as with no account stored on this computer is
// refused in the family's words — the credential ask, never a raw
// refusal — and neither engine runs: no door ask, no login spawn.
func TestAContinueWithNoStoredAccountNeverReachesAnEngine(t *testing.T) {
	fs := newFakeServer(t)
	openerLog, loginLog := fakeSetupEnv(t)
	runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	body := submitForm(t, pageURL, "/continue", nil)
	if !strings.Contains(body, "Log in with your email and password") {
		t.Fatalf("a continue with no stored account must land on the credential ask, got:\n%s", body)
	}
	if asks, _ := fs.ensureCounts(); asks != 0 {
		t.Fatalf("no account means no door ask, got %d asks", asks)
	}
	if _, err := os.Stat(loginLog); err == nil {
		t.Fatalf("no account means no login spawn:\n%s", readLog(t, loginLog))
	}
}
