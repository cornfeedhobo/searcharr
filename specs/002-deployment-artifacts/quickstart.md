# Validate deployment artifacts

Run from the repository root on disposable Linux AMD64 and ARM64 hosts.
Keep loopback ports 8000 and 18000 free.

Use the Go version in `go.mod`, Make, a C compiler, Chromium, Docker with Compose
and `docker save --platform`, Buildx and BuildKit 0.13 or newer with a
multi-platform builder, Helm 3.19, kubectl with Kustomize, kind, ORAS 1.3,
jq and SHA-256 utilities. The registry fixture uses plain HTTP on loopback.
Cache tools, modules and fixture images first. Set `KIND_NODE_IMAGE` to
select a cached kind node image. Export `BUILDX_BUILDER` if the default
builder lacks multi-platform or multiple output support.
Keep production environment files, kubeconfig, registry tokens and media apps
out of the test environment.

## Build and application regression

Run the following in Bash. The subshell removes only its own PostgreSQL instance.

```bash
(
  set -eu
  db=$(docker run -d --rm -e POSTGRES_PASSWORD=synthetic -e POSTGRES_DB=searcharr_test \
    -p 127.0.0.1::5432 postgres:17-alpine)
  trap 'docker stop "$db" >/dev/null' EXIT
  port=$(docker port "$db" 5432/tcp | cut -d: -f2)
  timeout 60 bash -c 'until docker exec "$1" pg_isready -h 127.0.0.1 -U postgres -d searcharr_test >/dev/null; do sleep 1; done' _ "$db"
  export TEST_DATABASE_URL="postgres://postgres:synthetic@127.0.0.1:$port/searcharr_test?sslmode=disable"
  make test
  make build
  test "$(env -i ./bin/searcharr --version)" = 'searcharr dev (commit unknown)'
  make build VERSION=1.2.3 REVISION=0123456789abcdef0123456789abcdef01234567
  test "$(env -i ./bin/searcharr --version)" = 'searcharr 1.2.3 (commit 0123456789abcdef0123456789abcdef01234567)'
)
```

Expect module verification, asset generation, both vet targets, Go race tests,
browser and recovery tests to pass. With no listener, `--healthcheck` must
exit nonzero in under three seconds. The Go suite times an unresponsive server
too. No flag starts a scheduler or reads database configuration.

## Render the packages

```bash
(
  set -eu
  POSTGRES_PASSWORD=synthetic-db AUTH_PASSWORD=synthetic-login \
    docker compose --env-file /dev/null -f deploy/compose/compose.yaml config --quiet
  kubectl kustomize deploy/kustomize >/dev/null
  kubectl kustomize deploy/overlays/local >/dev/null
  helm lint --strict deploy/helm
  helm template searcharr deploy/helm --namespace 123
  helm template demo deploy/helm --set-string image.tag=ignored \
    --set-string "image.repository=example.invalid/searcharr@sha256:$(printf '%064d' 1)"
  if helm template bad.name deploy/helm >/dev/null 2>&1; then exit 1; fi
)
```

Check the [deployment contract](contracts/deployment.md#kubernetes) against
rendered workloads, selectors, security settings, namespace and image.
The second chart must use only the digest. The dotted name must fail.
The automated cases also cover missing passwords and Secret keys, duplicate
environment names, long names with a shared prefix, invalid overrides, two
releases in one namespace, private pulls, Service overrides and install notes.
Check the [naming examples](contracts/deployment.md#kubernetes), including both
pairs that join to `a-b-c`, and reject attempted adoption across releases.

## Compose move

Run this read-only comparison in a disposable copy of the original installation.
Set `OLD_DB_ID` from the original `docker compose ps -q db` before switching
files. Use `PRIVATE_ENV` for the absolute path of the saved private environment.
Clear conflicting exported settings. Include any startup overrides in the same
order in the comparison. Never print the expanded configuration.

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

A mismatch must stop the move before startup. Repeat with a custom project
and confirm that an unused declaration, a different volume, a bind mount, a
wrong destination or a read-only mount each fails even if `data` still exists.
Follow the [handoff procedure](contracts/deployment.md#move-or-revert-an-existing-installation)
only for a match. The automated fixture exercises both move and rollback.

## End-to-end checks

```bash
make e2e
```

This target runs Go integration tests against temporary Compose projects,
a dedicated kind cluster with its own kubeconfig, synthetic media services,
disposable PostgreSQL, a local registry, a simulated GitHub API and a private
HTTP chart repository. Use isolated client configuration and clean up only
fixture-owned resources. Missing prerequisites fail the validation job.
With no `CANDIDATE` variable, Make builds and verifies both architectures first.
To reuse a staged build, set `CANDIDATE` to its absolute directory and supply
the same `VERSION` and `REVISION` used for that build.

| Scenario | Expected evidence |
| --- | --- |
| US1 · SC-001 | Verify all three checksums with `sha256sum -c SHA256SUMS` in the fixture download directory. Corrupt each file separately and require failure before install. Check architecture, executable equality with image, version and labels, then sign in to both forms away from the checkout. Exercise a non-UTC zone, certificate validation and bundled UI with no external assets. |
| US2 · SC-002 | For each deployment method, save a connection, progress and a submitted search ID against a fake app. Replace the deployment. Verify records, one owner and no repeat submission. Test backup and restore with the correct key and refusal with the wrong key. Verify uninstall preserves external state. Scan outputs for synthetic secret markers. |
| US2 · failure cases | Confirm a competing start fails, readiness recovers after a query outage without a restart, media downtime leaves readiness intact and ownership loss causes a restart. Check that the health command ignores proxy settings and refuses redirects. |
| US3 · SC-003, SC-004 | Replay every [event](contracts/release.md#event-rules), including failed pre-publication gates, malformed and deleted refs. Compare inventories for denied writes. Advance main just before promotion, during the write and before an older rerun. Verify stale skips, post-write digest and tip checks and reconciliation by the next validated run. Interrupt each step, simulate a lost reply and resume. Refuse conflicting content and missing recovery bytes. |
| US4 · SC-003, SC-005 | Publish `1.2.9` and `1.2.10` locally. Rebuild the site, check numeric order, run Helm repo add, update and search with `--versions`, then pull and install each version from the release, OCI and the index in isolation. Compare all three archive downloads to the release checksum and check the selected image. Check that relative links resolve locally during staging and to the advertised URLs under the production base. Compare the tested and promoted files byte for byte. Remove or mislabel a chart and require the prior site to remain intact. |
| US4 · catalog recovery | Fail Pages after a release is published. Confirm the release and previous site remain usable. Run a trusted manual rebuild with read-only release access and no registry access. Run all [catalog checks](contracts/release.md#catalog) without rebuilding images or repeating the application, native executable or deployment suites. Verify only the site changes. |

Record redacted results for both platforms. Report [publication readiness](plan.md#publication-readiness)
separately from fixture results. Do not use a production release,
live Sonarr or Radarr, or a shared database as a test fixture.
