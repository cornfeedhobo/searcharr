# Decisions and source evidence

Reference [gomaaz/missingarr at 36faefc](https://github.com/gomaaz/missingarr/tree/36faefc1255cb16a5b10399dea0de5c526ccca07),
VERSION 0.13.0. Paths starting with `backend/`, `tests/test_`, `templates/` and
`static/` in these design documents identify that snapshot. Source and regression
tests take precedence over shorthand in the README. This is a source review.

| Decision | Why | Alternative considered |
|---|---|---|
| Go service with embedded pages and assets | The UI mixes rendered pages, fragments, JSON, polling and an event stream. Retain the existing navigation and interactions. | A separate frontend build would duplicate routing and session integration. |
| PostgreSQL only, new database | Requested storage change. Preserve the meaning of the eight logical tables, with typed times, JSONB and transactional upserts. | Keeping SQLite at runtime would require two migration and concurrency paths. A historical importer would also need old keys and the original time zone. Defer it. |
| One active service | The rate window, cancellation, sent imports and failed-write buffers belong to one process. PostgreSQL alone cannot coordinate those external actions. | Multiple schedulers would require durable ownership, fencing and crash reconciliation. |
| Keep both secret sources | Preserve first-run behavior and one-way adoption of an external secret. Use Go's authenticated encryption for newly entered keys. Old cookies and ciphertext are outside the fresh-install contract. | Reusing the Python cookie and Fernet formats would only help with legacy data interchange. |
| Use absolute instants for stored times | Compare deadlines consistently across DST. Convert for local displays and quiet windows. | Copying local timestamp strings would make a repeated hour ambiguous. |
| Keep native and checked searches distinct | A command is verified later. A checked grab requires a fresh target and may have an uncertain result. | A common automatic retry policy could submit twice. |
| Port decisions using examples | Characterize Unicode normalization, lookaround-based token boundaries, SequenceMatcher scoring and canonical JSON with fixtures before translating them to Go. | Replacing those rules with generic fuzzy matching could select different media. |

## Decisions from the [clarifications](spec.md#clarifications)

| Decision | Rationale | Alternative considered |
|---|---|---|
| Keep the instance ID on a confirmed move. Replace the URL and key together | Existing progress and pending search commands still belong to that library | Recreating the connection loses continuity. Silent reassignment can mix unrelated IDs |
| Store the normalized URL and enforce [PostgreSQL uniqueness](https://www.postgresql.org/docs/17/ddl-constraints.html#DDL-CONSTRAINTS-UNIQUE-CONSTRAINTS) on type and URL | Concurrent saves compete for one destination even when disabled | A lookup before saving races. A constraint on enabled rows allows duplicate forced runs |
| Record a lost ordinary reply as terminal `unknown` and charge the attempt | The remote may have acted. The usual retry block survives restart and an operator can force a new run | Immediate retry risks duplication. Counting acceptance would overstate triggered searches |
| Recheck monitoring and profile assignment before an active grab | The file and queue can remain unchanged after an operator edit | Reusing the initial series or movie can approve an obsolete pick |
| Guard a lost discard for 600 seconds using a [monotonic deadline](https://pkg.go.dev/time#hdr-Monotonic_Clocks) | A delayed deletion can conflict with either action. A new import command cannot establish the outcome of a discard | Sharing the import guard's early release could allow premature action |

Radarr exposes monitoring and profile assignment on the [movie](https://raw.githubusercontent.com/Radarr/Radarr/v6.2.1.10461/src/Radarr.Api.V3/Movies/MovieResource.cs).
Sonarr exposes monitoring on the [episode](https://raw.githubusercontent.com/Sonarr/Sonarr/v4.0.20.3014/src/Sonarr.Api.V3/Episodes/EpisodeResource.cs)
and both fields on the [series](https://raw.githubusercontent.com/Sonarr/Sonarr/v4.0.20.3014/src/Sonarr.Api.V3/Series/SeriesResource.cs).
Use fresh reads of both Sonarr records.

Keep retries out of the mutation path. Omit idempotency headers that can enable
[Go transport retries](https://pkg.go.dev/net/http#Transport). Test lost replies by
having a simulated app record the request and abort the response. For local writes,
explicitly finish every [pgx transaction](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Pool.Begin)
even on cancellation. Reconcile a lost commit acknowledgement before retrying storage.

## Reference map

| Behavior | Source | Primary acceptance evidence |
|---|---|---|
| Sessions, redaction, configuration, UI | `backend/{auth,crypto,config,main}.py`, `backend/api/`, `backend/models/instance.py`, `templates/`, `static/js/app.js` | `tests/test_p4_*.py`, `test_p5_*.py`, `test_m1_mobile.py`, `scripts/mobile_check.py` |
| Timing, cache, selection, recovery | `backend/agents/`, `backend/skills/`, `backend/verification.py` | [SCH scenarios](contracts/scheduling.md), `test_verification.py` |
| Storage and housekeeping | `backend/database.py`, `backend/db/` | `test_database_regressions.py`, `test_p3_*.py`, `test_g2_*.py` |
| Additional release checks | `backend/checked_search/` | [CHK scenarios](contracts/checked-search.md), `test_g5_*.py` |
| Operator actions | `backend/imports/`, `backend/checked_search/import_check.py` | [IMP scenarios](contracts/imports.md), `tests/imports_fake_arr.py` |
| Packaging | `Dockerfile`, `docker-entrypoint.sh`, `docker-compose.yml`, `scripts/vendor_assets.py`, `.github/workflows/` | `test_p6_*.py`, `test_z_release.py` |

## Differences to test explicitly

- Require a configured administrator password so a generated credential never
  reaches startup logs. Use an absolute eight-hour session deadline so dashboard
  polling cannot extend a login. Remembered logins retain their original expiry.
- Share one monotonic start time per instance. Independent job timers could
  allow simultaneous searches even with a configured delay.
- Require a complete JSON object for a successful native command reply. An empty
  or truncated 2xx body can hide acceptance, so keep the normal retry block.
- Rotate through pending commands with a fixed upper bound per traversal. Poll
  failures leave check times unchanged, so ordering solely by check time can
  starve later commands. Recover triggered and verified counts from items.
  Persist the selected count separately before searching because a run can stop
  after processing only part of its selection.
- Check each import event against the download ID and command queue time.
  An older import or an unrelated event can appear in filtered history.
- Consume a single-use token at submission. Exclusivity alone ends before a
  successful write necessarily appears in the upstream queue. The token covers
  delayed replays without extending the ten-minute uncertainty guards.
- The project is named Searcharr. It starts with no instances, history, sessions or
  previous retry blocks. An operator can configure a disabled instance and test it.
- No database file, directory ownership sweep, SQLite startup repair or legacy local-time
  conversion. A PostgreSQL outage must be visible. There is no local fallback.
- Expose timestamps with an offset where consumed as instants. Keep local display
  precision and UTC import check times. Recheck clients that parse old unzoned strings.
- The UI and documented routes are the compatibility target. Preserve the authenticated
  API reference. Generated framework error text, identical HTML and old cookies are
  outside scope.
- One ambiguity in the README is resolved by `backend/skills/search_missing.py` and
  `tests/test_f5_anime.py`. The limit is one anime episode across a missing run.
  Season Packs also uses the density check. Neither option unconditionally sends packs.
- The private historical corpus in `test_g1_corpus.py` is absent. Record synthetic
  fixture results separately from any later corpus comparison.
