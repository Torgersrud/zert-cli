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

	// setupContinueIntro words the flow's current end: the key step
	// (#50) is the last step this build has, and the page says so in
	// the family's words. The steps that follow (#51–#53) replace
	// this sentence with their own pages.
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

// setupKeyReadyPage is where the key step lands (#50): the account
// holds this computer's key — the sentence says whether it was
// freshly registered or was already there on a resumed act — with
// the one-laptop law's cost said plainly when registering signed an
// old laptop out, and the flow's current end worded below.
func setupKeyReadyPage(email, keySentence string, displaced bool) string {
	body := setupHeading +
		"<p>Logged in as " + html.EscapeString(email) + ".</p>\n" +
		"<p>" + keySentence + "</p>\n"
	if displaced {
		body += "<p>" + setupKeyDisplaced + "</p>\n"
	}
	body += "<p>" + setupContinueIntro + "</p>\n"
	return setupPage(body)
}

// setupKeyFailedPage words the key step's refusal: the family's fact
// with the reason riding beside it (setupKeyWentWrong), and the retry
// one press away — a refused registration is a retry, not a dead
// end.
func setupKeyFailedPage(notice string) string {
	body := setupHeading +
		"<p>" + notice + "</p>\n" +
		"<form method=\"post\" action=\"/prepare-key\">\n" +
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
