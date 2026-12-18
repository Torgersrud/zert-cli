# One style module owns the shapes — one wording everywhere, static rows only

Status: accepted.

What should zert's output look like — and, once the question was
actually asked, how should it sound? Before the fold-in (#40–#44) the
answer was sediment, not decision: surfaces worded their truths in
sentences under a `zert:` prefix, warnings shouted (`WARNING:`),
status and me answered in bare unlabeled lines, and ls was a
tabwriter table whose columns stretched to fit. The question was
answered by building four candidate vocabularies side by side against
the CLI's real surfaces — A (ink, a 256-color palette), B (glyphs, an
iconography), C (editorial, a bold/dim hierarchy), D (structure,
fragments and layout carrying the meaning) — on the branch
`prototype-output-styles`, under its own go.mod so main's dependency
set stayed untouched. C won the styling round; D, composed on C's
palette and hierarchy, won the voice question. The verdict commit is
d38d581 on that branch — the primary evidence for this record, which
keeps the branch (main never carried `prototype/`) and folds in only
the decision. The record earns its place: the dependency is hard to
reverse (every released binary carries it), the rules are surprising
later (why the whole plain fallback is a library pass-through, why no
call site may pad, why nothing on the screen ever moves), and the
trade-offs are real (fixed table widths, standing rows, one wording
in both modes).

**The decisions that are not obvious:**

- **One style module owns every rendered shape.** `style.go` composes
  the field block (a dim key padded to 8, the value as given — the
  value's coloring has its own homes there: `fieldState` for the
  state word, `dimNote` for a dimmed note or label), the verb column
  (dim while the ask is in flight, bold when it lands,
  yellow for a warning — the verb names the kind of row it is), the
  outcome row (a bold fact joined to its dim " · " aside, the aside
  optional), the ruled table, the refusal couplet (a red bold fact,
  the way forward dim and indented two spaces below), and the
  inverted usage block (commands bold, prose dim — C's, reused
  unchanged). The shapes are rendering, not wordings: what a row says
  keeps its owner — the constructors and stories of ADR-0001, the row
  law of ADR-0004 — and the shape, the padding and the color live
  once, here. No call site pads or colors a string: pad-then-color is
  the module's load-bearing rule (a string is padded to its column
  width before it is colored; padding a colored string counts the
  ANSI escape bytes and collapses every column after it — the
  prototype caught and fixed this in every column helper, 1eaa3d3).
- **`fatih/color` enters go.mod — the first rendering dependency in a
  static binary — and the plain fallback is the library's, not
  code.** `color.NoColor` — set by the library itself for a pipe,
  `NO_COLOR` or `TERM=dumb` — turns `Sprint` into a pass-through, so
  a pipe prints the identical fragment bytes. There is no second,
  plain rendering and no mode-dependent wording anywhere: one wording
  per truth covers modes too (ADR-0001). The `zert:` prefix retired
  with the fold-in — the couplet's red fact is the first thing the
  Customer reads, and the command's name adds nothing a shell prompt
  has not already said.
- **Static rows only.** No spinners, no live updates: a long ask
  renders dim verb rows that stand still (placing, uploading,
  extracting). Rewriting a row in place means cursor addressing,
  redraw, and a second rendering path for plain mode — against the
  one-wording-everywhere rule whole — and no wait in the product is
  long enough to pay that (the fast-follow is recorded in
  docs/FOLLOWUPS.md).

Where the shapes render: status and me answer in the field block; the
door's stories, the copy arms' progress and events, kill's outcomes
and the warnings (`--keep`, the unencrypted connection) speak the
verb column; the ready line and the login/logout outcomes wear the
outcome row; every refusal renders as the couplet through the one
funnel (`errCouplet`); ls and the quota listing print the ruled
table; the bare answer inverts the usage block.

## Considered options

- **A (ink)** — rejected: a 256-color palette decorates; the meaning
  must survive the pipe, where every color is gone.
- **B (glyphs)** — rejected: iconography needs glyphs not every
  terminal carries, and says nothing a word does not.
- **C (editorial) alone** — rejected as the whole answer: the
  bold-fact/dim-tail split styles sentences but keeps them sentences;
  D composes C's palette and hierarchy with the structural voice, and
  reuses C's usage inversion unchanged.
- **A second rendering for plain mode** — rejected: two renderings of
  one truth is the wording drift ADR-0001 exists to prevent, one mode
  apart; the library's pass-through makes the question not arise.
- **Spinners / live rows** — rejected: the cost is the whole
  one-wording-everywhere rule (see above); no wait justifies it.
- **The tabwriter's elastic columns** — retired with the ruled table:
  elastic widths move every column to fit the longest cell, so one
  long label restyles the whole listing, and elastic padding composes
  badly with color. The ruled table's widths are the table's own.

## Consequences

- A rendering change lands in `style.go` and its suite; every call
  site keeps only the what-and-where (ADR-0001). Each shape is pinned
  once at the module — pad-then-color, and the TTY/plain
  byte-identity per shape — and the call-site suites pin fragments,
  never spellings.
- The prefix retirement is pinned by `TestTheZertPrefixIsRetired`
  (main_test.go): a scan of the package's own source for the retired
  prefixes — the `zert:`/`zert tunnel:` prefix and the `WARNING:`
  shout, the anywhere-invariant — self-armed: the scan's literals are
  assembled from halves so the pin is not itself an occurrence.
  login_test keeps its own negative on the rendered warning (the
  bytes the Customer reads, a seam the source scan cannot see).
- The ruled table's column widths are fixed, not adaptive: an
  over-long label overflows its column rather than reflowing the
  table. Accepted because the vocabulary is closed — ids are the
  server's fixed format, and the state word is `expiryLabel`'s closed
  set (ADR-0004).
- `fatih/color` v1.18.0 is the only rendering dependency;
  `go-colorable` and `go-isatty` travel with it. govulncheck runs in
  CI over the tree — a finding there is answered the way bd25545
  answered the stdlib's, not waved off.
- No spinner means no terminal cursor handling anywhere in the CLI
  and no dependency beyond fatih/color; the cost — a long placing ask
  prints one standing row — is the trade this record accepts.
