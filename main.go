package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// version is set at build time via -ldflags "-X main.version=...".
var version = "dev"

type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string { return e.err.Error() }

// usageText is the bare answer's every line, verbatim — the inversion
// renders it, plain mode reprints it, so the words live once.
const usageText = `zert — your hosted vm, from the command line

  zert setup                   the one act: a new laptop to the agent's window
  zert login [--stdin]        authenticate (GUIs: the --stdin contract is in the README)
  zert vm                     your machine, and an ssh session into it
  zert <path>                 copy a local file or dir into your vm, then enter it
  zert extract <vm-path>      copy a file or dir out of your vm
  zert status                 your machine in plain words — running, asleep, or none yet
  zert ls                     the technical listing: ids, state words, time left
  zert kill [<id>..]          end vms — bare kill ends every one you have, same as all

read more: github.com/Torgersrud/zert-cli#readme
`

func usage() {
	for _, line := range strings.Split(strings.TrimRight(usageText, "\n"), "\n") {
		fmt.Fprintln(os.Stderr, usageRow(line))
	}
}

func main() {
	var err error
	if len(os.Args) < 2 {
		// bare `zert` (#49): a terminal on stdin starts the Setup
		// flow — one act, two spellings, same as `zert setup`;
		// anything else keeps the scripts' contract, the pinned
		// usage bytes and exit 2
		err = bareZert()
	} else {
		switch cmd := os.Args[1]; cmd {
		case "login":
			err = cmdLogin(os.Args[2:])
		case "logout":
			err = cmdLogout(os.Args[2:])
		case "me":
			err = cmdMe(os.Args[2:])
		case "key":
			if looksLikePath(cmd) { // a local file/dir named "key" still uploads
				err = cmdUpload(os.Args[1:])
			} else {
				err = cmdKey(os.Args[2:])
			}
		case "status":
			err = cmdStatus(os.Args[2:])
		case "ls":
			err = cmdLS(os.Args[2:])
		case "vm":
			err = cmdVM(os.Args[2:])
		case "kill":
			err = cmdKill(os.Args[2:])
		case "extract":
			err = cmdExtract(os.Args[2:])
		case "setup":
			err = cmdSetup(os.Args[2:])
		case "tunnel": // hidden: used as ssh ProxyCommand
			err = cmdTunnel(os.Args[2:])
		case "help", "-h", "--help":
			usage()
		case "version", "-version", "--version":
			fmt.Println(version)
		default:
			if !looksLikePath(cmd) {
				fmt.Fprintln(os.Stderr, couplet(fmt.Sprintf("unknown command %q", cmd), ""))
				fmt.Fprintln(os.Stderr)
				usage()
				os.Exit(2)
			}
			err = cmdUpload(os.Args[1:])
		}
	}
	if err != nil {
		var ee *exitError
		if errors.As(err, &ee) {
			if ee.err != nil {
				fmt.Fprintln(os.Stderr, errCouplet(ee.err))
			}
			os.Exit(ee.code)
		}
		if alreadyRendered(err) {
			// the refusal already printed through the caller's writer
			// (the door's quota composition) — the exit is the
			// ordinary error path's, the rendering already happened
			// (wording.go)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, errCouplet(err))
		os.Exit(1)
	}
}

// bareZert answers what running the bare word `zert` does (#49): a
// terminal on stdin starts the Setup flow — the same act as
// `zert setup` — and no terminal keeps the long-standing contract with
// scripts: the pinned usage bytes on stderr and exit 2. `zert help`
// keeps the block permanently either way.
func bareZert() error {
	if stdinIsInteractive() {
		return cmdSetup(nil)
	}
	usage()
	return &exitError{2, nil}
}
