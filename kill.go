package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
)

// killAll reports whether args mean "every vm" (all).
func killAll(args []string) bool {
	return len(args) == 1 && (args[0] == "all")
}

func killIDs(a api, stderr io.Writer, ids []string) error {
	var failed int
	for _, id := range ids {
		resp, data, err := a.do("DELETE", vmPath(id), nil)
		if err != nil {
			fmt.Fprintf(stderr, "zert: kill %s failed: %v\n", id, err)
			failed++
			continue
		}
		if resp.StatusCode != http.StatusOK {
			fmt.Fprintf(stderr, "zert: kill %s failed: %v\n", id, mapped(resp, data))
			failed++
			continue
		}
		fmt.Fprintln(stderr, eventRow("killed", id))
	}
	if failed > 0 {
		return &exitError{1, fmt.Errorf("%d of %d VMs not killed", failed, len(ids))}
	}
	return nil
}

// cmdKill ends machines: bare (no args) and `all` both take down every
// vm the listing answers, explicit ids take down those alone. An
// empty-string argument is not an id — `zert kill ""` is the usage
// error, never the id guard's wording.
func cmdKill(args []string) error {
	if len(args) == 0 || killAll(args) {
		_, a := requireLogin()
		rows, err := listVMs(a)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			// the dim note, on the same stream as the outcome rows —
			// kill's human surface is one stream (stdout is data, and
			// this is an answer in words, not data)
			fmt.Fprintln(os.Stderr, dim.Sprint("no VMs to kill"))
			return nil
		}
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.SandboxID)
		}
		return killIDs(a, os.Stderr, ids)
	}
	if args[0] == "" {
		return errors.New("usage: zert kill <id>..")
	}
	for _, id := range args {
		if !validSandboxID(id) {
			return errInvalidVMID
		}
	}
	_, a := requireLogin()
	return killIDs(a, os.Stderr, args)
}
