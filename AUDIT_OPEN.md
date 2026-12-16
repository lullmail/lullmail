# Open audit items

Unresolved findings for this repository from the ChatGPT-led audit series.

- Passes 1-5 (2026-09-09 through 2026-09-11): every P0/P1 fixed; the P2
  tail was 12-of-13 fixed in commits `83e0dee`..`025a979`, each tagged
  `audit lullmail-NN`.
- Pass 6 (2026-09-17, `docs/audits/AUDIT-CHATGPT-2.md`, 63 findings): 37 findings
  fixed across commits `4948829`..`6252e15` (each message carries the
  report's IDs); 24 findings deferred below against recorded decisions;
  2 findings partially fixed with a remainder deferred. No finding was
  assessed as a false positive — every spot-checked finding reproduced
  against the pinned source.
- Pass 7 (2026-09-17, `docs/audits/AUDIT-CHATGPT-3.md`, 50 findings pinned at `f172169`): 30 findings fixed (19 fully, 11 partially with the
  remainder explicitly deferred below) across commits `ec8563d`..`4aef9e2`
  (each message tagged `audit 3-<ID>`); 20 findings deferred against
  standing or newly recorded decisions. No finding was assessed as a
  false positive; several supplied materially new information that
  narrowed or split an existing deferral (noted per entry).
- Round 3 / third pass of the fix series (2026-09-17,
  `docs/audits/AUDIT-CHATGPT-4.md`, 23 new findings F01-F23 plus 26 carried-forward
  risk items R01-R26, pinned at `52fe475`): 17 findings fixed fully and 6
  partially (each remainder explicitly deferred below) across commits
  `e0d58a9`..`9fba00c` (each message tagged `audit 4-<ID>`); the
  carried-forward R-items map one-to-one onto this register's standing
  deferrals and SEND-03, none reopened. No finding was assessed as a
  false positive; the Gmail endpoint/allowlist mismatch (F01), the pool
  hold-and-wait (F08), and the offline replay reordering (F09) each
  reproduced exactly as reported.   F06's server-computed reply defaults
  cover the owner's connected addresses; verified-alias configuration for
  addresses not recorded locally remains future product polish.
- Remainder pass (2026-09-18): the two round-3 register remainders that were
  gated on real-PostgreSQL test infrastructure landed. OPS-07's product-side
  harness (`556e272`) supplies `LULL_TEST_DATABASE_URL`, executes the real
  push candidate SQL, and is wired into the CI postgres job. AUTH-05's
  remainder / AUTH-01's auth-epoch pair (`4fbd4f6`) closed the
  verify-then-mint interleaving through that harness's race runs; that
  entry leaves this register. SYNC-03/04 keep their deferrals but no longer
  wait on the harness precondition.
- Staged reconciliation pass (2026-09-18, later): the mail-state
  reconciliation program landed against the same harness. SYNC-03/SYNC-01
  (staged resumable scans), SYNC-04 (mirror FKs + account lock order),
  SYNC-05/DATA-09 (retention-widening restoration), DATA-08 (versioned
  policy + durable reconcile jobs), and the OPS-02/OPS-03 migration-runner
  remainder are all fixed and leave this register; the regression tests
  run under both harnesses, including kill-between-pages at every phase.
  The SYNC-03 (pass 7) identity-promotion remainder stays deferred below —
  it needs the OPS-03 cross-pool transaction bridge, which stays deferred
  with it (not built, noted).
- Idempotency + offline-v2 + API-contract pass (2026-09-18, final): the
  four biggest deferrals closed together because they share one contract
  surface. WEB-04/WEB-03/R07 closed server-side (`0b30f84` api_mutations)
  and client-side (`6f99201` Web Locks replay + idempotency keys);
  WEB-07/WEB-01/R08+F11+F12 and the F05 remainder closed as the ratified
  offline-v2 storage (`9e52433`, plus the fresh-device preparation fix
  `0f3b8cc` caught by the new fake-indexeddb tests); DATA-06/DATA-11
  closed with keyset pagination and the dashboard load-more + MCP halves
  (`3df8501`); DATA-07/DATA-05 closed with absolute-UTC snooze and exact
  undo snapshots across server, dashboard and MCP (`0e294ef`); OPS-01
  closed with route body bounds, decode admission, provider read caps and
  export budgets, registered in `docs/route-limits.md` (`f281466`).
- Lifecycle + re-auth pass (2026-09-18, later still): the two standing
  app-lifecycle deferrals and the two re-authentication deferrals closed
  together. OPS-04/OPS-05 landed as one task-group + per-account-gate
  pass (`c341e02`); AUTH-02 (pass 7)/AUTH-06 (pass 6) landed as the
  re-authentication ceremony and AUTH-06 (pass 7) as the durable per-user
  TOTP budget (`b9c1027` server, `b889d95` dashboard) — all three leave
  this register.
- Round 6 / audit 6 (2026-10-04, `docs/audits/AUDIT-CHATGPT-6.md`, 14 findings pinned
  at `c0a5f70`): 5 findings fixed — F01 request-init TDZ guard (with typed
  fetch-mock regression tests), F08 offline send logic, F11 oversize Graph
  upload sessions (terminal pre-send failure, draft cleanup, no bearer on
  pre-authenticated upload URLs), F12 `/health/live` + `/health/ready`
  split with teploy wiring, F14 shared `providerHTTP` client with pooling
  and handshake/header timeouts (commit tagged `audit 6-<ID>`); F09 partial
  (outbox rows already v2 key-ID + AAD-bound; multi-key rotation and the
  unversioned `sealSecret` remainder deferred, OPS-10); 8 findings
  confirmed against source but deferred against standing entries —
  F02→DATA-04, F03→GRAPH-02/PROVIDER-01, F04→WEB-02, F05/F06→OPS-05/06,
  F07→WEB-03, F10→OPS-10, F13→WEB-02/03. F08's native-browser fault
  suites remain owner-pending (OFF-02/DRAFT-02). No finding was assessed
  as a false positive; every spot-checked finding reproduced against the
  pinned source.

- Round 5 / audit 5 (2026-09-19, `docs/audits/AUDIT-CHATGPT-5.md`, 42 findings — 20
  High, 19 Medium, 3 Low — pinned at `39e2518`, the first audit of the
  offline-v2/lifecycle/re-auth/IMAP-threading surface): 34 findings fixed
  across commits `806ace7`..`f4c44b8` (each message tagged `audit 5-<ID>`);
  8 deferred below against standing or newly recorded architectural
  decisions. No finding was assessed as a false positive — every
  spot-checked finding reproduced against the pinned source; the TOTP
  non-atomicity, the Graph multi-page completion loss, the offset-shift
  JMAP enumeration hole, the destructive rescan retry, and the owner-delete
  busy-connection failure all reproduced exactly as reported.

- Round 7 / audit 7 (2026-10-04, `docs/audits/AUDIT-CHATGPT-7.md`, follow-up review of
  the audit-6 delta at `02b1c8a`): 2 findings, both High, both confirmed
  and fixed — AUDIT7-F01 Graph oversize upload PUT followed redirects with
  no origin pin (now `validateGraphUploadURL` https + `outlook.office.com`
  host pin + no userinfo, and a no-redirect `graphUploadClient`;
  deterministic refusals classify NotSubmitted) and AUDIT7-F02 transport/5xx
  upload errors were unconditionally wrapped `NotSubmittedError` violating
  the oauth.go contract (now typed `graphHTTPError`, `graphDefinitelyRejected`
  4xx-only gating; F11 terminal semantics preserved where provable; cleanup
  failures retained via `errors.Join`). Partial: explicit
  `Content-Type`/`Content-Length` + `nextExpectedRanges` monotonic
  verification per chunk; session resume not implemented (ambiguous chunk
  failure stays ambiguous). Register read first; standing deferrals
  untouched. Race suites, dashboard 268 tests, typecheck + build green.

- Round 8 / audit 8 (2026-10-04, `docs/audits/AUDIT-CHATGPT-8.md`, follow-up review of
  the audit-7 delta at `7cbe476`): 4 findings, all confirmed and fixed —
  F01 non-final 2xx upload chunks advanced offset without a matching
  `nextExpectedRanges` continuation (now exactly-one-range match required;
  final tolerates metadata/empty, rejects past-end), F02 cleanup DELETE
  reused the attempt ctx so sendqueue deadlines/account cancellation killed
  it pre-dispatch (accountLifetimeKey lease ctx + fresh 5s-bounded DELETE
  ctx), F03 unescaped native/draft IDs in Graph paths (url.PathEscape),
  F04 upload-URL validator accepted :444 and fragments. Race suites,
  dashboard 268 tests, typecheck + build green. Standing deferrals
  untouched.

- Maintenance pass (2026-10-16, dependency/license/CI review — no new
  product-code findings): the site's four AGPL references corrected to
  FSL-1.1-MIT to match LICENSE/README (JSON-LD license URL now
  fsl.software, the "Free and open source" overline now "Free and
  source-available", both availability paragraphs and the meta strip
  updated; each release becomes MIT after two years). Go advisories
  cleared in all three modules: x/text v0.42.0, x/net v0.60.0, pgx v5.9.2,
  gRPC v1.83.1 (GO-2026-6629, the GO-2026-66xx x/net/http2 set,
  GO-2026-6348, GO-2026-5004), and `toolchain go1.26.9` pinned everywhere
  so local builds stop shipping the pre-1.26.9 net/http stdlib
  (CI/Docker already floated to patched versions). CI's verify job now
  builds the site (previously never built anywhere), runs
  govulncheck@v1.9.0 over all three Go modules, and runs
  `npm audit --audit-level=high` for both frontends — the npm highs
  (undici/devalue/source-map-js) were already eliminated by the
  neutron 0.3.2/vite 8.3.4 bump (`6cb132a`); the six remaining moderates
  per frontend are no-fix transitive (sprintf-js et al.). The stale
  OPS-03 "prerequisite for transactional cross-pool account creation"
  wording in the SYNC-03 and OPS-09 entries above was reconciled to the
  putMirrorAccountTx reality. Evidence: product/engine/mcp suites green
  against real PostgreSQL with the bumped modules and pinned toolchain;
  dashboard 325 tests, typecheck and 16-page build, site build,
  selection/keybinds/outbox S1-S7+e5b/c e2e green on vite 8.

- Identity-stability review pass (2026-10-16, second): before committing
  engineering effort to the OPS-03/SYNC-03 remainder, the scaffolded plan
  was adversarially reviewed by an independent pass and its load-bearing
  claims re-verified by a second one (both cite file:line). Outcome: the
  register's own loss mechanism was wrong — engine identity promotion is
  production-dead (positional⇒no-header is a contradiction; native
  providers never promote), the live loss is Graph destroy-and-recreate
  plus IMAP headerless churn, and the ImmutableId flip re-identifies
  folder IDs (mirror razing via the PutMailboxes stale sweep), making the
  migration a consumer of — not a precondition for — atomic remap
  machinery. The "one lock per transaction" invariant was corrected
  (bindGraphMailbox inverts it; deleteAccount is a live advisory→row
  edge). The corrected phased plan, accepted losses (IMAP headerless
  churn), estimates (~5-9 focused days) and residual live-provider
  uncertainties are scaffolded in `docs/identity-stability.md`; the
  SYNC-03 and SYNC-04 entries above were rewritten to match. No product
  code changed in this pass. Phase 0.5 (bindGraphMailbox lock order) landed
  the same day with deadlock regressions proving both directions
  (`6303f3d`). Phases 1-4 stay gated on live validation: a consumer
  Outlook account can run it — the checklist that settles the four
  residual uncertainties (and with them the phase decisions) is
  `docs/graph-live-validation.md`. Phases 1-3 landed the same session
  (see below).

- Identity-contract build pass (2026-10-16, owner-approved): the plan's
  Phases 1-3 are landed end to end. The binding Go contract was
  committed first as the anti-drift source of truth
  (`docs/identity-contract.md`), then built by parallel verified lanes:
  Phase 1 product side (`3f219f3` — alias table v11 with
  chain-collapsing writes, consult-on-miss resolution at outbox delivery
  and reply seeding, migration harness extracted to production), Phase 2
  upstream engine contracts (Neutron `76bdaa96` on fix/ci-followup —
  HookTx/IdentityHooks types, atomic IdentityReplaceStore and
  ReferenceAwareStore as optional capabilities, Engine.Hooks wiring,
  nil-hooks behavior preserved; dependency backflow `2f169310` restored
  the fix-upstream-first rule my earlier eb851ad commit had bent), Phase
  3 re-vendor + wiring (`ead56fa`, `5a24e39` — diff gate clean, product
  seam reshaped to mail.HookTx, newSyncEngine wires productIdentityHooks,
  ReferencesDropped deletes dead product references inside the engine's
  unit per the recorded decision). Every lane's fail-before/pass-after
  regressions verified, full PG suites + race green at each gate, and
  each diff orchestrator-reviewed before commit. Phase 4 machinery
  landed (Neutron 04b6350d, re-vendored c3326be — GraphMailboxKey,
  batched TranslateExchangeIds, PreferImmutableIds opt-in off
  everywhere with its zero value pinned by test; bindGraphMailbox's
  refuse-gate lifted by construction and its regression rewritten as
  the positive binding suite); the migration runner and any flip
  remain gated on the live-validation results by design. The destroy path now carries
  product reference deletion atomically instead of orphaning to the
  cleanup sweep — the one user-visible behavior change, regression-
  proven both directions.

## 2026-12 security audit (L-2, L-3, L-5, L-6, L-7) - FIXED in code; operator steps and two owner decisions remain

- **L-2 (credentials not bound to their row): fixed.**
  - Credentials are now sealed bound to the owner, the account, and every
    field that decides where the secret goes. Passkeys, TOTP and push
    subscriptions are bound to their row.
  - Binding is an explicit, one-way step: `lullmail reseal-secrets`. Until
    it runs, the server keeps writing the unbound format, so a deploy can
    be rolled back. Reads never re-seal.
  - Before the reseal, take an encrypted database dump and a copy of the
    key. After it, no older image can read the data.
  - `LULL_REQUIRE_BOUND_SECRETS=1` then refuses unbound values, and refuses
    to start while any remain.
  - `lullmail rotate-secret-key` re-keys everything. It is staged,
    resumable, and never overwrites a staged key.
  - The server and both commands exclude each other through an advisory
    lock.
  - See `docs/secret-key-rotation.md`.
- **L-3 (go1.26.11, x/net v0.62.0): fixed.** All modules declare go
  1.26.12 and use x/net v0.64.0. The Dockerfile bases are pinned by digest.
  govulncheck is clean on all three modules.
- **L-5 (image UID 100): fixed.** The app runs as fixed UID 10001, and the
  entrypoint re-owns existing DATA_DIR entries. Rolling back to an older
  image needs the chown step in the runbook.
- **L-6 (agent tokens can manage accounts): partial.** Agent tokens now get
  a generic connect error. The remainder is an owner decision: an agent
  token with `mail:act` can still connect and delete mail accounts. The
  options are to keep that, as the MCP `connect_account` and
  `delete_account` tools expect; to make it session-only; or to add a
  dedicated scope, which `docs/agent-tokens-contract.md` currently rules
  out.
- **L-7 (container privileges): partial.** `compose.yaml` drops every
  capability except the five the entrypoint needs and sets
  no-new-privileges. Open:
  - A read-only root filesystem, which has not been verified with the
    server.
  - The app process needs only `DATABASE_URL`. A deployment should not
    also pass it the database superuser password (`POSTGRES_PASSWORD`).
    Whether one does depends on the deploy tooling, not the image.
- **Build-time npm advisories (css-what, semver; dashboard and site):** not
  fixed. `npm audit fix` hits peer-dependency conflicts, so they are left
  for a dependency refresh.

## SEND-CONFIRM-01 - FIXED (owner decision recorded 2026-10-07)

**Known-ambiguous sends did not ask again before an edited draft could send a second copy**

- Evidence: Confirmed at `d8dd0ad` — when the server reports a send as
  `ambiguous` (directly in the send receipt, or found by the
  lost-acknowledgment outbox lookup), the send call resolved that as an
  ordinary failure outcome, and both the composer and the Today inline
  reply dropped the retained-key marker they keep for unresolved sends.
  Editing the draft then cleared its send key, and with no unconfirmed key
  surviving, the next send minted a fresh key and POSTed immediately — no
  confirmation — even though the server had said the first copy may already
  have reached the recipient. An unacknowledged send kept its key and asked
  after an edit; the strictly stronger server-asserted ambiguity signal
  did not.
- Decision: this was held open as a product question rather than a defect —
  the Outbox's warning-only workflow for composing a new draft from an
  ambiguous entry is a standing decision and was not in question. The owner
  decided on 2026-10-07: the same existing draft keeps the
  explicit-confirmation contract after a known-ambiguous send.
- Fixed: sends now end in a distinct `ambiguous` outcome, and the composer
  and the Today inline reply retain the draft's unconfirmed key for that
  outcome exactly as for an unacknowledged send. The marker survives edits,
  parking and reload (it is part of the persisted draft record), and the
  next send of edited content looks the earlier key up and demands explicit
  confirmation before a possible second copy goes out; it clears only on a
  definite answer (accepted, refused, or an entry provably not sent) or the
  user's own confirmation. The Outbox recovery path — a person deliberately
  creating a new draft from an ambiguous entry with its warning — is
  unchanged. `docs/durable-outbox.md` records the contract.
- Regressions (dashboard, fail-before/pass-after): ambiguous receipts via
  both the direct answer and the lost-acknowledgment lookup resolve as
  unresolved (provably-unsent failed/cancelled entries still settle as
  definite answers); the composer asks before an edited draft re-sends
  after a known-ambiguous send (Cancel: no second POST and the marker
  stays; confirm: a deliberate new key); the same gate after the draft is
  parked and reloaded; and the same gate in the Today inline reply.
  Dashboard suite 308 tests (run three times), typecheck and build green;
  the Go side is untouched.


## GMAIL-READ-01 / GMAIL-AUTH-01 - High - LANDED on main (synthetic + PostgreSQL evidence); live-provider gate remains (updated 2026-10-07)

A deterministic fake transport reproduces initial-page starvation after a
metadata throttle. Gmail reads now have bounded read-only retries and shared
local pacing; 100-ID initial pages reduce the pacing overhead before a durable
checkpoint. Exhausted attempts return no partial page and preserve staged
continuation, generation and seen evidence. Repeated-label metadata remains
fresh; no cached-ID shortcut changes labels or flags.

A real scheduler with fake HTTP/SQL reproduces two distinct credential bugs:
401 mid-run permanently paused a refreshable account, while invalid_grant at
admission did not pause it. Stored-account sync resolvers now perform one
origin-restricted GET-only refresh/replay through the application CAS path;
invalid refresh grants are typed and scheduler admission records reauth.
Sends and label mutations are not retried. Cancellation covers waits and refresh
lock acquisition. See `docs/gmail-read-reliability.md` for the contract, measured
synthetic budget, quota references and outstanding boundaries. Status update
2026-10-07: these repairs are merged on main and covered by the full CI pass
below (including the PostgreSQL integration job); the checked-in vendored
engine matches the recorded Neutron `888b01c7` snapshot, so the earlier
upstream-backflow prerequisite is met for this tree. Still outstanding and
separate: submission through a live Gmail mailbox and production deployment.

## Current verification status (2026-10-07)

This register distinguishes local implementations, executed checks, and release
requirements. As of 2026-10-07, CI run 37278867051 completed green on main at
`e94e288` with all six jobs: verify (product/engine/MCP tests + vet), postgres
integration (real PostgreSQL, race detector included), dashboard selection,
dashboard keybinds, dashboard outbox (real-browser durable-outbox recovery on
loopback fakes), and publish. The deeper-correctness work landed after that run
(phases 1–2 at `d8dd0ad`, SEND-CONFIRM-01 at `f4d00c3`, phases 3–4 in the
current tree) re-ran the same surfaces locally: `go test -race -count=1 ./...`
against local PostgreSQL 17, mail-engine and MCP suites, dashboard vitest ×3,
typecheck, build, and the synthetic Chromium selection/keybind/outbox suites.

Historical "local-only", "unmerged", "branch", and broad "PostgreSQL
unavailable" notes further below describe authoring-time status on 2026-10-02
and are superseded by this evidence — read them as history, not as open work.
Still separate gates, intentionally not claimed here: real-provider submission
(live Gmail/Graph mailboxes), production deployment, and the native
upgrade/crash/quota/privacy browser-fault matrices recorded under OFF-02 and
DRAFT-02.

## UI-SELECT-01 - FIXED locally (selection and navigation pass, 2026-10-02)

Message modifier clicks now support anchored ranges, individual toggles and additive ranges without opening mail. Focus and selected membership follow account-qualified identities across list changes; hidden readers, native controls, menus and composition are fenced from unrelated shortcuts. Route/search/account changes reveal their destination, and returning to the same list is the only navigation that restores its saved scroll offset. Today/Board show their existing keyboard selection state. See `docs/mail-selection.md` for the precise behavior contract and official Roundcube references.

The adjacent paging correction fences late first/continuation responses on account/query changes, refresh and unmount, prevents duplicate same-tick load-more requests, and stabilizes published row identity. Actual component/hook regression tests cover these boundaries. Chromium launch remains blocked by the authoring runtime's temporary-socket restriction; the separately available supported browser also rejects the self-contained fixture's file URL before page load. No native-browser or live-mailbox verification is claimed. A synthetic CI browser job is prepared with JSON/log/screenshot evidence and unchanged publication dependencies.

## UI-SELECT-02 - Medium - IMPLEMENTED locally; PostgreSQL validation pending

Confirmed and reproduced: Board pinned-card conversion fabricated `read: false` and `bucket: "imbox"`. Keyboard Done/Undo unread a read pin; moving/undo filed a non-Inbox pin into Inbox; snooze/undo lost the original bucket and exact date. The four original component regressions fail against the prior candidate and pass with this correction.

The Board response now includes owner/account/message-scoped read, bucket and snooze state without a schema change. Missing product state remains absent, and deadlines preserve microseconds. Only cards with complete, supported undo snapshots join the keyboard mutation list; stale/disconnected, dropped and incomplete dated-snooze cards retain their card controls but cannot invent mail state. Rendered cursor indices match that filtered list, and refresh prunes unavailable selected rows. Derived unread Inbox cards keep their known contract. Board remains count/Clear-only: card Done checks off a card, while keyboard e marks mail read.

Frontend action/undo and keyboard regressions pass, as do Go handler serialization/scoping tests under the race detector. The real-PostgreSQL regression is authored but skipped in this environment; actual SQL execution remains required before this item is closed. This corrects the fabricated representative-row snapshot only; the separate mixed-thread state/undo limitation remains under DATA-04 (pass 7).

## AUTH-POOL-01 / AUTH-BOUND-01 - High / Medium - FIXED locally (2026-10-02)

Passkey enrollment previously opened a credential transaction before consuming
its ceremony and loading the WebAuthn user through the pool. A one-connection
pool deadlocked until the request expired. Verification now consumes the one-use
ceremony and validates the proof before reserving the credential transaction;
bootstrap still rechecks installation state under its advisory lock and owner
lock before writing. Rejected proofs and failed inserts do not restore a
consumed challenge. Synthetic one-connection driver regressions fail on the old
code and pass under `-race` on both register and bootstrap routes.

WebAuthn finish parsing now reads through the documented 16 KiB bound, including
trailing bytes, before calling the library decoder. Exact-boundary and one-byte
over-limit regressions pass for login, registration and bootstrap; oversized
responses receive 413 and the original body is closed. This is not real hardware
passkey/browser verification.

## LIFE-CANCEL-01 / LIFE-DELETE-01 - High - FIXED locally; PostgreSQL lifecycle gate remains (2026-10-02)

An account lease previously counted operations without consistently propagating
its cancellation. Account deletion could wait behind a provider request that
never received cancellation; full-owner deletion also held the owner write-lock
behind request-long read locks. Admitted request/sync/send/export work now joins
caller and account contexts, and resolver-returned adapters bind later provider
methods and live streams to that lifetime while preserving optional interfaces.
The owner read-lock is released after request admission. Single-account deletion
holds the owner read-lock through its seal/drain/delete so a full-owner deletion
cannot mistake an in-progress seal for an already retired account.

A later independent review found admission lookup errors could fall through
without a lease after the owner lock was released. Admission now distinguishes
real missing rows from database/query-scan failure and rejects transient failure
with retryable 503 before entering the handler. A first-query-fails/later-query-
succeeds regression reproduces the bypass and passes with this guard.

Synthetic provider/context regressions, cancellation during dial and streams,
nested-lease preservation, unrelated-account behavior, failed-delete recovery,
and overlapping account/owner deletion pass under `-race`. Existing real-SQL
lifecycle suites remain skipped here. No mailbox or owner was deleted.

## EXPORT-TIMEOUT-01 - Medium - FIXED locally (2026-10-02)

A provider-local timeout was mistaken for cancellation of the whole export.
Fallback now depends on the actual export request context: a live request can
use the mirror with its disclosure, while request/account cancellation stops
the export. Provider deadline and caller-cancellation cases pass in unit tests.

## SYNC-REPAIR-01 - High - LANDED with full suite coverage; upstream parity met, production run remains (updated 2026-10-07)

Atomic terminal-page completion prevents new stranded staged scans. Historical
scans lack completion evidence and cannot safely be finalized by inference.
`repair-scans` defaults to inspection; mutation requires one exact `--scan` ID
plus `--apply`. The targeted transaction restarts enumeration without deleting
live envelopes, bodies, cursor or filing state, retains policy generation, and
rejects retired late page/finalizer IDs. Status update 2026-10-07: the
preservation/rollback SQL now runs in the regular PostgreSQL integration job
and locally under `-race` (the 2026-10-02 note predates the PG harness), and
the vendored engine on main matches the recorded Neutron snapshot, so the
upstream-parity prerequisite holds for this tree. This tool still has not been
run against production. See `docs/scan-repair.md`.

## Reliability follow-up (2026-10-02)

Contained fixes and regression coverage are prepared for these confirmed gaps:

- SEND-02: atomic same-key check/admission/publication at enqueue, including concurrent retries, full capacity, worker refusal, and undo; dashboard submissions retain an unchanged draft's key across ambiguous retries. Completed, ambiguous, and cancelled outcomes retain bounded in-process receipts (24 hours / 4096 keys) without message payloads; restart, expiry, and capacity eviction still require the durable-outbox contract below.
- SYNC terminal completion: PgStore commits the final page, pruning, cursor, and generation completion together before body prefetch; cursor resets preserve policy generation. Old already-stranded scans require a fresh non-destructive scan because completion evidence was lost. External stores need the additive FinalScanPageStore interface for the same atomic guarantee. The vendored fix requires matching upstream backflow before merge under mail-engine/VENDOR.md.
- Offline account cleanup: account responses expose mirror_account_id; dashboard cleanup purges both product/mirror identity lenses plus unified snapshots and fences late response writes. A missing identity mapping triggers conservative current-owner snapshot cleanup.
- Offline logout: synchronous private-state teardown clears live drafts, undo closures, and autosaves before storage erasure; asynchronous draft work is owner/generation-fenced. The expanded OFF-02/DRAFT-02 storage implementation is recorded below; native-browser durability validation remains open.

Product, engine and MCP compilation, non-PostgreSQL tests/race checks and vet now pass. PostgreSQL 17 integration execution remains a verification gate. See [reliability boundaries and outbox proposal](docs/reliability-boundaries.md) for contract limits and required checks.

## Durable outbox (2026-10-02; merged via PRs 21 and 22 — updated 2026-10-07)

The durable outbox (`docs/durable-outbox.md`) landed: PR 21 introduced it and
PR 22 followed with admission fairness, the concurrent worker, drain budget,
lost-ack lookup and account-delete coverage. The current application sends
through `handleSend` → `acceptOutbox`; nothing runs on the old volatile
timer-map path, and the historical "only volatile timer-map sends" diagnosis no
longer describes this code. The deferral recorded for SEND-01/SEND-03 below is
therefore resolved as implemented-and-merged; deployment of the outbox build is
not independently verified, which is why the entries keep their history.

Its review found and fixed: encrypted Sent-copy MIME exceeding its admission
reservation; cancellation lookup errors answering Too Late; discarded payloads
claiming provider acceptance; a global (not per-owner) retained-receipt cap that
one owner could use to stop everyone sending; saved compositions sealed without a
key id or row binding; uncertain and provably-unsent failures both recorded as
`ambiguous`; and compositions missing from the owner's export.

The 7-to-8 migration, claim and cancel exclusivity, every persistence and
provider boundary (process kill, dropped connection, lost commit
acknowledgment, pool exhaustion), concurrent teardown, and the fence are
exercised against PostgreSQL 17 and real sockets — in CI since run 37278867051
and locally under `-race`. Remaining duplicate-send windows are enumerated in
the document; the largest is a pre-outbox build writing to the same database,
which only the deployment rule can prevent. Later passes added the single-writer
schema fence across admission, claim, sweep and Sent filing, and the
deeper-pass ordering repairs (see the phases 1–4 sections below).

Standing decision, updated: **SEND-01 = SEND-03 (pass 6) = lullmail-10 below** —
one item across three reports, previously this register's only recorded product
deferral; that deferral is now discharged by PRs 21/22 as above.

## F07 (round 3) - Medium - DELIBERATE READ-ONLY JMAP TRANSPORT (synchronous refusal preserved)

**JMAP accounts have no verified send transport**

- Kind: Product gap surfaced as a defect
- Evidence: Confirmed per the report - `deliveryFor` special-cases Gmail and Graph and sends everything else through `SMTPFor`, which for a JMAP account dials the API host on port 587 with the API token as an SMTP password. The send was accepted into the queue and failed asynchronously after the undo window closed, losing the draft.
- Fixed (round 3, commits tagged `audit 4-F07`): `handleSend` rejects both the fresh-send and reply-parent paths synchronously with 422 "Sending Not Configured" for JMAP accounts, before queue acceptance - the draft stays in the composer instead of silently dying in delivery.
- Deferral (remainder): implementing the real transport is a product feature, not a repair: either JMAP EmailSubmission against the session-advertised capability or a separately verified SMTP submission credential (a transport discriminator plus encrypted SMTP fields on the account). Until one lands, JMAP accounts are read-only for sending by design of the guard; the report's `can_send` accounts-API surface belongs to that same feature.

## F05 (round 3) - Medium - FIXED (offline-v2 storage landed)

**Draft persistence failed silently on large undo seeds and dropped attachment-only drafts**

- Kind: Storage-layer defect + design remainder
- Evidence: Confirmed per the report - the ring serialized full base64 attachment sets into localStorage and suppressed write errors; a multi-megabyte undo seed blew the quota and dropped the whole ring's save; `restoreDrafts` tested only to/subject/body.
- Fixed (round 3, commits tagged `audit 4-F05`): the transitional patch kept the ring in localStorage with payloads in IndexedDB, surfaced quota failures, and kept attachment-only drafts restorable.
- Fixed (remainder, offline-v2 `9e52433`): one draft is ONE IndexedDB record — fields and attachment payloads in the same row, the draft ring those rows in seq order — so the two-engine atomicity gap and the localStorage quota ceiling are both gone. Regression (fake-indexeddb): field edits merge into the single record without clobbering its attachments (`offline-storage.test.ts`).

## lullmail__lullmail-10 - P2 / SEND-03 (pass 6) / SEND-01 (pass 7) High - IMPLEMENTED AND MERGED via PRs 21/22 (updated 2026-10-07; deployment not independently verified)

**Expose a durable send outcome instead of only an undo token**

- Kind: Improvement / reliability
- Evidence: enqueue immediately returns queued/undo_seconds. The worker sends its result to a buffered done channel, logs failures and removes the map entry. The inspected product routes expose undo but no delivery-status lookup; no reader of done appears in the inspected queue code.
- Impact: The enqueue response is not a delivery acknowledgment. A later provider failure or restart during the undo window has no durable outcome in this path. The frontend draft lifecycle was not inspected, so draft loss itself is not asserted.
- Proposed fix: Add persistent outbox states and a delivery-result event or status endpoint. Retain/recover draft content until an outcome is known; distinguish accepted, submitting, submitted, failed and ambiguous. Define retry/idempotency behavior rather than blindly retrying sends.
- Resolution (2026-10-07): the product redesign this item proposed shipped as the durable outbox — PR 21 (states, undo deadline, status endpoint, recoverable drafts) and PR 22 (admission fairness, concurrent workers, drain, lost-ack lookup, account deletion). SEND-04's durable Sent-copy filing state landed with it. The historical deferral text below is retained for the record: the original sendqueue.go design comment recorded the decision this item argued against — "Five seconds is the whole feature — no queue table, no worker, just a timer map" — and the pass-7 restatement with a full outbox_jobs design; the recorded product decision was later revisited and the outbox merged. Partial hardening that landed in pass 7 (aggregate admission budget, account-use lease) is subsumed.
- Review commit: `49d159b6654d3dbd27866f87ac783402f19c6cb7` (last reviewed 2026-09-10)

## AUTH-02 (pass 7) / AUTH-06 (pass 6) - Medium - FIXED (lifecycle + re-auth pass, 2026-09-18)

**Long-lived sessions can enroll durable replacement credentials without fresh proof**

- Kind: Hardening; requires an already compromised authenticated session
- Evidence: Confirmed per both reports — factor enrollment, recovery-code regeneration and agent-token creation require only a standing session. Password replacement and full account deletion already require fresh proof (the report credits this).
- Fixed (`b9c1027` + `b889d95`): the re-authentication ceremony landed as the roadmap item it was. `POST /security/reauthenticate` verifies the standing password with the same KDF admission, failure counting, and account lockout as sign-in, then stamps `reauthenticated_at` on the confirming session (epoch-matched; migration 5). Every credential-enrolling mutation — TOTP begin/confirm/delete, password set/delete, recovery-code regeneration, agent-token creation — refuses with 428 unless the session is younger than ten minutes or was confirmed within ten minutes; a fresh sign-in satisfies the gate by construction (the same rule full-account deletion applies), the setup token passes (it retires with the first credential), and passkey ceremonies stay outside the gate because WebAuthn user verification IS the fresh proof. The dashboard turns a 428 into an inline password-confirmation dialog that retries the parked action; a wrong confirmation keeps it parked with the server's message. Regressions on the live-PostgreSQL harness: stale-session 428s across the gated surface, fresh-session and confirmed-session passes, stamp expiry, wrong-password counting into the account lockout (`TestIntegrationReauthFreshnessGate`, `TestIntegrationReauthenticateWrongPasswordAndLockout`).

## AUTH-06 (pass 7) - Medium - FIXED (lifecycle + re-auth pass, 2026-09-18)

**Standalone TOTP guessing is limited per peer, not by a shared account budget**

- Evidence: Confirmed — replay protection exists (step consumption) and the per-peer limiter is the repaired fail-closed parser, but guesses from many peers against one account share no budget. TOTP is an intentional alternative credential, not a second factor.
- Fixed (`b9c1027`): the report's `auth_factor_windows` design landed with product migration 5 — a durable per-user fixed five-minute window (server-computed boundaries, never client values) counts every failed standalone-TOTP guess through an atomic upsert; ten failures from any set of peers exhaust the window and further attempts — including the correct code — answer 429 with `Retry-After` to the boundary. The fixed deadline never extends on new failures, spent windows prune after a day in the housekeeping purge, the per-peer limiter stays in front, and the password/passkey/recovery paths are untouched (a shared budget is still a denial-of-service lever against the owner — the window is short and bounded for exactly that reason; ingress rate limiting for exposed deployments remains the deployment-policy item it was under OPS-05/OPS-06 below). Regressions: distributed exhaustion across distinct peers, correct-code refusal, rollover after the window passes, per-user isolation (`TestIntegrationTOTPPerUserBudgetExhaustion`, `TestIntegrationTOTPBudgetIsPerUser`).

## AUTH-07 (remainder) / AUTH-03 (pass 7) - Medium - IMPLEMENTED (installation-scoped initialization, 2026-10-07)

**First-run completion is not a single transactional installation transition**

- Kind: Concurrency gap (remainder)
- Evidence: The pass-7 report proved the pass-6 recheck was insufficient for the no-owner case: two ceremonies with different names create different owner rows, lock different rows, and the global `ownerConfiguredDB` check under a row lock cannot serialize them. FIXED in pass 7: both bootstrap finish paths now take a transaction-scoped installation-wide advisory lock before the configured check, so two concurrent ceremonies can no longer both install a first credential (commit tagged `audit 3-AUTH-03`).

- Implementation (2026-10-07): Owner initialization now holds the installation advisory lock and inserts only when the installation has no user. Setup passes its provisional email directly rather than mutating shared config. Existing historical extra rows are preserved for operator reconciliation; no uniqueness migration deletes them.

## AUTH-04 (remainder) - Medium - IMPLEMENTED (synchronized configuration reads, 2026-10-07)

**Setup mutates shared configuration without a consistent synchronization boundary**

- Evidence: Confirmed. FIXED in pass 7: `setOriginForSetup` now validates the candidate on a Config copy and publishes origin + WebAuthn instance together only after construction succeeds, and `handleLoginFinish` reads the instance through the locked accessor (commit tagged `audit 3-AUTH-04`). Bootstrap token retirement already mutates under waMu.

- Implementation (2026-10-07): Runtime readers take configuration copies under the publication lock. Origin initialization is pinned once; configuration reads, WebAuthn publication and setup-token retirement share the same lock. A race regression exercises concurrent readers during publication.

## WEB-04 (pass 6) / WEB-03 (pass 7) / R07 (round 3) - Medium - FIXED (idempotency + offline-v2 pass, 2026-09-18)

**Offline replay is not coordinated across tabs or made idempotent at the server**

- Kind: Concurrency/uncertain-retry gap
- Evidence: Confirmed per both reports — each tab can replay the shared queue and no idempotency key exists server-side. Pass 7 landed the retry-scheduling and rejection-surfacing companions (WEB-04/WEB-05 there), so failures are no longer stranded or invisible; round 3 (F09/F10) additionally made replay strictly order-preserving and self-rescheduling on network-only failures. Duplication under multi-tab replay or a lost acknowledgment remained.
- Fixed (server, `0b30f84`): the `api_mutations` table (product migration 4, versioned runner from the OPS-02 work) keys one recorded answer per (user, Idempotency-Key ≤128 chars) with request-hash conflict detection (409 on reuse with a different request); the recorded answer — success or handler error — replays verbatim on a lost acknowledgment, recorded answers prune after 30 days, and the buffered idempotency copy of the request body is capped at 1 MiB. Every mutable product endpoint takes the key.
- Fixed (client, `6f99201`): every queueable mutation mints its key before the first fetch attempt, queued rows carry it, replay sends it, and the replay pass runs under a Web Locks held lock (uncoordinated fallback only where `navigator.locks` is absent — safe now that the server contract exists).
- Regressions: `TestIntegrationConcurrentSameKeyMutationAppliesOnce` (parallel same-key racers apply exactly once), `TestIntegrationLostAcknowledgmentReplaysRecordedResponse`, `TestIntegrationIdempotencyKeyConflictRejectsDifferentRequest`, `TestIntegrationIdempotentHandlerErrorIsReplayed`, `TestIntegrationIdempotencyKeyLengthAndBodyBound`; dashboard-side key minting/transport tests.

## WEB-07 (pass 6) / WEB-01 (pass 7) / R08+F11+F12 remainders (round 3) - Medium - FIXED (offline-v2 pass, 2026-09-18)

**Browser caches and drafts need an immutable owner namespace and generation fencing**

- Kind: Isolation gap; exposure depends on logout/reset paths
- Evidence: Confirmed per both reports — persistent owner identity is the (mutable, reusable) email; drafts use global storage keys; in-flight reads are not fenced against an owner change. Pass 7 made the wipe itself atomic and error-propagating (WEB-02 there). Round 3 landed the contained halves: fail-closed suspension on storage-preparation failure (F11) and disconnect/retention snapshot purge (F12).
- Fixed (remainder, offline-v2 `9e52433`): every offline store is namespaced `installation_id/user_id` (the server mints the installation id into `app_settings`; both ids ride `/auth/status`); a generation counter bumped on every owner/account switch and wipe fences every async authenticated read — a stale-generation write is discarded inside the write transaction, never published; cache records are per-mailbox so one account's deletion keeps other mailboxes' snapshots; a one-time migration carries the SAME owner's parked drafts and pending queue from the v1 engine and wipes a different owner's remnants. Logout semantics are the founder-ratified ones: logout/owner switch clears that owner's caches, queue, and drafts (no survivorship) — implemented as the one-transaction wipe with the generation counter deliberately never removed.
- Fixed (follow-up, `0f3b8cc`): the v1-remnant wipe inside the one-time migration stripped the just-written namespace on a fresh device, silently no-op'ing every offline store; the migration now runs before the markers are written. Caught by the first real-IndexedDB tests (fake-indexeddb): the logout wipe clears caches/queue/attachments/drafts, drops the namespace marker, and keeps the generation counting.

## DATA-06 (pass 6) / DATA-11 (pass 7) - Medium - FIXED (idempotency + offline-v2 pass, 2026-09-18)

**Bucket/search result limits have no continuation contract**

- Evidence: Confirmed — buckets cap at 200 threads and search at 60 with no cursor; a client cannot distinguish truncation from completeness. FIXED in pass 7: the deterministic tie-breaker (received_at DESC, id DESC) landed on bucket and search ordering, so equal-timestamp rows no longer reorder between requests (commit tagged `audit 3-DATA-11`).
- Fixed (remainder, `3df8501`): buckets and search answer `{rows, has_more, next_cursor}` and accept `?cursor=` + `?limit=` (1-200, clamped). The cursor pins the last row's (received_at DESC NULLS LAST, id DESC) key, so rows arriving between pages never duplicate or skip what earlier pages delivered; received_at comparisons go through `AT TIME ZONE 'UTC'` because the mirror stores UTC-naive timestamps. Dashboard buckets and search page at 50 with a load-more tail (board and calendar unwrap page one); MCP `list_bucket` and `search_mail` expose limit/cursor and document the iteration. Regressions: `TestIntegrationKeysetPaginationStableUnderInsertion` (walk to exhaustion while inserting), malformed-cursor 400, limit clamping.

## DATA-07 (pass 6) / DATA-05 (pass 7) - Medium - FIXED (idempotency + offline-v2 pass, 2026-09-18)

**Relative snooze durations make offline replay and undo change the intended date**

- Evidence: Confirmed — snoozes store server-relative day counts; replay applies them later; undo reconstructs a prior snooze through rounded remaining days. Pass 7 did not change this.
- Fixed (`0e294ef`): `set_aside` takes `until` — an absolute RFC3339 instant captured at user-intent time and stored verbatim, so offline replay applies the exact intended deadline no matter when it runs; `until: null` parks the thread as someday (the later bucket, no date); `until_days` stays as deprecated server-relative compat. The response echoes the applied bucket and `snooze_until` so undo snapshots are exact: the dashboard captures the row's prior instant verbatim and restores it (the old path re-derived rounded day counts from remaining time), and the SnoozeMenu deadline is computed at click time. MCP `message_action` takes `until` (or null) with the legacy days form still accepted. Regressions: `TestIntegrationSnoozeUntilAbsoluteAndUndoExactness` (microsecond equality through move-and-restore), `TestIntegrationSnoozeUntilNullIsSomeday`, `TestIntegrationSnoozeValidationAndLegacyPath` (garbage-until 422, legacy bounds).

## DATA-04 (pass 7) / R11+F20 remainder (round 3) - Medium - IMPLEMENTED (conditional mixed-thread restore, 2026-10-07)

**Thread-wide mutations cannot be undone exactly from one summary row**

- Evidence: Confirmed — the action handler mutates every message in the resolved thread while the browser inverse is computed from one list row's flags, so mixed read/bucket state inside a thread is lost on undo. (Per-row snapshots already make single-row read/unread undo exact.) Round 3 removed the adjacent board-pin variant's worst case: re-pins no longer clobber the standing card and the undo deletes only cards the pin created (F20, commits tagged `audit 4-F20`); an edit landing between a pin and its undo is still not conflict-detected.

- Implementation (2026-10-07): Message actions capture each retained message’s bucket, read timestamp and snooze instant in the mutation transaction. The dashboard submits that snapshot for atomic conditional restoration; changed post-action state returns 409. Actions above 2000 retained messages refuse before mutation. Board card removal/edit conflicts remain separate from mail-state restoration.

## DATA-08 (pass 7) - Medium - FIXED (staged reconciliation pass, 2026-09-18)

**Backfill and retention settings can commit before their corresponding data transition succeeds**

- Evidence: Confirmed — the setting update and the pruning/classification/retention that realize it are separate operations; a later failure leaves the new policy committed with an error response and no durable reconciliation status. (DATA-10's fix in pass 7 means post-sync failures are no longer reported as healthy syncs.)
- Fixed: the report's design landed as committed. `email_accounts.policy_version`/`applied_policy_version` plus `account_reconcile_jobs` (product migration 3); the setting update and the durable job commit in ONE transaction; the endpoints answer 202 with the job state (`full_enumeration` true exactly when the window widened); a worker consumes the job and advances `applied_policy_version` only when the desired version still matches — an older job can never mark a newer version applied (regression: `TestIntegrationOlderReconcileJobNeverMarksNewerVersionApplied`). The job is durable across restarts ('running' rows reset to pending at boot; interrupted jobs resume staged scans). The account item API exposes the job state as `reconcile` so a UI can show "rebuilding retained history" until completion.

## SYNC-03 (pass 6) / SYNC-01 (pass 7) - High - FIXED (staged reconciliation pass, 2026-09-18)

**Destructive cursor reset can erase local filing state before a rebuild succeeds**

- Evidence: Confirmed ordering: an invalid cursor drops local mailbox state before the replacement enumeration exists; if the rebuild then fails, orphan cleanup can read the missing mirror rows as authoritative deletions of user filing state.
- Fixed: staged, resumable reconciliation is the engine's only recovery path. `mirror_scans`/`mirror_scan_seen` (engine migration 2) hold one durable scan per mailbox: every page commits envelopes + seen IDs + continuation in one transaction (`ApplyScanPage`), and the ONLY deletion in the recovery path is `FinishScan`'s single completion transaction (prune memberships absent from the complete seen set, delete membership-less messages, publish the terminal cursor, drop the scan rows). Cursor invalidation, provider `Reset`, and every full enumeration now enter scans (the pass-7 SYNC-02 durable-bookkeeping fold-in), so MaxPages cuts and process restarts resume from the stored continuation instead of losing the seen set. Product orphan cleanup can no longer observe a mid-rebuild mirror because the mirror is never removed mid-rebuild. Regressions at every interruption phase (offline matrix `TestStagedScanInterruptionAtEveryPhaseNeverPrunes`, real-PG restart proof `TestIntegrationStagedScanSurvivesKillBetweenPages`, end-to-end `TestIntegrationReconcileInterruptionKeepsStateAndResumes`); multi-mailbox membership survives the prune (`...FinishScanKeepsOtherMailboxMembership`). Stores that do not implement `ScanStore` keep the legacy destructive path — PgStore, the only production store, implements it.

## SYNC-04 (pass 6) / SYNC-04 (pass 7) - Medium - FIXED (staged reconciliation pass, 2026-09-18)

**Retention and mirror writes can race, leaving expired or orphaned data**

- Evidence: Confirmed — retention deletes mirror rows while sync/body writes run; the mirror has no foreign keys tying bodies and memberships to messages.
- Fixed: engine migration 3 runs the orphan audit first, then lands `mail_bodies_message_fk` and `mail_membership_message_fk` as NOT VALID → VALIDATED `ON DELETE CASCADE` constraints, so a body or membership whose parent expired can never be written (the mid-race body write is refused by the FK and surfaces as the prefetch path's best-effort warn). Every transaction that writes or deletes mirror rows — engine writeback and scan staging/completion on the pgx pool, product retention, orphan cleanup, and account deletion on the database/sql pool — takes `pg_advisory_xact_lock(mail.AccountLockKey(account))` as its FIRST statement; one lock per transaction is the entire, deadlock-free lock order (documented in `mail-engine/schema.go`). *(2026-10-16 correction: that invariant covers mirror-writing transactions only — `bindGraphMailbox` takes row locks before the advisory lock (dead today, fails closed on the missing translator) and `deleteAccount` is already a live advisory→row edge; the rule going forward is advisory-first in every transaction that takes it. See `docs/identity-stability.md` §4.)* Envelope re-insertion after expiry converges through the post-sync retention sweep rather than ingestion-time filtering — the report's preferred shape, but the FK plus sweep satisfies the regression's finish line (final state honors policy, zero orphans) under `-race` (`TestIntegrationProductRetentionRacingEngineSync`, engine-side `TestIntegrationConcurrentRetentionAndSyncLeaveNoOrphans`).

## SYNC-05 (pass 6) / DATA-09 (pass 7) - Medium - FIXED (staged reconciliation pass, 2026-09-18)

**Increasing retention does not restore older messages removed from the mirror**

- Evidence: Confirmed — an incremental provider will not re-report unchanged old messages after local retention removed them; widening the window changes policy only.
- Fixed: `needsRetentionExpansion(old, new)` gates a `full_enumeration` reconcile job (old bounded AND (new unbounded OR wider)); the worker drives `Engine.RequestRescan` — staged scans for every mailbox, the same non-destructive machinery as SYNC-03, never the destructive reset — and the job is consumed (state complete, `applied_policy_version` advanced) only after every scan finished under the new policy. An interrupted rebuild leaves the request pending with its staged progress durable. Regression: `TestIntegrationRetentionIncreaseRestoresOlderMessages` (prune an unchanged month-old message at 7 days, widen to 90, provider reports no delta — the message returns), plus the interruption/resume case.

## SYNC-03 (pass 7) - High - ORDERING FIXED; ATOMIC PRODUCT-STATE PROMOTION REQUIRES UPSTREAM INTERFACE

**Identity promotion deletes the old message before its replacement is written**

- Evidence: Confirmed — `apply` called `DeleteMessages` on the old identity before `PutEnvelopes` wrote the new one, so a failed write lost the only readable copy. FIXED in pass 7: the replacement envelope is now written first and the old identity retires only afterwards, so a failure leaves the old record intact and the next sync retries (commit tagged `audit 3-SYNC-03`). The staged-scan pass preserves this ordering inside scans (promotions retire after `ApplyScanPage` staged the replacement).
- Deferral (remainder, re-diagnosed 2026-10-16): two adversarial review passes verified that the recorded loss mechanism — engine identity promotion retiring `prepared.promoted` — is **production-dead**: `UpgradeIdentity` fires only for positional identities that carry a Message-ID header, IMAP assigns identity from the same field at parse (positional ⇒ no header, a contradiction), and Gmail/Graph/JMAP are native-only; only synthetic tests exercise the path. The live mechanisms are destroy-and-recreate: Graph folder moves (`@removed` → `RemoveFromMailbox` deletes message+body unpaired; `cleanupMirrorOrphans` then deletes the filing/receipt rows) and IMAP UIDVALIDITY churn of headerless messages (unpairable by construction; headered mail is safe). The Graph ImmutableId flip re-identifies folder IDs too — cursors, `mail_sync_state` keys, memberships — and the first post-flip `PutMailboxes` stale sweep razes the mirror, so the migration is a **consumer of** atomic remap machinery, not a precondition. The corrected phased plan (neutral seam + alias table → two upstream contracts → re-vendor/wire → per-account flip), the lock-order correction, accepted losses and estimates are scaffolded in `docs/identity-stability.md`.

## GMAIL-IMPORT-01 - High - FIXED locally with GMAIL-READ-01 / GMAIL-AUTH-01; upstream and provider gates remain

The report in contributor [PR #1](https://github.com/lullmail/lullmail/pull/1)
led to current-source synthetic regressions. The frozen source reproduced the
metadata-throttle page loss, refreshable 401 becoming permanent reauth, and
invalid_grant admission retry defects. The independently implemented fixes are
now part of the default hardening-plus-Gmail candidate; see GMAIL-READ-01 /
GMAIL-AUTH-01 above and `docs/gmail-read-reliability.md` for precise behavior.
The contributor patch was not applied or accepted, and its live performance
figures are not claimed as verified.

100-ID pages, bounded paced read retries and shared process-local cooldowns
preserve staged continuation, generation and seen evidence. Metadata is still
refetched across labels; no cached-ID dedup shortcut changes flags or membership.
One origin-restricted GET-only credential recovery uses existing encrypted
storage, a cancellable refresh lock and CAS. No send or label-mutation retry was
introduced, and the body-prefetch default is unchanged. Google quota profiles
can differ for grandfathered projects. PostgreSQL, live-provider and Neutron
upstream/re-vendor requirements remain separate release gates.

## GMAIL-03 - Low - FIXED end to end (2026-10-16, Neutron 621951af + lullmail 3d957e6/8fd3f83)

**Attachment flags are inferred from MIME structure excluded by metadata requests**

- Evidence: Confirmed — envelope requests use format=metadata, which does not return the part tree that `payloadHasAttachment` walks.
- Fixed: the honest tri-state landed through the whole stack. Engine (upstream first, then re-vendored): `Envelope.Attachment AttachmentState` (Unknown/Absent/Present) replaces the bool; mirror migration v5 backfills provider-aware (Gmail false recovers to Unknown — its absence was never provable; every other provider's false stays Absent); IMAP/Graph/JMAP map their definitive sources, Gmail metadata envelopes report Unknown. The rejected alternative (format=full per envelope, quota cost) was never deployed. Product: `/search` and `/buckets/{bucket}` carry `attachment_state: "unknown"|"absent"|"present"` on the wire (old field gone, pinned by test); export warns on omitted bytes only for Present; the dashboard clip renders only on present — unknown renders nothing (no claim), replacing the interim '?' chip; offline cache round-trips the string verbatim; e2e seed migrated. Fail-befores: engine (old walk, naive backfill, collapsing read), product (SQLSTATE 42703 before the SQL fix, dashboard tri-state vs unchanged component). Gates green both repos against real PostgreSQL; dashboard 327/327. The Gmail live-validation checklist's attachment probe now observes honest Unknowns on real metadata envelopes.

## GRAPH-02 / PROVIDER-01 (pass 7) - Medium - BLOCKED ON LIVE ID-TRANSLATION MIGRATION

**Graph message identity changes on folder moves because immutable IDs are not requested**

- Evidence: Confirmed per both reports — no `Prefer: IdType="ImmutableId"` header on any request, while Graph default IDs are mutable on moves.
- Deferral: Both reports are explicit that a header-only rollout is wrong: existing mirrors hold default-format IDs, and switching the preference without translating them changes every message's identity overnight (duplicate threads, lost filing state). The mandatory accompaniment is an ID-translation migration of mirror memberships, bodies, product filing and push receipts, plus a real Graph test mailbox regression. That migration touches production data and needs a provider integration environment; it is planned Graph work, not a sweep item.

## OPS-01 (pass 6) / OPS-01 (pass 7) / R19+F14 remainder (round 3) - Medium - FIXED (idempotency + offline-v2 pass, 2026-09-18)

**Request, provider-response and export resource limits are incomplete**

- Evidence: Confirmed scope: many JSON handlers read bodies uncapped; provider reads and export staging allocate before validation. Partial bounds existed earlier (send handler 34 MiB wire cap, push 64 KiB, per-attachment caps, engine-side 90 MB part cap; pass 7 added strict bounded single-document decoding with unknown-field rejection on the account-settings routes and an aggregate send-queue admission budget; round 3 made that budget count retained header fields, F14).
- Fixed (remainder, `f281466`): every request-body decode is bounded ahead of allocation with `http.MaxBytesReader` per route (`decodeJSON`/`decodeJSONLimit`, 64 KiB default; oversized bodies answer 413, not malformed-JSON 400); the send route takes one of 2 global decode slots BEFORE its 34 MiB reader allocates (queue at admission, 503 on give-up, ~68 MiB peak decode memory); every provider JSON path decodes through a bounded reader (OAuth identity/graphCall 4 MiB, engine Graph/JMAP method responses 64 MiB, JMAP session 4 MiB, token callback 1 MiB, error bodies 2 KiB); export builds write through a 2 GiB `budgetedWriter`, cap each provider raw-message read at 128 MiB (mirror fallback beyond), and sweep stale temp archives synchronously ahead of ListenAndServe. `docs/route-limits.md` is the route/bound register this deferral required. Offline tests cover the budgeted writer, slot admission, and the 413-vs-400 handler contract.

## OPS-02 (pass 6) / OPS-02+OPS-03 (pass 7) - Medium - FIXED (staged reconciliation pass, 2026-09-18)

**Database connection budgeting and startup migrations are not production-safe by construction**

- Evidence: Confirmed. Fixed in pass 7: the product pool is bounded (16 open / 4 idle, 5-minute idle / 30-minute lifetime caps) and the per-request `last_seen_at` session write is throttled to once per minute with a read fallback that still refuses revoked sessions immediately (commit tagged `audit 3-OPS-02`).
- Fixed (remainder = pass-7 OPS-03): both schema owners now converge through versioned migration runners with a ledger, checksums, and real advisory-lock serialization — the engine (`mail_migrations`, `mail-engine/migrate.go`) and the product (`app_migrations`, `migrate.go`). Version 1 on each side is the old boot-time statement list verbatim, so every existing database converges by recording it and moving on; nothing is rewritten in place, and a modified already-applied migration refuses to boot. `pg_advisory_lock` serializes concurrent runners on a dedicated connection (bootstrap inside the lock — two concurrent `CREATE TABLE IF NOT EXISTS` race on the catalog), with the pooled connection discarded rather than returned if the unlock fails. The ledger bootstrap and every migration application run in one transaction per version. Boot order is fixed everywhere (engine first, then product: product v2 reads `mail_messages`) so the two runners can never deadlock. Regressions: convergence of a simulated pre-ledger database with live data on both sides, two concurrent runners recording each version exactly once, and the direct advisory-lock proof (a runner waits while another session holds the key, then proceeds). Nucleus backends without `pg_advisory_lock` still migrate sequentially (probed once; the ledger's primary key remains the backstop) — lullmail deployments run real PostgreSQL. Per-suite database isolation for potentially destructive harness suites remains CI infrastructure work tracked under OPS-07 below.

## OPS-04 (pass 6) / OPS-04 (pass 7) - Medium - FIXED (lifecycle + re-auth pass, 2026-09-18)

**Shutdown does not join all application-owned background work**

- Evidence: Confirmed per both reports — async sends, initial syncs and post-sync work run on background contexts; pools close after the HTTP drain without joining them. Pass 7 bounded the finishSync detached context (previously bare `context.Background()`), so finalization work now carries its own deadline.
- Fixed (`c341e02`): one `backgroundTasks` group owns every background launch — scheduler, housekeeping loop, initial/manual/OAuth-callback syncs, reconcile jobs, push dispatches, and send-delivery workers — with admission refused once the drain begins. `stopBackground` cancels the group root and joins in-flight work (bounded 30 s) after the HTTP drain and BEFORE the pools close; account-gate contexts derive from the same root, so the cancellation reaches provider I/O. The writeback-noise residual is gone both ways: the join lets finalization land while the pools are open, and a sync canceled by the drain owes no finalization (no spurious `last_error`, no failed-record logs). Regressions: `TestIntegrationShutdownDrainsInFlightSync` (the join outlasts the provider call's post-cancel cleanup; cancellation reached the adapter; `last_error` stays clean; post-drain admission refused).
- The deferral's IMAP-02 note is superseded: the residual it recorded (failed writeback noise at shutdown) is what this pass removed.

## OPS-05 (pass 7) - Medium - FIXED (lifecycle + re-auth pass, 2026-09-18)

**Deleting one account can wait behind unrelated account work and uncancellable locks**

- Evidence: Confirmed — the lifecycle gate was one global owner RWMutex; a long read on account A delays account B's deletion, and engine/OAuth refresh mutexes do not observe cancellation.
- Fixed (`c341e02`): per-account admission gates replace the global lock on the work path — an active-operation counter sealed by deletion plus a per-account context derived from the background root. Deletion seals the gate (new admissions fail), CANCELS the account context so in-flight provider I/O aborts, and waits for the count to drain bounded by the request context plus a hard cap; an uncommitted deletion resurrects the gate. The global owner lock survives only around full-owner deletion (which enumerates, seals, and drains every account while blocking creation and gated requests), account creation, and the middleware that holds a request's per-account lease. Duplicate manual syncs coalesce on a context-aware per-account lock: a queued waiter returns immediately on cancellation without another provider connection (the engine's own per-account mutex is unchanged — its critical sections are ctx-aware provider calls). Regressions: `TestIntegrationAccountDeletionIndependentAndCancelling` (B deletes while A's sync is parked; A's deletion cancels A's provider call and drains), `TestIntegrationDuplicateSyncCoalescesOnContextGate`, plus the offline gate-matrix in `accounts_test.go`.

## OPS-05 (pass 6) / OPS-06 (pass 7) - Medium - DELIBERATE LOCAL/PRIVATE DEPLOYMENT COMPATIBILITY

**Default port publication and URL configuration permit unintended plaintext exposure**

- Evidence: Confirmed per both reports (deployment hardening, not an unauthenticated-login finding): compose publishes 8080 on all interfaces, HTTP origins away from loopback are accepted, origin detection trusts forwarded headers without a proxy-peer check.
- Deferral: Binding the compose default to loopback silently breaks every existing deployment whose ingress dials the published port, and enforcing HTTPS-only origins plus trusted-proxy forwarded parsing needs the same deployment-policy decision as pass-6 AUTH-01. The dashboard already surfaces a public-exposure warning; the enforcement change belongs to a release-noted deployment-policy update, not a sweep.

## OPS-07 (remainder) - Medium - IMPLEMENTED (separate CI suite databases, 2026-10-07)

**CI lacks real SQL integration coverage**

- Evidence: Confirmed — engine integration tests skip without `NEUTRON_MAIL_TEST_DATABASE_URL`. FIXED in pass 7: CI now runs a disposable postgres:17 service job that executes the engine store integration suite and race runs for all three Go modules (commit tagged `audit 3-OPS-07`); the normal green build no longer excludes every database test.
- Fixed (remainder pass, 2026-09-18, `556e272`): `LULL_TEST_DATABASE_URL` gates a product-side integration suite with the same skip-offline contract as the engine's — it resets only product-owned tables, re-runs the real schema migration entry point inside one transaction, and executes the production push candidate SQL (hoisted to `pushCandidateSQL` so the suite runs the shipped statement, not a copy) plus the auth-epoch schema/lookup sync checks. The CI postgres job runs it with `-race` alongside the engine and MCP modules; the harness was verified end-to-end against a live local PostgreSQL (disposable database, created and dropped for the run).
- Implementation (2026-10-07): CI creates a product_mailtest database separate from the engine mailtest database. Both real PostgreSQL suites execute sequentially; their destructive resets do not share a database. Remote execution of this new workflow remains pending.

## OPS-09 (pass 6) / OPS-09+PROVIDER-03-remainder (pass 7) - Medium/Low - PUSH FIXED; PRIVATE MAIL HOSTS SUPPORTED; JMAP POLICY UPSTREAM

**Outbound URL trust boundaries are implicit, including push endpoints and authenticated continuations**

- Evidence: Confirmed as conditional hardening — push registration accepts arbitrary endpoints; JMAP sends tokens to session-advertised origins. Pass 7 landed the Graph half: continuation URLs are now validated against the configured origin/path before any request (PROVIDER-02 fix), and OAuth account creation joined the owner lifecycle gate with duplicate-address rejection (the contained half of PROVIDER-03).
- Deferral (remainder): Provider-specific HTTPS allowlists, redirect policies, and resolved-address validation for configurable hosts is a deliberate egress-policy design (and user-selected private mail servers are an intentional feature, so a blanket ban is wrong). Cross-pool account creation is atomic through `putMirrorAccountTx` (see the reconciliation above); it does not wait on the OPS-03 bridge. Deferred with the deployment-policy pass (OPS-05 above).

## OPS-10 - Low - AGENT-TOKEN HALF FIXED (2026-10-16, `8367d7b`); SECRET-KEY HALF REMAINS DELIBERATE

**Secret-key overrides, local privacy and agent credentials need explicit security policies**

- Evidence: Hardening per the report: SECRET_KEY accepts arbitrary text, agent tokens are broad and unexpiry'd, no key rotation/versioning.
- Fixed (agent-token half): per docs/agent-tokens-contract.md (owner-approved) — four named scopes over the unchanged route denylist (mail:read/mail:send/mail:act/agent:manage; default all four, so existing trust is byte-identical), optional per-token expiry (distinct 401 title), rotation with a 10-minute dual-validity grace behind requireRecentReauth, migration v12 whose DEFAULT IS the legacy backfill (every existing es_/lull_ row full-scope forever, per the AGENTS.md pre-rename rule), deny-by-default 403 with the 40-row route x scope table pinned against the real mux, and the reserved-future status of agent:manage recorded. Fail-before regressions incl. the legacy-row migration proof; full suite + dashboard green. Contract amendment recorded: outbox cancel-within-undo is mail:send (the table governed over an errant prose line).
- Hardened (2026-12, `sec/hardening`): a pinned SECRET_KEY must be at least 32 bytes or startup fails; SECRET_KEY is now a root secret with HKDF-SHA256 subkeys for encryption and the recovery-code HMAC. Every new sealed value is `v3:` (key id, AEAD additional data on both bound and unbound values); legacy unversioned, `v2:` and pre-subkey recovery digests are still read and upgrade on write/use.
- Deferral (remainder): key rotation (a keyring keyed by the stored key id) and a bulk re-encryption migration remain their own security-feature task; today's secure defaults (generated 32-byte keys, the route denylist outer boundary, auth-surface fencing) hold the line.

## SEND-01 (audit 5) - High - IMPLEMENTED AND MERGED via PRs 21/22 (updated 2026-10-07; deployment not independently verified)

**Accepted sends and their only recoverable draft can disappear**

- Evidence: Confirmed per the report — the queue is in-process, worker errors are logged, the composer retires the draft on the queued response, and a restart or provider failure inside the window loses both. This is the same finding as SEND-01/SEND-03 (pass 7)/lullmail-10 above, restated with the full durable-outbox design.
- Resolution (2026-10-07): the durable outbox this entry required is merged (PRs 21/22) — durable states and undo deadline, recoverable compositions until a definite outcome, an owner-scoped status endpoint, and no automatic retry across uncertain outcomes. Deployment of the outbox build is not independently verified.
- Contained hardening (audit 5 SEND-02/LIFE-03, extended in the reliability follow-up), retained as history: acceptance claims are atomic, and completion/ambiguous/cancelled receipts retain the request hash and original token for up to 24 hours, bounded to 4096 keys. A different body under a retained key is 409. Shutdown-refused work unrolls reservations and answers 503; accepted work cancelled before submission retains a cancelled receipt. The dashboard carries stable submission keys and does not offer undo after a replayed zero-second window. The restart, receipt-expiry, and capacity-eviction gaps this hardening could not close are exactly what the merged outbox now covers.

## SYNC-02 (audit 5) - High - BLOCKED ON LIVE GRAPH ID-TRANSLATION MIGRATION

**Graph message identities are not made stable across folder moves**

- Evidence: Confirmed; identical to GRAPH-02/PROVIDER-01 (pass 7) above — the `Prefer: IdType="ImmutableId"` header cannot roll out without translating every stored default-format ID across envelopes, bodies, memberships, product filing, and push receipts. The standing deferral and its provider-integration prerequisite are unchanged.

## API-01 (audit 5) - High / API-02 (audit 5) - Medium - IMPLEMENTED, PostgreSQL validation pending

**The mutation ledger and its local domain writes must commit together**

- Prior evidence: the wrapper held a ledger transaction while handlers committed independently. A crash could retain the domain write but lose its key; concurrent requests could exhaust the pool while each held an outer connection and requested an inner one.
- Implementation: all ten wrapped board, note, screener, and message-action routes share the ledger transaction through mutationDB/beginMutation. Owner-row locking precedes ledger insertion to prevent foreign-key lock-upgrade deadlocks. This intentionally serializes short, database-only keyed mutations per owner.
- Error contract: a savepoint rolls back partial handler writes before deterministic rejections are recorded. HTTP 408/429/5xx roll back the claim too, allowing same-key retry. Migration 7 stores bounded response metadata (Content-Type, Location, Retry-After, Cache-Control); cookies/authentication/transport headers are not replayed.
- Regressions prepared: all wrapped routes on a one-connection pool; ledger-write failure and handler panic roll back domain state; transient failures retry safely; deterministic rejections preserve metadata without side effects; sixteen distinct-key screener decisions do not deadlock.
- Executed: product compilation, non-PostgreSQL race tests and vet. Remaining gate: real PostgreSQL race/integration execution, including the one-connection route matrix and rollback/deadlock tests. The durable-send/outbox contract is separate and remains open.

## OFF-02 (audit 5) - High - IMPLEMENTED locally; native-browser validation pending

**Owner changes must fence storage, replay and UI publication atomically**

The earlier response/cache/queue-generation fixes now have a v4 IndexedDB
metadata authority. Cache, draft and queue operations include `meta` in their
transaction, so missing/delayed cross-tab events cannot authorize stale data.
LocalStorage remains an invalidation/display mirror. Admitted identities and
same-tab transition versions fence obsolete preparations, logout and suspension;
failed wipe retry intent remains bound to its original owner/generation. A
newer same-owner invalidation is conservatively erased before fresh admission.

Account-cache purge recovery uses unique owner/generation-scoped persisted
hints. Pending matching hints disable snapshot reads; fresh admission clears
cache only and acknowledges only the recovered hints. Query/open/transaction
failures, unrelated successful purges, delayed marker publication, v3 upgrade,
and newer-owner preservation have synthetic regressions. Drafts and queued
mutations are preserved by cache-only recovery. If both persistence layers fail,
physical deletion and cross-reload recovery cannot be promised; failures are
surfaced and the current tab remains suspended.

Replay checks authority per item, preserves mutation keys/order/backoff, skips
contended Web Locks, propagates lock failures without a second fallback pass,
and bounds network/error-body attempts to 30 seconds before persisting retry
backoff. Without Web Locks, replay is uncoordinated across tabs and still relies
on server-side idempotency. The four storage/reliability suites pass 90 tests with fake IndexedDB.
Native browser upgrade/crash/quota/cross-tab checks remain unrun; this is not a
claim that IndexedDB transactions stop an already-transmitted server request.

## DRAFT-02 (audit 5) - Medium - IMPLEMENTED locally; native-browser validation pending

**Async reads and delayed saves must not outlive or overwrite their draft**

Draft records use monotonic revision comparison and durable retirement
tombstones in the same IndexedDB transaction. An unchanged hydration write does
not advance revision; background reads do not silently authorize a stale editor.
Stale save/discard conflicts are surfaced and require reload, rather than losing
a newer edit. Legacy migration and its marker commit together; valid v3 records
survive the v4 upgrade and failed localStorage cleanup cannot remigrate over a
newer committed draft.

The shared draft ring owns attachment fields, pending reads and submission
state across parking/remounting. Per-file 15 MiB, per-message 25 MiB/20-file, and
estimated cross-draft 128 MiB reservations are taken before file reads. Partial
file failure retains other valid attachments. Retirement/session invalidation
fences late reads and saves; sending waits for admitted reads and prevents
incompatible edits/discard. Unit/component tests pass; these estimates do not
claim a strict bound on browser heap overhead or native filesystem durability.

## DATA-04 (audit 5) - Medium - IMPLEMENTED (bounded envelope pages and targeted bodies, 2026-10-07)

**Thread reads return unbounded cached message bodies despite a bounded eager-fetch count**

- Evidence: Confirmed — the thread endpoint selects and serializes every message and cached body in a thread with no envelope-page bound; the eight-message eager-fetch limit bounds only NEW provider fetches.

- Implementation (2026-10-07): Thread pages carry at most 50 envelopes and an account-qualified keyset cursor; the dashboard loads older pages and targeted bodies, and MCP exposes the same contract. Legacy array reads are bounded to 50 and advertise continuation in a response header. See docs/route-limits.md.

## WEB-01 (audit 5) - Medium - RECONCILED (existing fix present at reviewed baseline)

**Deployment-versioned service-worker cache lifecycle**

- The earlier register entry inspected the source placeholder but missed the production serving path. `shellRenderer.worker` in `cmd_serve.go` already hashes the built shell and replaces that placeholder in the served worker; activation deletes older Lull Mail and legacy shell caches. This behavior is present in baseline `7e3ba75`, not a new fix in this pass.
- `TestServiceWorkerVersionCoversAllShellAssets` passes under the race detector, including icon-only and manifest-only changes. The browser reinstall/activation/offline lifecycle still needs real-browser execution; synthetic code tests do not claim that end-to-end result.

## WEB-02 (audit 5) - Medium - IMPLEMENTED (network-inert preprocessing, 2026-10-07)

**Raw email HTML is parsed before remote-content removal can be guaranteed**

- Evidence: Conditional per the report itself — the reader sanitizes by parsing with DOMParser and stripping/removing remote sources afterward, and MDN documents that a parsed inert document can still request resources; the report explicitly did not browser-verify any actual tracking request, and neither can this pass.

- Implementation (2026-10-07): The reader uses parse5 followed by an inert template, so sender HTML never enters DOMParser. Native browser evidence shows readable text and zero pre-consent tracking requests; consent permits image requests while scripts, frames, imports and preloads remain removed.

## WEB-03 (audit 5) - Medium - IMPLEMENTED (authenticated inline raster images, 2026-10-07)

**Inline cid images have no complete metadata-to-rendering path**

- Evidence: Confirmed — the engine records Content-ID values and the sanitizer preserves `cid:` references, but the thread response exposes no inline-part mapping and the renderer has no path from a cid to authenticated bytes, so embedded images render broken.

- Implementation (2026-10-07): Reader responses expose existing MIME Content-ID metadata. The client resolves img cid references through account-scoped authenticated attachment fetches into raster blobs, capped at 16 parts, 10 MiB each and 20 MiB total, with abort and revoke on teardown. Native browser evidence shows an inline PNG decoded before remote-image consent. Inline SVG is excluded because it can contain external resource references.

## Deeper correctness pass (2026-10-06) — LUL-D01/D02/D10, LUL-F01/F05/F06, LUL-F02/F03/F04 all FIXED

Phases 1–2 of the deeper correctness review (report AUDIT-CHATGPT-9
follow-up material consolidated at landing). Every fix shipped with
fail-before/pass-after regressions; suites: go build/vet + full go test
-race against local PostgreSQL (51s, incl. new PG admission/owner-fence
tests), mail-engine + mcp -race green, dashboard 31 files/304 tests x3
runs, tsc clean, build clean, Chromium selection + 24 keybind scenarios,
outbox e2e S1–S7.

- **LUL-D01 (High) FIXED — durable logout erasure.** clearOfflineData
  retains mirror setItem failures, always attempts the authoritative IDB
  wipe, and reports the erase outcome from what actually committed;
  SecurityView surfaces erase failure as erase failure, never as
  "sign-out failed". Baseline reproduced quota-exceeded skipping the wipe
  with rows restorable after reload.
- **LUL-D02 (High) FIXED — confirmed replay identity.** ReplayAdmission
  {owner, generation, sessionEpoch} published only after a successful
  status read plus committed preparation; cleared on failed status/401/
  invalidation/suspension and every prepare (epoch bump); guards before
  work selection and before each send. Server: X-Lullmail-Owner compared
  against the authenticated identity in requireAuth before handlers,
  idempotency or side effects (absent = legacy unenforced; email
  namespace accepted; lookup failure = 503). Baseline replayed account
  A's queue into B's offline display; server accepted another owner's
  namespace with 204.
- **LUL-D10 (High) FIXED — disconnect/admission ordering.** Per-account
  context-aware admission gate (stable registry, never deleted while
  held); acceptOutbox holds it from before the account lease through
  saveOutbox commit; deleteAccount takes it before the initial count and
  holds through disconnect, unsealing before unlock. Baseline reproduced
  an accepted send erased unsent (deletion=200, rows=0, delivered=0) and
  a 409 refusal that cancelled the send it protected. accountLifetimeKey
  and the PR-22 lock orders untouched; race + count=2 flake checks green.
- **LUL-F01 FIXED — draft revision CAS.** tx.oncomplete splits
  sessionCurrent (owner/generation/suspension) from snapshot liveness so
  a committed own write advances draftRevisions even when a newer local
  edit superseded the payload; pre-write/tombstone/CAS checks unchanged;
  cross-tab rejection retained.
- **LUL-F05 + LUL-F06 FIXED — replay wakeups + ordered queue admission.**
  queueMutation signals lullmail-mutation-queued only after the verified
  committed result; driver coalesces, keeps wakes pending on
  lock-unavailable, never bypasses head backoff. DB v4→v5: sequences
  allocated from the shared META counter inside the same readwrite tx
  (legacy rows sequenced in historical order, strays swept, mixed-version
  writers fenced); replayPlan sorts by sequence. Baseline replayed
  equal-timestamp entries newest-first and never fired wakes on newly
  queued work (5s timeouts).
- **LUL-F02 + LUL-F03 FIXED — reply defaults + identity.** Shared
  loadReplySeed performs the owner-fenced thread read; loaded-reader r
  uses reply_to with empty = ask; row-only r and Today resolve the seed
  async with list-key/owner guards and never substitute From;
  matchesOpen requires the row account to equal the reader account.
  Baseline sent to From when Reply-To differed and could draft against
  account A while B was highlighted.
- **LUL-F04 FIXED — snooze deadline in reader Undo.** Thread query
  returns set_aside_until verbatim (RFC3339Nano) through a shared
  readerRow conversion used by both targetRows and Thread.tsx; restore()
  declines to undo a set_aside with an unknown deadline with a visible
  error rather than silently applying a default. Baseline dropped the
  deadline (undo sent undated set_aside).

Owner-gated (resolved 2026-10-07): the send-confirmation ambiguity for
draft-edited known-ambiguous sends was decided by the owner and landed as
SEND-CONFIRM-01 above. Phase-3/4 items (migrated-draft hydration D03,
Gmail MIME preflight D11, native reply thread context D12, Graph request
budget GRAPH-01, staged-scan cleanup B01, Sent-copy schema fence B02,
account-detail policy versions B03, documentation reconciliation DOC-01)
landed 2026-10-07 — see the phases 3–4 section at the end of this
register.

## Deeper correctness pass phases 3–4 (2026-10-07) — LUL-B01/B02/B03, LUL-GRAPH-01, LUL-D11/D12, LUL-D03 all FIXED; LUL-DOC-01 reconciled

Follow-up to the phases 1–2 section above, same review. Every fix shipped
with fail-before/pass-after regressions; suites: go build/vet + full go test
-count=1 against local PostgreSQL 17 (product, engine, MCP), dashboard vitest
3/3, tsc clean, production build, Chromium selection/keybind/outbox e2e.

- **LUL-B01 FIXED — full-owner deletion omitted both staged-scan tables.**
  handleFullAccountDelete now removes mirror_scan_seen/mirror_scans for each
  connected mirror inside the same transaction (first in the per-mirror list),
  matching the single-account disconnect. Both tables carry no FK to the rows
  the handler already deleted, so nothing else could reclaim them — an
  unfinished scan's identifiers, continuation and seen set survived "delete
  everything" forever. PG regressions: staged rows for both deleted mirrors
  gone, an unrelated owner's scan/seen/completion marker untouched, and a
  forced later-delete failure rolls the whole deletion back (owner, mirror
  rows and staging all restored together).
- **LUL-B02 FIXED — Sent-copy claim had no atomic schema fence.** The worker
  checks the ledger once per sweep; a newer migration could commit between
  that check and the filing claim, letting an old build APPEND a saved copy a
  newer build owns. claimSentCopy now carries the same
  newest-ledger-version <= supported predicate inside the UPDATE as the
  submission claim (third bind parameter), covering both the
  oldest-waiting-row and submission-completion (by-id) claim paths. A refused
  claim leaves the copy pending for the capable worker; proven acceptance
  outcomes are never discarded. PG regression extends the fence suite:
  both claim paths refuse under a newer ledger and leave the row pending, a
  processOutbox pass whose sweep already ran does not dial the provider, and
  exactly one filing claim succeeds once the fence lifts.
- **LUL-B03 FIXED — account detail zeroed the policy versions.** The list
  selected ea.policy_version/ea.applied_policy_version; the detail handler
  selected neither, so GET /api/accounts/{id} serialized 0/0 for every
  account and a single-connection refresh could not tell a pending policy
  transition from an applied one — despite the handler's own promise of the
  list shape. Detail now selects and scans both columns. PG regression:
  4/2 from both endpoints (with and without a reconcile job), 4/4 after the
  job completes.
- **LUL-GRAPH-01 FIXED — complete serialized Graph request budget.** A
  conservative 4,000,000-byte application budget (under Microsoft's
  documented 4 MB write cap) now plans every serialized request with one
  marshal-based check on actual wire bytes, at admission and again at
  delivery: the one-shot sendMail body, the draft/reply PATCH (body +
  recipients, no attachments), each inline attachment POST, and each
  upload-session metadata request. Multi-file aggregates over the budget
  still send — routed through the draft path whose pieces were proven to
  fit — and the fast one-shot path is preserved for payloads that fit.
  The 3 MiB inline/session boundary is now inclusive (a file at the
  provider's documented upload-session minimum rides the session; its
  base64 inline JSON could not fit the budget anyway). Compositions with
  no legal split — an oversized body, or a file below the session minimum
  whose inline JSON is over budget — are refused synchronously with 422
  before durable acceptance (draft retained), and delivery re-checks before
  any provider call so nothing oversized is ever attempted. Boundary
  regressions cover both sides of the serialized crossover, the session
  minimum, the fast route, oversize-file-plus-oversize-body, and a fake
  provider that refuses over-budget bodies never sees one from a supported
  composition.
- **LUL-D11 FIXED — Gmail preflight ignores MIME expansion.** Neither the
  34 MiB input-JSON cap nor the 15/25 MiB raw attachment caps bound the
  rendered MIME (base64 attachments plus line breaks, quoted-printable
  text). Admission now renders the complete composition with the
  production renderer (renderGmailMIME/RenderWithBcc, both fresh and reply
  branches, after the same-key replay lookup) and enforces Gmail's
  documented message budget — the discovery document's
  users.messages.send.mediaUpload.maxSize, 36,700,160 bytes — with an
  explicit 4 KiB allowance for re-minted Message-ID/boundary/Date bytes;
  delivery re-renders and rechecks the exact submitted bytes and refuses
  as known-unsent before any provider call. Oversize compositions get a
  synchronous 422 naming the Gmail limit with the draft retained. The
  deterministic counterexample (two 12 MiB files + a 1 MiB '=' body:
  input JSON under every cap, rendered MIME over the budget) is rejected
  before any outbox INSERT, computed with the real Go renderer; realistic
  UTF-8 dual-alternative compositions with attachments just under the raw
  caps stay admissible, and Bcc still rides the Gmail MIME. The note's
  exact-byte persistence variant (preparing the MIME once and persisting
  it in the payload) was deliberately deferred in favor of the sanctioned
  renderer-backed-boundary + delivery-recheck variant; no retry was added
  and outcome classification is unchanged.
- **LUL-D12 FIXED — Gmail replies dropped the stored native thread ID.**
  Google's threading contract wants the message to name its thread; the
  Gmail branch sent only {"raw": ...} while the adapter faithfully stored
  the parent's native ThreadId. Admission now captures the verified
  parent's ThreadID from the ownership-checked envelope (never the client
  body, never a message-ID prefix) into an optional account-qualified
  reply_thread_id field of the encrypted outbox payload; delivery carries
  it through the existing closure (account-lease order untouched) and adds
  threadId beside raw for Gmail replies. Fresh sends carry no threadId;
  legacy pending payloads recover the id from the mirror while the parent
  is still retained and send without one otherwise (RFC
  References/In-Reply-To headers ride regardless — no invented ids).
  Changed-subject behavior is decided, not accidental: the captured id is
  sent as-is and Google's documented subject condition decides whether the
  message actually joins the thread — no claim is made that the field can
  force a reworded subject into the old conversation.
  Regressions: fake Gmail transport captures the persisted id, MIME keeps
  the RFC headers, mirror recovery and unmirrored-parent behavior are
  explicit, fresh sends omit the field, admission persists each account's
  own id when two accounts share the same provider-local message id, a
  restart-equivalent delivery pass submits exactly the persisted id, and
  the same-key replay lookup still precedes everything.
- **LUL-D03 FIXED — successful migration admission never retried draft
  hydration.** The only production hydrateDrafts() call rode mount-time
  layout resolution, which runs before refreshAuth prepares storage: on a
  v3→v4/v5 upgrade (or legacy migration, or recovered missing-owner
  mirror) the rows survive on disk but the meta store has no session, so
  the early loadDrafts transaction matches no metadata and returns
  nothing — and nothing hydrated again until a manual reload. A successful
  prepareOfflineOwner inside refreshAuth now triggers exactly one more
  hydrateDrafts(), driven by admission rather than polling; the existing
  generation/owner/liveness guards make it a no-op when nothing changed
  and it never clobbers a live draft ring. Dashboard regressions
  (fake-indexeddb): v3 and legacy-migration fixtures hydrate after
  authentication without a reload (attachments and send keys included), a
  live ring survives a later refresh, and a failed preparation publishes
  nothing while the parked rows stay intact on disk.
- **LUL-DOC-01 FIXED — verification-status drift reconciled.** The
  register, docs/reliability-boundaries.md, docs/gmail-read-reliability.md
  and the CI workflow comment no longer describe the durable outbox as a
  future branch, Gmail reads as an unmerged local patch, or the browser
  outbox job as never-run: PRs 21/22 are merged and are what the app runs,
  CI run 37278867051 passed all six jobs at e94e288, and the checked-in
  engine matches the recorded Neutron snapshot. SEND-01/SEND-03/lullmail-10
  moved from deferred to implemented-and-merged with deployment still
  unverified. Historical authoring-time notes are kept as history with a
  supersession pointer. Real-provider submission, production deployment,
  and the native upgrade/crash/quota/privacy matrices remain separate
  gates, and publish.needs is unchanged (making the browser suites a
  mandatory release gate is a release-policy call, not a documentation
  fix).

Not reopened (per standing decisions): GRAPH-02/PROVIDER-01 immutable-ID
preference remains the recorded architecture deferral — the new request
budget deliberately does not touch persisted Graph identities. Gmail's
JSON-route submission still sends the same rendered bytes the media-upload
budget bounds; a measured JSON-route threshold, live-mailbox acceptance,
and the standing WEB-02/WEB-03/OFF-02/DRAFT-02 matrices stay separate.

## Final engineering reconciliation (2026-10-07)

OPS-07: the PostgreSQL CI job now creates a separate product test database;
engine and product resets cannot contaminate the other suite. New workflow
execution remains a remote CI gate.

OPS-09: browser push subscriptions require public HTTPS endpoints, port 443,
no userinfo or fragment, no redirects, and public resolved dial addresses.
The transport pins each validated address at dial time. Private mail servers
remain an intentional supported configuration; JMAP advertised-origin policy
belongs upstream. Cross-pool account creation is already atomic through
putMirrorAccountTx; the older bridge deferral does not describe that path.

OPS-10: generated keys remain 32 random bytes and private key files remain
0600. Text overrides are compatibility inputs and are SHA-256-derived by the
cipher implementation; they are not treated as evidence of entropy. Operators
must retain the effective key with backups. Agent credentials intentionally
represent trusted full mail access within the existing auth-route denylist;
scoped automation principals and online key rotation are separate features.

F07 remains the deliberate JMAP read-only transport contract: unsupported
sending is rejected before acceptance and keeps the draft. GRAPH-02,
PROVIDER-01 and SYNC-02 still require a live Graph ID-translation migration;
GMAIL-03 and promotion-state migration require upstream engine interfaces.
No vendored engine changes were made in this pass. Live provider delivery,
production rollout and exhaustive browser crash/quota matrices are external
acceptance gates, not claims from synthetic fixtures.

Product migration assertions now scope columns and indexes to current_schema;
a foreign-schema outbox fixture verifies that unrelated tables cannot make a
rollback or upgrade assertion fail. This complements suite database isolation.

Final local verification for the 2026-10-07 tail: product PostgreSQL race run
passed 261 top-level tests (433 including subtests), with GOMAXPROCS=2 and
-p 1; engine PostgreSQL race run passed 246 top-level tests (310 including
subtests), with six live-IMAP oracle tests skipped for absent live configuration.
MCP race: 9 tests passed. Dashboard: 33 files / 316 tests, typecheck and build
passed. Chromium selection, all 24 keybind scenarios and outbox S1–S7 passed.
All three Go modules passed vet/build. These local receipts supersede the
historical PostgreSQL-pending labels; live provider and deployment gates remain.

## Product review round 3 (2026-10-07) — exact Undo, CID lifecycle, public push, product promotion hooks

Round 2 (lullmail-review-r2.md, aggregate patch cab452637a4453e0c94857f79079965738f9e10de9253b2673280d2476273771)
requested changes on three product items and separated upstream work from
product work. This round completes the product half in the working tree. The
tree was verified against that seal first: every one of the 36 candidate
paths matched byte-for-byte before this round's edits, and the vendored
mail-engine still has a zero-line diff.

R2-03 exact Undo — IMPLEMENTED (supersedes the tuple-equality closure wording
in the DATA-04/DATA-12 pass-7 entry above). Thread actions now capture a
durable, owner/account/message/thread/action-bound receipt (migration v9:
message_action_undo plus a mutation_revision sequence and BEFORE UPDATE
trigger on hey_messages bucket/read_at/set_aside_until). Restore accepts only
the action's 64-hex undo_token — client-supplied restore arrays are refused
with 422 — and consumes the authority in the same transaction that verifies
every message's revision against the snapshot's postimage. Revisions are
monotonic across all SQL writers, so an intentional same-value write still
advances authority: the A→B→C→B stale undo, consumed-token reuse, one
conflicting row (zero rows restored, authority retained), forged snapshots,
unclassified arrivals, thread/action mismatch, expiry and the 2000/2001 plus
snapshot-byte boundaries are all covered by real-PostgreSQL regressions
(message_undo_pg_test.go). The dashboard carries and presents only the token
(reader-snooze, BoardView, actions and keybind tests updated to the receipt
contract; a server that returns no authority is declined visibly, never
reconstructed client-side).

R2-04 CID lifecycle/bounds — IMPLEMENTED for inline raster references.
Body.tsx collects only CIDs the sanitized HTML actually references (exact
case-sensitive normalization; malformed percent-escapes and unmatched
brackets refused), selects the first eligible MIME part per CID deterministically,
tracks every allocated blob URL independently, revokes overwritten and
discarded URLs immediately and on teardown, and stops issuing further
requests once the 20 MiB aggregate or 10 MiB per-image budget is exhausted
(streaming may overshoot by the just-delivered chunk; that practical bound is
documented in code). Tests cover duplicate IDs, unreferenced parts, lying
metadata at cap−1/cap/cap+1, aggregate exhaustion stopping the next fetch,
abort/owner-change cancelling before publication, and navigation reclaiming
every allocation.

R2-05 public push-address policy — IMPLEMENTED. push_egress.go now rejects
0.0.0.0/8 (including nonzero 0/8 hosts), 6to4 2002::/16 and Teredo 2001::/32
alongside the prior special-use set, keeps HTTPS/443, no userinfo/fragment,
no redirects, no environment proxies, and pins dial to the validated
addresses. The DNS validation and checked-IP dial paths are exercised through
injected lookup/dial seams: mixed public/private answers in either order
refuse before dialing, redirects are refused, and rejected URLs never reach
DNS or dial.

Graph identity promotion, product half — IMPLEMENTED AS PRODUCT HOOKS, ENGINE
CONTRACT PENDING (supersedes any impression that R2-01/R2-02 closed).
identity.go carries admitIdentityWrite (owner/account fence inside the
caller's transaction), remapProductIdentity (hey_messages, push_deliveries,
message_action_undo rows plus canonical re-sort of undo snapshots, refusing
thread-identity changes), graphReferenceInventory (every retained reference
including undo snapshot members and sealed outbox ReplyParent/request
payloads; non-Graph namespaces refuse), and bindGraphMailbox (verified-key
binding that refuses closed until the upstream verification contract exists).
New Graph connections capture the /me immutable id at OAuth time (redirect
hardened, id-less providers refused; migration v10 stores graph_mailbox_key).
These hooks run on an explicit product-owned transaction interface satisfied
by *sql.Tx today; the previous session had drafted them against engine APIs
(mail.OpenWithGraphIdentityPolicy, dialer.Policy, store.ResolveIdentity/
GraphIdentityFormat/MigrateGraphIdentity, graph.WithIdentityPreference) that
do not exist in the vendored engine. Those phantom-contract call sites were
removed — including the outbox GraphIdentityFormat gate and the alias-
resolving adapter/HTTP plumbing — because the vendored engine is never
edited in this repo and Neutron is outside this lane. Real-PostgreSQL
regressions (identity_pg_test.go) drive the hooks through one transaction in
the engine's replacement-before-retirement shape: all product references move
with the replacement envelope, a refused thread change rolls back mirror and
product state together, remapped undo receipts still restore their exact
preimage, and the inventory/binding refusals hold. Atomic promotion itself
(R2-02), bounded translateExchangeIds with per-account format state (R2-01)
and JMAP advertised-origin enforcement (R2-06) remain upstream-first work:
implement in Neutron, re-vendor under mail-engine/VENDOR.md, then wire the
hooks in mail.go. R2-07 (constraint OID scoping), R2-08 (gray-matter chain)
and R2-09 (attachment tri-state; the dashboard renders an honest unknown chip
once the server can send it — the engine column does not exist yet) also
remain upstream. R2-10's product half landed: outbox admission renders through
the production renderer and refuses unsplittable headers with 422 before any
durable row exists.

Fail-before evidence for this round, run against the preserved r2 candidate
tree: the push predicate accepted 0.1.2.3, ::ffff:0.1.2.3, 2002::1 and
2001::1; the ABA sequence (imbox→feed, then later→feed, then the stale
restore array) silently overwrote the later deliberate Feed choice; and the
reader leaked the overwritten duplicate-CID blob (three allocations, two
revocations) while also fetching an unreferenced part. All three now fail
their r3 regressions and pass on this tree.

Validation (this round, GOMAXPROCS=2, -p 1, count=1): product
LULL_TEST_DATABASE_URL PostgreSQL race run passed all tests including the
new undo/identity regressions; engine NEUTRON_MAIL_TEST_DATABASE_URL race
run passed all six modules with the six live-IMAP oracles still skipped for
absent live configuration; MCP race passed 9/9; go vet/build clean for all
three modules; dashboard 33 files / 325 tests passed three consecutive runs,
typecheck and the 16-page static build passed; Chromium selection passed,
all 24 keybind scenarios and 23 help rows passed with the receipt-based
undo expectations, and outbox S1–S7 including S5b/S5c passed (one S5b
sign-in-gate click timed out under a concurrently loaded host and passed
cleanly on the two following runs; the failed receipt is retained, not
counted). No commits, pushes or engine edits; live provider, deployment and
upstream-engine gates remain external.

## Security review follow-up (2026-11-03, branch security/review-2026-11-03)

- Dashboard CSP: `script-src` no longer allows `'unsafe-inline'`. Each served
  HTML page lists the SHA-256 of its inline scripts (theme bootstrap and
  speculation rules), computed once per page from the embedded build; every
  other response gets `script-src 'self'`. Mail-body and compose-preview
  iframes already carried their own `script-src 'none'` policy.
- Agent tokens: newly minted tokens default to `mail:read`. `mail:send`,
  `mail:act` and `agent:manage` must be requested by name (the dashboard asks
  for send and act explicitly). Existing rows, the migration-v12 column
  default, and rotation (inherits the predecessor's scopes) are unchanged.
  docs/agent-tokens-contract.md decision 1 updated.

## Independent review round (2026-11-14) — all findings FIXED

Three scoped read-only reviews (auth and HTTP boundary; mail classification
and derivation; the dashboard client) ran against `3cc7ff1` plus the Sent
bucket work. Nothing below is open; this entry records what was found so a
later round does not rediscover it. No report file exists for this round —
the findings were delivered in session and are summarised here.

Mail data (`internal/app/classify.go`, `briefing.go`):

- **A snoozed sent-only thread never came back.** The sweep returned it to
  the Imbox and the classifier's heal filed it under Sent on the next pass.
  FIXED: the heal leaves a returned snooze alone when nobody else has
  written in the thread.
- **Owner mail classified mid-sync stayed filed as sent.** A note to self
  whose Sent copy synced first was marked sent and read, and nothing moved
  it back when the Inbox copy landed. FIXED: a reverse heal returns sent
  rows with Inbox membership to the Imbox, unread.
- **Undo of a thread move answered 409 after a classify pass.** The move
  rewrote the owner's sent rows, the heal rewrote them back, and the
  revision check failed. FIXED: bucket moves leave `sent` rows alone
  (a snooze still takes the whole thread).
- **"You're waiting" ignored answers outside the Imbox, and trashed mail.**
  FIXED: the thread's Imbox mail must not be in Trash, and a later message
  from anyone else in any non-blocked bucket ends the wait.
- **The mailbox lens changed who counted as the owner.** FIXED: every
  owner address is loaded regardless of the lens.

Auth (`internal/app/auth.go`, `password.go`, `reauth.go`):

- **Sign-in endpoints revealed whether a login name exists**, four ways:
  differing recovery-code text; 429 "Busy" for a known name vs 401 for an
  unknown one under KDF saturation; one lock bucket shared by every unknown
  name; a TOTP budget only real names could exhaust. FIXED: one recovery
  message; the dummy verify reports saturation and answers Busy; unknown
  names hold their own (digested, capped) lock and TOTP state.
- **First-run setup routes were outside the per-host limiter.** Only
  exploitable with an operator-chosen short `LULL_TOKEN`. FIXED: the three
  bootstrap handlers are throttled, and a wrong setup bearer is charged.

Dashboard (`dashboard/src/app/`):

- **A `<template data-mail-body>` in a message's head returned the mail
  unsanitized** (links, forms, handlers, remote images uncounted). The
  reading frame's sandbox and CSP still held — no script ran and no image
  loaded — but the sanitizer was bypassed as a layer. FIXED: wrappers are
  taken by position, opaque containers (`template`, `noscript`, raw-text
  relics) are removed, and stray marker attributes are stripped.
- **The phone's More sheet did not fence global shortcuts or focus.** FIXED:
  it counts as an overlay and keeps Tab inside.
- **A Trash inside its undo window was lost on sign-out.** FIXED: sign-out
  flushes pending moves first.
- **"Always load images for this sender" survived sign-out.** FIXED: it is
  cleared with the rest of the owner's local state.
- Swipe-to-Done slid the row away and back; a second finger stranded a row
  mid-swipe; tapping the current tab left the sheet open; a toast covered
  the docked bulk bar. All FIXED.
