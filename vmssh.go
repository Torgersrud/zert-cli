package main

// VM ssh invocation module — the one answer to "how does zert run ssh
// against a vm": enterVM (the interactive Entry) and execInVM (the
// transfer module's piped exec) share every private policy — see ADR-0002.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"golang.org/x/term"
)

// sshPath is the ssh binary seam (tests replace it).
var sshPath = "ssh"

// defaultStdinIsInteractive asks the terminal whether stdin is one — the
// same golang.org/x/term check login.go uses to read the password.
func defaultStdinIsInteractive() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// stdinIsInteractive is the seam that says whether an entry is interactive
// (tests replace it; the production answer reads os.Stdin, which is what
// every entry path hands to ssh).
var stdinIsInteractive = defaultStdinIsInteractive

// childEnv returns base with exactly one ZERT_TUNNEL_TOKEN and one ZERT_HOST,
// set to token/host. Any pre-existing values are removed first (last wins).
func childEnv(base []string, token, host string) []string {
	out := make([]string, 0, len(base)+2)
	for _, kv := range base {
		if strings.HasPrefix(kv, "ZERT_TUNNEL_TOKEN=") || strings.HasPrefix(kv, "ZERT_HOST=") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "ZERT_TUNNEL_TOKEN="+token, "ZERT_HOST="+host)
}

// sshOptsWithArg lists the ssh(1) option letters whose value is taken as a
// separate argument (-b -c -D -E -e -F -I -i -J -l -L -m -O -o -p -Q -R -S
// -w): such a value is not positional and never starts a remote command.
const sshOptsWithArg = "bcDEeFIiJlLmOopQRSw"

// sshScan is what one walk of the ssh argv grammar answers: the args to
// forward verbatim to ssh, whether the deprecated --keep was swallowed (it
// changes nothing, and the caller owns its deprecation notice), and
// whether the forwarded args carry the start of a user-supplied remote
// command — the first token ssh would read as neither an option nor an
// option's value.
type sshScan struct {
	args      []string
	sawKeep   bool
	remoteCmd bool
}

// scanSSHArgs is the one scanner of the ssh argv grammar, in a single
// walk — see ADR-0002.
func scanSSHArgs(args []string) sshScan {
	var scan sshScan
	options := true       // "--" ends option territory: past it, everything is ssh's
	valuePending := false // the next forwarded token is an option's value, never positional
	for _, a := range args {
		if options {
			switch a {
			case "--":
				options = false
				continue
			case "--keep", "-keep":
				// swallowed wherever option territory finds it — even
				// blind, in an option's value position — because it
				// changes nothing wherever it appears
				scan.sawKeep = true
				continue
			}
		}
		scan.args = append(scan.args, a)
		if scan.remoteCmd {
			continue
		}
		if valuePending {
			valuePending = false
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			// unknown letters read as plain flags, so the argv stays unwrapped (ADR-0002)
			if len(a) == 2 && strings.ContainsRune(sshOptsWithArg, rune(a[1])) {
				valuePending = true
			}
			continue
		}
		scan.remoteCmd = true
	}
	return scan
}

// warnKeepDeprecated prints the one --keep deprecation notice (--keep
// changes nothing: no entry path kills a VM on exit — see ADR-0004);
// each entry path that scans once prints it at most once. The notice
// is the verb column's warning: the yellow verb names the kind of row,
// the detail says the flag and the consequence.
func warnKeepDeprecated(stderr io.Writer) {
	fmt.Fprintln(stderr, warningRow("obsolete", "--keep — VMs no longer die on exit"))
}

// TmuxWrapCmd is the remote command an interactive entry runs in place
// of a bare login shell (the detach-restores and no-tmux-fallback
// rationale — see ADR-0002). It is exported so the suite that pins the
// ssh invocation shares this one literal — the wrap is the contract,
// and a contract is spelled once.
const TmuxWrapCmd = `command -v tmux >/dev/null 2>&1 && exec tmux new -As zert || exec "${SHELL:-sh}" -l`

// selfExe is the path the ProxyCommand execs: zert running itself as the
// tunnel child. The bare-name fallback keeps the invocation alive in the
// unlikely case the OS cannot tell us our own path.
func selfExe() string {
	self, err := os.Executable()
	if err != nil {
		self = "zert"
	}
	return self
}

// vmUserDest is the ssh destination inside every vm: the guest user at the
// vm's id. Commands may print it; only this module puts it into an
// invocation.
func vmUserDest(vmID string) string {
	return "user@" + vmID
}

// vmLink is the machine one ssh invocation dials together with the
// credentials its tunnel child needs — the pair every vm ssh path
// travels with, bundled so the invocation and transfer seams carry the
// dial facts as one value instead of a clump of arguments. Naming the
// machine stays the caller's: a link is handed over already resolved.
type vmLink struct {
	creds *Credentials
	vm    *vmRow
}

// vmSSHCommand assembles what every ssh invocation against a vm shares:
// the base options, the child's stdio, and the session token in the
// child's environment, never its argv. Callers append the destination
// and any remote command(s) in their path's order.
func vmSSHCommand(link vmLink, stdin io.Reader, stdout, stderr io.Writer) *exec.Cmd {
	sshCmd := exec.Command(sshPath)
	sshCmd.Args = append(sshCmd.Args,
		"-o", proxyCommand(selfExe(), link.vm.SandboxID),
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ServerAliveInterval=30",
		"-o", "ServerAliveCountMax=4",
	)
	sshCmd.Stdin, sshCmd.Stdout, sshCmd.Stderr = stdin, stdout, stderr
	sshCmd.Env = childEnv(os.Environ(), link.creds.Token, link.creds.Host)
	return sshCmd
}

// sshResult gives every path the same two failure wordings: the ssh child's
// own exit code is preserved as an exitError so zert exits with what ssh
// exited with, and anything else that went wrong around the child reports
// the one wording "run ssh: %w".
func sshResult(waitErr error) error {
	var ee *exec.ExitError
	if errors.As(waitErr, &ee) {
		return &exitError{ee.ExitCode(), fmt.Errorf("ssh exited with %d", ee.ExitCode())}
	}
	if waitErr != nil {
		return fmt.Errorf("run ssh: %w", waitErr)
	}
	return nil
}

// runWithSignalForwarding is the one spawn-and-wait tail — see ADR-0002.
func runWithSignalForwarding(sshCmd *exec.Cmd) error {
	sigc := make(chan os.Signal, 2)
	signal.Notify(sigc, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigc)
	if err := sshCmd.Start(); err != nil {
		// a child that never was, in the one wording every path reports;
		// no path tells it from "the child ran and lost" — the transfer
		// module releases its codec the same way either way
		return fmt.Errorf("spawn ssh: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- sshCmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-done:
	case sig := <-sigc:
		_ = sshCmd.Process.Signal(sig)
		waitErr = <-done
	}
	return sshResult(waitErr)
}

// enterVM opens an interactive ssh session to the vm through the tunnel.
// When the session ends — whatever the reason — the vm keeps running:
// only `zert kill` ever ends it — a lease left to lapse puts the machine
// to sleep instead — see ADR-0004. The wrap decision consumes
// scan.remoteCmd, the one walk's answer — no second walk here (ADR-0002).
func enterVM(link vmLink, scan sshScan, stdin io.Reader, stdout, stderr io.Writer) error {
	wrapped := stdinIsInteractive() && !scan.remoteCmd
	sshCmd := vmSSHCommand(link, stdin, stdout, stderr)
	if wrapped {
		// ssh only gives an explicit remote command a tty on request,
		// and tmux needs one
		sshCmd.Args = append(sshCmd.Args, "-t")
	}
	sshCmd.Args = append(sshCmd.Args, scan.args...)
	sshCmd.Args = append(sshCmd.Args, vmUserDest(link.vm.SandboxID))
	if wrapped {
		sshCmd.Args = append(sshCmd.Args, TmuxWrapCmd)
	}
	return runWithSignalForwarding(sshCmd)
}

// execInVM runs remoteCmd inside the vm as a non-interactive ssh exec
// with piped stdio: a piped stream never gets the wrap — structural,
// see ADR-0002 — and a non-nil error from here is the authoritative
// failure, outranking stream fallout (ADR-0003).
func execInVM(link vmLink, remoteCmd string, stdin io.Reader, stdout, stderr io.Writer) error {
	sshCmd := vmSSHCommand(link, stdin, stdout, stderr)
	sshCmd.Args = append(sshCmd.Args, vmUserDest(link.vm.SandboxID), remoteCmd)
	return runWithSignalForwarding(sshCmd)
}
