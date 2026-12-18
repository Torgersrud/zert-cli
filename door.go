package main

// The door module: every path that needs the Customer's machine asks
// here, through two asks (askMachine, askWhichRow), and the ask's whole
// story — outcome derivation, wordings, refusals, row predicates —
// lives once in this file. See ADR-0001.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// doorOutcome is which of the three things the ensure ask did. The 201
// body never carries an outcome word (state is always "running" by
// then), so the module derives it from the ask's own id against the
// pre-ask snapshot — see ADR-0001.
type doorOutcome int

const (
	// doorAnswered: the machine was already there, running, and the ask
	// handed it back as it was.
	doorAnswered doorOutcome = iota + 1

	// doorWoken: the machine was Asleep and the ask woke it.
	doorWoken

	// doorPlaced: nothing answerable was listed and the ask placed a
	// machine.
	doorPlaced
)

func (o doorOutcome) String() string {
	switch o {
	case doorAnswered:
		return "answered as-is"
	case doorWoken:
		return "woken"
	case doorPlaced:
		return "placed"
	}
	return "unknown outcome"
}

// story is the outcome's one answer, the verb row the path speaks
// while the ask's effect is in flight: verb and detail, not a sentence.
// The story stays the door's (ADR-0001); the dim in-flight shape is the
// style module's.
func (o doorOutcome) story() (verb, detail string) {
	switch o {
	case doorAnswered:
		return "entering", "your VM"
	case doorWoken:
		return "waking", "your VM …"
	case doorPlaced:
		return "placing", "a VM …"
	}
	return "", ""
}

// askMachine is the door's first ask: "give me my machine" — the machine
// plus which of the three outcomes happened. Silence on the story writer
// is a caller choice (the stable name passes io.Discard); a refusal's
// way forward is never silenced — every caller hands its real error
// stream. See ADR-0001.
func askMachine(a api, story, refusal io.Writer) (*vmRow, doorOutcome, error) {
	rows, err := listVMs(a)
	if err != nil {
		return nil, 0, err
	}
	vm, err := ensureVM(a, refusal)
	if err != nil {
		return nil, 0, err
	}
	outcome := askOutcome(rows, vm.SandboxID)
	verb, detail := outcome.story()
	fmt.Fprintln(story, verbRow(verb, detail))
	return vm, outcome, nil
}

// askOutcome derives the outcome from the ask's own id against the
// snapshot's rows — the snapshot can be stale; the id cannot. See
// ADR-0001.
func askOutcome(rows []vmRow, id string) doorOutcome {
	mine := rowsMatching(rows, func(r vmRow) bool { return r.SandboxID == id })
	switch {
	case len(rowsMatching(mine, rowIsAsleep)) > 0:
		return doorWoken
	case len(rowsMatching(mine, rowIsAnswerable)) > 0:
		return doorAnswered
	}
	return doorPlaced
}

// askWhichRow is the door's second ask: "which row is my machine" —
// answered typed: the machine, none, unanswerable rows, or a
// several-machine anomaly. The ask renders nothing and costs no ensure
// ask; the callers that read this answer decide what it means on their
// own paths (ADR-0001).
func askWhichRow(a api) (doorRowAnswer, *vmRow, error) {
	rows, err := listVMs(a)
	if err != nil {
		return 0, nil, err
	}
	switch {
	case len(rows) == 0:
		return doorRowNone, nil, nil
	case len(rows) == 1:
		// one row is the machine whatever state word it carries — see ADR-0001
		return doorRowMachine, &rows[0], nil
	}
	answerable := rowsMatching(rows, rowIsAnswerable)
	switch len(answerable) {
	case 0:
		return doorRowUnanswerable, nil, nil
	case 1:
		return doorRowMachine, &answerable[0], nil
	default:
		return doorRowSeveral, nil, nil
	}
}

// The row predicates, one flag test each — a sleep-model change edits a
// predicate here, never a loop elsewhere (ADR-0001).
var (
	// rowIsLive: the record's Live — the row counts: running or Asleep.
	rowIsLive = func(r vmRow) bool { return r.Live }

	rowIsAsleep = func(r vmRow) bool { return r.Asleep }

	// rowIsRunning: the awake half of Live — a machine running now. The
	// paths that dial a row the listing named ask this, never Live
	// alone, so a sleeper reaches the ask that wakes it instead of a
	// connection to a machine that is not there.
	rowIsRunning = func(r vmRow) bool { return r.Live && !r.Asleep }

	// rowIsAnswerable: a machine the door can answer — running, asleep,
	// or being made. Clock-run-out rows and state words this build has
	// never seen answer nothing.
	rowIsAnswerable = func(r vmRow) bool {
		return rowIsLive(r) || rowIsAsleep(r) || r.Creating
	}
)

func rowsMatching(rows []vmRow, keep func(vmRow) bool) []vmRow {
	var out []vmRow
	for _, r := range rows {
		if keep(r) {
			out = append(out, r)
		}
	}
	return out
}

// doorRowAnswer is the which-row ask's typed answer — see ADR-0001.
type doorRowAnswer int

const (
	// doorRowMachine: the listing names the Customer's one machine — a
	// single row whatever state it carries, or the one answerable row
	// among several.
	doorRowMachine doorRowAnswer = iota + 1

	doorRowNone

	// doorRowSeveral: the several-machine anomaly, answered typed so
	// every path admits it instead of acting on an arbitrary row
	// (ADR-0001).
	doorRowSeveral

	// doorRowUnanswerable: several rows, none of which answers — a
	// listing that names rows but no machine the door can answer.
	// Reads as none on the paths that act — see ADR-0001; status,
	// which only reads, admits the listing as unusual.
	doorRowUnanswerable
)

func (r doorRowAnswer) String() string {
	switch r {
	case doorRowMachine:
		return "machine"
	case doorRowNone:
		return "none"
	case doorRowSeveral:
		return "several"
	case doorRowUnanswerable:
		return "unanswerable rows"
	}
	return "unknown row answer"
}

// ensureVM is the wire ask itself — POST /v1/vm, the door's idempotent
// ensure. The response says what the machine is, never which of the
// three happened. See ADR-0001.
func ensureVM(a api, refusal io.Writer) (*vmRow, error) {
	resp, data, err := a.do("POST", "/v1/vm", map[string]any{})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusBadGateway {
		// idempotent ensure makes one 502 retry safe — refusals are answers, never retried (ADR-0001; docs/FOLLOWUPS.md)
		resp, data, err = a.do("POST", "/v1/vm", map[string]any{})
		if err != nil {
			return nil, err
		}
	}
	switch resp.StatusCode {
	case http.StatusCreated:
	case http.StatusConflict:
		// the quota refusal composes the shapes: the couplet — the
		// server's detail as the fact, the way forward dim below —
		// then the dim label on the Customer's listing, then the table.
		// It renders here, through the caller's writer, and returns
		// typed (wording.go's renderedRefusal) so the funnel carries
		// the exit without printing the fact a second time.
		fact := detail(data)
		fmt.Fprintln(refusal, couplet(fact,
			joinAsides("zert ls lists your VMs", "zert kill <id> (or zert kill all) frees a slot")))
		fmt.Fprintln(refusal, dimNote("your VMs:"))
		if rows, err := listVMs(a); err == nil {
			printVMs(refusal, rows)
		}
		return nil, &renderedRefusal{fact: fact}
	default:
		return nil, mapped(resp, data)
	}
	var out struct {
		SandboxID string  `json:"sandbox_id"`
		ExpiresAt float64 `json:"expires_at"`
		State     string  `json:"state"`
	}
	if err := json.Unmarshal(data, &out); err != nil || out.SandboxID == "" {
		return nil, errors.New("malformed ensure response")
	}
	if !validSandboxID(out.SandboxID) {
		return nil, errors.New("malformed server response: invalid VM id")
	}
	// every 201 outcome — created, woken or returned live — hands over a
	// running machine, so anything else is a door that did not keep the
	// contract, and the CLI refuses to enter it
	if out.State != "running" {
		return nil, errors.New("malformed ensure response: vm not running")
	}
	return &vmRow{SandboxID: out.SandboxID, ExpiresAt: out.ExpiresAt, Live: true}, nil
}
