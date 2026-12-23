# Implementation Plan — Searcharr

**Branch** `001-automate-media-search` · **Date** 2026-12-23 · [Specification](spec.md)

## Summary

Implement one Go service for missing and upgrade searches, release checks and
operator-confirmed imports and discards across Sonarr and Radarr libraries.
Use PostgreSQL for durable state. Preserve the reference workflows and validate
decisions against synthetic upstream responses before enabling any live writes.

### Searcharr changes to the reference workflows

Follow the [specification](spec.md) and its linked contracts. Use synthetic
fixtures alongside the pinned reference cases in [research](research.md).

| Decision | Expected result | Acceptance |
|---|---|---|
| Move an existing library | Require a fresh key and explicit confirmation. Preserve progress and pending searches. A different library or app type needs a new instance | WEB-05, DB-08 |
| Save a duplicate type and normalized URL | Reject the second save even when disabled or racing another save | WEB-06, DB-08 |
| Start missing and upgrade searches together | Share one start-to-start delay and rolling cap per instance, including forced and interactive searches | SCH-03 |
| Lose an ordinary command reply or receive an unreadable 2xx body | Charge one attempt, persist an unknown outcome and normal block, skip polling. Force still obeys the cap | SCH-12, DB-09 |
| Lose monitoring or change the assigned profile during selection | Recheck the movie or both episode and series. Record the change and skip the grab without advancing progress | CHK-11 |
| Verify pending searches | Rotate through bounded batches so failed reads cannot starve later IDs. On restart preserve the committed selection count and recompute triggered and verified counts from stored items | SCH-13–14 |
| Verify a completed import | Require a stable app, a clear queue and an import event for the same download at or after the command’s queue time | IMP-08–09 |
| Replay a manual confirmation | Consume a token once per review. Reject a replay even while the queue still shows the download | IMP-13 |
| Lose a discard reply | Guard import and discard for 600 seconds. Require fresh checks and confirmation after expiry | IMP-11–12 |

## Technical Context

| Concern | Planned approach |
|---|---|
| Runtime | Go version from `go.mod`, net/http, html/template, embed, context cancellation, timers and explicit per-instance synchronization |
| Database | PostgreSQL 17 baseline, pgx/v5 pool and versioned SQL. No SQLite driver or filesystem database |
| Other libraries | Go standard cryptography, x/crypto/bcrypt and x/text/unicode/norm. Pin modules and vendor browser assets with integrity and license records |
| Deployment | One non-root Linux service on port 8000, amd64 and arm64 container builds. Include CA certificates and zone data. No writable media volume |
| Scope | One operator, multiple instances. Sonarr v4 and Radarr v6 using API v3. Jobs, proposal concurrency, pagination, stream buffers and retention are bounded by the contracts |
| Operating limits | Default 25 actions per instance per rolling hour across both searches. Two concurrent import probes per app. Isolate slow log viewers with a 500-event queue each |
| Verification | Go table tests and race detector, httptest remotes, disposable PostgreSQL and browser tests on phone and desktop. No release action against real libraries in CI |

The implementation uses Go for the server, browser logic, fixtures and test
drivers. The browser code compiles to WebAssembly. A local loader starts the
matching Go runtime. Go tests drive Chromium through chromedp, including virtual
time for import polling. See the [acceptance record](../../tests/acceptance.md).

### Configuration and credentials

- Require DATABASE_URL with a PostgreSQL connection string. Reject paths, missing
  configuration and unusable connections before work starts. Redact the DSN.
  Provide a Compose example with a separate database volume and an external-DSN
  example. Use a dedicated database role and verified TLS for remote connections.
- Preserve TZ=Europe/Berlin, LOG_LEVEL=INFO, MAX_LOG_ENTRIES=10000,
  HISTORY_RETENTION_DAYS=365 (zero disables age retention), AUTH_USERNAME=admin,
  COOKIE_SECURE=false and FORWARDED_ALLOW_IPS=127.0.0.1. Validate bounds and zone.
  Expose the build version, default dev. The service name is Searcharr.
- Require AUTH_PASSWORD as plain text or a supported bcrypt hash. Reject missing,
  empty or malformed credentials before starting the HTTP server or scheduler.
  Never generate a fallback password or print credentials or hashes.
- Enforce [session deadlines](contracts/http.md#access-and-sessions) on the server.
  Sessions last eight hours without sliding renewal. A remember token can restore
  a session within its original 30 days. Expiry or revocation closes live streams.
- Encrypt API keys using authenticated encryption with a fresh nonce per write
  (AES-256-GCM). Use independent signing and encryption keys. With SECRET_KEY,
  derive separate keys and a verification value via HKDF-SHA256 with distinct labels.
  Otherwise persist generated random keys in app_settings. In this mode a database
  backup also contains the decryption key. Protect backups accordingly.
- When SECRET_KEY is first supplied to a database using stored keys, re-encrypt every
  key atomically, record the source and verifier and remove stored keys. Invalidate
  previous sessions. Fail closed if the configured secret subsequently changes or
  disappears. Keep external secrets and pre-transition backups under separate controls.

### Startup, shutdown and failure behavior

1. Validate configuration, connect, acquire ownership, migrate and verify keys. Recover interrupted runs,
   perform housekeeping and start enabled agents. Start serving only after initialization.
2. Use a single active process per database and stop the old process before replacement.
   Hold a dedicated PostgreSQL advisory lock for the service lifetime to reject an
   accidental second start. Monitor that session. On loss stop scheduling, reject new
   mutations, cancel work, drain and exit. This guard cannot fence an already-sent request.
3. Do not issue upstream writes while storage is known unavailable. Return 503 for
   unavailable operations and [readiness](contracts/http.md#readiness). Keep liveness
   independent of PostgreSQL. Recover unsaved results before resuming affected
   searches. A disconnected writer may need operator review.
4. On shutdown stop accepting actions, wake stream subscribers, cancel jobs and delays,
   let in-flight requests settle within their configured deadlines, flush bookkeeping,
   then release database ownership. Allow sufficient termination grace for release
   searches up to 600 seconds. Proxy timeouts must accommodate import probes, slot
   waits and command submission. Disable response buffering on live streams.

### Restart limits and cutover

Restart resets rate windows, action spacing, verification cursors, manual command tracking,
confirmation tokens, both ten-minute action guards and in-memory repair buffers.
Submitted native commands with IDs and committed search blocks survive. Searcharr cannot
atomically commit to PostgreSQL and a remote app. A crash in between can cause a
repeated search. Inspect the remote queue and commands before retrying unresolved
work. Do not promise exactly-once delivery.

Start fresh. No automated SQLite import is planned. Preserve the old database and its
secret for rollback. Re-enter connections disabled. Test connectivity, then stop
Missingarr before enabling overlapping work. Review outstanding commands, set conservative
limits, preview release checks and inspect differences before active grabs. Preview
still contacts indexers. Existing blocks and retry history will be absent. To roll
back, stop Searcharr, reconcile remote effects and restart the original installation.
Restoring a database cannot undo remote file movement or deletion.

For a failed schema upgrade, leave the service stopped, verify the transaction
rolled back and run the previous build against its compatible schema. If a committed
change needs reversal, restore the matching backup and key material, then reconcile
upstream work before enabling jobs.

## Constitution Check

| Gate | Before design | After design |
|---|---|---|
| Behavior | Pin reference and map stories | [Evidence and differences](research.md) and the acceptance cases above |
| Operator control | Explicit manual actions only | Fresh targets and proposals, no automatic replay of ambiguous writes |
| Privacy | Mask keys and limit trust | [Access contract](contracts/http.md), WEB-01, WEB-05 and DB-06 |
| Progress | PostgreSQL transaction boundaries | [Data model](data-model.md), DB-01–09 and disclosed crash window |
| Offline tests | Controlled remotes and real database | [Validation guide](quickstart.md) and per-story test tasks |

All five gates pass before research and after design. Implementation evidence is still required.

## Project Structure

### Documentation

[Spec](spec.md) → [decisions](research.md) → [data model](data-model.md) and
[HTTP](contracts/http.md), [scheduling](contracts/scheduling.md),
[release checks](contracts/checked-search.md), [imports](contracts/imports.md)
→ [validation](quickstart.md) → [tasks](tasks.md).

### Proposed source tree

```text
cmd/searcharr/        startup and shutdown
internal/store/       PostgreSQL queries and migrations/
internal/arr/         API v3 client and wire data
internal/search/      scheduler, eligibility, commands and verification
internal/checked/     pure matching rules and checked runner
internal/imports/     queue, evaluation and operator actions
internal/web/         sessions, handlers, templates/ and static/
tests/                fakearr/, integration/, browser/ and testdata/
```

Keep rules independent of HTTP and SQL. Share the same client and matching rules
between search and import where the contracts agree. Place unit tests beside the code.

## Complexity Tracking

No exceptions to the [constitution](../../.specify/memory/constitution.md).
The planned versions, driver, single-process guard and fresh-install boundary are
design choices for this port.
