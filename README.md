# <img src="internal/web/static/logo.svg" width="36" height="36" alt="" align="middle"> Searcharr

Searcharr schedules missing and upgrade searches across Sonarr v4 and Radarr v6,
reviews releases before a grab, and lets one operator resolve blocked imports.
PostgreSQL 17 holds settings, history, progress and decisions.

## Install a release

Pick a version on [GitHub Releases](https://github.com/cornfeedhobo/searcharr/releases).
Download all four files into a new directory. For example, on Linux with
GitHub CLI, use the numeric version without the leading `v` below.

```sh
set -eu
V=1.2.3
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64) arch=arm64 ;;
  *) exit 1 ;;
esac
gh release download "v$V" -R cornfeedhobo/searcharr \
  -p "searcharr-$V-linux-amd64" -p "searcharr-$V-linux-arm64" \
  -p "searcharr-$V.tgz" -p SHA256SUMS
sha256sum "searcharr-$V-linux-amd64" "searcharr-$V-linux-arm64" "searcharr-$V.tgz" | cmp - SHA256SUMS
sha256sum -c SHA256SUMS
chmod 0755 "searcharr-$V-linux-$arch"
"./searcharr-$V-linux-$arch" --version
install -Dm755 "searcharr-$V-linux-$arch" "$HOME/.local/bin/searcharr"
image=ghcr.io/cornfeedhobo/searcharr:$V
docker run --rm "$image" --version
```

Check the reported version and full commit against the tag before supplying
credentials. Use the [standalone settings](#run-from-source) with PostgreSQL 17.
For the image, pass a private environment file with `DATABASE_URL` and
`AUTH_PASSWORD`, plus any external `SECRET_KEY`. If a proxy handles login,
see [Reverse proxies](#reverse-proxies) to disable built-in authentication.

```sh
docker run --env-file /private/searcharr.env --read-only --cap-drop ALL \
  --security-opt no-new-privileges --stop-timeout 660 --restart unless-stopped \
  -p 127.0.0.1:8000:8000 "$image"
```

Build locally with `make build` and check `bin/searcharr --version`. The default
is `searcharr dev (commit unknown)`. Use `make build VERSION=1.2.3 REVISION="$commit"`
or pass both as Docker build arguments. `make candidate` uses a Buildx container
builder to export and verify both platforms under `dist/candidate`.

Install the chart from `oci://ghcr.io/cornfeedhobo/searcharr/helm`, the
[Helm repository](https://cornfeedhobo.github.io/searcharr/) or the tarball on
[GitHub Releases](https://github.com/cornfeedhobo/searcharr/releases).
The [chart guide](deploy/helm/README.md) covers installation and checksum verification.

## Publishing and recovery

A successful push to `main` publishes `ghcr.io/cornfeedhobo/searcharr:sha-<full-commit>`.
Only the current validated tip can promote its digest to `latest`. CI serializes
writers and checks the tip before and after promotion. If it moves mid-write,
the next validated main run reconciles the alias.

Review `.github/release-notes.md` for configuration and search eligibility
changes before creating an immutable tag such as `v1.2.3`. Use three numeric
components without leading zeros or suffixes. CI publishes image tags `1.2.3`
and `v1.2.3`, the OCI chart, GitHub release and Pages catalog. This leaves the
development alias unchanged. Ordinary manual runs, pull requests and other
branches only validate. Moved or malformed release tags fail.

If publication is interrupted, inspect the job summary and logs for pending
destinations. Rerun failed jobs on the original Actions run within 30 days.
CI verifies the original artifact identity and staged hashes, checks destinations
again and fills gaps. Stop on conflicts or missing recovery inputs. Recover the
original files and recorded digests if expired. Never overwrite release assets,
retag an existing version or assume a rebuild is identical. Use a new version
for changed contents. For a Pages-only failure, dispatch **Helm catalog** on
main. This only reads completed releases and packages and refreshes Pages.

### Repository owner checklist

- Protect `main` and restrict release tag creation to maintainers. Block tag moves and deletion.
- Confirm Linux AMD64 and ARM64 runner availability, with Docker, Chromium and permission to run kind. Allow at least 31 days of artifact retention.
- Allow Actions to read artifacts, generate notes, create releases and publish the GHCR image and chart. Limit write grants to the relevant jobs.
- Select GitHub Actions as the Pages source. Allow the `github-pages` environment to deploy trusted release tags and manual refreshes from main.
- After first publication, check the visibility and pull permissions of both `ghcr.io/cornfeedhobo/searcharr` and `ghcr.io/cornfeedhobo/searcharr/helm`. For public installs test anonymous pulls. For private installs authenticate Docker and Helm to `ghcr.io` with package read access and supply a namespace-local image pull Secret.

## Move an existing Compose installation

The root Compose files moved to `deploy/compose`. Before changing checkouts,
use the original project and environment options to identify the running
database. Keep the old definition, image and private environment file
(including any external key) outside the checkout.

```bash
export OLD_DB_ID=$(docker compose ps -q db)
export PRIVATE_ENV=/private/searcharr.env
project=$(docker inspect -f '{{ index .Config.Labels "com.docker.compose.project" }}' "$OLD_DB_ID")
umask 077
docker compose exec -T db pg_dump -U searcharr -Fc searcharr > /private/before.dump
```

From the new checkout, remove any shell variables overriding the file.
Run this check with the **same** Compose file list as startup, including
any overrides. Stop on any failure. Printing the full config exposes secrets.

```bash
(
  set -euo pipefail
  project=$(docker inspect -f '{{ index .Config.Labels "com.docker.compose.project" }}' "${OLD_DB_ID:?}")
  volume=$(docker inspect -f '{{json .Mounts}}' "$OLD_DB_ID" |
    jq -er '[.[] | select(.Type == "volume" and .Destination == "/var/lib/postgresql/data")] |
      select(length == 1) | .[0].Name')
  test -n "$project" && test "$project" != '<no value>' || exit 1
  docker volume inspect "$volume" >/dev/null
  docker compose -p "$project" --env-file "${PRIVATE_ENV:?}" -f deploy/compose/compose.yaml \
    config --format json | jq -e --arg p "$project" --arg v "$volume" \
    '.name == $p and
     .volumes.data.name == $v and
     (
       [.services.db.volumes[] | select(.target == "/var/lib/postgresql/data")]
       | length == 1 and
         .[0].type == "volume" and
         .[0].source == "data" and
         .[0].read_only != true
     )' >/dev/null
)
```

Stop the old app with its original Compose invocation and wait for it to exit.
Take a final dump as above. Leave the database and its volume in place.
With the same shell variables, start the replacement from the new checkout.

```bash
docker compose -p "$project" --env-file "$PRIVATE_ENV" -f deploy/compose/compose.yaml up --build --wait
curl -fsS http://127.0.0.1:8000/api/health
```

Check the saved connections and progress, then verify only one scheduler owns
the database. Never use `down -v` to move the installation. To revert, stop
the replacement before starting the saved definition with the original
project, compatible database and matching key. See [recovery](#cutover-and-rollback).

## Start with Compose

For a fresh installation, `cd deploy/compose`. Copy `.env.example` to `.env` and restrict it to the service owner. Set
`AUTH_PASSWORD` and `POSTGRES_PASSWORD` to different random values. You can omit
`AUTH_PASSWORD` [behind an authenticating proxy](#reverse-proxies) with
`AUTH_DISABLED=true`. Use a URL-safe database password. Set a persistent
`SECRET_KEY` before the first start if you keep secrets outside PostgreSQL.

```sh
docker compose up --build --wait
curl --fail http://127.0.0.1:8000/api/health
```

Open [Searcharr](http://127.0.0.1:8000/) as `admin`. Add each library disabled,
include its URL base if it has one, save and test the connection. Enable scheduling
when ready. The service runs as UID 65532 with a read-only root filesystem. Compose
stores PostgreSQL in the `data` volume. The service needs no media mount.

To use a published image instead, create `published.yaml` beside the Compose file.

```yaml
services:
  searcharr:
    image: ghcr.io/cornfeedhobo/searcharr:1.2.3
```

```sh
docker compose -f compose.yaml -f published.yaml pull searcharr
docker compose -f compose.yaml -f published.yaml up --no-build --wait
```

Compose health uses `/searcharr --healthcheck`, a two-second local HTTP
probe independent of storage. Check `/api/health` for database readiness.

## Kubernetes

Provide an existing PostgreSQL database and a namespace-local Secret named
`searcharr` as described in the [Helm guide](deploy/helm/README.md).
Run one deployment per database. Take a PostgreSQL backup before switching
methods and stop the previous owner first. Use the default namespace for
the base. To deploy a local image instead, load `searcharr:local` on the
nodes, create the Secret in `searcharr-demo` and use `deploy/overlays/local`
in place of `deploy/kustomize`.

```sh
kubectl apply -k deploy/kustomize
kubectl rollout status deployment/searcharr --timeout=16m
kubectl port-forward service/searcharr 8000:8000
```

Use `curl -fsS http://127.0.0.1:8000/api/health` in another terminal. For Helm
use `helm upgrade --install searcharr deploy/helm --wait --timeout 16m`
instead of applying the base. To pin an image in a Kustomize overlay set
`images[].name` to `ghcr.io/cornfeedhobo/searcharr` and set
`digest: sha256:…` in that entry. For a private image add a Deployment patch
with `spec.template.spec.imagePullSecrets: [{name: ghcr}]`.

## Run from source

Use the Go version in `.go-version`. The UI uses Go compiled to WebAssembly.
Generate it before building and after browser source changes. The Go toolchain's
runtime and a small loader start it locally. No separate frontend build system is required.

```sh
go mod download
go mod verify
go generate ./internal/web
go build -tags timetzdata -o searcharr ./cmd/searcharr
```

Set `DATABASE_URL` to a dedicated PostgreSQL database. Set `AUTH_PASSWORD` unless
you [disable built-in login](#reverse-proxies), then run `./searcharr`. See [.env.example](deploy/compose/.env.example)
for a remote DSN with verified TLS. The role must own the schema and be able
to apply migrations. Compose supplies its own internal DSN. The standalone
binary listens on port 8000 on all interfaces. Restrict direct access.

| Setting | Default and use |
| --- | --- |
| `AUTH_DISABLED` | `false`. Set to `true` only when a proxy protects the entire service. |
| `AUTH_USERNAME`, `AUTH_PASSWORD` | `admin` and a required password when built-in login is enabled. Plain text or a bcrypt hash with prefix `$2a$`, `$2b$` or `$2y$`. Bcrypt uses the first 72 bytes. Single-quote hashes in Compose env files. |
| `SECRET_KEY` | Optional high-entropy value. Keep it stable and back it up separately. |
| `COOKIE_SECURE` | `false` for local HTTP. Set `true` behind HTTPS. |
| `FORWARDED_ALLOW_IPS` | `127.0.0.1`. Comma-separated proxy IPs and CIDRs trusted for `X-Forwarded-For`. |
| `FORWARDED_ALLOW_TOKEN` | Unset. Shared proxy secret. When set with `AUTH_DISABLED=true`, Searcharr requires it on all requests except health probes. |
| `TZ` | `Europe/Berlin` for quiet hours. Browser timestamps use local time. |
| `LOG_LEVEL`, `MAX_LOG_ENTRIES` | `INFO` and 10,000 stored events. |
| `HISTORY_RETENTION_DAYS` | 365 days. Zero disables age-based pruning. Open work and current previews are protected. |

With built-in login, sessions last eight hours. Remember me can restore a session
for 30 days from login. Polling never renews either deadline. Sign out revokes
all devices. Browse
[/api/docs](http://127.0.0.1:8000/api/docs) or download
[/openapi.json](http://127.0.0.1:8000/openapi.json).

Without `SECRET_KEY`, PostgreSQL holds generated encryption and signing keys,
so a database backup also contains the means to decrypt API keys. Adding an
external secret re-encrypts stored keys in one transaction and revokes sessions.
A subsequent missing or different secret prevents startup.

## Reverse proxies

If Authentik handles login, protect every route and set `AUTH_DISABLED=true`.
Omit `AUTH_PASSWORD`. For Helm use `--set config.AUTH_DISABLED=true`. For
Kustomize patch the `AUTH_DISABLED` environment variable to `"true"` in your
overlay. Searcharr skips session cookies and ignores identity headers.

To block direct access, set `FORWARDED_ALLOW_TOKEN` to a random secret
(for example, `openssl rand -hex 32`). After authenticating the user, have the
proxy **overwrite** `X-Forwarded-Token` with that secret on every request.
Keep the token out of logs and browsers and protect the proxy-to-app connection.

With built-in login disabled and a token configured, Searcharr returns 403
for missing, incorrect or duplicate tokens, even from `FORWARDED_ALLOW_IPS`.
Only `HEAD /login` and `GET` or `HEAD /api/health` skip the check.
**If the token is unset or empty, anyone who can reach Searcharr has full access.**

Preserve `Host` including the port and disable buffering for
`/api/activity/stream`. Browser origin checks stay active in both modes.
For built-in login over HTTPS, set `COOKIE_SECURE=true`.

With built-in login enabled, the token only controls trust in `X-Forwarded-For`
for login rate limiting. Users still sign in. For per-client limits, have the
proxy overwrite `X-Forwarded-For` with the client IP it observes and either
send the token or list the proxy in `FORWARDED_ALLOW_IPS`.

## Operate safely

- Each app type and normalized URL can appear once, including disabled entries.
  Moving the same library requires a fresh key and confirmation. Its progress,
  pending searches and rate usage stay with it. Create a separate connection for
  another library or app type.
- Missing and upgrade jobs share 25 actions per rolling hour by default.
  A lost command reply uses a slot and blocks ordinary retries. Zero retry hours
  keeps the block until reset or a qualifying profile change. Force bypasses the
  ordinary block and quiet hours but still obeys the cap.
- Preview release checks with `dry_run` before enabling `active`. Preview queries
  indexers. Active checks skip a grab if the target enters the queue, its file
  changes, monitoring stops or the assigned profile changes. Compare choices on
  Pre-filter and export the filtered CSV.
- Review every file and target before confirming an import. Discard can delete
  client files. The server rechecks the queue and commands. A confirmation token
  is valid once for ten minutes and expires on connection edits or restart.
  Import also requires the reviewed proposal key. After an uncertain discard,
  both actions are blocked for ten minutes. Inspect the queue and review again.
  A completed import command still needs matching history evidence.

## Availability and recovery

Run one process per database with a dedicated PostgreSQL session for ownership.
Use `GET /api/health` for readiness and a process or TCP check for liveness.
A query outage returns 503 with `storage_unavailable` and refuses writes.
Readiness recovers after queries work again. Losing the ownership connection
shuts down the process. A media app outage affects its connection status only.

Allow at least five minutes plus network margin for import
requests, including the two-minute slot wait and two-minute probe. Allow eleven
minutes of termination grace for long release searches.

Committed progress and submitted search IDs survive restart. Rate windows,
spacing, verification cursors, unsaved results, manual command tracking,
confirmation tokens and both ten-minute guards are in memory. A crash between
sending a request and recording its outcome can lead to duplicate work. Check
the upstream queue, history and commands before retrying.

## Cutover and rollback

For an existing Searcharr deployment, keep the database and matching key.
Follow the [Compose move](#move-an-existing-compose-installation) if applicable.
For a first migration from Missingarr, follow these steps.

1. Back up the old database and secrets. Start with an empty PostgreSQL database.
   SQLite history and retry blocks are not imported.
2. Re-enter connections disabled. Verify connectivity, stop the old scheduler,
   reconcile pending work and set conservative limits before enabling searches.
3. To roll back, stop Searcharr, reconcile remote changes and restart the old
   installation with its original data. Restoring a database cannot reverse
   file deletion or movement.

### Searcharr upgrades

Before an upgrade, take a PostgreSQL backup (`pg_dump -Fc` with a private
connection profile, then `pg_restore --list` to inspect it) and keep the matching secret and
image. On migration failure, leave scheduling stopped and check `schema_versions`
for rollback. Use the previous build only on a compatible schema. For a
committed incompatible upgrade, restore the backup into a fresh database,
verify its secret and start the matching build there. Use
`pg_restore --exit-on-error --no-owner -d searcharr_restored backup.dump`
as the schema owner against an empty database and update the private DSN.

## Design and verification

Run `make test` and `make e2e` using the [deployment validation guide](specs/002-deployment-artifacts/quickstart.md).
See [deployment results and publication readiness](tests/release/acceptance.md).

See the [five user stories](specs/001-automate-media-search/spec.md) and
[Go test and recovery results](tests/acceptance.md). Tests use disposable
PostgreSQL schemas, simulated upstream apps and isolated Chrome profiles.

| Question | Document |
| --- | --- |
| How does Searcharr decide what to do? | [Decision trees](specs/001-automate-media-search/diagrams/README.md) |
| How will it run and how do we switch over? | [Implementation plan](specs/001-automate-media-search/plan.md) |
| What changes from Missingarr 0.13.0? | [Decisions and source map](specs/001-automate-media-search/research.md) |
| What must PostgreSQL preserve? | [Data model and failure tests](specs/001-automate-media-search/data-model.md) |
| What can the operator do? | [Web UI and HTTP API](specs/001-automate-media-search/contracts/http.md) |
| Which titles qualify and when? | [Scheduling and verification](specs/001-automate-media-search/contracts/scheduling.md) |
| Which releases pass? | [Checked search](specs/001-automate-media-search/contracts/checked-search.md) |
| When can a download be imported or discarded? | [Imports](specs/001-automate-media-search/contracts/imports.md) |
| How do we build and verify it? | [Tasks](specs/001-automate-media-search/tasks.md) · [Validation guide](specs/001-automate-media-search/quickstart.md) |

Spec Kit's [constitution](.specify/memory/constitution.md) applies to the project.

## License

Searcharr is licensed under the [MIT License](LICENSE). See the
[browser asset notices](internal/web/static/NOTICE) for third-party terms.
