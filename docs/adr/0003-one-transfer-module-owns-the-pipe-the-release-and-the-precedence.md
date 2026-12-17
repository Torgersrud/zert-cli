# One transfer module owns the pipe, the release and the precedence

Status: accepted.

Both copy directions run through one in-process module, `transfer.go`,
each with its own codec: extract's unpack reads a stream out of the vm,
upload's pack writes one in. A copy is one one-shot stream through a
single ssh exec — upload's tree travels as a tar.gz
(`tar -xzf - -C ~`), not per-file scp — because scp pays a round trip
per file over the tunnel while one stream pays it once, and the
compression happens client-side, before the encrypted tunnel, so the
relay carries the compressed bytes. What every path through the module gets,
once:

- **The pipe is the module's.** Its ends are opened, counted, aborted
  and closed by the module alone, and its unread tail is drained on the
  way out of the vm — a codec may stop reading before the stream ends
  (tar stops at its end-of-archive marker), and the child's stdout copy
  must finish instead of stalling on a pipe nobody reads anymore. A
  codec gets a reader or a writer, never a pipe end; a caller never
  touches one.
- **A child that never started is released the same way a finished one
  is.** The write end closes after `execInVM` returns either way,
  handing the codec its end instead of a hang — and a spawn failure is
  indistinguishable from a clean exit by design (ADR-0002's one
  wording), so the release rule needs no special case.
- **The failure precedence is pinned at the interface**
  (`transferResult`): the ssh child's failure is authoritative — its
  exit code preserved, so zert exits with what ssh exited with — and
  the codec's failure reaches the Customer only when the child ended
  clean, shaped by the copy path's own wording constructor. The closed
  pipe never reaches the Customer at all: it is the fallout of a
  truncated transfer, not a failure of the copy.
- **The module never owns the codec's wording.** The error a codec
  returns is the payload that aborts the pipe, raw — it can resurface
  through the child's own "run ssh:" report, where it must read as the
  codec said it — and the wording constructor shapes only the failure
  that survives precedence, so each copy path keeps its own words for
  its own failure.

Naming the machine, and the listing and session prologue around a copy,
stay with the caller: that is the door module's (ADR-0001, spec #30),
not the stream's.

## Considered options

- **Caller-owned pipes** — rejected: a caller holding a pipe end can
  forget a close and hang either the codec or the child; the release
  and drain rules need one owner.
- **Module-shaped codec wording** — rejected: extract and upload name
  their own failures in their own words; a module-level wording would
  make the two copies read the same where they must not.
- **Codec failure as authoritative** — rejected: a truncated transfer
  is the child's story to tell; the codec's error survives only when
  the child ended clean, so the Customer never hears two failures for
  one copy.

## Consequences

- The boundary comments in `upload.go` and `extract.go` point here; the
  pipe mechanics that are not policy — drain-the-tail, the
  CloseWithError/EPIPE abort — stay as inline comments at their
  statements.
- The transfer suite's per-function docs name their pin and point here;
  the precedence rule itself is pinned once, at `transferResult`'s
  tests.
- A copy path's report and the stream agree by construction:
  `compressed` counts every byte that crossed the pipe, drained tail
  included.
