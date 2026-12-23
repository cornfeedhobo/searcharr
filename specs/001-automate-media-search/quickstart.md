# Validation quickstart

Run these checks against disposable databases and simulated media apps only.
See the [recorded results](../../tests/acceptance.md).

## Local setup

Use the Go version in `go.mod` with race detector support, PostgreSQL 17, psql, createdb, OpenSSL, curl and Chrome or Chromium.
The example assumes local peer authentication and permission to create databases.
The integration harness must use a separate disposable database and simulated apps.

```sh
createdb searcharr_dev
createdb searcharr_test
export DATABASE_URL="postgresql:///searcharr_dev?host=/var/run/postgresql"
export TEST_DATABASE_URL="postgresql:///searcharr_test?host=/var/run/postgresql"
export AUTH_PASSWORD="$(openssl rand -hex 20)"
export SECRET_KEY="$(openssl rand -hex 32)"
export TZ=America/Chicago
go mod download
go mod verify
go generate ./internal/web
go vet ./...
GOOS=js GOARCH=wasm go vet ./cmd/browser
go test -race -count=1 ./...
go run ./cmd/searcharr
```

The shell supplies the required AUTH_PASSWORD for the admin login. Keep the same
credentials for restarts. Test missing, empty and malformed bcrypt credentials
separately. Each must fail before serving HTTP or scheduling work, with no secret
in either output stream. With the service running, check from another terminal.

```sh
curl --fail http://127.0.0.1:8000/api/health
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8000/api/instances
```

Expect the Searcharr version and status ok, followed by 401. Use
[readiness](contracts/http.md#readiness) independently of liveness. For DB-07,
interrupt application queries while preserving the ownership session. Check
`GET /api/health` for 503 with `storage_unavailable`, refused mutations and
recovery to 200. An offline media app alone leaves readiness at 200. Separately
drop the ownership session and expect shutdown. Open the dashboard.
Run the browser suite with its isolated fixtures and browser prerequisites as
documented in the [browser test guide](../../tests/browser/README.md).

## Acceptance sequence

Run the numbered cases in the [HTTP](contracts/http.md), [scheduling](contracts/scheduling.md),
[checked search](contracts/checked-search.md) and [imports](contracts/imports.md)
contracts and the [database checks](data-model.md). Use a controlled clock for
deadlines. For a lost reply, have the simulated app consume and record the complete
request, then close the connection before responding. Count writes at the app.

| Step | Exercise | Expected |
|---|---|---|
| 1 · US1 | Run WEB-01–02 and WEB-05–06 against fake Sonarr and Radarr. Test fixed session expiry, revocation, a move, disabled duplicates and restart | Only a confirmed move with a fresh key preserves the pending search at the new address. Duplicate saves fail. Keys stay masked and connection states separate. A second simultaneous process on the same database fails startup |
| 2 · US2 | Run SCH-01–14 with seeded order. Force an overdue search, race both jobs, test lost and malformed replies, poll 120 commands with 50 persistent failures and restart twice after submitting one of five selected titles | Check targets, shared cap, [two-second spacing](contracts/scheduling.md#shared-spacing) and cache ownership. The wanted count stays at five after restart. All 70 readable commands settle within three passes. Submitted native commands survive restart. Terminal items settle without polling. Lost or unreadable replies use one slot and block ordinary retries without polling. A valid empty JSON object counts as triggered without a block |
| 3 · US3 | Run WEB-03–04 with enough records for two pages. Clear history and reset one instance. Test slow viewers and stream closure on session expiry and logout | Totals, retained items and isolation match the contract. No clipped controls or blocked jobs |
| 4 · US4 | Run CHK-01–11. Change monitoring or profile assignment during selection and compare both current_round settings with CSV during a reset | No preview or stale grabs. Active picks exactly match expected targets. No repeated POST after lost reply. Stable export |
| 5 · US5 | Run IMP-01–13. Race actions, replay a token after success, lose each reply separately and check guards at 599 and 600 seconds with fresh tokens | One mutation per valid confirmation. Replays return 409 even with a stale queue. A lost discard blocks both actions until expiry. Require fresh checks and confirmation afterward. With a stable app and clear queue, only [matching history](contracts/imports.md#history-matching) at or after the command’s queue time confirms import |
| 6 · Recovery | Run DB-01–09 with real PostgreSQL, competing saves, injected failures and controlled restarts | One connection per destination. No half-written decisions, unwanted deletions, stale ownership or silent fallback. Counts match before and after recovery |

Use `go test -race -count=1 ./tests/integration/...` for a fresh integration run.
The harness must fail if the test database is absent or aliases the development
database. Browser tests must isolate their ports, database and remote stubs.

## Release evidence

Record fixture version, Go and PostgreSQL versions, suite results, normalized
request traces, redacted decision differences and browser screenshots at both
viewports. Resolve deviations before cutover. Follow [the plan](plan.md) for
backup, switch-over and rollback. Never test a discard against a real client.
