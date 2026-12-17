package main

import "errors"

// The cross-command wordings: every customer-facing truth two paths
// share is spelled once here, as a constructor — see ADR-0001.

var (
	// errSessionExpired is the 401 truth: the session is gone and
	// `zert login` is the way back. The API's HTTP 401 mapping and the
	// tunnel's 4401 close code are the same rule on two wires.
	errSessionExpired = errors.New("session expired — run `zert login`")

	// errVMGone is the gone-machine truth: the machine is ended — which
	// no lease lapse ever does (ADR-0004) — and `zert vm`, whose one ask
	// places a new one, is the way back.
	errVMGone = errors.New("your vm is gone — `zert vm` places a new one")

	// errInvalidVMID is the id guard kill and tunnel share: a word that
	// is neither the stable name nor a valid id is refused before any
	// ask is made.
	errInvalidVMID = errors.New("invalid vm id")

	// errUnusualListing is the several-row truth: a listing this command
	// cannot answer is a server-side anomaly, admitted and pointed at
	// `zert ls`, never guessed from — see ADR-0001.
	errUnusualListing = errors.New("your machine listing is unusual — `zert ls` shows what the server says")

	// errSeveralMachinesNoCopy is the copy arms' several-machine
	// refusal: a file must never land on or leave a machine the Customer
	// did not choose — see ADR-0001.
	errSeveralMachinesNoCopy = errors.New("several machines are listed — refusing to copy to or from one you did not choose; `zert ls` shows what the server says")
)
