# Deployment acceptance · 2026-12-23

**Native AMD64 passed. Native ARM64 is pending.** The ARM64 binary and image passed
the startup suite under emulation. Complete T014 and T056 only after both native CI
jobs and the [quickstart](../../specs/002-deployment-artifacts/quickstart.md) pass
on an ARM64 host with the same candidate.

## Local evidence

These results and digests predate moving the container image to the root repository.

Linux AMD64, Go 1.26.11, Chromium 156.0.8078.79, PostgreSQL 17.12,
Docker 29.9.2-ce, Buildx 0.38.1, Compose 5.0.1, kubectl 1.36.3
(Kustomize 5.8.1), kind 0.33.0 with `kindest/node:v1.35.0`, Helm 3.19.0
and ORAS 1.3.0. Only temporary databases, local services, test credentials
and isolated clusters were used. No live release or catalog was published.

The commands below omit temporary paths and credentials. Use the quickstart
to provide the test DSN, builder and tools.

```sh
make test
go vet -tags=e2e ./tests/...
make build
env -i ./bin/searcharr --version
make build VERSION=1.2.3 REVISION=0123456789abcdef0123456789abcdef01234567
env -i ./bin/searcharr --version
make candidate
CANDIDATE="$PWD/dist/candidate" make e2e
GOOS=linux GOARCH=arm64 go test -tags=e2e -c -o "$work/arm64.test" ./tests/deployment
CANDIDATE="$PWD/dist/candidate" "$work/arm64.test" -test.run '^TestNativeBuild$'
```

The race suite, both vet targets, browser tests and isolated database tests passed.
The full AMD64 deployment and release suites passed. Focused reruns covered the
additional interruption and workflow retry tests. Shell examples were syntax
checked. Local actionlint 1.7.12 required a narrow exception for the
[workflow queue key](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency).
Hosted execution still needs confirmation.

| Story | Result |
|---|---|
| US1 · SC-001 | Both ELF targets, image labels, executable equality, offline identity and modified download rejection passed. Login, dashboard, time zone, trusted TLS and invalid certificate rejection passed on AMD64 and emulated ARM64. Native ARM64 remains open. |
| US2 · SC-002 | Fresh Compose build, original volume move and rollback, Kustomize replacement, Helm install and upgrade, external state retention, single ownership, restore with matching key and wrong-key refusal passed. Readiness recovered from a query outage without a restart. Loss of ownership triggered a restart. Authenticated image and chart pulls passed. Scans found no test secrets or borrowed license in the outputs. |
| US3 · SC-003 and SC-004 | Verified four files, matching registry tags, chart layer, release notes and immutable identities. Tested denied events, stale and advancing main, conflicts, missing state, retries after each of three registry writes, draft creation, four uploads and publication. All writes went to fixtures. |
| US4 · SC-003 and SC-005 | The local catalog listed 1.2.10 ahead of 1.2.9. Both versions installed from OCI and the indexed repository in kind. The running binaries reported the selected versions. The downloads matched release checksums. A corrupt release blocked a refresh and preserved the previous site. |

## Artifact SHA-256 values

The development candidate used `dev` and `unknown`. The release rehearsal used
the synthetic revision below and a separate empty output directory. These
digests identify this run only. Packaging timestamps and provenance can change.

```sh
export CANDIDATE="$work/example" VERSION=1.2.3 REVISION=0123456789abcdef0123456789abcdef01234567
make candidate
go run ./internal/release package
(cd "$CANDIDATE/files" && sha256sum -c SHA256SUMS)
```

```text
d4d513c826d012a61b368884ac264d971a011154bd8f9bf4927022b32ceedbda  dev image index
67932abe8d9863ba69253e1f4e6fa7bbdc0734edf7c3b2e4d7a7f5233d0ebdfc  dev linux/amd64
e602cfdda2364b52b28209cbbe6efbae756dc37e7d19deb6fe94f53139130e2f  dev linux/arm64
53544303b068f999af937f1ee470a6b5b0b0cda86e9515773af0478ab2190709  1.2.3 image index
21da3598af978dcd4db7663e1c10670a21c9d932b97d782d5c012f2139fad0f8  1.2.3 OCI chart manifest
b703e9450873e791240d6f9aa278689c1eed09020e7dd5881c2e5355ec5e4444  searcharr-1.2.3-linux-amd64
1ac0290c3665eb574372605dda81997ffa1745431faafbd9dc9cad3dada18bf7  searcharr-1.2.3-linux-arm64
aff447bfdcf31f9e80c9b86c415b6388094ff962adddb0f9f327e9a96306d201  searcharr-1.2.3.tgz
4de52f90e17358774848affc01338c0eb2676a9db316a6f3e322fac4130ba32a  SHA256SUMS
```

## Publication readiness

**Pending owner verification.** The read-only `gh api repos/cornfeedhobo/searcharr`
request returned HTTP 404. This does not establish whether the repository or
packages exist. The local checkout had no readable Git metadata. No remote
settings were changed.

| Status | Evidence or action |
|---|---|
| Confirmed locally | Workflows request native AMD64 and ARM64, retain candidate and state for 31 days and serialize writers. Main staging is read-only. Release staging requests contents write for [generated notes](https://docs.github.com/en/rest/releases/releases#generate-release-notes-content-for-a-release). Only the registry job requests package write. The catalog job reads releases without registry access. Only the Pages deployment uses Pages and identity token writes. |
| Missing locally | Native ARM64 hardware and evidence of a hosted CI run. |
| Unverified before enablement | The owner must confirm main protection, restricted creation of release tags, blocked tag moves and deletion, both native runners, at least 31 days of artifact retention, Actions access to artifacts, GHCR write access for the image and chart, release permissions, Pages workflow source and trusted environment rules. See the [owner checklist](../../README.md#repository-owner-checklist). |
| At first publication | Verify visibility and pull access for `ghcr.io/cornfeedhobo/searcharr` and `ghcr.io/cornfeedhobo/searcharr/helm`. Test anonymous pulls if public, or authorized pulls and denied anonymous access if private. Verify the deployed index and release downloads. |

## MIT license follow-up

The hashes above predate the license change. A fresh local build verified the
`MIT` image label and matching license text on AMD64 and ARM64. The packaged
Helm chart's `searcharr/LICENSE` matched the repository [LICENSE](../../LICENSE)
byte for byte.
