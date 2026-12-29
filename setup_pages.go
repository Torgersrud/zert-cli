package main

import (
	"errors"
	"html"
)

// The Setup act's wordings and the wizard's page family — the contract
// every later Setup step (#50–#54) inherits: the CLI's plain-words law
// (ADR-0001) carried to the browser whole (ADR-0007), one wording
// family with the terminal, no raw ids, no implementation names — the
// machine's words (the stdin protocol, engines, hosts) never render.
// The pages' words live here, spelled once; the way-forwards the
// terminal renders too (setupEntryWay, setupQuotaWay) live at the
// wordings' one home (wording.go, ADR-0001's letter), and the pages
// compose from them. Later steps extend these files, they do not fork
// them.

// setupOpenedNote is the terminal's one line once the browser has
// taken over (#47's story: the terminal must not scare the Customer
// into thinking they still need it).
const setupOpenedNote = "Setup has opened in your browser — you can close this window."

// The family's sentences — the glossary's words (Setup, never wizard;
// the account, never ids; the login engine's own recorded plain-word
// mappings, login.go). setupBadCredentials and the unprovisioned pair
// are the sentences the --stdin protocol's outcome words map to.
const (
	setupAskIntro = "Log in with your email and password, and zert takes it from there."

	setupEmptyPair = "Enter both your email and your password."

	setupBadCredentials = "That password doesn't match this account."

	setupRateLimited = "Too many attempts — wait a minute, then try again."

	setupUnprovisionedFact = "Your account isn't fully set up."
	setupUnprovisionedWay  = "Contact whoever invited you — they can finish setting it up."

	// The key step's sentences (#50) — the one-laptop law (ADR-0005)
	// in the Customer's words, and never the word keygen or any
	// implementation name.
	setupKeyMade = "zert made a key for this computer and added it to your account."

	// setupKeyDisplaced words what registering this computer's key did
	// to the laptop before it: signed it out, at once, no confirm
	// anywhere — never a silent surprise (#47's story 12).
	setupKeyDisplaced = "Your old laptop was signed out so this one could take its place."

	// setupKeyAlready words the resumed act's skip: the account
	// already holds this very computer's key, so nothing is
	// registered again.
	setupKeyAlready = "This computer's key is already with your account."

	// setupEntryFact words the stable-name entry step's broken outcome
	// (#51): the fact in the family's voice — the machine's own reason
	// (paths, permissions) is machine-speak the family bans, so it
	// never renders. The emergency exit every broken step offers
	// (ADR-0007) rides beside it as the way forward, spelled once at
	// the wordings' home (wording.go's setupEntryWay) because the
	// terminal renders it too: the terminal Entry needs no
	// preparation.
	setupEntryFact = "zert couldn't prepare the way into your machine."
)

// The ensure step's sentences (#52) — the door's own story family
// (door.go's outcome stories), carried to the page whole: the standing
// words the wait renders while the ask is in flight, spelled once here
// so the terminal and the page cannot drift apart.
const (
	// setupEnsureAnswered words the wait that answers a machine already
	// running, as it stands.
	setupEnsureAnswered = "Entering your VM."

	// setupEnsureWoken words the wait that wakes an Asleep machine.
	setupEnsureWoken = "Waking your VM …"

	// setupEnsurePlaced words the wait that places a machine for a
	// Customer who has none.
	setupEnsurePlaced = "Placing a VM …"

	// setupEnsureReady words the landed truth every outcome shares:
	// the ask answered and the machine is there, running.
	setupEnsureReady = "Your VM is ready."

	// setupEnsureFailed words the ask that did not answer — the fact
	// alone, never the engine's own reason: the door's errors can
	// carry addresses and ids the page's law forbids, so the page
	// speaks only the family's words and offers the retry.
	setupEnsureFailed = "Preparing your VM didn't work."
)

// setupWentWrong words the outcome an engine words itself: the fact in
// the family's voice — what didn't work, named by the step that calls
// — with the reason that earned it riding beside when the server
// itself worded one (theServerReason decides; the login engine's own
// error: word and the register engine's server-worded refusal are the
// two that ride). The reason is the one fragment of a page that is
// not the family's own words, so it is neutralized here, where it
// enters the family — sanitized against control runes and escaped for
// the page — and every page renders its notice as trusted family
// text.
func setupWentWrong(what, reason string) string {
	if reason == "" {
		return what + " didn't work."
	}
	return what + " didn't work: " + html.EscapeString(sanitize(reason)) + "."
}

// theServerReason says the reason an error carries when the server
// itself worded it — a refusal's fact or an api detail, the same
// words the quota page and the login engine's error: word already
// ride beside the family's facts — and nothing otherwise: the
// machine's own reasons (a transport error names the full address it
// dialled) are machine-speak the page's law bans, so they never
// render — the ensure step's own discipline (setupEnsureFailed never
// renders the door's reason), carried to every engine the key step
// calls.
func theServerReason(err error) string {
	var r *refusal
	if errors.As(err, &r) {
		return r.fact
	}
	var a *apiError
	if errors.As(err, &a) {
		return a.msg
	}
	return ""
}

// setupPage is the one layout every page of the family renders
// through: a main landmark and one heading a screen reader can walk,
// labels wired to their inputs, a viewport that lets small screens
// reflow, rem widths only, and a visible focus for keyboard-only
// navigation — the structure contract every later step inherits. The
// ensure step (#52) streams its page in two halves — the standing
// words render and flush before the door's ask, the rest when it
// answers — so the layout is held here as its top and bottom halves.
func setupPage(body string) string {
	return setupPageTop() + body + setupPageBottom()
}

// setupPageTop is the layout through the opening of the page body.
func setupPageTop() string {
	return "<!doctype html>\n" +
		"<html lang=\"en\">\n" +
		"<head>\n" +
		"<meta charset=\"utf-8\">\n" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n" +
		"<title>Set up zert</title>\n" +
		"<style>\n" + setupCSS + "\n</style>\n" +
		"</head>\n" +
		"<body>\n<main>\n"
}

// setupPageBottom closes what setupPageTop opened.
func setupPageBottom() string {
	return "</main>\n</body>\n</html>\n"
}

// setupCSS is the family's one style: rem widths only, so a small
// screen reflows instead of cropping, and a focus outline the
// keyboard can see.
const setupCSS = `body { margin: 0; font: 1rem/1.5 system-ui, sans-serif; }
main { max-width: 40rem; margin: auto; padding: 1rem; }
h1 { font-size: 1.5rem; }
label { display: block; margin: 1rem 0 0.25rem; }
input { width: 100%; max-width: 22rem; padding: 0.5rem; font: inherit; }
button { margin-top: 1rem; padding: 0.5rem 1rem; font: inherit; }
a { display: inline-block; margin-top: 1rem; }
:focus-visible { outline: 2px solid; }`

// setupHeading is the family's one heading: the act's own name, the
// glossary's Setup.
const setupHeading = "<h1>Set up zert</h1>\n"

// setupFormPage is the authenticate step's ask: the email and the
// password asked in the browser, posted to the flow's own server —
// credentials never travel in a URL. notice, when set, is the
// sentence the previous attempt earned — family text, neutralized
// where it entered (setupWentWrong) — rendered above the form.
func setupFormPage(notice string) string {
	body := setupHeading +
		"<p>" + setupAskIntro + "</p>\n"
	if notice != "" {
		body += "<p>" + notice + "</p>\n"
	}
	body += "<form method=\"post\" action=\"/authenticate\">\n" +
		"<label for=\"email\">Email</label>\n" +
		"<input id=\"email\" name=\"email\" type=\"email\" autocomplete=\"username\" required>\n" +
		"<label for=\"password\">Password</label>\n" +
		"<input id=\"password\" name=\"password\" type=\"password\" autocomplete=\"current-password\" required>\n" +
		"<button type=\"submit\">Log in</button>\n" +
		"</form>\n"
	return setupPage(body)
}

// setupStoredAccountPage is the offer a Customer with an account
// already on this computer meets on entry: continue as it, with a
// different account one link away.
func setupStoredAccountPage(email string) string {
	e := html.EscapeString(email)
	body := setupHeading +
		"<p>Logged in as " + e + ".</p>\n" +
		"<form method=\"post\" action=\"/continue\">\n" +
		"<button type=\"submit\">Continue as " + e + "</button>\n" +
		"</form>\n" +
		"<a href=\"/signin\">Use a different account</a>\n"
	return setupPage(body)
}

// setupTryAgain is the family's retry form — one button riding the
// flow's own route — the shape every refusal page offers: the way
// back into the step that refused, wherever the flow continues.
func setupTryAgain(action string) string {
	return "<form method=\"post\" action=\"" + action + "\">\n" +
		"<button type=\"submit\">Try again</button>\n" +
		"</form>\n"
}

// setupKeyFailedPage words the key step's refusal: the family's fact
// with the reason riding beside it when the server worded one
// (setupWentWrong), and the retry one press away, riding the flow's
// own /continue — the pattern the entry step's refusal set (#51): the
// step runs again wherever the flow continues.
func setupKeyFailedPage(notice string) string {
	body := setupHeading +
		"<p>" + notice + "</p>\n" +
		setupTryAgain("/continue")
	return setupPage(body)
}

// setupEntryNotWrittenPage words the entry step's broken outcome: the
// fact plainly, the terminal Entry as the way in that still works, and
// the retry — the step runs again wherever the flow continues.
func setupEntryNotWrittenPage() string {
	body := setupHeading +
		"<p>" + setupEntryFact + "</p>\n" +
		"<p>" + setupEntryWay + "</p>\n" +
		setupTryAgain("/continue")
	return setupPage(body)
}

// setupUnprovisionedPage words the outcome that stops the flow: the
// account exists but is not finished, whoever invited the Customer is
// the one who can finish it — no retry is offered, because retrying
// cannot fix it.
func setupUnprovisionedPage() string {
	body := setupHeading +
		"<p>" + setupUnprovisionedFact + "</p>\n" +
		"<p>" + setupUnprovisionedWay + "</p>\n"
	return setupPage(body)
}

// setupEnsureOpening is the ensure step's page up to its standing
// words (#52) — the half the step streams first, so the multi-second
// wait of placing or waking says what it is doing on the page and
// never reads as a hang. The rest of the page renders when the ask
// answers. email, when the flow knows its account, rides along as the
// family's logged-in line.
func setupEnsureOpening(email, standing string) string {
	body := setupHeading
	if email != "" {
		body += "<p>Logged in as " + html.EscapeString(email) + ".</p>\n"
	}
	body += "<p>" + standing + "</p>\n"
	return setupPageTop() + body
}

// setupEnsureLanded completes the page the ask answered: the landed
// truth every outcome shares, the key step's sentences when the act
// carries them (#50 — the page this act lands on says what the key
// step did), and the flow's continue — the steps that follow (#53's
// Desktop install) render their own pages, so the button runs them
// (/ready).
func setupEnsureLanded(keyNotes ...string) string {
	body := "<p>" + setupEnsureReady + "</p>\n"
	for _, note := range keyNotes {
		body += "<p>" + note + "</p>\n"
	}
	return body +
		"<form method=\"post\" action=\"/ready\">\n" +
		"<button type=\"submit\">Continue</button>\n" +
		"</form>\n" +
		setupPageBottom()
}

// setupQuotaRest completes the page the ask refused — the quota
// truth. fact is the server's own detail, the same fact the door's
// couplet renders at the terminal, escaped here where it enters the
// family; the way forward is the family's mirrored one, and the
// Customer's listing stays at the terminal, where its raw ids belong.
func setupQuotaRest(fact string) string {
	return "<p>" + html.EscapeString(fact) + "</p>\n" +
		"<p>" + setupQuotaWay + "</p>\n" +
		setupPageBottom()
}

// setupEnsureFailedBody is the ask that did not answer: the fact in
// the family's voice and the retry — never silence, never the door's
// own reason (its errors can carry what the page's law forbids).
func setupEnsureFailedBody() string {
	return "<p>" + setupEnsureFailed + "</p>\n" +
		setupTryAgain("/ensure")
}

// setupEnsureFailedRest completes the streamed page the ask did not
// answer.
func setupEnsureFailedRest() string {
	return setupEnsureFailedBody() + setupPageBottom()
}

// setupEnsureFailedPage is the same refusal when the step never opened
// — no stored account to ask with, a listing that did not answer: one
// whole page, the family's words, the retry.
func setupEnsureFailedPage() string {
	return setupPage(setupHeading + setupEnsureFailedBody())
}

// The Desktop-install step's sentences (#53): the agent Desktop in the
// Customer's words — the agent's app, never the implementation's own
// name (the glossary's Agent law).
const (
	setupDesktopAsk = "Now zert installs the agent's app on this computer — this can take a few minutes."

	setupDesktopFailed = "The download didn't work — check this computer's internet connection, then try again."

	// setupDesktopInstallFailed words the install's own failure — a
	// mount that refuses, a copy that cannot land: the machine's
	// trouble, not the network's, so the sentence blames nothing the
	// Customer cannot act on — the retry is the whole way forward.
	setupDesktopInstallFailed = "Installing the agent's app didn't work — try again."
)

// The handover step's sentences (#54) — the done state is the agent
// window itself, so the step's pages word only what can go wrong on
// the way to it, each with the terminal Entry the family offers
// (setupEntryWay, spelled once — every broken step offers the same way
// in) and the retry; the closing line points at the window that is
// the done state and offers nothing to launch.
const (
	// setupHandoverUnreachable words a machine the pre-check could not
	// reach: the fact says the machine, never the agent — an
	// unreachable machine has refused nothing.
	setupHandoverUnreachable = "zert couldn't reach your VM to check on its agent."

	// setupHandoverGateRefused words the gate's refusal: the agent on
	// the machine is missing or out of date, said here — before the
	// Desktop can fail cryptically (#47's story 26). The Customer
	// cannot fix the agent themselves (the Template pins it), so the
	// way forward is the terminal Entry and asking again.
	setupHandoverGateRefused = "The agent on your VM is missing or out of date."

	// setupHandoverWouldNotOpen words a Desktop that is broken or
	// missing at launch: the fact in the family's voice — the OS's
	// own reason is machine-speak the family bans, so it never renders.
	setupHandoverWouldNotOpen = "zert couldn't open the agent's app."

	// setupHandoverDone words the done state's one truth, the sentence
	// both spellings of the act end on — the page's closing line and
	// the returning act's terminal line (#55): the agent's window is
	// the done state, so the words point there and offer nothing to
	// launch — no completion screen, no leftover step.
	setupHandoverDone = "The agent's app is opening — its window is the end of Setup."

	// setupHandoverDonePageNote is the page spelling's own half of the
	// closing line: the browser's page is the one leftover the
	// Customer can close once the window is opening. The terminal
	// spelling ends on the truth alone.
	setupHandoverDonePageNote = " You can close this page."
)

// setupDesktopPage is the Desktop-install step's offer: one button
// does the download. notice, when set, is the sentence a failed
// attempt earned — and the button becomes the retry, so a download
// that fails is never a dead end. keyNotes are the key step's
// sentences (#50), riding the first page a fresh sign-in lands on —
// what the key step did, or displaced, is said here too.
func setupDesktopPage(notice string, keyNotes ...string) string {
	button := "Install the app"
	if notice != "" {
		button = "Try again"
	}
	body := setupHeading +
		"<p>" + setupDesktopAsk + "</p>\n"
	for _, note := range keyNotes {
		body += "<p>" + note + "</p>\n"
	}
	if notice != "" {
		body += "<p>" + notice + "</p>\n"
	}
	body += "<form method=\"post\" action=\"/desktop\">\n" +
		"<button type=\"submit\">" + button + "</button>\n" +
		"</form>\n"
	return setupPage(body)
}

// setupHandoverFailedPage words a degraded handover: the fact, the
// terminal Entry (the family's one spelling, setupEntryWay), and the
// retry. action is the flow's own route the retry rides — /ready
// re-runs the steps that follow the ensure ask, /desktop re-installs
// the app — so a degraded path is never a dead end.
func setupHandoverFailedPage(fact, action string) string {
	body := setupHeading +
		"<p>" + fact + "</p>\n" +
		"<p>" + setupEntryWay + "</p>\n" +
		setupTryAgain(action)
	return setupPage(body)
}

// setupHandoverDonePage is the act's closing line: the done state is
// the agent's window, so the page points at it and offers nothing to
// launch — no completion screen, no leftover step.
func setupHandoverDonePage() string {
	return setupPage(setupHeading + "<p>" + setupHandoverDone + setupHandoverDonePageNote + "</p>\n")
}
