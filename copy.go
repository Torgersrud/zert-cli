package main

// The copy arms' shared prologue — the half of `zert <path>` and
// `zert extract` that is one conversation, not two — see ADR-0001.

import "io"

// resolveCopyTarget opens the profile lookup and the door's listing
// concurrently — the two asks are independent, not an ordering that
// wants serializing.
func resolveCopyTarget(stderr io.Writer) (creds *Credentials, vm *vmRow, created bool, err error) {
	creds, a := requireLogin()
	var me *meInfo
	meCh := make(chan error, 1)
	go func() {
		var err error
		me, err = getMe(a)
		meCh <- err
	}()
	which, row, err := askWhichRow(a)
	if meErr := <-meCh; meErr != nil {
		return nil, nil, false, meErr // 401 -> errSessionExpired
	}
	if err != nil {
		return nil, nil, false, err
	}
	// several machines answer: no copy may pick a row — refused, never
	// resolved (ADR-0001)
	if which == doorRowSeveral {
		return nil, nil, false, errSeveralMachinesNoCopy
	}
	if err := ensurePubkey(a, me, stderr); err != nil {
		return nil, nil, false, err
	}
	if which == doorRowMachine && rowIsRunning(*row) {
		return creds, row, false, nil
	}
	vm, _, err = askMachine(a, stderr, stderr)
	if err != nil {
		return nil, nil, false, err
	}
	return creds, vm, true, nil
}
