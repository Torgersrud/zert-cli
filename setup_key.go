package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// The Setup flow's key step (#50, spec #47, ADR-0005's one-laptop
// law): after the sign-in, the flow prepares this laptop's key — a
// dedicated keypair under the CLI's own configuration directory, a
// sibling of the stored credentials, never the Customer's ~/.ssh,
// whose personal keys are never read and never uploaded. The public
// key line reaches the account through the key-register engine
// (key.go's keyRegisterRun, the engine's injectable-stdio seam)
// called in-process, the key on a reader — the engine's own
// never-argv law, kept at its seam. Displacement is detected before
// registering: the wire has no "displaced" signal (the server answers
// {"ok": true} either way), so the flow fetches the account's
// currently registered key (GET /v1/me, me.go's getMe) and compares
// it with this laptop's line — a different key means registering
// signs the old laptop out at once, and the page says so.

// The dedicated pair's names under the CLI's own configuration
// directory, and the words the public line is built from.
const (
	setupKeyFile = "setup-key"
	setupKeyPub  = "setup-key.pub"

	sshKeyType      = "ssh-ed25519"
	setupKeyComment = "zert"
)

// setupKeyMu serializes the keypair's making: two pages racing on a
// fresh laptop must not make two keys, the second overwriting the
// first's registration.
var setupKeyMu sync.Mutex

// zertConfigDir is the CLI's own configuration directory — the roof
// the flow keeps what it makes under (the stored credentials already
// live there). A sibling helper of credentialsPath, joined the same
// way.
func zertConfigDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "zert"), nil
}

// prepareKey is the step after the sign-in (#50): make this laptop's
// dedicated key if it has none, then see what the account already
// holds. This very key means a resumed act registers nothing again; a
// different key means registering signs the old laptop out, and the
// page this act lands on says so; no key at all means a plain first
// registration. A successful step hands the flow to afterSignIn with
// its sentences, so the steps that follow run in the same act and the
// landing carries what the key step did; a refused registration keeps
// the flow open with the retry riding the flow's own /continue. The
// account is read through ensureAPI — the door's own no-exit reading
// — never requireLogin: the wizard's surface is the page, and
// credential trouble mid-act is a plain-words failure there (the
// ensure step's own law), never the terminal's os.Exit, which would
// leave a dead tab the Customer cannot answer.
func (w *wizard) prepareKey(rw http.ResponseWriter, email string) {
	pub, err := ensureSetupKey()
	if err != nil {
		renderPage(rw, setupKeyFailedPage(setupWentWrong("Preparing this computer", "")))
		return
	}
	a, err := ensureAPI()
	if err != nil {
		renderPage(rw, setupKeyFailedPage(setupWentWrong("Preparing this computer", "")))
		return
	}
	me, err := getMe(a)
	if err != nil {
		renderPage(rw, setupKeyFailedPage(setupWentWrong("Preparing this computer", theServerReason(err))))
		return
	}
	if me.SSHPubkey != nil && sameRegisteredKey(*me.SSHPubkey, pub) {
		w.afterSignIn(rw, email, setupKeyAlready)
		return
	}
	displaced := me.SSHPubkey != nil && strings.TrimSpace(*me.SSHPubkey) != ""
	if err := keyRegisterRun(strings.NewReader(pub), io.Discard); err != nil {
		renderPage(rw, setupKeyFailedPage(setupWentWrong("Preparing this computer", theServerReason(err))))
		return
	}
	if displaced {
		w.afterSignIn(rw, email, setupKeyMade, setupKeyDisplaced)
		return
	}
	w.afterSignIn(rw, email, setupKeyMade)
}

// ensureSetupKey returns this laptop's dedicated public key line,
// making the keypair under the CLI's own configuration directory on
// first use and reusing it ever after — the key a previous act made
// is the key this act registers, which is what lets a resumed act
// skip registering and keeps a re-run from displacing this very
// laptop. The Customer's ~/.ssh is never read.
func ensureSetupKey() (string, error) {
	setupKeyMu.Lock()
	defer setupKeyMu.Unlock()
	// the key a previous act made is the key this act registers
	if line, err := storedSetupPubKey(); err == nil {
		return line, nil
	}
	dir, err := zertConfigDir()
	if err != nil {
		return "", err
	}
	// a pair that is half missing is made whole: a public line whose
	// private half is gone can reach no machine
	return writeSetupKeyPair(dir, filepath.Join(dir, setupKeyFile), filepath.Join(dir, setupKeyPub))
}

// storedSetupPubKey is the read half of the key step's persistence:
// the public line this laptop's dedicated pair already carries under
// the CLI's own roof, both halves present, without making anything.
// The fast path's question (#55) may not write, and the key step's
// own resume test lives here: a pair that is half missing or empty is
// no key at all.
func storedSetupPubKey() (string, error) {
	dir, err := zertConfigDir()
	if err != nil {
		return "", err
	}
	line, err := os.ReadFile(filepath.Join(dir, setupKeyPub))
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(dir, setupKeyFile)); err != nil {
		return "", err
	}
	if s := strings.TrimSpace(string(line)); s != "" {
		return s, nil
	}
	return "", fmt.Errorf("the stored public key line is empty")
}

// writeSetupKeyPair makes the dedicated pair and stores it in
// OpenSSH's own formats — the public line the account registers, the
// private file a later step's ssh configuration can point at without
// conversion — under the CLI's roof, the private half tightened to
// 0600 the way the stored credentials are (a pre-existing looser
// file is chmodded back).
func writeSetupKeyPair(dir, privPath, pubPath string) (string, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	line := setupPubKeyLine(pub)
	if err := os.WriteFile(privPath, []byte(opensshPrivateBlock(pub, priv)), 0o600); err != nil {
		return "", err
	}
	if err := os.Chmod(privPath, 0o600); err != nil {
		return "", err
	}
	if err := os.WriteFile(pubPath, []byte(line+"\n"), 0o644); err != nil {
		return "", err
	}
	return line, nil
}

// sameRegisteredKey says whether two public key lines carry the same
// key: the type and the material — the first two fields — decide, not
// the trailing comment. The server may hold the line under a
// different comment than this laptop wrote, and that is not a
// different key.
func sameRegisteredKey(a, b string) bool {
	af, bf := strings.Fields(a), strings.Fields(b)
	if len(af) < 2 || len(bf) < 2 {
		return false
	}
	return af[0] == bf[0] && af[1] == bf[1]
}

// sshWire is openssh's length-prefixed string — the one shape every
// blob in the format is built from.
func sshWire(b []byte) []byte {
	out := make([]byte, 4+len(b))
	binary.BigEndian.PutUint32(out, uint32(len(b)))
	copy(out[4:], b)
	return out
}

// sshPublicKeyWire is the public key's own wire blob — the type and
// the material, length-prefixed — the one shape both halves carry:
// the public line's base64 and the private container's key section.
func sshPublicKeyWire(pub ed25519.PublicKey) []byte {
	return append(sshWire([]byte(sshKeyType)), sshWire(pub)...)
}

// setupPubKeyLine is the public line the account registers: the key's
// type, its material, and a comment naming the tool that made it.
func setupPubKeyLine(pub ed25519.PublicKey) string {
	return sshKeyType + " " + base64.StdEncoding.EncodeToString(sshPublicKeyWire(pub)) + " " + setupKeyComment
}

// opensshPrivateBlock is the private half in OpenSSH's own container
// (openssh-key-v1, unencrypted): the twice-said check int, the pair,
// the comment, and the padding run to the block size — the format ssh
// itself reads.
func opensshPrivateBlock(pub ed25519.PublicKey, priv ed25519.PrivateKey) string {
	var check [4]byte
	_, _ = rand.Read(check[:]) // crypto/rand never fails (Go 1.24+); GenerateKey already needed it
	pubWire := sshPublicKeyWire(pub)
	// the encrypted section opens with the check int said twice,
	// raw — no length prefix: it is the container's own integrity
	// check, not one of its strings
	enc := append([]byte(nil), check[:]...)
	enc = append(enc, check[:]...)
	enc = append(enc, sshWire([]byte(sshKeyType))...)
	enc = append(enc, sshWire(pub)...)
	// ed25519's private key is the 64-byte seed-then-public that
	// openssh stores for the type
	enc = append(enc, sshWire(priv)...)
	enc = append(enc, sshWire([]byte(setupKeyComment))...)
	for i := byte(1); len(enc)%8 != 0; i++ {
		enc = append(enc, i)
	}
	blob := append([]byte("openssh-key-v1\x00"), sshWire([]byte("none"))...)
	blob = append(blob, sshWire([]byte("none"))...) // the kdf
	blob = append(blob, sshWire(nil)...)            // no kdf options
	blob = append(blob, 0, 0, 0, 1)                 // one key
	blob = append(blob, sshWire(pubWire)...)
	blob = append(blob, sshWire(enc)...)
	var b strings.Builder
	b.WriteString("-----BEGIN OPENSSH PRIVATE KEY-----\n")
	armor := base64.StdEncoding.EncodeToString(blob)
	for len(armor) > 70 {
		b.WriteString(armor[:70])
		b.WriteString("\n")
		armor = armor[70:]
	}
	b.WriteString(armor)
	b.WriteString("\n-----END OPENSSH PRIVATE KEY-----\n")
	return b.String()
}
