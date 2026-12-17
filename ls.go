package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"text/tabwriter"
	"time"
)

type vmRow struct {
	SandboxID string  `json:"sandbox_id"`
	ExpiresAt float64 `json:"expires_at"`
	Live      bool    `json:"live"`
	Creating  bool    `json:"creating"`
	Asleep    bool    `json:"asleep"`
}

func listVMs(a api) ([]vmRow, error) {
	resp, data, err := a.do("GET", "/v1/vm", nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, mapped(resp, data)
	}
	var rows []vmRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	for _, r := range rows {
		if !validSandboxID(r.SandboxID) {
			return nil, errors.New("malformed server response: invalid vm id")
		}
	}
	return rows, nil
}

// durationLeft is the time the row's clock has left, as the door states it.
func durationLeft(r vmRow) string {
	return time.Until(time.Unix(int64(r.ExpiresAt), 0)).Round(time.Second).String()
}

func expiryLabel(r vmRow) string {
	switch {
	case r.Creating:
		return "creating"
	case r.Asleep:
		// a sleeping machine is listed as itself, never as expired: the
		// state word comes from the door's flag, not the clock
		return "asleep"
	case !r.Live:
		// a clock-run-out row answers nothing — usually a machine
		// Asleep for real that the door has not settled — so the label
		// names the row's answer, never a machine's end
		return "unanswerable"
	default:
		return durationLeft(r) + " left"
	}
}

func printVMs(w io.Writer, rows []vmRow) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tLIVE\tEXPIRES\tCREATING")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%v\t%s\t%v\n", r.SandboxID, r.Live, expiryLabel(r), r.Creating)
	}
	_ = tw.Flush()
}

func cmdLS([]string) error {
	_, a := requireLogin()
	rows, err := listVMs(a)
	if err != nil {
		return err
	}
	printVMs(os.Stdout, rows)
	return nil
}
