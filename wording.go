package main

import (
	"errors"
	"fmt"
)

// The cross-command wordings: every customer-facing truth two paths
// share is spelled once here, as a refusal — the fact the Customer
// hit plus the way forward past it, the two fragments the couplet
// renders as two lines (style.go). See ADR-0001.

// The shared way-back fragments, spelled once each — a second spelling
// is a wording drift waiting to happen (one wording per truth).
const (
	// runLogin is the way back into every session truth — the expired
	// one and the never-happened one.
	runLogin = "run `zert login`"

	// lsShows is the way forward every listing anomaly points at: the
	// technical listing reports what the server says, and no command
	// guesses past it.
	lsShows = "`zert ls` shows what the server says"
)

// refusal is the wording shape: the fact, then the way forward. Its
// Error is the plain form — the identical fragments a pipe prints —
// so an error's message and its rendering can never drift apart.
type refusal struct {
	fact string
	way  string
}

// coupletLayout is the refusal shape's one layout: the fact alone
// when no way forward is named, else the fact with the way forward
// indented two spaces on the line below — the indent joins the way
// before the row renderer runs, like the columns' padding. Both
// forms build on it: the plain error message renders each fragment
// as its own bytes (fmt.Sprint, the identity for one fragment), the
// colored couplet (style.go) passes the couplet's colors — so the
// pipe and the TTY print the same layout and the two forms cannot
// drift apart (ADR-0006: one wording in both modes). The renderers
// share the color library's own Sprint signature.
func coupletLayout(fact, way string, renderFact, renderWay func(...any) string) string {
	if way == "" {
		return renderFact(fact)
	}
	return renderFact(fact) + "\n" + renderWay("  "+way)
}

func (r *refusal) Error() string {
	return coupletLayout(r.fact, r.way, fmt.Sprint, fmt.Sprint)
}

var (
	// errSessionExpired is the 401 truth: the session is gone and
	// `zert login` is the way back. The API's HTTP 401 mapping and the
	// tunnel's 4401 close code are the same rule on two wires.
	errSessionExpired = &refusal{fact: "session expired", way: runLogin}

	// errVMGone is the gone-machine truth: the machine is ended — which
	// no lease lapse ever does (ADR-0004) — and `zert vm`, whose one
	// ask places a new one, is the way back.
	errVMGone = &refusal{fact: "your VM is gone", way: "`zert vm` places a new one"}

	// errInvalidVMID is the id guard kill and tunnel share: a word that
	// is neither the stable name nor a valid id is refused before any
	// ask is made.
	errInvalidVMID = &refusal{fact: "invalid VM id"}

	// errUnusualListing is the several-row truth: a listing this command
	// cannot answer is a server-side anomaly, admitted and pointed at
	// `zert ls`, never guessed from — see ADR-0001.
	errUnusualListing = &refusal{fact: "your machine listing is unusual", way: lsShows}

	// errSeveralMachinesNoCopy is the copy arms' several-machine
	// refusal: a file must never land on or leave a machine the
	// Customer did not choose — see ADR-0001.
	errSeveralMachinesNoCopy = &refusal{
		fact: "several machines are listed — refusing to copy to or from one you did not choose",
		way:  lsShows,
	}

	// errNotLoggedIn is the no-credentials truth: nothing is stored
	// yet, and `zert login` is the way in. requireLogin prints and
	// exits on it (the error funnel is unreachable there); the tunnel's
	// own target resolution returns it.
	errNotLoggedIn = &refusal{fact: "not logged in", way: runLogin}
)

// coupletFragments splits any error into the couplet's two lines: a
// refusal carries its own fact and way forward; any other error is a
// fact alone.
func coupletFragments(err error) (fact, way string) {
	var r *refusal
	if errors.As(err, &r) {
		return r.fact, r.way
	}
	return err.Error(), ""
}

// errCouplet renders any error in the refusal shape — the one funnel
// every error path and refusal stream renders through.
func errCouplet(err error) string {
	fact, way := coupletFragments(err)
	return couplet(fact, way)
}

// renderedRefusal is the refusal the caller's writer already printed —
// the quota composition: the couplet, the listing label, the ruled
// table, all rendered by the door before the error returns (ADR-0001:
// the door renders through the caller's writer and returns an
// ordinary error; it owns no exit policy). Typed so the one funnel
// can tell it from a refusal still to render: the funnel carries the
// exit and renders nothing, because a second fact beneath the listing
// is the same truth printed twice.
type renderedRefusal struct {
	fact string
}

func (r *renderedRefusal) Error() string { return r.fact }

// alreadyRendered is the funnel's one recognition rule: whether the
// error is a refusal the caller's writer already printed — render
// nothing, and let the ordinary error path carry the exit.
func alreadyRendered(err error) bool {
	var rr *renderedRefusal
	return errors.As(err, &rr)
}
