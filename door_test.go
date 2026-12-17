package main

// The door module's suite: the ensure ask and its outcome story, pinned
// once at the module's interface — askMachine, "give me my machine" —
// against the existing door fake, which models the door's ensure contract
// (what was asked, what woke, what was placed). No command runner, no
// credentials, no ssh binary is involved: the door takes an api value,
// and what a test observes is what crosses the door — the asks it
// received, what was placed, the story told to the writer the caller
// handed over — never how the module is assembled.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// askMachine discarding is the caller that renders nothing: the stable
// name's choice, taken here so the cases below assert only what their
// own writer saw.
func askQuietly(a api) (*vmRow, doorOutcome, error) {
	return askMachine(a, io.Discard, io.Discard)
}

// TestDoorAskOutcomes pins the three outcomes once, one per starting
// state: the machine plus which of the three things the ask did —
// answered as-is, woken, or placed — and the one verb row each outcome
// answers, (verb, detail) rendered in the style module's dim in-flight
// shape, told to the caller's writer once the ask has answered. The
// outcome comes from the door, never from a caller's guess at a
// listing: unanswerable rows answer nothing, so a listing whose rows
// are all unanswerable is told as placing, matching what the ask then
// does. A several-row listing is the second ask's question (landing
// (b) of spec #30): the first ask proceeds — the door answers the
// machine — and the story is the outcome's, never a refusal.
func TestDoorAskOutcomes(t *testing.T) {
	cases := []struct {
		name    string
		live    []string
		asleep  []string
		expired []string
		want    doorOutcome
		wantVM  string
		verb    string
		detail  string
		notSay  string
	}{
		{
			name:   "a running machine is answered as it was",
			live:   []string{"vmlive"},
			want:   doorAnswered,
			wantVM: "vmlive",
			verb:   "entering",
			detail: "your VM",
		},
		{
			name:   "a sleeping machine is woken under its own id",
			asleep: []string{"vms"},
			want:   doorWoken,
			wantVM: "vms",
			verb:   "waking",
			detail: "your VM …",
			notSay: "entering",
		},
		{
			name:   "a customer with nothing gets one placed",
			want:   doorPlaced,
			wantVM: "vm123",
			verb:   "placing",
			detail: "a VM …",
			notSay: "entering",
		},
		{
			name:    "an unanswerable row is not a machine: one is placed",
			expired: []string{"vmdead"},
			want:    doorPlaced,
			wantVM:  "vm123",
			verb:    "placing",
			detail:  "a VM …",
			notSay:  "entering",
		},
		{
			name:   "a several-row listing still gets its machine answered",
			live:   []string{"vmA", "vmB"},
			want:   doorAnswered,
			wantVM: "vmA",
			verb:   "entering",
			detail: "your VM",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fs := newFakeServer(t)
			fs.live = tc.live
			fs.asleep = tc.asleep
			fs.expired = tc.expired

			// the fragments are mode-independent; force plain so the
			// exact-byte pin holds however the suite's stdout is wired
			withNoColor(t, true)
			var stderr bytes.Buffer
			vm, outcome, err := askMachine(api{host: fs.URL}, &stderr, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			if outcome != tc.want {
				t.Fatalf("outcome = %v, want %v", outcome, tc.want)
			}
			if vm.SandboxID != tc.wantVM {
				t.Fatalf("the ask must answer the Customer's machine %s, got %s", tc.wantVM, vm.SandboxID)
			}
			if got, want := stderr.String(), verbRow(tc.verb, tc.detail)+"\n"; got != want {
				t.Fatalf("the story told to the caller's writer = %q, want %q", got, want)
			}
			if tc.notSay != "" && strings.Contains(stderr.String(), tc.notSay) {
				t.Fatalf("the story must never say %q, got %q", tc.notSay, stderr.String())
			}
			asks, placed := fs.ensureCounts()
			if asks != 1 {
				t.Fatalf("the ask is exactly one ensure call, got %d", asks)
			}
			if outcome == doorPlaced {
				if len(placed) != 1 || placed[0] != tc.wantVM {
					t.Fatalf("a placed outcome must place the one machine, placed %v", placed)
				}
			} else if len(placed) != 0 {
				t.Fatalf("%v places nothing, placed %v", outcome, placed)
			}
		})
	}
}

// TestDoorVerbRowsAreTheSameFragmentsPiped is the fold-in's diff
// verification on the verb column, as the prototype did it by hand: the
// story piped (NoColor on, what a pipe or NO_COLOR makes of it) must be
// the color-forced rendering's identical fragments, attributes
// stripped — one wording everywhere, no restyling for plain mode. A
// story carries no clock, so two renders cannot drift apart by a
// second; each render gets its own sleeper, because the first ask is
// the one that wakes it.
func TestDoorVerbRowsAreTheSameFragmentsPiped(t *testing.T) {
	run := func() string {
		fs := newFakeServer(t)
		fs.asleep = []string{"vms"}
		var stderr bytes.Buffer
		if _, _, err := askMachine(api{host: fs.URL}, &stderr, &stderr); err != nil {
			t.Fatal(err)
		}
		return stderr.String()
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

// TestDoorStoryToleratesTheStaleSnapshot pins story 26's mechanism: a
// snapshot that disagrees with the ask loses — see ADR-0001.
func TestDoorStoryToleratesTheStaleSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name     string
		live     []string
		asleep   []string
		answered string
		notSay   string
	}{
		{
			// the snapshot says live, so a snapshot-derived story would
			// say entering — but the ask answered a machine no row names,
			// and entering is a story this ask cannot back
			name:     "a snapshot that says live loses to an ask that answers an unlisted machine",
			live:     []string{"ghost"},
			answered: "vmreal",
			notSay:   "entering",
		},
		{
			// the snapshot says asleep, so a snapshot-derived story would
			// say waking — but nothing was woken: the ask answered a
			// machine no row names
			name:     "a snapshot that says asleep loses the same way",
			asleep:   []string{"ghost"},
			answered: "vmreal",
			notSay:   "waking",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := newFakeServer(t)
			fs.live = tc.live
			fs.asleep = tc.asleep
			fs.create = func(w http.ResponseWriter, _ int) {
				w.WriteHeader(201)
				json.NewEncoder(w).Encode(map[string]any{
					"sandbox_id": tc.answered, "expires_at": json.Number("9999999999"),
					"state": "running",
				})
			}

			var stderr bytes.Buffer
			vm, outcome, err := askMachine(api{host: fs.URL}, &stderr, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			if vm.SandboxID != tc.answered {
				t.Fatalf("the ask answers the machine it answered, got %s", vm.SandboxID)
			}
			if outcome != doorPlaced {
				t.Fatalf("an id no listed row names is a placed outcome — the story the ask did — got %v", outcome)
			}
			story := stderr.String()
			if !strings.Contains(story, "placing") {
				t.Fatalf("the story must be the ask's (placing), got %q", story)
			}
			if strings.Contains(story, tc.notSay) {
				t.Fatalf("the story must never say %q — the snapshot's word, not the ask's, got %q", tc.notSay, story)
			}
		})
	}
}

// TestDoorAsksFromItsOwnSnapshot pins that the door takes its own
// listing snapshot before the ask — see ADR-0001.
func TestDoorAsksFromItsOwnSnapshot(t *testing.T) {
	fs := newFakeServer(t)
	fs.asleep = []string{"vms"}

	vm, outcome, err := askQuietly(api{host: fs.URL})
	if err != nil {
		t.Fatal(err)
	}
	if outcome != doorWoken || vm.SandboxID != "vms" {
		t.Fatalf("the sleeper must be woken under its own id, got %v %s", outcome, vm.SandboxID)
	}
	fs.mu.Lock()
	live, asleep := append([]string(nil), fs.live...), append([]string(nil), fs.asleep...)
	fs.mu.Unlock()
	if len(asleep) != 0 || len(live) != 1 || live[0] != "vms" {
		t.Fatalf("the ask must wake the sleeper, live=%v asleep=%v", live, asleep)
	}
}

// TestEnsureTwiceAnswersSameMachine, moved from the vm suite to the seam
// that owns the contract: POST /v1/vm is the ensure ask, so a second ask
// must answer the machine the first one placed — never place a second —
// and the outcome story must tell which of the two happened. The fake
// places a machine only when the account has none, so "the second ask
// placed nothing" is read off fs.placed.
func TestEnsureTwiceAnswersSameMachine(t *testing.T) {
	fs := newFakeServer(t)

	first, outcome, err := askQuietly(api{host: fs.URL})
	if err != nil {
		t.Fatal(err)
	}
	second, outcome2, err := askQuietly(api{host: fs.URL})
	if err != nil {
		t.Fatal(err)
	}

	if first.SandboxID != second.SandboxID || first.SandboxID != "vm123" {
		t.Fatalf("both asks must answer the same machine, got %s then %s", first.SandboxID, second.SandboxID)
	}
	if outcome != doorPlaced || outcome2 != doorAnswered {
		t.Fatalf("the story must answer placed then answered-as-is, got %v then %v", outcome, outcome2)
	}
	asks, placed := fs.ensureCounts()
	if len(placed) != 1 || placed[0] != "vm123" {
		t.Fatalf("the second ask must place nothing, placements: %v", placed)
	}
	if asks != 2 {
		t.Fatalf("each ask must reach the door, want 2 POSTs, got %d", asks)
	}
}

// The retry shape, pinned here once: exactly one retry, and only on a
// 502 — see ADR-0001.

func TestEnsure502RetriesOnce(t *testing.T) {
	fs := newFakeServer(t)
	fs.create = func(w http.ResponseWriter, tries int) {
		if tries == 1 {
			http.Error(w, `{"detail":"failed to bootstrap VM, try again"}`, 502)
			return
		}
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]any{"sandbox_id": "vm123", "expires_at": json.Number("9999999999"), "state": "running"})
	}

	vm, _, err := askQuietly(api{host: fs.URL})
	if err != nil {
		t.Fatalf("502 retry should succeed, got %v", err)
	}
	if vm.SandboxID != "vm123" {
		t.Fatalf("the retried ask must answer the machine, got %s", vm.SandboxID)
	}
	if asks, _ := fs.ensureCounts(); asks != 2 {
		t.Fatalf("the retry is one more ask: want 2 POSTs, got %d", asks)
	}
}

// TestEnsure502RetryPlacesOneMachine routes the headline through the
// retry itself: an ask that dies on the door's far side (502) places
// nothing, the retry places the one machine, and a later ask answers
// that same machine without placing anything — the retried bad-gateway
// answer returns the Customer's one machine, never a second.
func TestEnsure502RetryPlacesOneMachine(t *testing.T) {
	fs := newFakeServer(t)
	fs.create = func(w http.ResponseWriter, tries int) {
		fs.mu.Lock()
		placed := len(fs.placed) > 0
		fs.mu.Unlock()
		if !placed {
			if tries == 1 {
				// the ask reached the door and died past it: the
				// bootstrap failed, so nothing was placed
				http.Error(w, `{"detail":"failed to bootstrap VM, try again"}`, 502)
				return
			}
			fs.mu.Lock()
			fs.placed = append(fs.placed, "vm123")
			fs.mu.Unlock()
		}
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]any{
			"sandbox_id": "vm123", "expires_at": json.Number("9999999999"),
			"state": "running",
		})
	}

	if _, _, err := askQuietly(api{host: fs.URL}); err != nil {
		t.Fatalf("502 retry should succeed, got %v", err)
	}
	if _, _, err := askQuietly(api{host: fs.URL}); err != nil {
		t.Fatal(err)
	}
	asks, placed := fs.ensureCounts()
	if len(placed) != 1 || placed[0] != "vm123" {
		t.Fatalf("retry places the one machine, later asks place nothing: %v", placed)
	}
	if asks != 3 {
		t.Fatalf("want 3 asks (502, retry, later ask), got %d", asks)
	}
}

// TestEnsureRefusalNotRetried pins that a refusal is final: the ensure
// refusals (400 no/invalid pubkey, 429 rate-limited, 503 wake/arm failed)
// place nothing and are never retried — only the bad gateway asks again.
func TestEnsureRefusalNotRetried(t *testing.T) {
	for _, code := range []int{400, 429, 503} {
		fs := newFakeServer(t)
		fs.create = func(w http.ResponseWriter, _ int) {
			http.Error(w, `{"detail":"refused"}`, code)
		}

		_, _, err := askQuietly(api{host: fs.URL})
		if err == nil {
			t.Fatalf("%d: want the refusal as an error", code)
		}
		asks, placed := fs.ensureCounts()
		if asks != 1 {
			t.Fatalf("%d: a refusal must not be retried, got %d asks", code, asks)
		}
		if len(placed) != 0 {
			t.Fatalf("%d: a refusal places nothing, got %v", code, placed)
		}
	}
}

// TestEnsure502RetriedOnceOnly pins the retry's shape: the 502 keeps its
// trigger and its single attempt — a door that answers 502 twice gets two
// asks, never a third.
func TestEnsure502RetriedOnceOnly(t *testing.T) {
	fs := newFakeServer(t)
	fs.create = func(w http.ResponseWriter, _ int) {
		http.Error(w, `{"detail":"failed to bootstrap VM, try again"}`, 502)
	}

	_, _, err := askQuietly(api{host: fs.URL})
	if err == nil || !strings.Contains(err.Error(), "bootstrap") {
		t.Fatalf("want the 502 word after one retry, got %v", err)
	}
	if asks, _ := fs.ensureCounts(); asks != 2 {
		t.Fatalf("the retry is one attempt: want 2 asks, got %d", asks)
	}
}

// TestEnsureRequiresRunningState pins the response contract's one promise
// about the machine: every 201 hands over a running machine, whatever
// outcome got it there. A door that answers any other state word is not
// obeying the ensure contract, and the CLI refuses to hand the machine
// over.
func TestEnsureRequiresRunningState(t *testing.T) {
	fs := newFakeServer(t)
	fs.create = func(w http.ResponseWriter, _ int) {
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]any{
			"sandbox_id": "vm123", "expires_at": json.Number("9999999999"),
			"state": "asleep",
		})
	}

	_, _, err := askQuietly(api{host: fs.URL})
	if err == nil || !strings.Contains(err.Error(), "not running") {
		t.Fatalf("want a not-running refusal, got %v", err)
	}
}

// TestEnsureRejectsMaliciousID pins the id guard at the door: the id the
// response carries is refused unless it passes validSandboxID, before any
// path can put it into an ssh argv. (The no-ssh half of the old vm-suite
// pin stays there: TestVMNoSpawnOnMaliciousID.)
func TestEnsureRejectsMaliciousID(t *testing.T) {
	fs := newFakeServer(t)
	fs.create = func(w http.ResponseWriter, _ int) {
		w.WriteHeader(201)
		io.WriteString(w, `{"sandbox_id":"x; touch /tmp/pwned","expires_at":9999999999,"state":"running"}`)
	}
	_, _, err := askQuietly(api{host: fs.URL})
	if err == nil || !strings.Contains(err.Error(), "invalid VM id") {
		t.Fatalf("want invalid-vm-id error, got %v", err)
	}
}

// TestDoorWhichRowAnswers pins the second ask's typed answer at the
// door's interface — see ADR-0001.
func TestDoorWhichRowAnswers(t *testing.T) {
	cases := []struct {
		name     string
		live     []string
		asleep   []string
		creating []string
		expired  []string
		want     doorRowAnswer
		wantVM   string // "" — the answer names no machine
	}{
		{
			name: "an empty listing answers none",
			want: doorRowNone,
		},
		{
			name:   "one running row is the machine",
			live:   []string{"vmlive"},
			want:   doorRowMachine,
			wantVM: "vmlive",
		},
		{
			name:   "one sleeping row is the machine",
			asleep: []string{"vms"},
			want:   doorRowMachine,
			wantVM: "vms",
		},
		{
			name:     "one row mid-create is the machine",
			creating: []string{"vmc"},
			want:     doorRowMachine,
			wantVM:   "vmc",
		},
		{
			// the unknown-state honesty starts here: a single row is
			// the machine even when its state word is one this build
			// does not know — the caller reports the row's state, so
			// a clock-run-out row is reported as the state it carries,
			// never as "no machine"
			name:    "one unanswerable row is still the machine, its state the caller's to report",
			expired: []string{"vmdead"},
			want:    doorRowMachine,
			wantVM:  "vmdead",
		},
		{
			// the anomaly, typed: the one-machine law says the
			// Customer has one machine, so two rows that both answer
			// are a server-side anomaly — the answer admits it instead
			// of naming whichever row sorted first
			name: "several answerable rows are a typed ambiguity, never rows[0]",
			live: []string{"vmA", "vmB"},
			want: doorRowSeveral,
		},
		{
			name:   "a running row and a sleeper are the same typed ambiguity",
			live:   []string{"vmlive"},
			asleep: []string{"vms"},
			want:   doorRowSeveral,
		},
		{
			name:    "the one answerable row among unanswerable ones is the machine",
			live:    []string{"vmlive"},
			expired: []string{"vmdead"},
			want:    doorRowMachine,
			wantVM:  "vmlive",
		},
		{
			// the typed ambiguity is several machines the door could
			// answer: two being made answer like two running ones
			name:     "several rows mid-create are the same typed ambiguity",
			creating: []string{"vmA", "vmB"},
			want:     doorRowSeveral,
		},
		{
			// several unanswerable rows are not the several-machine
			// anomaly — the Customer has no machine the door could
			// answer, let alone several, so the answer says so typed:
			// the copy arms read it as none and let the ask place,
			// status admits the listing as unusual
			name:    "several rows with nothing answerable answer unanswerable rows, not the anomaly",
			expired: []string{"vmA", "vmB"},
			want:    doorRowUnanswerable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fs := newFakeServer(t)
			fs.live = tc.live
			fs.asleep = tc.asleep
			fs.creating = tc.creating
			fs.expired = tc.expired

			which, row, err := askWhichRow(api{host: fs.URL})
			if err != nil {
				t.Fatal(err)
			}
			if which != tc.want {
				t.Fatalf("the ask answered %v, want %v", which, tc.want)
			}
			if tc.wantVM == "" && row != nil {
				t.Fatalf("%v names no machine, got the row %s", which, row.SandboxID)
			}
			if tc.wantVM != "" && (row == nil || row.SandboxID != tc.wantVM) {
				t.Fatalf("the ask must name the machine %s, got %v", tc.wantVM, row)
			}
			if asks, placed := fs.ensureCounts(); asks != 0 || len(placed) != 0 {
				t.Fatalf("reading the listing places nothing and asks for nothing, got %d asks, placed %v", asks, placed)
			}
		})
	}
}

// TestEnsureQuota409ShowsList pins the quota refusal's whole story —
// the door's message, the Customer's listing and the way forward —
// rendering through the refusal writer the caller handed the ask —
// see ADR-0001.
func TestEnsureQuota409ShowsList(t *testing.T) {
	fs := newFakeServer(t)
	fs.create = func(w http.ResponseWriter, _ int) {
		http.Error(w, `{"detail":"quota reached (1 live VM)"}`, 409)
	}

	var stderr bytes.Buffer
	_, _, err := askMachine(api{host: fs.URL}, &stderr, &stderr)
	if err == nil || !strings.Contains(err.Error(), "quota reached") {
		t.Fatalf("want quota-reached error, got %v", err)
	}
	var ee *exitError
	if errors.As(err, &ee) {
		t.Fatalf("the door owns no exit policy: the quota refusal must be an ordinary error, got %T", err)
	}
	// the refusal the door already rendered returns typed, so the one
	// funnel carries the exit without rendering the fact a second
	// time — the Customer read the couplet, the label and the table,
	// and a second red fact beneath the table is the same truth
	// printed twice (wording.go's renderedRefusal)
	if !alreadyRendered(err) {
		t.Fatalf("the rendered refusal must return typed for the funnel to recognize, got %T", err)
	}
	story := stderr.String()
	if got := strings.Count(story, "quota reached"); got != 1 {
		t.Fatalf("the fact renders exactly once — the recognized return makes the door's rendering the whole story, got %d occurrences in %q", got, story)
	}
	if !strings.Contains(story, "quota reached (1 live VM)") {
		t.Fatalf("the door's refusal message must render to the caller's writer, got %q", story)
	}
	if !strings.Contains(story, "your VMs:") || !strings.Contains(story, "LIVE") {
		t.Fatalf("the listing must render to the caller's writer, got %q", story)
	}
	if !strings.Contains(story, "─") {
		t.Fatalf("the listing beneath the refusal is the ruled table, got %q", story)
	}
	if strings.Contains(story, "hint:") {
		t.Fatalf("the way forward is the couplet's dim line, not a hint: prefix, got %q", story)
	}
	if !strings.Contains(story, "\n  zert ls lists your VMs") {
		t.Fatalf("the way forward must be the couplet's indented second line, got %q", story)
	}
	if strings.Contains(story, "attach") {
		t.Fatalf("quota-409 hint must not teach the removed attach command, got %q", story)
	}
	if !strings.Contains(story, "zert ls") {
		t.Fatalf("quota-409 hint must state a way forward that is not attach, got %q", story)
	}
	if !strings.Contains(story, "zert kill <id>") {
		t.Fatalf("quota-409 hint must still offer zert kill, got %q", story)
	}
	if asks, _ := fs.ensureCounts(); asks != 1 {
		t.Fatalf("a 409 refusal must not be retried, got %d asks", asks)
	}
}

// TestQuotaListingNeverCallsARowExpired pins the quota listing's label:
// a clock-run-out row is never called expired — see ADR-0004.
func TestQuotaListingNeverCallsARowExpired(t *testing.T) {
	fs := newFakeServer(t)
	fs.expired = []string{"vmA", "vmB"}
	fs.create = func(w http.ResponseWriter, _ int) {
		http.Error(w, `{"detail":"quota reached (2 live VMs)"}`, 409)
	}

	var stderr bytes.Buffer
	_, _, err := askMachine(api{host: fs.URL}, &stderr, &stderr)
	if err == nil || !strings.Contains(err.Error(), "quota reached") {
		t.Fatalf("want quota-reached error, got %v", err)
	}
	story := stderr.String()
	if !strings.Contains(story, "your VMs:") || !strings.Contains(story, "vmA") {
		t.Fatalf("the refusal must render the listing that names the machines, got %q", story)
	}
	if strings.Contains(story, "expired") {
		t.Fatalf("a clock-run-out row is never called expired on the quota path, got %q", story)
	}
	if !strings.Contains(story, "unanswerable") {
		t.Fatalf("the listing must name the clock-run-out row's answer, got %q", story)
	}
}
