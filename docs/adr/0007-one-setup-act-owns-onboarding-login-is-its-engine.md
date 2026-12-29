# One Setup act owns onboarding — login is its engine

Status: accepted.

Getting from an installed binary to a working agent asked the Customer
for a hand-configured chain: an account login, an ssh keypair they may
not have, a stable-name entry hand-written into their ssh
configuration, and an agent desktop installed and pointed at the VM.
The author's own hermes-over-ssh setup proved the platform works; it
also proved the chain is a terminal-native's path. A previous attempt
at a GUI for this died of scope — so this decision is as much about
the fence as the feature.

**The decisions that are not obvious:**

- **One act.** Setup — `zert setup`, and bare interactive `zert`,
  which is the same act — takes a new laptop to the agent window:
  authenticate, prepare the laptop's key, prepare its ssh
  configuration, ensure the machine, install the Desktop, hand over.
  A laptop already set up skips straight to the handover. The act is
  TTY-gated: non-interactive bare `zert` keeps printing usage, so
  scripts keep working; `zert help` is where usage lives now.
- **Setup is an orchestrator, not a reimplementation.** It calls the
  existing engines — the login engine's stdin protocol, the key
  register verb, the door's ensure ask — and adds no second
  implementation of any of them. The authenticate step sits behind
  one seam ("produce credentials for this account") so a future SSO
  method drops in without rework; the server has no SSO surface
  today, so nothing speculative is built for it.
- **A dedicated keypair, generated and registered by Setup.** Setup
  generates its own key, stored with zert's own configuration, and
  registers it through the key register engine — displacing a
  previous laptop per ADR-0005. The Customer's personal key is never
  uploaded, and the "no ssh key on this machine" error path
  disappears from the Setup surface entirely: no Customer meets the
  word keygen.
- **The stable-name entry is written, as an idempotent managed
  block.** Setup writes the `Host zert` entry between marker lines
  and replaces only that block on re-run; lines outside the markers
  are never touched. The hand-made entry the glossary documented
  becomes the fallback, not the way.
- **The wizard is a loopback web page the command opens itself.** One
  static Go binary stays the product trait: the Setup server binds
  loopback, opens the browser within seconds, and the terminal says
  to close it. ADR-0006's static-rows law is a terminal law; the
  plain-words law (ADR-0001) carries to the wizard whole — every step
  answers in the same wording family, and raw ids never render there.
- **The done state is the agent window, and the Desktop is upstream's.
  ** Setup downloads and installs the pinned upstream Hermes Desktop
  — the tested pair with the Template's baked hermes — and launches
  it against the stable name. The Desktop owns the capability gate on
  every connect; Setup pre-checks it once so a first-run failure says
  something friendly. A gate failure or a broken Desktop degrades to
  plain words plus the terminal Entry, never to silence.
- **The host is baked.** The binary carries `https://demo.zert.no` as
  the default host; `--host` and `$ZERT_HOST` remain as hidden
  dev/ops escapes (the test suite logs in against local stubs), and
  no Customer is ever asked for an address. `demo` is interim for a
  business market; the rename is recorded in docs/FOLLOWUPS.md.

## Considered options

- **Sequenced standalone steps** (`zert login`, keygen, hand-edit
  ssh config, install Desktop) — rejected: the ceremony is the
  problem; a non-technical Customer cannot sequence six tools, and a
  business one will not.
- **A bundled, branded zert Desktop app** — rejected for this
  decision's scope: a fork/branding/release project. Setup installs
  the pinned upstream Desktop; the branded app stays the recorded
  end-goal (docs/FOLLOWUPS.md).
- **A TUI wizard** — rejected: in-terminal questions are what the
  non-technical Customer finds intimidating; the browser is the
  widget toolkit that costs no second artifact.
- **An ongoing dashboard** — rejected: the wizard ends; status and
  kill remain the CLI's, in the wording they already have.
- **Automating the local-hermes ssh backend** (`~/.hermes/.env`)
  — rejected: that is the author's own topology, not the Customer's;
  the VM already ships hermes configured and keyed.

## Consequences

- Bare interactive `zert` no longer prints usage — a behavior change
  for a terminal native, accepted because the non-technical Customer
  is the audience and "type the program's name and it starts" is the
  least surprising behavior they can meet. `zert help` keeps the
  usage block.
- The full out-of-scope fence (dashboard, branded app, local-hermes
  automation, business SSO, host-key pinning, second catalog agent,
  `.app` signing) lives in docs/FOLLOWUPS.md; a downloaded binary
  still meets Gatekeeper on first double-click — that wall is ops
  work, recorded there.
- Setup's engines keep their own suites; the Setup flow is pinned at
  its own seam, driven the way its pages drive it, with the door, the
  API and the laptop's files faked the way the existing suites fake
  them.
