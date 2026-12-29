package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// The stable-name entry step (#51, the step that follows a finished
// sign-in — spec #47, ADR-0007): the wizard writes the ssh
// configuration entry for the Customer — the stable-name entry, the
// CLI's own path as the ProxyCommand dialling the stable name — so
// `ssh zert` enters the Customer's VM (GLOSSARY's Stable name: "Setup
// writes it for you — the hand-made entry is the fallback, not the
// way"). The entry is a managed block: fenced by marker comments,
// owned by Setup, replaced whole whenever Setup runs again, while
// every byte outside the markers survives untouched — a
// hand-configured file keeps every other machine working, and a
// hand-made entry is never touched or detected. The block spells what
// every CLI path already dials — proxyCommand (the one quoting home,
// sandbox.go) with the stable name as its destination, the guest user
// and the options vmSSHCommand spells — one spelling, not a second.

// afterSignIn is where the key step (#50) hands the flow: the steps
// that follow it run here, each completing into the next, in the
// spec's order (#47) — the stable-name entry, the ensure ask, the
// Desktop install. This build runs the stable-name entry and
// completes into the ensure step (#52), which completes into the
// Desktop-install step (#53) that ends the flow — each step doing its
// work now or finding it done and skipping. keyNotes are the key
// step's sentences, carried onward so the page this act lands on says
// what the key step did.
func (w *wizard) afterSignIn(rw http.ResponseWriter, email string, keyNotes ...string) {
	if err := ensureSSHEntry(); err != nil {
		renderPage(rw, setupEntryNotWrittenPage())
		return
	}
	w.ensureStep(rw, email, keyNotes...)
}

// stableName is the one word the ssh configuration carries forever —
// the Host the managed block below writes, `ssh zert` the way in —
// the config's own spelling of the glossary's Stable name (whose
// sentinel, tunnelMe, is tunnel.go's). Every path into the Customer's
// machine that targets it — the gate pre-check's probe, the Desktop's
// connection — dials this word; the raw id has no spelling anywhere
// a Customer or a child process can see.
const stableName = "zert"

// sshEntryBeginMarker and sshEntryEndMarker fence the managed block
// Setup owns: everything between them is replaced whole on the next
// run, and nothing outside them is ever modified. The words are the
// family's, for the Customer who opens the file: plain sentences that
// say where Setup's lines end and theirs are safe.
const (
	sshEntryBeginMarker = "# zert setup: the lines below are Setup's — running Setup again replaces them"
	sshEntryEndMarker   = "# zert setup: Setup's lines end here"
)

// sshConfigPath is the laptop's ssh configuration file — where the
// stable-name entry lives, created with its folder when Setup is the
// first to need either.
func sshConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ssh", "config"), nil
}

// sshEntryBlock is the managed block Setup writes: the stable-name
// stanza — Host zert, the guest user every vm destination spells, the
// CLI's own path as the ProxyCommand dialling the stable name
// (tunnelMe), and the options every ssh invocation against a vm
// shares — fenced by the markers.
func sshEntryBlock() string {
	return sshEntryBeginMarker + "\n" +
		"Host " + stableName + "\n" +
		"  User user\n" +
		"  " + proxyCommand(selfExe(), tunnelMe) + "\n" +
		"  StrictHostKeyChecking accept-new\n" +
		"  ServerAliveInterval 30\n" +
		"  ServerAliveCountMax 4\n" +
		sshEntryEndMarker + "\n"
}

// ensureSSHEntry is the step's whole act: when the block is present
// and current — exactly what Setup would write — the step is already
// done and nothing is touched (an abandoned Setup never redoes a
// finished step); otherwise the block is spliced in, replacing the
// old one whole if there was one, creating folder and file when the
// laptop has neither.
func ensureSSHEntry() error {
	path, err := sshConfigPath()
	if err != nil {
		return err
	}
	content, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if sshEntryCurrent(string(content)) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(replaceSSHEntry(string(content), sshEntryBlock())), 0o600); err != nil {
		return err
	}
	// WriteFile only sets the mode on create; chmod tightens a
	// pre-existing file that may have looser permissions — the
	// credentials store's discipline (credentials.go).
	return os.Chmod(path, 0o600)
}

// sshEntrySpan finds the managed block's span in content: the byte
// its begin marker starts at, and the byte just past the end marker's
// line — the newline after the end marker included, and the CRLF a
// hand file may carry too, so the whole block goes when it is
// replaced. ok says a fenced pair is there at all.
func sshEntrySpan(content string) (start, end int, ok bool) {
	i := strings.Index(content, sshEntryBeginMarker)
	if i < 0 {
		return 0, 0, false
	}
	j := strings.Index(content[i:], sshEntryEndMarker)
	if j < 0 {
		return 0, 0, false
	}
	j += i + len(sshEntryEndMarker)
	if strings.HasPrefix(content[j:], "\r\n") {
		j += 2
	} else if strings.HasPrefix(content[j:], "\n") {
		j++
	}
	return i, j, true
}

// sshEntryCurrent reports whether content carries the block exactly
// as Setup writes it — the resume test: a current block is skipped,
// a hand-edited or stale one is rewritten.
func sshEntryCurrent(content string) bool {
	i, j, ok := sshEntrySpan(content)
	if !ok || (i > 0 && content[i-1] != '\n') {
		return false
	}
	return content[i:j] == sshEntryBlock()
}

// replaceSSHEntry splices the block into content: between the markers
// when a pair is there — the old block replaced whole, everything it
// said goes — else at the file's end. Every byte outside the markers
// survives byte for byte; a block that lands at the end is kept on
// its own line, and the file keeps its missing last newline rather
// than gaining one before the block.
func replaceSSHEntry(content, block string) string {
	if i, j, ok := sshEntrySpan(content); ok {
		// a hand file that glued the marker to its last line
		// keeps that line; the block starts on its own
		sep := ""
		if i > 0 && content[i-1] != '\n' {
			sep = "\n"
		}
		return content[:i] + sep + block + content[j:]
	}
	if content == "" {
		return block
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + block
}
