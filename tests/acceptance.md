# Searcharr acceptance run · 2026-12-23

Go 1.26.11 on Linux amd64, PostgreSQL 17.12, Chromium 156.0.8078.79 and
chromedp v0.24.8. [Go fixtures](fakearr/server.go) simulate Sonarr v4 and Radarr
v6 over API v3. All app endpoints, downloads, usernames and secrets were synthetic.
Each database test created and removed a private schema in a dedicated test database.

Follow the [quickstart](../specs/001-automate-media-search/quickstart.md) to repeat.
The local run used a loopback PostgreSQL container and separate databases for test,
clean start and restore. The browser tests used temporary profiles and random ports.
The final `go test -race -count=1 ./...` run passed 55 top-level tests and 30
subtests. Go module verification, both vet targets, the native build and Compose
validation passed.

## Story results and normalized traces

Counts below refer to separate fixtures. Requests omit hosts, authentication,
confirmation tokens and paths to files.

| Story | Observed checks |
|---|---|
| US1 · access and connections | Two signed-in browsers lost access after global logout. Server checks accepted sessions immediately before 8 hours and rejected them at expiry. Remember restoration stopped at 30 days. Racing creates and edits each returned one success and one 409. A move during selection sent the next command only to the replacement host. Reflected credentials in a status reply produced a generic 502. Both docs routes required login. |
| US2 · scheduling and progress | A second start of the same job returned 409. Competing jobs with one slot sent one command. The spacing test was still waiting at 1.999 s and proceeded at 2 s. A failed selection write led to zero searches. Three verification passes settled 70 commands behind 50 persistent failures. Two recovery passes preserved wanted counts of zero or five and the same terminal states. |
| US3 · history and activity | Literal percent and underscore filters each matched one row. Clearing history kept the open run. Progress reset removed its pause. Of 502 activity writes, a stalled viewer held at most 500 events and a fast viewer received all 502. Streams closed on expiry and revocation. |
| US4 · release decisions | Two forced previews of the same round issued one release query and zero grabs. The first approved release targeted another movie. Searcharr selected the second and marked the third unchecked. Active selection sent one grab. Lost and refused replies each produced one attempt. A changed queue, file, monitoring flag or profile produced zero grabs. The indexer outage fixture paused for six hours and a later clean miss expired at seven days. |
| US5 · import and discard | Browser cancellation sent zero writes. One confirmed import sent one command despite a lost response. Each successful action invalidated both reviewed tokens. Replays returned 409. For each dropped reply, both actions failed at 599 seconds. A fresh review allowed one new attempt at 600 seconds. A partial queue count remained marked incomplete. Reload and navigation held the proposal peak at two. |

| Trace | Result |
|---|---|
| `POST /api/v3/command` → lost response | One observed POST before restart. One unknown item, one block. A normal run after restart and history clear sent zero more. Explicit force after restart sent one more. |
| `GET /api/v3/command/53` after a confirmed move, restart and history clear | Zero requests to the old host. One check on the new host using its replacement key. The item completed. |
| `GET /api/v3/release?movieId=1` → `POST /api/v3/release` | Active fixture selected GUID `right`. The dropped reply produced `grab_uncertain`. Preview and stale-target cases made no POST. |
| `DELETE /api/v3/queue/7` → lost response | HTTP 502 and `uncertain`. No automatic retry. Both guarded actions returned 409. |
| `GET /api/v3/command/10` → completed | A visible queue row returned `confirming` at 99 s and `unconfirmed` at 100 s. Once clear, unrelated, early or malformed events returned `unknown`. Matching history at the same instant in another offset returned `imported`. |

## PostgreSQL and recovery

| Case | Evidence |
|---|---|
| DB-01 | The clean packaged startup installed five migrations. A conflicting table rolled back test migration changes and left the original table intact. |
| DB-02 | Forced failures after decision and item inserts left zero rows in all three tables. The successful retry produced one joined decision, item and block. |
| DB-03 | Verification failed an older command after a new submission for the same target. The newer item retained ownership. |
| DB-04 | A snapshot returned 250 decisions during a round reset and retention purge. A fresh query returned zero. HTTP history clearing preserved pending work and detached retained references. |
| DB-05 | Reopening the application database connection across the Chicago repeated hour preserved a block at 3,599 seconds and removed it at 3,600. Both local 01:30 instants fell inside quiet hours. |
| DB-06 | A corrupt encrypted key prevented adoption and retained previous ciphertext. Successful adoption changed ciphertext. Absent and wrong external secrets then failed startup. |
| DB-07 | The read-only amd64 container ran as 65532. Missing credentials and a competing owner each failed startup. With the settings table temporarily renamed, readiness and a login mutation returned 503. Restoring the table restored 200. Terminating the lock session exited the service with code 1. |
| DB-08 | Duplicate destination races and a disabled connection were tested. A pending command survived a move and restart. |
| DB-09 | A failed progress insert rolled back the matching item. Repair recorded the dropped reply without another submission. Clearing history after restart preserved the ownerless block. A separate lost COMMIT acknowledgement did not create a duplicate. |

The clean instance returned 200 for readiness and 401 for anonymous management.
After ownership loss, `pg_dump -Fc` and `pg_restore --exit-on-error` reproduced
the database in a different empty database. The packaged service started against
the restored copy with the same secret and returned 200. The final image served
`application/wasm` with a content validator. A conditional request returned 304
in the Go test. Both Linux images built and reported the expected non-root user.

## Browser and release scope

The [390 × 844](screenshots/history-390x844.png) and
[1280 × 800](screenshots/history-1280x800.png) runs exercised connection
management, force controls, History pagination, Progressed, Logs, Help, preview
filters and import review. Screenshots show the first two of three synthetic
items. The desktop edit test initially clicked while the dashboard was updating.
It now waits for the countdown before clicking.

Browser behavior and tests are written in Go. The UI uses WebAssembly, Go's
matching runtime and a three-line JavaScript loader. A Go fixture checks the
canonical profile payload against the [pinned reference rules](https://github.com/gomaaz/missingarr/blob/36faefc1255cb16a5b10399dea0de5c526ccca07/backend/checked_search/fingerprint.py).
The suite groups contract cases across unit, database, HTTP and browser tests.
It does not establish exhaustive parity with the historical application.
Guard boundaries used a controlled server clock. Chromium virtual time drove the
120-second polling deadline while real HTTP responses came from the fixtures.
A still-running command led to queue guidance and exactly one submission.
Arm64 was cross-built and inspected only.
GitHub-hosted CI and cutover to live media apps were outside the local run.
