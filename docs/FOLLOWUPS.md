# Follow-ups

These items were identified in the security audit but are out of scope for the
client because they need API changes. Tracked here so they are not lost.
The client-side section at the end needs no server change; each entry names
the decision that deferred it.

## Host key pinning

`zert` connects with `StrictHostKeyChecking=accept-new`, so the first
connection to each VM is trust-on-first-use through the relay. A proper fix:
the API returns the VM's host key (or fingerprint) when the VM is created, and
the client writes it to a temporary `UserKnownHostsFile` and connects with
`StrictHostKeyChecking=yes`. This requires a new field on the create-VM /
`/v1/me` responses.

## Real token revocation endpoint

`zert logout` (S5) sends a best-effort `POST /v1/logout`, but the backend does
not yet revoke tokens server-side. Once a real revocation endpoint exists,
confirm the path/semantics and treat a 2xx as authoritative.

## Idempotency key for `POST /v1/vm` — closed

Closed, and not by a key: `POST /v1/vm` became idempotent **ensure** — "give me
my machine" (backend ticket `Torgersrud/zert-backend#121`; the contract lives
in zert-backend's GLOSSARY **Ensure** entry, its ensure tests, and
`docs/gotchas/host-and-stack.md`). The same ask
always answers the Customer's one machine — live → that one, Asleep → woken,
nothing → created — so the CLI's one `502` retry (`ensureVM` in the door
module, `door.go`) returns
the machine the failed ask already placed instead of minting a second. The
retry keeps its trigger and its single attempt; refusals place nothing and are
never retried. CLI side: [Torgersrud/zert-cli#18](https://github.com/Torgersrud/zert-cli/issues/18).

## Client-side follow-ups (from the D output fold-in, #40–#44)

None of these needs a server change; each was left on purpose, and the
decision that deferred it is ADR-0006's where one exists.

### Spinner / live status

The fold-in renders static rows only: a long ask (placing, waking,
uploading, extracting) prints dim verb rows that stand still — the
decision and its cost are ADR-0006's (#42 settled it). If the waits
ever read as long, the fast-follow is a spinner or a live-updating
status line; it costs cursor addressing and a second rendering path
for plain mode, which is why the fold-in did not take it.

### Outcome-row streams

Login's success row prints on stderr, beside its prompts, while
logout's moved to stdout (#44's ticket named only logout's line, and
the asymmetry survived it). One of them should move: decide which
stream an outcome row owns — kill already argues its own case ("stdout
is data, and this is an answer in words").

### Unswept render sites

- Usage prose still says lowercase "your hosted vm" / "end vms"
  (main.go's `usageText`): the usage ticket's scope was the inversion,
  not the words, and the block is pinned byte-for-byte in plain mode
  (main_test.go), so the sweep moves the pin with the words.
- `zert key register`'s outcome note "registered ssh pubkey (…)"
  (key.go) and `ensurePubkey`'s "uploaded ssh pubkey (…)" (vm.go)
  never joined the D shapes — no fold-in ticket owned either render
  site.
