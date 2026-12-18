package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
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
			return nil, errors.New("malformed server response: invalid VM id")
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
		// the state word comes from the door's flag, not the clock (ADR-0004)
		return "asleep"
	case !r.Live:
		// the label names the row's answer, never a machine's end (ADR-0004)
		return "unanswerable"
	default:
		return durationLeft(r) + " left"
	}
}

// printVMs renders the listing as the ruled table: the dim header, the
// rule beneath it, one row per machine — the shapes live in the style
// module (pad-then-color holds there), the state word each row carries
// stays expiryLabel's law (ADR-0004).
func printVMs(w io.Writer, rows []vmRow) {
	fmt.Fprintln(w, tableHeader())
	fmt.Fprintln(w, tableRule())
	for _, r := range rows {
		fmt.Fprintln(w, tableRow(r.SandboxID, r.Live, expiryLabel(r), r.Creating))
	}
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
