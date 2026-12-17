package main

import (
	"fmt"
)

// cmdStatus renders the which-row ask's answer as the D field block: a
// state row plus one of lease / note / hint, the same shape for every
// state — the rows and coloring live in the style module, the choice of
// rows is the only decision this command owns (ADR-0001). The machine's
// raw id never appears here; ids live in `zert ls` (see README).
func cmdStatus([]string) error {
	_, a := requireLogin()
	which, row, err := askWhichRow(a)
	if err != nil {
		return err
	}
	switch which {
	case doorRowNone:
		fmt.Println(fieldRow("state", dim.Sprint("none")))
		fmt.Println(fieldRow("hint", "`zert vm` makes you one"))
		return nil
	case doorRowSeveral, doorRowUnanswerable:
		// a listing anomaly, not a machine state: the several-row
		// truth speaks its own wording, rendered as the couplet —
		// status only reads, so this is an answer, not a failure
		// (ADR-0001)
		fmt.Println(errCouplet(errUnusualListing))
		return nil
	}
	r := *row
	switch {
	case r.Creating:
		fmt.Println(fieldRow("state", cyan.Sprint("creating")))
		fmt.Println(fieldRow("note", dim.Sprint("ask again in a moment")))
	// Asleep is asked before Live because a sleeper is Live too — Live
	// includes Asleep — and a sleeper carries no clock, so the Live
	// branch would tell it running with a negative time left
	case r.Asleep:
		fmt.Println(fieldRow("state", cyan.Sprint("asleep")))
		fmt.Println(fieldRow("note", dim.Sprint("wakes on connect — just as you left it")))
	case r.Live:
		fmt.Println(fieldRow("state", green.Sprint("running")))
		fmt.Println(fieldRow("lease", durationLeft(r)+" left"))
	default:
		// a state word this build has never seen: admitted, pointed at `zert ls` (ADR-0001)
		fmt.Println(fieldRow("state", dim.Sprint("unknown to this zert")))
		fmt.Println(fieldRow("hint", lsShows))
	}
	return nil
}
