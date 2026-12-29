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

## Setup (ADR-0007) — deliberately deferred

Each item is out of scope for the Setup act by ADR-0007's decision;
none is lost, and each names where it lands when taken up.

### Ongoing dashboard (status, lease, kill in the GUI)

The wizard ends at the agent window; it is not a control surface —
status, lease and kill stay the CLI's, in the wording they already
have (ADR-0007's rejected "ongoing dashboard"). When taken up, the
dashboard lands in the GUI the Setup pages establish — buttons beside
the same truths the CLI words, never a second wording family.

### Business SSO (server-side first)

The wizard's authenticate step sits behind one seam so an SSO method
can drop in without rework — but the server has no SSO surface at all
(no OIDC/SAML/OAuth; accounts are invite-only, operator-created). The
follow-up is the server's: an org/SSO story (OIDC redirect or device
flow) before the client seam has anything to call.

### Branded zert app bundling the Desktop

Setup downloads and installs the pinned upstream Hermes Desktop. The
recorded end-goal — the zert app bundling a pinned Desktop, a tested
pair with the Template's hermes — is a fork/branding/release project,
v2+.

### `.app` bundle, signing, notarization

Bare interactive `zert` makes double-clicking the binary work for
brew- or ops-installed users, but a *downloaded* binary still meets
Gatekeeper's "developer cannot be verified" wall — only a signed,
notarized `.app` clears it. That is an ops task (Apple Developer ID,
signing secrets in CI, a cask in the tap), not a code task.

### Baked host rename

The binary bakes `https://demo.zert.no` as the default host
(`--host`/`$ZERT_HOST` remain hidden escapes). `demo` reads interim
for a business market; when the production or per-tenant host story
settles, the rename is a one-line constant change plus a release.

### Local-hermes ssh-backend automation

Setup writes the way into the VM — the stable-name entry — and leaves
the author's own local-hermes topology (`~/.hermes/.env` writing)
unautomated: the VM already ships its agent configured and keyed, so
the Customer needs none of it (ADR-0007's rejected option). It stays
a CLI path; if ever taken up it lands as a developer-side CLI
convenience, never on the Setup surface.

### Second agent in the catalog

The design keeps a one-entry seam: the pinned tested pair — one
agent, one Desktop (`setup_desktop.go`'s pins, in lockstep with the
server template) — and only the hermes pair ships. A second agent in
the catalog lands as a second pin beside the first when taken up: a
release act on both sides of the new pair, the same lockstep law the
first pin already carries.
