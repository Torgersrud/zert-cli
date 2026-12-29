package main

import (
	"html"
)

// The Setup act's wordings and the wizard's page family — the contract
// every later Setup step (#50–#53) inherits: the CLI's plain-words law
// (ADR-0001) carried to the browser whole (ADR-0007), one wording
// family with the terminal, no raw ids, no implementation names — the
// machine's words (the stdin protocol, engines, hosts) never render.
// The words live here, spelled once, at the family's one home; later
// steps extend this file, they do not fork it.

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

	// setupContinueIntro words where the flow's current end lands:
	// the Desktop-install step is the flow's last step in this
	// build. The step that follows (#54's handover) replaces this
	// sentence with its own page.
	setupContinueIntro = "That's as far as this version of Setup goes — the steps that follow arrive with an update."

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

	// setupEntryFact and setupEntryWay word the stable-name entry
	// step's broken outcome (#51): the fact in the family's voice —
	// the machine's own reason (paths, permissions) is machine-speak
	// the family bans, so it never renders — and the emergency exit
	// every broken step offers (ADR-0007): the terminal Entry needs
	// no preparation.
	setupEntryFact = "zert couldn't prepare the way into your machine."
	setupEntryWay  = "You can still get in from the terminal: zert vm."
)

// setupWentWrongNotice words the outcome the engine words itself
// (error: <reason>): the fact in the family's voice, with the engine's
// reason riding beside it when it gave one. The reason is the one
// fragment of a page that is not the family's own words, so it is
// neutralized here, where it enters the family — sanitized against
// control runes and escaped for the page — and every page renders its
// notice as trusted family text.
func setupWentWrongNotice(reason string) string {
	if reason == "" {
		return "Logging in didn't work."
	}
	return "Logging in didn't work: " + html.EscapeString(sanitize(reason)) + "."
}

// setupPage is the one layout every page of the family renders
// through: a main landmark and one heading a screen reader can walk,
// labels wired to their inputs, a viewport that lets small screens
// reflow, rem widths only, and a visible focus for keyboard-only
// navigation — the structure contract every later step inherits.
func setupPage(body string) string {
	return "<!doctype html>\n" +
		"<html lang=\"en\">\n" +
		"<head>\n" +
		"<meta charset=\"utf-8\">\n" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n" +
		"<title>Set up zert</title>\n" +
		"<style>\n" + setupCSS + "\n</style>\n" +
		"</head>\n" +
		"<body>\n<main>\n" + body + "</main>\n</body>\n</html>\n"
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
// where it entered (setupWentWrongNotice) — rendered above the form.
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

// setupKeyWentWrong words the key step's refusal the way the ask
// words the login engine's own failure: the fact in the family's
// voice, the reason that earned it riding beside — sanitized and
// escaped here, where it enters the family.
func setupKeyWentWrong(reason string) string {
	if reason == "" {
		return "Preparing this computer didn't work."
	}
	return "Preparing this computer didn't work: " + html.EscapeString(sanitize(reason)) + "."
}

// setupContinuePage is where the finished steps land — and the slot
// the steps that follow (#54's handover) take over: the key step's
// notes (#50) ride here from the step that made them, the flow ends
// after the Desktop-install step, and the page says so in the
// family's words.
func setupContinuePage(email string, notes ...string) string {
	body := setupHeading +
		"<p>Logged in as " + html.EscapeString(email) + ".</p>\n"
	for _, note := range notes {
		body += "<p>" + note + "</p>\n"
	}
	body += "<p>" + setupContinueIntro + "</p>\n"
	return setupPage(body)
}

// setupKeyFailedPage words the key step's refusal: the family's fact
// with the reason riding beside it (setupKeyWentWrong), and the retry
// one press away, riding the flow's own /continue — the pattern the
// entry step's refusal set (#51): the step runs again wherever the
// flow continues.
func setupKeyFailedPage(notice string) string {
	body := setupHeading +
		"<p>" + notice + "</p>\n" +
		"<form method=\"post\" action=\"/continue\">\n" +
		"<button type=\"submit\">Try again</button>\n" +
		"</form>\n"
	return setupPage(body)
}

// setupEntryNotWrittenPage words the entry step's broken outcome: the
// fact plainly, the terminal Entry as the way in that still works, and
// the retry — the step runs again wherever the flow continues.
func setupEntryNotWrittenPage() string {
	body := setupHeading +
		"<p>" + setupEntryFact + "</p>\n" +
		"<p>" + setupEntryWay + "</p>\n" +
		"<form method=\"post\" action=\"/continue\">\n" +
		"<button type=\"submit\">Try again</button>\n" +
		"</form>\n"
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

// The Desktop-install step's sentences (#53): the agent Desktop in the
// Customer's words — the agent's app, never the implementation's own
// name (the glossary's Agent law).
const (
	setupDesktopAsk = "Now zert installs the agent's app on this computer — this can take a few minutes."

	setupDesktopFailed = "The download didn't work — check this computer's internet connection, then try again."

	setupDesktopDone = "The agent's app is on this computer."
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

// setupDesktopDonePage is where a finished install lands today: the
// app is on the computer, and the flow's current end says so in the
// words it already had — the handover step (#54) replaces the tail.
func setupDesktopDonePage() string {
	body := setupHeading +
		"<p>" + setupDesktopDone + "</p>\n" +
		"<p>" + setupContinueIntro + "</p>\n"
	return setupPage(body)
}
