# Tasks — Searcharr

**Feature** `001-automate-media-search` · [Specification](spec.md) · [Plan](plan.md) · [Research](research.md) · [Data model](data-model.md) · [Decision trees](diagrams/README.md) · [Quickstart](quickstart.md)

Paths in tasks start at the repository root. `[P]` marks independent work in the
[parallel groups](#parallel-execution). Story labels follow the specification.
Write the tests for each story first and confirm they fail for the intended reason.
Run the affected tests with the race detector and the relevant browser checks at
each checkpoint. Use synthetic data, simulated apps and disposable PostgreSQL only. Follow the
[constitution](../../.specify/memory/constitution.md) for recovery and offline tests.

## Phase 1 — Setup

Prepare the Go project and shared test fixtures.

- [X] T001 Initialize `github.com/cornfeedhobo/searcharr` for Go 1.26 in `go.mod`, pin the plan’s pgx/v5, x/crypto and x/text dependencies, record checksums in `go.sum` and create `cmd/searcharr/main.go`.
- [X] T002 [P] Build Sonarr v4 and Radarr v6 API v3 stubs in `tests/fakearr/server.go` with synthetic libraries, seeded responses, request counts, mutable queue and profile data, and the ability to drop a reply after recording the request.
- [X] T003 [P] Build disposable PostgreSQL 17 fixtures in `tests/integration/database_test.go`. Refuse absent or aliased test databases before cleanup. Support isolated runs, failed migrations and lost commit acknowledgements.
- [X] T004 [P] Test the plan’s environment defaults, invalid configuration, proxy trust, time zones, required AUTH_PASSWORD and secret redaction in `cmd/searcharr/config_test.go`, then implement parsing in `cmd/searcharr/config.go`.
- [X] T005 [P] Pin chromedp for Go browser tests in `go.mod`, isolate ports and fixtures in `tests/browser/fixtures_test.go` and document reproducible setup and run commands in `tests/browser/README.md`.

**Checkpoint** The module builds and each harness can load isolated fixtures without contacting a live library.

## Phase 2 — Foundations

Complete this phase before any story. FR-012 applies to every mutation.

### Tests

- [X] T006 [P] Test DB-01, DB-06, DB-07 readiness, startup storage failure, competing processes and ownership loss in `tests/integration/startup_test.go`. Assert rollback and zero upstream writes before readiness. Reject missing, empty and malformed password configuration without printing credentials or hashes. Verify 200 → 503 → 200 with ownership retained and shutdown on ownership loss.
- [X] T007 [P] Test API base paths, URL and key pairing, deadlines, malformed replies, refusals, redirects, lost replies and redaction in `internal/arr/client_test.go`. Distinguish complete 2xx JSON objects from empty, truncated, malformed and non-object replies. Assert one observed mutation and no credential forwarding.
- [X] T008 [P] Test migrations against the field definitions, foreign keys, cascades, retained references and indexed list queries in `tests/integration/schema_test.go`.

### Implementation

- [X] T009 Implement the pgx pool, dedicated advisory lock session, lock monitoring, migration runner and transactional version ledger in `internal/store/postgres.go`. Reject incompatible schemas and finalize transactions on cancellation.
- [X] T010 Create `internal/store/migrations/001_instances.sql` with destination uniqueness and the model’s connection and settings constraints for [`app_settings.key`](data-model.md#tables), [`app_settings.value`](data-model.md#tables), [`instances.id`](data-model.md#tables), [`instances.name`](data-model.md#tables), [`instances.type`](data-model.md#tables), [`instances.url`](data-model.md#tables), [`instances.api_key`](data-model.md#tables), [`instances.enabled`](data-model.md#tables), [`instances.search_missing_enabled`](data-model.md#tables), [`instances.search_upgrades_enabled`](data-model.md#tables), [`instances.interval_minutes`](data-model.md#tables), [`instances.retry_hours`](data-model.md#tables), [`instances.rate_window_minutes`](data-model.md#tables), [`instances.rate_cap`](data-model.md#tables), [`instances.missing_per_run`](data-model.md#tables), [`instances.upgrades_per_run`](data-model.md#tables), [`instances.seconds_between_actions`](data-model.md#tables), [`instances.hours_after_release`](data-model.md#tables), [`instances.search_order`](data-model.md#tables), [`instances.missing_mode`](data-model.md#tables), [`instances.upgrade_source`](data-model.md#tables), [`instances.quiet_start`](data-model.md#tables), [`instances.quiet_end`](data-model.md#tables), [`instances.search_again_after_profile_change`](data-model.md#tables), [`instances.checked_search`](data-model.md#tables), [`instances.checked_search_settings`](data-model.md#tables), [`instances.dry_run_round`](data-model.md#tables), [`instances.dry_run_round_started_at`](data-model.md#tables), [`instances.profile_fingerprints`](data-model.md#tables), [`instances.profile_fingerprints_baseline`](data-model.md#tables), [`instances.connection_status`](data-model.md#tables), [`instances.last_seen_at`](data-model.md#tables), [`instances.created_at`](data-model.md#tables), [`instances.updated_at`](data-model.md#tables).
- [X] T011 Create `internal/store/migrations/002_history.sql` with ownership, command states and verification indexes for [`search_history.id`](data-model.md#tables), [`search_history.instance_id`](data-model.md#tables), [`search_history.instance_name`](data-model.md#tables), [`search_history.skill`](data-model.md#tables), [`search_history.wanted_count`](data-model.md#tables), [`search_history.triggered_count`](data-model.md#tables), [`search_history.verified_count`](data-model.md#tables), [`search_history.started_at`](data-model.md#tables), [`search_history.finished_at`](data-model.md#tables), [`search_history.status`](data-model.md#tables), [`search_history.error_message`](data-model.md#tables), [`search_history_items.id`](data-model.md#tables), [`search_history_items.run_id`](data-model.md#tables), [`search_history_items.title`](data-model.md#tables), [`search_history_items.arr_id`](data-model.md#tables), [`search_history_items.item_type`](data-model.md#tables), [`search_history_items.command_id`](data-model.md#tables), [`search_history_items.command_status`](data-model.md#tables), [`search_history_items.cache_key`](data-model.md#tables), [`search_history_items.created_at`](data-model.md#tables), [`search_history_items.verified_at`](data-model.md#tables), [`search_history_items.last_checked_at`](data-model.md#tables).
- [X] T012 [P] Create `internal/store/migrations/003_progress.sql` with progress ownership, pause keys and lookup indexes for [`searched_items.id`](data-model.md#tables), [`searched_items.instance_id`](data-model.md#tables), [`searched_items.cache_key`](data-model.md#tables), [`searched_items.title`](data-model.md#tables), [`searched_items.item_type`](data-model.md#tables), [`searched_items.searched_at`](data-model.md#tables), [`searched_items.profile_fingerprint`](data-model.md#tables), [`searched_items.grabbed_at`](data-model.md#tables), [`searched_items.no_results_at`](data-model.md#tables), [`searched_items.history_item_id`](data-model.md#tables), [`checked_search_pauses.instance_id`](data-model.md#tables), [`checked_search_pauses.cache_key`](data-model.md#tables), [`checked_search_pauses.failures`](data-model.md#tables), [`checked_search_pauses.paused_until`](data-model.md#tables).
- [X] T013 [P] Create `internal/store/migrations/004_decisions.sql` with decision relationships and review indexes for [`checked_search_log.id`](data-model.md#tables), [`checked_search_log.instance_id`](data-model.md#tables), [`checked_search_log.run_id`](data-model.md#tables), [`checked_search_log.mode`](data-model.md#tables), [`checked_search_log.skill`](data-model.md#tables), [`checked_search_log.arr_id`](data-model.md#tables), [`checked_search_log.cache_key`](data-model.md#tables), [`checked_search_log.title`](data-model.md#tables), [`checked_search_log.created_at`](data-model.md#tables), [`checked_search_log.outcome`](data-model.md#tables), [`checked_search_log.arr_pick`](data-model.md#tables), [`checked_search_log.pick`](data-model.md#tables), [`checked_search_log.pick_indexer`](data-model.md#tables), [`checked_search_log.pick_score`](data-model.md#tables), [`checked_search_log.pick_size`](data-model.md#tables), [`checked_search_log.pick_quality`](data-model.md#tables), [`checked_search_log.candidates`](data-model.md#tables), [`checked_search_log.error_message`](data-model.md#tables), [`checked_search_log.profile_fingerprint`](data-model.md#tables), [`checked_search_log.profile_id`](data-model.md#tables), [`checked_search_log.dry_run_round`](data-model.md#tables), [`checked_search_log.settings_fingerprint`](data-model.md#tables).
- [X] T014 [P] Create `internal/store/migrations/005_activity.sql` and implement redacted activity writes and pruning in `internal/store/activity.go` for [`activity_log.id`](data-model.md#tables), [`activity_log.instance_id`](data-model.md#tables), [`activity_log.instance_name`](data-model.md#tables), [`activity_log.level`](data-model.md#tables), [`activity_log.skill`](data-model.md#tables), [`activity_log.message`](data-model.md#tables), [`activity_log.created_at`](data-model.md#tables).
- [X] T015 [P] Implement separate signing and encryption keys, authenticated API key storage, atomic external secret adoption, session invalidation and startup verification in `internal/store/secrets.go`.
- [X] T016 [P] Implement the shared API v3 client in `internal/arr/client.go`. Bind each request to one connection snapshot, reject redirects, enforce deadlines, classify ambiguous writes and prevent replay or secret leakage.
- [X] T017 Embed and apply the migrations. Require configured credentials before startup. Wire initialization, [public readiness](contracts/http.md#readiness), independent liveness, mutation refusal, cancellation and graceful shutdown in `cmd/searcharr/main.go` and `internal/web/server.go`. Run the startup suite with migrations in numeric order.

**Checkpoint** One process starts on a fresh database and restarts cleanly. Failed setup or ownership loss prevents new writes.

## Phase 3 — User Story 1 · Connect and control a library (P1, MVP)

**Goal** Authenticate one operator and manage independent connections under [FR-001 and FR-002](spec.md#functional-requirements).

**Independent test** Sign in on two devices. Manage one online and one offline stub without running a search. Seed a pending command and progress, move the library, then restart. Check preserved state, key isolation, pause, deletion and global logout.

### Tests

- [X] T018 [P] [US1] Test WEB-01 under the [access contract](contracts/http.md#access-and-sessions) in `internal/web/auth_test.go`. Use a controlled clock just before and at eight hours and 30 days. Cover polling, restoration without renewal, credential changes, throttling, proxy handling, local redirects, cross-site rejection and global revocation.
- [X] T019 [P] [US1] Test [instance routes](contracts/http.md#routes), validation, busy deletion, WEB-05, WEB-06 and DB-08 in `tests/integration/instances_test.go`. Race creates and edits, include disabled duplicates, and check preserved progress and pending IDs after a move.
- [X] T020 [P] [US1] Automate WEB-01, WEB-02, WEB-05 and WEB-06 for connection management in `tests/browser/instances_test.go`. Exercise masked keys, address edits with each prerequisite missing, confirmation reset, offline status, expiry during polling and two-device logout.

### Implementation

- [X] T021 [US1] Implement validated instance storage and masked responses in `internal/store/instances.go` and typed checked settings in `internal/checked/settings.go`. Apply [PUT merge rules](contracts/http.md#instance-configuration), fixed type and URL normalization. Lock edits, require a fresh key and request-only `confirm_same_library` for moves, and map only destination conflicts to 409.
- [X] T022 [US1] Implement credential checks, throttling, signed cookies, fixed eight-hour sessions, restoration within the original 30 days, revocation on credential change and global logout, origin and proxy checks, and page, HTMX and API authentication in `internal/web/auth.go` and `internal/web/templates/login.html`.
- [X] T023 [US1] Implement connection tests, independent health polling, last contact, enabled state, revision tracking and safe cancellation on disable or delete in `internal/search/instances.go`. Restore scheduling after a busy deletion timeout.
- [X] T024 [US1] Wire authenticated instance CRUD, test, status, toggle and skill toggle handlers in `internal/web/instances.go`. Refresh runtime state only after commit. Preserve the instance ID and existing work across confirmed moves.
- [X] T025 [US1] Embed the dashboard, forms, help, status polling, move confirmation and deletion confirmation in `internal/web/templates/dashboard.html`, `internal/web/templates/instances.html`, `internal/web/templates/card.html` and `cmd/browser/main_js.go`. Serve local assets through `internal/web/server.go`.

**Checkpoint** SC-001 passes for the available surfaces. US2 adds actual command polling after a move.

## Phase 4 — User Story 2 · Find missing media and upgrades (P1)

**Goal** Run bounded searches and reconcile their outcomes under FR-003, FR-004 and FR-005.

**Independent test** Use a controlled clock and seeded libraries. Race both jobs for one slot, drop a command reply, move an instance carrying a pending command and restart during verification. Check exact targets, request counts and block ownership.

### Tests

- [X] T026 [P] [US2] Test SCH-01–03, DB-05 and the [manual trigger API](contracts/http.md#routes) in `internal/search/scheduler_test.go` and `internal/web/triggers_test.go`. Include DST, zero limits, shared capacity, edits, busy responses, force and cancellation. Test [shared spacing](contracts/scheduling.md#shared-spacing) at 1.999 and 2 seconds, zero delay, cancelled waits and independent instances.
- [X] T027 [P] [US2] Encode SCH-04–08 in `internal/search/selection_test.go` using seeded page order, grouped targets, anime, cutoff and monitored sources, profile fingerprints and retry boundaries.
- [X] T028 [P] [US2] Test SCH-09–12, SCH-13, SCH-14, DB-03, DB-07 and DB-09 in `tests/integration/commands_test.go`. Compare refusals, lost replies and [2xx responses](contracts/scheduling.md#ordinary-command-responses). With cap one and retry zero, an unknown result permits no poll and only a later force can send after the window expires. Inject rollback and lost commit acknowledgement. Verify 70 healthy commands behind 50 failures in three passes. Fail the selection count write before any search. Restart twice across every recovery status and verify [partial run counts](contracts/scheduling.md#interrupted-selections) without resubmission. Complete WEB-05 by polling a seeded pending command only at the new address after a move.
- [X] T029 [P] [US2] Exercise WEB-02 job controls, countdown, busy, quiet and offline states against simulated apps in `tests/browser/search_test.go`.

### Implementation

- [X] T030 [US2] Implement complete profile refresh, canonical fingerprints, fallback snapshots, eligibility and batched progress lookups in `internal/search/profiles.go` and `internal/store/progress.go` per [retry rules](contracts/scheduling.md#retry-and-profile-rules).
- [X] T031 [P] [US2] Implement [missing selection](contracts/scheduling.md#missing-titles), page budgets, availability, release delays, ordering, anime limits and actual command scope in `internal/search/missing.go`.
- [X] T032 [P] [US2] Implement [upgrade selection](contracts/scheduling.md#upgrades), monitored score sampling, cutoff fallback, source failures and cross-source deduplication in `internal/search/upgrades.go`.
- [X] T033 [US2] Implement native payloads and [submission outcomes](contracts/scheduling.md#history-verification-and-recovery) in `internal/search/commands.go` and `internal/store/history.go`. Commit `wanted_count` after selection before any search. Stop on failure. Persist item and progress together. A valid 2xx object without an ID counts as triggered and expires without a block. A lost or unreadable reply charges one slot and records terminal `unknown` with a normal block, no polling and no triggered or verified increment. Repair ambiguous commits without replaying the POST.
- [X] T034 [US2] Implement [bounded per-instance command polling and startup reconciliation](contracts/scheduling.md#history-verification-and-recovery), ownership-safe block release and retention in `internal/search/verify.go`, `internal/store/history.go` and `internal/store/housekeeping.go`. Advance the in-memory cursor even on errors without changing failed-read timestamps. Keep the committed `wanted_count`. Recompute triggered and verified counts and settle interrupted runs atomically. Preserve terminal errors, open work and current rounds.
- [X] T035 [US2] Integrate both jobs, startup recovery, verification and hourly pruning in `internal/search/run.go`, `internal/search/scheduler.go` and `cmd/searcharr/main.go`. Enforce [cadence, reservations, spacing and cancellation](contracts/scheduling.md#scheduling-and-control). Atomically coordinate rate reservations and monotonic start times across both jobs per instance. Keep usage and spacing across edits and enable cycles. Stop before the next action on storage loss. Allow force past ordinary retry blocks only when capacity remains.
- [X] T036 [US2] Expose trigger, health and verification commands in `internal/web/triggers.go`. Connect job state, controls, countdown and latest totals in `internal/web/templates/card.html` and `cmd/browser/main_js.go`.

**Checkpoint** SC-002 passes. An unverified submission with an ID survives restart. A lost reply charges one slot and leaves a normal retry block.

## Phase 5 — User Story 3 · Inspect results and manage retries (P1)

**Goal** Provide searchable results, live logs and scoped progress controls under FR-006 and FR-007.

**Independent test** Seed two libraries with matching titles, submitted and settled commands, pauses and preview records. Page through results, clear history, reset one instance and disconnect a slow viewer. Check counts, surviving records and the other viewer on both screen sizes.

### Tests

- [X] T037 [P] [US3] Test [list and stream contracts](contracts/http.md#lists-counts-and-streams) in `tests/integration/views_test.go`. Cover literal filters, consistent totals, concurrent resets, retention, stalled viewers, disconnects and live stream closure on expiry and revocation. Verify DB-04 preservation and DB-09 owner removal through HTTP history clearing.
- [X] T038 [P] [US3] Automate WEB-03 and WEB-04 for history, progress, logs, help and navigation in `tests/browser/views_test.go`. Check keyboard focus, touch controls, confirmations, reconnect and local times at 390 × 844 and 1280 × 800.

### Implementation

- [X] T039 [US3] Implement parameterized snapshot queries, stable ordering, activity filtering, safe history clearing and serialized global or per-instance progress and pause resets in `internal/store/views.go`. Keep current previews and pending verification intact.
- [X] T040 [US3] Connect activity writes to bounded live subscriptions in `internal/web/stream.go` and `internal/store/activity.go`. Filter debug output, redact secrets, send keepalives and release subscribers on disconnect, session expiry, revocation or shutdown.
- [X] T041 [US3] Wire history, items, searched counts, progress, activity, stream and clear routes in `internal/web/views.go`. Validate filters and pagination, report protected runs and expose unknown outcomes distinctly.
- [X] T042 [US3] Build filtered list pages, live logs, confirmations, mobile navigation and help in `internal/web/templates/history.html`, `internal/web/templates/searched.html`, `internal/web/templates/logs.html`, `internal/web/templates/help.html`, `cmd/browser/main_js.go` and `internal/web/static/app.css`.

**Checkpoint** SC-003 passes for connected pages. Repeat the viewport checks as US4 and US5 add pages.

## Phase 6 — User Story 4 · Preview and apply release checks (P2)

**Goal** Compare release choices without grabbing, then allow one safe active grab under FR-008 and FR-009.

**Independent test** Replay the same synthetic releases in both modes. Change the queue, file, monitoring or assigned profile between selection and submission. Reset a round during export. Verify zero preview or stale grabs, one valid grab and consistent CSV rows.

### Tests

- [X] T043 [P] [US4] Cover CHK-01 and CHK-04–06 in `internal/checked/rules_test.go` with synthetic reference vectors in `tests/testdata/releases/rules.json`. Test merged defaults, normalization, namesakes, episode scoring, numbering and fingerprints.
- [X] T044 [P] [US4] Exercise CHK-02, CHK-03, CHK-07–09, CHK-11 and DB-02 in `tests/integration/checked_test.go`. Repeat SCH-03 with interactive searches and verify a grab takes no extra slot or delay. Mutate movie, episode and series monitoring independently, change either assigned profile, omit safety fields and inject cancellation, lost replies and transaction failures.
- [X] T045 [P] [US4] Test CHK-10, DB-04 and the [review and CSV API](contracts/http.md#lists-counts-and-streams) in `tests/integration/export_test.go`. Race export with reset, clear and expiry. Compare list and CSV for both current_round values across instances, including active decisions. Check snapshot consistency, row counts, formula escaping, redaction and cancellation.
- [X] T046 [P] [US4] Extend WEB-01, WEB-03 and WEB-04 to preview, active mode warnings, filtered comparisons, export and reset in `tests/browser/checked_test.go`.

### Implementation

- [X] T047 [US4] Implement round changes, atomic decisions, pauses, history, cache and season holds in `internal/store/decisions.go`. Integrate [eligibility and retention](contracts/checked-search.md#outcomes-and-persistence) in `internal/store/progress.go` and `internal/store/housekeeping.go`.
- [X] T048 [US4] Implement shared normalization, file comparison, candidate gates, canonical settings fingerprints and reusable rule inputs in `internal/checked/normalize.go`, `internal/checked/candidates.go` and `internal/checked/settings.go`.
- [X] T049 [P] [US4] Implement [Radarr decisions](contracts/checked-search.md#radarr) for title variants, years, fallback titles and conflicting movie IDs in `internal/checked/radarr.go`.
- [X] T050 [P] [US4] Implement [Sonarr decisions](contracts/checked-search.md#sonarr) for suffixes, publication timing, namesakes, episode scoring and numbering evidence in `internal/checked/sonarr.go` and `internal/checked/episodes.go`.
- [X] T051 [US4] Implement [preflight and preview](contracts/checked-search.md#run-sequence) in `internal/checked/runner.go` and `internal/search/run.go`. Persist the selected count before searching. Use the shared spacing and rate reservation once per interactive search, with no extra delay for a grab. Apply budgets, context caching, health checks, round membership and ordered comparisons. Ensure preview issues no queue reads or grabs.
- [X] T052 [US4] Implement active selection in `internal/checked/active.go` and `internal/checked/runner.go`. Before the single grab, reload queue, file, monitoring and assigned profile for the movie or both episode and series. Record changes without progress, pause on incomplete reads, honor cancellation and protect possible grabs without retry or fallback.
- [X] T053 [US4] Implement mode controls, warnings, current-round and difference filters, change indicators, independent round reset and snapshot CSV streaming in `internal/store/decisions.go`, `internal/web/checked.go`, `internal/web/templates/checked.html` and `internal/web/templates/instances.html`.

**Checkpoint** SC-004 passes, including a stale target with unchanged file and queue, and a lost grab reply with two passing releases.

## Phase 7 — User Story 5 · Resolve blocked downloads (P2)

**Goal** Review blocked downloads and require explicit, conflict-free action under FR-010 and FR-011.

**Independent test** Simulate grouped downloads, a partial queue, changed proposals, concurrent confirmations and lost replies. Count remote writes, advance the clock through guard expiry and verify import evidence without a real client.

### Tests

- [X] T054 [P] [US5] Cover IMP-01–04 for queue grouping, partial counts, startup state, file locks, stable proposal keys and advisory warnings in `internal/imports/proposal_test.go`.
- [X] T055 [P] [US5] Test [import routes](contracts/http.md#imports), IMP-05–09 and IMP-11–13 in `tests/integration/imports_test.go`. Race submissions and edits, verify evidence polling, redact errors and drop recorded POST and DELETE replies. Exercise [history matching](contracts/imports.md#history-matching) with stale, unrelated, malformed and mixed events and equal instants with different offsets. Check guards at 599 and 600 seconds with fresh tokens. With unchanged queue data, reject both a replay and a second tab’s earlier token after success. Cover scope mismatches, expiry, edits and restart.
- [X] T056 [P] [US5] Automate IMP-04, IMP-10, WEB-03 and WEB-04 in `tests/browser/imports_test.go`. Exercise warnings, cancellation, duplicate clicks, delayed confirmation replay, fresh review after rejection, stale responses, lost browser replies, partial counts and polling deadlines.

### Implementation

- [X] T057 [US5] Build grouped downloads, queue limits, startup probes, partial counts and cache invalidation in `internal/imports/queue.go` per [queue rules](contracts/imports.md#queue-and-counts).
- [X] T058 [US5] Implement bounded proposal reads, video qualification, locks, canonical proposal keys and [advisory verdicts](contracts/imports.md#advisory-verdict) using shared release rules in `internal/imports/proposal.go`. Keep warnings separate from locks.
- [X] T059 [US5] Implement per-download exclusion, live queue and command reads, fresh proposal validation, revision checks and atomic single-use token consumption before import or discard in `internal/imports/actions.go`. Bind tokens to instance, revision and download. Enforce expiry and invalidate outstanding tokens on consumption. Rebuild payloads from upstream records and honor the confirmed blocklist choice.
- [X] T060 [US5] Implement distinct lost-reply guards in `internal/imports/actions.go` before releasing exclusive access. Guard both actions on uncertain discard for the full 600 seconds. Keep that guard across edits and queue refreshes. Require new confirmation and checks after expiry. Allow early release only for an uncertain import with new matching evidence. Never replay writes.
- [X] T061 [US5] Track submitted imports. Require stable app lifetime, a clear queue and an import event matching the exact download ID at or after upstream `queued` time. Compare UTC instants. Log terminal outcomes once in `internal/imports/status.go` per [import outcomes](contracts/imports.md#import-outcomes).
- [X] T062 [US5] Wire list, count, proposal, import, status and discard handlers with safe HTTP errors in `internal/web/imports.go`. Issue tokens on download review, require them for both writes and return 409 on replay. Invalidate stale tokens, views and tracking on committed instance changes in `internal/web/instances.go` without releasing active guards.
- [X] T063 [US5] Implement grouped cards, dashboard and navigation counts, queue links, bounded proposal loading, token-backed confirmations requiring fresh review on replay, uncertainty guidance and timed polling in `internal/web/templates/imports.html`, `internal/web/templates/dashboard.html` and `cmd/browser/imports_js.go`.

**Checkpoint** SC-005 passes. Every valid confirmation sends one mutation. Cancellation, staleness, replay and conflicts send none. Validation reads are allowed.

## Phase 8 — Polish and cross-cutting validation

- [X] T064 [P] Package the non-root service with CA certificates, zone data, verified local assets and license records in `Dockerfile` and `internal/web/static/NOTICE`. Require AUTH_PASSWORD without a fallback. Provide separate database volume and external DSN examples in `compose.yaml` and `.env.example`.
- [X] T065 [P] Describe all HTTP routes, authentication, response headers, confirmation fields and error states in `internal/web/static-spec/openapi.yaml`. Serve the schema and docs behind login in `internal/web/server.go` and check access in `internal/web/server_test.go`.
- [X] T066 [P] Document required credentials, fixed session expiry, readiness, confirmation tokens, connection moves, eligibility changes, proxy timeouts, restart limits, migration recovery, cutover and rollback in `README.md`. Preserve the links to the design and decision trees.
- [X] T067 Add Go race, PostgreSQL readiness and ownership-loss tests, isolated browser and amd64/arm64 image checks in `.github/workflows/ci.yml`. Use synthetic credentials and simulated apps throughout.
- [X] T068 Run the [quickstart](quickstart.md) against a clean install, rehearse outage recovery and rollback, and record all five stories, DB-01–09, request counts, redacted traces, viewport results and deviations in `tests/acceptance.md`.

**Checkpoint** All 53 numbered scenarios and SC-001 through SC-005 pass. Document differences from the pinned reference before cutover.

## Dependencies and execution order

```mermaid
flowchart LR
    Setup --> Foundations --> US1
    US1 --> US2
    US1 --> US3
    US2 --> US4
    US3 --> US4
    US4 --> US5 --> Release
```

- US2 needs connection ownership and credentials. US3 can use seeded records after US1. Coordinate edits to shared web assets and repeat the pending-work checks with US2 running.
- US4 integrates the US2 scheduler and US3 review pages. US5 reuses US4 movie and episode rules.
- Apply migrations in numeric order. Each story’s implementation follows its tests. Integrate endpoints after storage and services, then validate the story before advancing priority.

## Parallel execution

Use ID order within each phase except for these groups. US2 and US3 may overlap after US1.

| Phase | Start together | Prerequisite |
|---|---|---|
| Setup | T002–T005 | T001 |
| Foundations | T006–T008 | Setup complete |
| Foundations | T012–T016 | T011, with migrations applied together in T017 |
| US1 | T018–T020 | Foundations complete |
| US2 | T026–T029 | US1 complete |
| US2 | T031 and T032 | T030 |
| US3 | T037 and T038 | US1 complete, using seeded records |
| US4 | T043–T046 | US2 and US3 complete |
| US4 | T049 and T050 | T048 |
| US5 | T054–T056 | US4 complete |
| Release | T064–T066 | All five stories complete |

## Implementation strategy

1. **MVP** Complete T001–T025. Demonstrate sign-in, safe connection changes and health without search traffic.
2. **First automation increment** Deliver US2 and US3 with ordinary search and operator-visible recovery. Disable unfinished actions and reject unsupported modes. Never silently switch a preview to a live search.
3. **Checked searches and manual actions** Validate preview before enabling active grabs. Add confirmed imports and discards last. Recheck all browser workflows and run Phase 8 before live cutover.
