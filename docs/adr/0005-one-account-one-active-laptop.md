# One account, one active laptop — key registration displaces

Status: accepted.

The server's law (zert-app#1): one account has one active laptop, and
the account key is what identifies it. `POST /v1/me/key` is the one
endpoint that can set or rotate the account key (issue #20 — the zert
app's wizard calls it after generating its dedicated keypair).

The CLI's decision: surface the law as-is. Registering a new key over a
previous one displaces that laptop — the old key stops working at once,
and with it every Entry from that machine. There is no confirm step,
here or server-side: the zert app's wizard asks the customer beforehand,
using `zert me`'s `pubkey:` line as the pre-check, and the CLI adds no
second asking.

The key line arrives on stdin, never argv — argv is visible to any
process listing, and the app's seam tests pin that nothing key-shaped
ever appears there. The server owns validity: a key it refuses comes
back as its 400 reason.

## Consequences

- `key.go` keeps the stdin-never-argv rule and the issue links at the
  site; the rotation semantics point here.
- Rotation is not a CLI feature: no verb lists, confirms or revokes
  laptops — displacing is what registering means, and the wizard owns
  the asking.
