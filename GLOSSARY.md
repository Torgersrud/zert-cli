# zert CLI

The customer-facing command line for the zert hosted-VM product. This
glossary holds the settled words of this repo — domain words only, no
implementation detail: the *why* lives in `docs/adr/`, not here. The
product vocabulary of record is `~/dev/GLOSSARY.md` and wins on any
conflict. The entries sit in two sections: **borrowed words**, the
record's terms restated thin with only the CLI's own fact added, and
**the CLI's own words**, which the record does not define.

## Borrowed words

**VM**:
The record's word for the one Linux machine a Customer launches and
shells into. Say VM everywhere — CLI, docs, prose.
_Avoid_: sandbox, instance, container

**Asleep**:
The record's word for the state of a VM whose memory and disk the
platform holds while its machine is gone: no clock running, nothing
executing, the same VM under the same name when woken. A state, not a
failure — it is neither gone nor unreachable. The CLI's own fact: an
Asleep machine is still the Customer's one machine — the listing shows
it as itself, never as no machines.
_Avoid_: paused, stopped, hibernated, suspended, killed

**Sleep**:
The record's word for putting a running VM to Asleep. The CLI's own
fact: it happens on its own when a detached VM's Lease lapses — the
normal lifecycle, and no CLI wording speaks of a VM ending for it.
_Avoid_: pause, suspend, hibernate

**Wake**:
The record's word for bringing an Asleep VM back with its Lease
granted — reaching the machine, restoring its memory, and granting the
Lease as one step. The CLI's own fact: the Wake is inside Entry — no
CLI surface asks for one by name.
_Avoid_: resume, restart

**Lease**:
The record's word for the deadline a VM carries: granted at birth,
renewed while a Customer is attached, left to lapse when detached —
and its expiry puts the VM to Sleep, never ends it. The CLI's own
fact: `zert kill` is the one command the Customer has that ends a VM.
_Avoid_: TTL, timeout, VM lifetime, grace period

**Live**:
The record's word for the one answer to whether a VM counts: running
with time left on its Lease, or Asleep — the platform holds a sleeper,
so a sleeper is still that Customer's one machine. The CLI's own fact:
Live means running-or-Asleep everywhere, and the awake half is said as
*running*.
_Avoid_: healthy, active, running as if it were the whole of Live

**gone**:
The record's word for the machine ended — `zert kill`, an operator's
Retire, platform loss — and its only sense here. The CLI's own fact:
gone is said of machines only; no listing row is ever dead — a row
whose lease the clock shows run out usually names a machine Asleep for
real.
_Avoid_: dead (for a row or a VM), expired as if it ended the machine

**Ensure**:
The record's word for asking the door for your machine and getting it,
whichever state you were in: a running one comes back as it stands, an
Asleep one comes back woken, and having none gets you a new one — one
ask, not three, and the only way the platform places a VM. The CLI's
own fact: asking twice is the same question and answers the same
machine — which is what makes the CLI's one `502` retry safe.
_Avoid_: create, launch, resume, "get or create"

**Attach**:
The record's word for opening a connection to a running VM — back into
the same shell, running programs and scrollback included. The CLI's
own fact: the CLI never renders the word; it names the connection half
of Entry.
_Avoid_: reconnect, "ssh in"

## The CLI's own words

**Entry**:
The customer's one act: the Ensure ask answers — a running machine as
it stands, an Asleep one woken, none placed — and then you attach. The
Wake is inside Entry; Attach, the record's word, names its connection
half. `zert vm`, `zert <path>` and the stable name are how the
Customer makes one.
_Avoid_: ssh in, reconnect, login (the act is entering, not
authenticating)

**Stable name**:
The one word an ssh configuration can carry forever: `zert tunnel me`,
the hidden command's sentinel. Every connection through it resolves,
from the caller's credentials, to that customer's one machine — one
ensure ask, then the relay dials the concrete id that ask answered, so
the id exists only inside that ask and the tunnel URL and nothing the
Customer types, sees or configures ever carries one. The CLI's own
fact: Setup writes it for you — the hand-made entry is the fallback,
not the way.
_Avoid_: hostname router, alias

**Setup**:
The Customer's one act on a new laptop: from nothing installed or
configured to the agent window open — authenticate, prepare this
laptop's key, prepare its ssh configuration, ensure the machine, and
hand over to the Desktop. One act, not six: `zert setup` and bare
interactive `zert` are it, and a laptop already set up skips straight
to the handover.
_Avoid_: onboarding, wizard, installer

**Agent**:
The Customer's word for the helper that lives in their VM — what Setup
ends at and running `zert` returns to. The thing's implementation
name never reaches the Customer.
_Avoid_: hermes (customer-facing), assistant, bot
