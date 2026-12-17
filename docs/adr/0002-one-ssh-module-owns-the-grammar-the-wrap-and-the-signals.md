# One ssh module owns the grammar, the wrap and the signals

Status: accepted.

The whole answer to "how does zert run ssh against a vm" lives in one
in-process module, `vmssh.go`, with two named entry points that share
every private policy: `enterVM`, the interactive Entry (`zert vm` and
the post-copy entry of `zert <path>`), and `execInVM`, a non-interactive
exec over piped stdio that the transfer module's two copy streams use.

**The decisions that are not obvious:**

- **One scanner answers the ssh argv grammar, in a single walk.**
  `scanSSHArgs` answers everything any path asks of the customer's ssh
  arguments — the args forwarded verbatim (everything past `--` is
  passthrough), the deprecated `--keep` swallowed wherever option
  territory finds it, because it changes nothing wherever it appears,
  and the bare-token position where a user-supplied remote command
  starts. The option table (`sshOptsWithArg`) is the grammar's one
  copy: a change to it — a new option-with-value letter, long options —
  lands there and nowhere else. Unknown option letters count as plain
  flags, so a following bare token lands on the command side — erring
  that way leaves the argv unwrapped, the safe reading of "passed
  through". Every consumer reads this scan and nothing walks the args
  again, so the copy's answers and the Entry that follows it cannot
  disagree.
- **Only an interactive entry wraps, and the wrap is structural, not
  remembered.** The interactive Entry runs `TmuxWrapCmd` in place of a
  bare login shell — it enters, creating when missing, the one tmux
  session "zert", so a Detach (detach key, dropped link, dead laptop)
  only drops the viewer and the next Attach restores the same shell;
  when the guest has no tmux the guard falls back to a plain login
  shell. The forced `-t` is added only when wrapped, because ssh(1)
  gives an explicit remote command a tty only on request, and tmux
  needs one. `execInVM`'s signature cannot express the wrap or a forced
  `-t` — "a piped stream never gets the wrap" is a fact of the
  interface rather than a rule to remember.
- **One spawn-and-wait tail, one failure wording.**
  `runWithSignalForwarding` registers SIGINT/SIGTERM, forwards a signal
  that arrives while the child runs, and reaps it. `sshResult` preserves
  the child's exit code as an `*exitError` so zert exits with what ssh
  exited with; anything else around the child reports the one wording
  "run ssh:", a spawn failure "spawn ssh:" — a child that never started
  is indistinguishable from one that ran and lost, which is exactly
  what the transfer module's release rule (ADR-0003) depends on.
- **The session token reaches the tunnel child by environment, never
  argv** — argv is visible to any process listing. The base options are
  spelled once: the self-exec ProxyCommand dialling through the tunnel,
  accept-new host keys, the keepalive pair; the destination is the
  guest user at the vm's id.
- **Entering a vm never ends its life** — the product's law
  (~/dev/docs/adr/0002, "the connection never ends a vm's life", and
  ~/dev/docs/adr/0003, "a vm sleeps instead of dying"): no function in
  the module so much as mentions DELETE; only `zert kill` or a lease
  left to lapse — which puts the machine to Sleep, never ends it
  (ADR-0004) — does.

## Considered options

- **Per-path ssh assembly** — rejected: every path that assembled its
  own argv could drift from every other; the invariants (token
  transport, host-key policy, keepalives) hold once because the
  assembly lives once.
- **A second walk at a consumer** — rejected: the copy path that
  scanned the customer's args and the Entry it hands them to must read
  the same answers; a second walk diverges from the first exactly when
  it matters.
- **Wrap every entry** — rejected: a piped stream cannot carry the
  wrap, and forcing it there would corrupt the transfer module's
  streams; the interface expresses the split instead.

## Consequences

- A grammar change lands in `scanSSHArgs` and its option table, nowhere
  else; `vmRun` and `uploadRun` read the scan once — before the ask,
  and before the copy decides anything, so even a refused upload has
  warned for a swallowed `--keep`.
- `TmuxWrapCmd` is exported so the suite that pins the ssh invocation
  shares the one literal instead of duplicating it byte-for-byte — the
  wrap is the contract, and a contract is spelled once.
- The suites pin the invocation through the `sshPath` and
  `stdinIsInteractive` seams.
- The wrap decision consumes `scan.remoteCmd` — where the one walk
  judged the user's command to start — so no second walk happens there.
