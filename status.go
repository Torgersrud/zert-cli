package main

import (
	"fmt"
)

// cmdStatus renders the which-row ask's answer in plain words —
// rendering is the only decision it owns (ADR-0001). The machine's raw
// id never appears here; ids live in `zert ls` (see README).
func cmdStatus([]string) error {
	_, a := requireLogin()
	which, row, err := askWhichRow(a)
	if err != nil {
		return err
	}
	switch which {
	case doorRowNone:
		fmt.Println("no machine yet — run `zert vm` to make one")
		return nil
	case doorRowSeveral, doorRowUnanswerable:
		fmt.Println(errUnusualListing.Error())
		return nil
	}
	r := *row
	switch {
	case r.Creating:
		fmt.Println("your machine is being created — give it a moment, then ask again")
	// Asleep is asked before Live because a sleeper is Live too — Live
	// includes Asleep — and a sleeper carries no clock, so the Live
	// branch would tell it running with a negative time left
	case r.Asleep:
		fmt.Println("your machine is asleep — connect to it and it wakes up, just as you left it")
	case r.Live:
		fmt.Printf("your machine is running — %s left before it goes to sleep\n", durationLeft(r))
	default:
		// a state word this build has never seen: admitted, pointed at `zert ls` (ADR-0001)
		fmt.Println("your machine is in a state this version of zert does not know — `zert ls` shows what the server says")
	}
	return nil
}
