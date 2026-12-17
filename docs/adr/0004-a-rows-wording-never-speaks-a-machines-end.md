# A row's wording never speaks a machine's end from its clock

Status: accepted.

The law: a row's state word comes from the door's flags, never from the
clock, and no listing row is ever spoken of as dead or expired.

- A sleeping machine is listed as itself — "asleep" — never as expired:
  the state word comes from the door's flag, not the clock.
- A clock-run-out row answers nothing — usually a machine Asleep for
  real whose row the door has not settled — so its label names the
  row's answer ("unanswerable"), never a machine's end.
- gone is said of machines only — `zert kill`, an operator's Retire,
  platform loss — and a lease left to lapse puts a machine to Sleep,
  never ends it (~/dev/docs/adr/0003, "a vm sleeps instead of dying";
  GLOSSARY: gone, Lease, Sleep).

Where the law renders: `ls.go`'s `expiryLabel`, the door's quota
listing, `wording.go`'s `errVMGone` ("ended, which no lease lapse ever
does"), and the `--keep` deprecation notice ("vms no longer die on
exit").

## Considered options

- **Word the row from its clock** — rejected: a clock that ran out
  usually names a machine Asleep for real; calling that row expired
  speaks a machine's end that never happened.
- **Hide the clock-run-out row** — rejected: the listing reports what
  the server says; a hidden row is a guess, and the row's answer
  ("unanswerable") is the honest word for it.

## Consequences

- The law is stated once, here; the copies that restate it — the
  interactive-entry doc in `vmssh.go`, the epilogue in `upload.go`, the
  `assertNoVMDeleted` helper's doc — shrink to pointers.
- The rendering is pinned by `TestQuotaListingNeverCallsARowExpired`
  and the ls suite's pins; the gone wording is pinned once, in
  `wording_test.go`.
