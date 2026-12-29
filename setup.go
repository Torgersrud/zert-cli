package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The Setup flow (#49, the tracer bullet of the one-act spec #47,
// ADR-0007): `zert setup` — and bare interactive `zert`, the same act
// by its second spelling — binds a page server on loopback alone,
// hands the system browser the address, and walks the Customer
// through the chain in the page family's plain words (setup_pages.go,
// the family's one home). The flow calls engines and owns none of
// their logic: the authenticate step drives the login engine's --stdin
// protocol by spawning this very binary, so credentials persist
// exactly the way `zert login` persists them — the flow's state lives
// in what the engines stored, never in the wizard's memory, which is
// what makes an abandoned Setup resume past a finished step.

// setupOpener is the command that opens the system browser (tests
// replace it): the platform's own opener — `open` on darwin,
// `xdg-open` elsewhere.
var setupOpener = defaultOpener()

func defaultOpener() string {
	if runtime.GOOS == "darwin" {
		return "open"
	}
	return "xdg-open"
}

// selfBin is the wizard's own binary — the login engine it spawns in
// `--stdin` mode, found the way the OS found this process. A seam for
// the same reason sshPath is one: the Setup suite points it at a stub
// executable that records argv and stdin and speaks the engine's
// outcome words.
var selfBin = func() (string, error) { return os.Executable() }

// cmdSetup is the Setup act's dispatcher entry — the same flow bare
// interactive `zert` runs (one act, two spellings, #47). The pages
// serve until the flow completes or the terminal that started them
// goes away.
func cmdSetup(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return setupRun(ctx, args, os.Stderr)
}

// setupRun is the Setup flow's runner: bind the pages on loopback
// alone, ask the system browser to open them, tell the terminal it
// can be closed, and serve until the flow completes or the terminal
// that started it goes away (ctx). The pages a request answers with
// are the flow's whole contract — the suite drives exactly this seam,
// the way the pages drive it. A laptop already set up (#55) never gets
// here: returning is the same one act, straight to the handover, with
// no pages to serve.
func setupRun(ctx context.Context, args []string, stderr io.Writer) error {
	fs := newFlagSet("setup") // the wizard asks nothing; no page asks for an address
	if err := fs.Parse(args); err != nil {
		return err
	}
	// the already-set-up laptop: the same one act, straight to its end
	// — the handover, the terminal its one surface
	if alreadySetUp() {
		return setupFastPath(stderr)
	}
	// loopback alone: the pages serve this machine and nothing else
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return errors.New("Setup could not open its page on this computer")
	}
	w := &wizard{flowDone: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", w.entry)
	mux.HandleFunc("GET /signin", w.signIn)
	mux.HandleFunc("POST /authenticate", w.authenticate)
	mux.HandleFunc("POST /continue", w.continueAs)
	mux.HandleFunc("POST /ensure", w.ensure)
	mux.HandleFunc("POST /ready", w.ready)
	mux.HandleFunc("POST /desktop", w.installDesktop)
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	pageURL := "http://" + ln.Addr().String() + "/"
	openBrowser(pageURL, stderr)
	fmt.Fprintln(stderr, dimNote(setupOpenedNote))
	select {
	case <-ctx.Done():
	case <-w.flowDone:
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return errors.New("Setup could not serve its page")
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// wizard is the Setup flow's own state. It holds nothing the next run
// needs: every step's result persists where its engine persists it
// (login stores credentials; the key step stores its keypair under
// the CLI's own roof; the entry step stores the managed block in the
// ssh configuration; the Desktop step's persistence is the installed
// build), so the flow resumes from what is stored, never from memory.
// keyNotes are the one within-act exception: the key step's sentences
// (#50) carried across the ensure step's request boundary — a fresh
// act re-derives them, so nothing here outlives the act.
type wizard struct {
	flowDone chan struct{}
	doneOnce sync.Once
	keyNotes []string
}

// stepComplete ends the flow. The steps that follow a finished
// sign-in (#50–#54 — the key step, then the steps afterSignIn runs)
// each complete into the next, and the last of them — the handover
// (#54) — ends the flow here: the Desktop is launched, and the agent
// window is the done state.
func (w *wizard) stepComplete() {
	w.doneOnce.Do(func() { close(w.flowDone) })
}

// renderPage writes one page of the family (setup_pages.go).
func renderPage(w http.ResponseWriter, page string) {
	w.Header().Set("content-type", "text/html; charset=utf-8")
	io.WriteString(w, page)
}

// entry answers the flow's front page: a Customer with an account
// stored on this computer is offered to continue as it, anyone else
// meets the ask — credentials are asked in the browser, never in the
// terminal.
func (w *wizard) entry(rw http.ResponseWriter, r *http.Request) {
	if c, err := loadCredentials(); err == nil && c.Email != "" {
		renderPage(rw, setupStoredAccountPage(c.Email))
		return
	}
	renderPage(rw, setupFormPage(""))
}

// signIn is the switch-account path: the ask, offered even when an
// account is already stored.
func (w *wizard) signIn(rw http.ResponseWriter, r *http.Request) {
	renderPage(rw, setupFormPage(""))
}

// authenticate drives the login engine: the page's credential pair
// goes to the engine's stdin — never argv, never a URL — and the one
// outcome word the engine prints decides the page the Customer reads.
func (w *wizard) authenticate(rw http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(rw, r.Body, 1<<20)
	if err := r.ParseForm(); err != nil {
		renderPage(rw, setupFormPage(setupEmptyPair))
		return
	}
	email := r.PostFormValue("email")
	password := r.PostFormValue("password")
	if email == "" || password == "" {
		renderPage(rw, setupFormPage(setupEmptyPair))
		return
	}
	word, err := loginViaEngine(email, password)
	if err != nil {
		renderPage(rw, setupFormPage(setupWentWrongNotice("")))
		return
	}
	switch word {
	case stdinOK:
		// the sign-in's ok hands the flow to the key step (#50),
		// which completes into the steps after it and renders the
		// page this act lands on
		w.prepareKey(rw, email)
	case stdinBadCredentials:
		renderPage(rw, setupFormPage(setupBadCredentials))
	case stdinUnprovisioned:
		renderPage(rw, setupUnprovisionedPage())
	case stdinRateLimited:
		renderPage(rw, setupFormPage(setupRateLimited))
	default:
		reason, _ := strings.CutPrefix(word, "error: ")
		renderPage(rw, setupFormPage(setupWentWrongNotice(sanitize(reason))))
	}
}

// continueAs continues the flow as the account already stored on this
// computer — the returning Customer's half of the entry offer.
func (w *wizard) continueAs(rw http.ResponseWriter, r *http.Request) {
	c, err := loadCredentials()
	if err != nil || c.Email == "" {
		renderPage(rw, setupFormPage(""))
		return
	}
	// continuing as the stored account goes straight to the key step
	// (#50): the credentials are this flow's own persistence, so the
	// step reads the account and decides what is left to do
	w.prepareKey(rw, c.Email)
}

// loginViaEngine is the one seam behind "produce credentials for this
// account" (#47): the wizard spawns its own binary in the login
// engine's --stdin mode — the email and password on the child's
// stdin, never its argv — and reads the machine-readable outcome word
// the engine prints (the exit statuses are its mirror; the word is
// the contract). The engine owns everything else: the host chain
// ($ZERT_HOST, stored credentials, the baked default), the ask, and
// the storing of credentials on ok — persistence that makes an
// abandoned wizard resume past this step.
func loginViaEngine(email, password string) (string, error) {
	bin, err := selfBin()
	if err != nil {
		return "", err
	}
	cmd := exec.Command(bin, "login", "--stdin")
	cmd.Stdin = strings.NewReader(email + "\n" + password + "\n")
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return "", err // the engine never ran
		}
		// the engine ran and spoke its outcome word
	}
	word, _, _ := strings.Cut(string(out), "\n")
	if word = strings.TrimSpace(word); word == "" {
		return "", errors.New("the login engine printed no outcome")
	}
	return word, nil
}

// openBrowser asks the system's opener to open the pages. Nothing
// fails silently: an opener that is missing or refuses leaves the
// pages up, so the Customer gets the address to visit by hand.
func openBrowser(pageURL string, stderr io.Writer) {
	if err := exec.Command(setupOpener, pageURL).Run(); err != nil {
		fmt.Fprintln(stderr, warningRow("warning", "the browser did not open — go to "+pageURL))
	}
}
