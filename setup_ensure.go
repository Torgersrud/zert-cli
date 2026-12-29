package main

// The Setup flow's ensure step (#52, spec #47, ADR-0007): the wizard
// ensures the machine by asking the door's ask through the door's own
// engine — askMachine, the same ask every Entry makes — never a second
// implementation. The step sits in the flow's chain between the
// stable-name entry (#51) and the Desktop install (#53) — the spec's
// order (#47). The page carries the wait in the family's standing
// words (setup_pages.go, the door's own story family), streamed and
// flushed before the ask so a multi-second placing or waking says what
// it is doing and never reads as a hang; the ask's answer — or its
// refusal — renders in the same family when it lands. The engine's own
// semantics stay the engine's (ADR-0001): the single 502 retry, the
// never-retried refusals, the outcome derivation — relied on here,
// untouched.

import (
	"errors"
	"io"
	"net/http"
)

// ensureStep is the flow's ensure step, slotted after the stable-name
// entry (#51) and before the Desktop install (#53) — the spec's chain
// order (#47). The standing words render and flush while the ask is
// in flight; the ask answers into the landed words, and the flow
// continues on the page's button (/ready runs the steps that follow).
// keyNotes are the key step's sentences (#50), carried onto the landed
// page — the page this act lands on says what the key step did — and
// held for the continuation past the button, the one piece of state
// the act carries between requests (a fresh act re-derives it through
// the key step). A refusal or a failed ask renders its own page and
// leaves the flow open: the step is the ensure ask, and asking again
// is always the same question (GLOSSARY's Ensure).
func (w *wizard) ensureStep(rw http.ResponseWriter, email string, keyNotes ...string) {
	w.keyNotes = keyNotes
	a, err := ensureAPI()
	if err != nil {
		renderPage(rw, setupEnsureFailedPage())
		return
	}
	standing, err := ensureStanding(a)
	if err != nil {
		renderPage(rw, setupEnsureFailedPage())
		return
	}
	// the standing words first: the page says what the wait is doing
	// while the ask is in flight, so it never reads as a hang
	rw.Header().Set("content-type", "text/html; charset=utf-8")
	io.WriteString(rw, setupEnsureOpening(email, standing))
	if f, ok := rw.(http.Flusher); ok {
		f.Flush()
	}
	// the door's ask, through the door's engine. The story writer is
	// silent — the page has already spoken the standing words, in the
	// same family, in flight — and the refusal writer is silent
	// because the page is the wizard's surface: the way forward moves
	// there, rendered in the family's own words (below), never
	// dropped — the door's terminal couplet, ruled table and raw ids
	// have no place in the page's law.
	_, _, err = askMachine(a, io.Discard, io.Discard)
	if err != nil {
		var rr *renderedRefusal
		if errors.As(err, &rr) {
			io.WriteString(rw, setupQuotaRest(rr.fact))
			return
		}
		io.WriteString(rw, setupEnsureFailedRest())
		return
	}
	// the ask answered: the landed truth completes the page, and the
	// flow continues on the button — the steps that follow (#53's
	// Desktop install) render their own pages, so this response ends
	// here and /ready runs the rest of the chain
	io.WriteString(rw, setupEnsureLanded(keyNotes...))
}

// ensure is the step's retry path: the failed ask's page offers it,
// and the step runs again as the account stored on this computer —
// with the notes the act already carries.
func (w *wizard) ensure(rw http.ResponseWriter, r *http.Request) {
	email := ""
	if c, err := loadCredentials(); err == nil {
		email = c.Email
	}
	w.ensureStep(rw, email, w.keyNotes...)
}

// ready is the landed page's continue: the machine is ensured, and
// the steps that follow (#53's Desktop install) run now, as the
// account stored on this computer, carrying the key step's notes
// onto the pages the rest of the act lands on.
func (w *wizard) ready(rw http.ResponseWriter, r *http.Request) {
	email := ""
	if c, err := loadCredentials(); err == nil {
		email = c.Email
	}
	w.desktopStep(rw, email, w.keyNotes...)
}

// ensureStanding picks the standing words the page renders while the
// ask is in flight, from the machine's standing before the ask — the
// door's own which-row ask, typed; no second derivation is built
// here. A running machine comes back as it stands, an Asleep one
// woken, and having none gets one placed; which of the three actually
// happened stays the door's to derive, from the ask's own answer.
func ensureStanding(a api) (string, error) {
	answer, row, err := askWhichRow(a)
	if err != nil {
		return "", err
	}
	switch {
	case answer == doorRowMachine && rowIsRunning(*row):
		return setupEnsureAnswered, nil
	case answer == doorRowMachine && rowIsAsleep(*row):
		return setupEnsureWoken, nil
	}
	return setupEnsurePlaced, nil
}

// ensureAPI builds the door's api from the credentials this flow's
// authenticate step stored — the same host-and-token requireLogin
// builds for the command runners, read without the funnel's exit:
// the wizard's surface is the page, and an account that cannot be
// asked with is a plain-words failure there, never an os.Exit.
func ensureAPI() (api, error) {
	c, err := loadCredentials()
	if err != nil {
		return api{}, err
	}
	host := c.Host
	if !c.Insecure {
		h, err := checkHost(c.Host)
		if err != nil {
			return api{}, err
		}
		host = h
	}
	return api{host: host, token: c.Token}, nil
}
