package main

// The key step's own suite (#50, spec #47): the same loopback seam as
// the rest of the Setup flow, driven exactly the way the pages drive
// it. The door is the shared in-process fakeServer — the step calls
// the key-register engine in-process, and the engine speaks to
// /v1/me/key while the step itself reads the account at /v1/me — and
// the laptop is temp HOME/XDG with the Desktop's build pre-installed
// (#53's preInstallThePinnedBuild), so a finished key step carries
// through the steps that follow to the flow's end. What a test may
// observe: the words the page renders, the files under the CLI's own
// roof, the key lines the door's key endpoint heard, and whether the
// flow finished. The key-register engine's own suite (key_test.go) is
// not duplicated here: its stdin-trimming and never-argv laws stay
// pinned at its seam.

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// thePersonalKey is the decoy the Customer's ~/.ssh already holds on
// a laptop that had a life before zert arrived — the flow must never
// read it and never upload it (#47's story 13 — the personal key
// stays the Customer's, and their access to other machines stays
// untouched).
const thePersonalKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPERSONALKEYOFANOTHERLAPTOP personal@laptop"

// plantPersonalKey puts the decoy where a personal key lives, and
// returns the ~/.ssh path the untouched-pin reads back.
func plantPersonalKey(t *testing.T) string {
	t.Helper()
	sshDir := filepath.Join(os.Getenv("HOME"), ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sshDir, "id_ed25519.pub"), []byte(thePersonalKey+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return sshDir
}

// theStoredPubKeyLine reads this laptop's stored public key line —
// the file the flow made under its own roof, the line every
// registration pin compares against.
func theStoredPubKeyLine(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "zert", "setup-key.pub"))
	if err != nil {
		t.Fatalf("the flow must store this computer's public key under its own roof: %v", err)
	}
	return strings.TrimSpace(string(b))
}

// TestTheStepMakesThisComputersKeyUnderZertsOwnRoof pins the first
// promise (#50/#47): the flow makes a dedicated keypair under the
// CLI's own configuration directory — the public line the account
// expects, the private half in OpenSSH's own format, tightened to
// 0600 — and the Customer's ~/.ssh is never the source or the store:
// the decoy personal key planted there is still byte for byte what
// it was, and no key of Setup's ever lands beside it.
func TestTheStepMakesThisComputersKeyUnderZertsOwnRoof(t *testing.T) {
	openerLog, _, _ := fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t)
	sshDir := plantPersonalKey(t)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	if body := submitForm(t, pageURL, "/authenticate", theCustomerPair()); !strings.Contains(body,
		"zert made a key for this computer and added it to your account.") {
		t.Fatalf("the key step must say it made this computer's key, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the key step must finish the flow, got %v", err)
	}

	privPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "zert", "setup-key")
	info, err := os.Stat(privPath)
	if err != nil {
		t.Fatalf("the flow must store this computer's private key under its own roof: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("the private key's mode = %o, want 600", got)
	}
	b, err := os.ReadFile(privPath)
	if err != nil || !strings.HasPrefix(string(b), "-----BEGIN OPENSSH PRIVATE KEY-----") {
		t.Fatalf("the private key must be in OpenSSH's own format, got %q, %v", string(b), err)
	}
	if line := theStoredPubKeyLine(t); !strings.HasPrefix(line, "ssh-ed25519 ") {
		t.Fatalf("the public line must be an ed25519 key line, got %q", line)
	}
	// the personal key stays the Customer's: untouched, and no key of
	// Setup's ever lands in ~/.ssh (the entry step's config is the
	// only thing the flow puts there)
	if got, err := os.ReadFile(filepath.Join(sshDir, "id_ed25519.pub")); err != nil || strings.TrimSpace(string(got)) != thePersonalKey {
		t.Fatalf("the personal key must be untouched, got %q (%v)", string(got), err)
	}
	entries, err := os.ReadDir(sshDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == setupKeyFile || e.Name() == setupKeyPub {
			t.Fatalf("the dedicated key lives under the CLI's own roof, never in ~/.ssh: found %s", e.Name())
		}
	}
}

// TestRegistrationCarriesThisComputersKeyNotThePersonalOne pins the
// wire law at the step (#50): the public key line that reaches the
// account is this computer's own, freshly made line — exactly the
// bytes stored under the CLI's roof, heard once — and never the
// personal key in ~/.ssh. The engine is called in-process, so there
// is no child argv to leak: the engine's own suite keeps the
// never-argv law pinned at its seam (key_test.go).
func TestRegistrationCarriesThisComputersKeyNotThePersonalOne(t *testing.T) {
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t)
	plantPersonalKey(t)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	submitForm(t, pageURL, "/authenticate", theCustomerPair())
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the key step must finish the flow, got %v", err)
	}

	posts := fs.keyPosts()
	if len(posts) != 1 {
		t.Fatalf("this computer's key must be registered exactly once, got %d posts: %q", len(posts), posts)
	}
	if line := theStoredPubKeyLine(t); posts[0] != line {
		t.Fatalf("the registered line must be the stored one, got %q, want %q", posts[0], line)
	}
	if posts[0] == thePersonalKey || strings.Contains(posts[0], "PERSONAL") {
		t.Fatalf("the personal key must never be uploaded, got %q", posts[0])
	}
}

// TestADifferentRegisteredKeySaysTheOldLaptopWasSignedOut pins the
// one-laptop law's plain words (#50/#47, ADR-0005): an account
// already holding a different laptop's key gets this computer's key
// registered, and the page says what that means — the old laptop was
// signed out, never a silent surprise.
func TestADifferentRegisteredKeySaysTheOldLaptopWasSignedOut(t *testing.T) {
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t)
	// the account already holds the old laptop's key (the fake's default)
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	body := submitForm(t, pageURL, "/authenticate", theCustomerPair())
	for _, want := range []string{
		"zert made a key for this computer and added it to your account.",
		"Your old laptop was signed out so this one could take its place.",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("a displacing registration must say %q, got:\n%s", want, body)
		}
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("a displacing registration must finish the flow, got %v", err)
	}
	if len(fs.keyPosts()) != 1 {
		t.Fatalf("the displaced registration must register this computer's key, got %q", fs.keyPosts())
	}
}

// TestAFreshAccountRegistersWithoutSigningAnyoneOut pins the
// displacement sentence's other half (#50): an account holding no key
// yet gets this computer's key with no laptop mentioned — the
// sentence is earned by displacement alone.
func TestAFreshAccountRegistersWithoutSigningAnyoneOut(t *testing.T) {
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t)
	fs.pubkey = nil
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	body := submitForm(t, pageURL, "/authenticate", theCustomerPair())
	if !strings.Contains(body, "zert made a key for this computer and added it to your account.") {
		t.Fatalf("a fresh registration must say the key was made, got:\n%s", body)
	}
	if strings.Contains(body, "old laptop") {
		t.Fatalf("an empty account displaces no one, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("a fresh registration must finish the flow, got %v", err)
	}
	if len(fs.keyPosts()) != 1 {
		t.Fatalf("a fresh account must still be registered, got %q", fs.keyPosts())
	}
}

// TestResumingSkipsRegistrationWhenTheAccountAlreadyHoldsThisKey pins
// the step's resumability (#50/#47's story 34): a later act on a
// laptop whose key the account already holds registers nothing again
// — the step recognizes its own key, says so, and the door's key
// endpoint hears no second line.
func TestResumingSkipsRegistrationWhenTheAccountAlreadyHoldsThisKey(t *testing.T) {
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t)
	// act one: this laptop's key is made and registered
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)
	submitForm(t, pageURL, "/authenticate", theCustomerPair())
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("act one must finish the flow, got %v", err)
	}
	// the account now holds this laptop's key
	fs.pubkey = strptr(theStoredPubKeyLine(t))
	// the laptop is one leg short of set-up (#55) — the managed entry
	// went stale — so the resumed act still opens the wizard: the page
	// this test pins is the key step's skip, which needs every other
	// leg standing
	staleTheManagedEntry(t)
	// act two: the resumed act continues as the stored account
	done = runWizard(t, io.Discard)
	pageURL = openerArg(t, openerLog, 2)

	body := submitForm(t, pageURL, "/continue", nil)
	if !strings.Contains(body, "This computer's key is already with your account.") {
		t.Fatalf("a resumed act must recognize its own key, got:\n%s", body)
	}
	if strings.Contains(body, "made a key") {
		t.Fatalf("a resumed act must not claim to make a key again, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the skipped step must still finish the flow, got %v", err)
	}
	if posts := fs.keyPosts(); len(posts) != 1 {
		t.Fatalf("a resumed act must not register again, got %d posts: %q", len(posts), posts)
	}
}

// TestCredentialTroubleMidActIsAPlainRetryNeverADeadTab pins the
// in-flow law the wizard's surface demands (#50, ADR-0007): credential
// trouble that finds the act already past the ask — a store that went
// unreadable as the engine finished, a stored host the laptop refuses
// — is answered on the page, in the family's plain words with the
// retry, and the tab stays alive; the terminal's own os.Exit answer
// (requireLogin's) belongs to the terminal commands that own it, never
// to a flow whose Customer is in a browser.
func TestCredentialTroubleMidActIsAPlainRetryNeverADeadTab(t *testing.T) {
	for name, tc := range map[string]struct {
		stage func(t *testing.T)
		drive func(t *testing.T, pageURL string) string
	}{
		"the store went unreadable as the engine finished": {
			stage: func(t *testing.T) { t.Setenv("FAKE_LOGIN_CORRUPT", "1") },
			// the trouble finds the act mid-flow: the engine said ok,
			// and the store it left behind is unreadable
			drive: func(t *testing.T, pageURL string) string {
				return submitForm(t, pageURL, "/authenticate", theCustomerPair())
			},
		},
		"the stored host is one the laptop refuses": {
			stage: func(t *testing.T) {
				if err := saveCredentials(&Credentials{Host: "http://example.com", Email: "bob@example.com", Token: testToken}); err != nil {
					t.Fatal(err)
				}
			},
			drive: func(t *testing.T, pageURL string) string {
				return submitForm(t, pageURL, "/continue", nil)
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			openerLog, _ := fakeSetupEnv(t)
			tc.stage(t)
			done := runWizard(t, io.Discard)
			pageURL := openerArg(t, openerLog, 1)

			body := tc.drive(t, pageURL)
			for _, want := range []string{
				"Preparing this computer didn't work.",
				">Try again<",
			} {
				if !strings.Contains(body, want) {
					t.Fatalf("mid-act credential trouble must say %q with the retry, got:\n%s", want, body)
				}
			}
			select {
			case err := <-done:
				t.Fatalf("mid-act credential trouble must not end the flow, got %v", err)
			case <-time.After(300 * time.Millisecond):
			}
			// the tab is alive: the flow still serves its pages
			if alive := fetchPage(t, pageURL); !strings.Contains(alive, "Set up zert") {
				t.Fatalf("the tab must stay alive — a dead tab is the os.Exit the wizard must never take, got:\n%s", alive)
			}
		})
	}
}

// TestTheKeySteppersRefusalIsPlainWordsAndARetry pins the
// nothing-fails-silently law at the key step (#50/#47): a
// registration the server refuses renders as the family's fact with
// the server's reason riding beside it, the flow stays open, and one
// press tries the step again — the keypair is reused, not remade, so
// the retry is safe and lands on the made-key page.
func TestTheKeySteppersRefusalIsPlainWordsAndARetry(t *testing.T) {
	openerLog, _, fs := fakeSetupEnvWithDoor(t)
	preInstallThePinnedBuild(t)
	fs.keyPostFail = 400
	done := runWizard(t, io.Discard)
	pageURL := openerArg(t, openerLog, 1)

	body := submitForm(t, pageURL, "/authenticate", theCustomerPair())
	// the reason's apostrophe rides HTML-escaped — the bytes the
	// browser reads, the way every page pin asserts them
	if !strings.Contains(body, "Preparing this computer didn't work: the server did not accept this computer&#39;s key.") {
		t.Fatalf("the refused registration must render plain, got:\n%s", body)
	}
	if !strings.Contains(body, ">Try again</button>") {
		t.Fatalf("the refusal must offer the retry, got:\n%s", body)
	}
	select {
	case err := <-done:
		t.Fatalf("a refused registration must not end the flow, got %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	// the retry: the step again wherever the flow continues, and this
	// time the server takes the key
	fs.keyPostFail = 0
	body = submitForm(t, pageURL, "/continue", nil)
	if !strings.Contains(body, "zert made a key for this computer and added it to your account.") {
		t.Fatalf("the retry must land on the made-key page, got:\n%s", body)
	}
	submitForm(t, pageURL, "/ready", nil) // carry past the ensure step (#52)
	if err := awaitDone(t, done); err != nil {
		t.Fatalf("the retried step must finish the flow, got %v", err)
	}
}
