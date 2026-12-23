# Implementation Plan — Searcharr deployment artifacts

**Branch** `002-deployment-artifacts` · **Date** 2026-12-23 · [Spec](spec.md)

**Input** `specs/002-deployment-artifacts/spec.md`

## Summary

Build Searcharr once for Linux AMD64 and ARM64. Verify the exact executables
inside the images, then publish the tested outputs under the [specified names](spec.md#artifact-names-and-identity).
Package one Helm archive for GitHub Releases, GHCR and the indexed repository. Keep
development promotion separate from numbered releases.

Move Compose without changing the attached database. Give Kustomize and Helm
the same single-instance runtime contract. Preserve authentication, configuration,
database ownership and search behavior. Only the CLI flags and build identity
change in the running service.

## Technical Context

| Area | Decision |
| --- | --- |
| Language and version | Go as pinned in `go.mod` for service, browser WebAssembly, release logic and tests. Make and workflow YAML invoke standard tools. |
| Primary dependencies | Existing pgx/v5 and chromedp. Docker Buildx and BuildKit 0.13+ with multiple exporters, Compose, Helm 3, kubectl with Kustomize, kind, ORAS 1.x, GitHub Actions, GHCR, Releases and Pages. No new runtime dependency. |
| Storage | Existing PostgreSQL 17 and ownership session. Keep Compose volume `data`. External database for standalone and cluster installs. Immutable workflow artifacts retain recovery inputs. No schema change. |
| Testing | `make test` preserves generation, module verification, native and browser vet, `go test -race -count=1 ./...`, isolated Chrome, real PostgreSQL and fake media services. `make e2e` runs Go deployment and publication tests against disposable targets. |
| Target platform and type | One static Go web service with embedded UI. Linux AMD64 and ARM64 executables, multi-platform scratch image, Compose, Kustomize and Helm. |
| Performance goals | Fail unreachable health checks within three seconds. Allow 660 seconds for termination, 900 seconds for rollout progress and 16 minutes for rollout checks. |
| Constraints | No media mounts, cluster privileges, embedded credentials, implicit data migration or concurrent schedulers. Validate before publishing. Keep completed artifacts byte-identical when later writes fail. Preserve the previous site on catalog validation failure. |
| Scale and scope | One process per database, two CPU architectures, four release assets and an index retaining every released chart version. |

## Constitution Check

[Constitution 1.0.0](../../.specify/memory/constitution.md) · Both reviews pass.

| Principle | Before research | After design |
| --- | --- | --- |
| I. Preserve observable behavior | Pass. Packaging changes no eligibility, timing or selection rule. | Pass. A saved search command ID survives replacement for verification without repeat submission. [Probe behavior](contracts/deployment.md#process-and-probes) preserves readiness. Release notes state configuration and eligibility impact. |
| II. Keep the operator in control | Pass. Installation grants no media action. | Pass. Health checks start no workers. Replacement keeps existing recovery rules. Operators explicitly switch deployments and confirm all destructive actions. |
| III. Keep credentials private | Pass. Retain authenticated management and origin checks. | Pass. [Runtime inputs](contracts/deployment.md#shared-runtime) use private settings. Test missing inputs, redirects and redaction. Limit publication credentials by job. |
| IV. Protect progress | Pass. PostgreSQL remains the sole durable application store. | Pass. [Compose handoff](contracts/deployment.md#move-or-revert-an-existing-installation), stop-first upgrades, ownership exclusion and rollback protect committed records. Reconcile uncertain publication writes by digest. |
| V. Prove behavior offline | Pass. All scenarios admit synthetic fixtures. | Pass. [Validation](quickstart.md) uses fake Sonarr and Radarr, disposable PostgreSQL, browsers, kind, a registry and simulated publication endpoints. |

No exceptions. The reference supplies distribution conventions. Searcharr omits
controller resources, RBAC and authorization proxies. Its database stays operator
controlled on Kubernetes. The [research](research.md) records the differences in
image extraction, chart upload, recovery and licensing.

## Project Structure

### Documentation (this feature)

```text
specs/002-deployment-artifacts/
├── spec.md
├── checklists/requirements.md
├── plan.md
├── research.md
├── data-model.md
├── contracts/
│   ├── deployment.md
│   └── release.md
└── quickstart.md
```

### Source Code (repository root)

Planned additions and affected paths follow. The two root Compose files move
together. Update README and CI references in the same change.

```text
Makefile
Dockerfile
.dockerignore
.gitignore
README.md
cmd/searcharr/                 CLI flags, identity and Go tests
internal/web/                  existing asset generation and readiness tests
internal/release/              Go build-time command and policy tests
deploy/
├── compose/
│   ├── compose.yaml
│   └── .env.example
├── kustomize/                 kustomization, Deployment and Service
├── overlays/local/            namespace and image example
└── helm/
    ├── Chart.yaml
    ├── values.yaml
    ├── README.md
    └── templates/             helpers, Deployment, Service and NOTES.txt
.github/
├── workflows/ci.yml           existing checks, candidate builds and publication
├── workflows/helm-pages.yml   reusable catalog refresh and dedicated dispatch
├── helm/index.html            catalog landing page template
└── release-notes.md           reviewed operator impact for the tagged revision
tests/
├── deployment/                Go package, replacement and recovery checks
├── release/                   Go publication and catalog checks
├── browser/                   reuse isolated browser coverage
├── fakearr/                   reuse media fixtures
└── testdb/                    reuse dedicated database guard
```

**Structure decision** Keep the existing Go module and runtime entrypoint.
Use one internal Go command for event classification, artifact verification,
reconciliation and catalog rendering. Keep registry transfers and packaging in
standard tools. Exclude release tooling, generated host outputs, nested private
environment files and test data from the final image. Keep the matching Go asset
generator and notices available to the build.

## Implementation sequence and evidence

1. **Build and identify** · US1 · FR-001, FR-002, FR-003 · SC-001. Follow the
   [build contract](contracts/release.md#build-outputs). Run the generator on
   the host, then target each platform. Use a container-backed Buildx builder.
   Export the OCI archive and `linux_amd64/searcharr` and `linux_arm64/searcharr`
   together. Test each native candidate before it can be promoted.
2. **Deploy and recover** · US2 · FR-004, FR-005, FR-006, FR-007, FR-008,
   FR-009, FR-010 · SC-002. Apply the [deployment contract](contracts/deployment.md).
   Verify the original Compose project and effective writable database mount.
   Exercise fresh and replacement cluster installs, including [Helm naming collisions](contracts/deployment.md#kubernetes), and confirm no duplicate actions under ownership loss.
3. **Publish** · US3 · FR-011, FR-012, FR-013 · SC-003, SC-004. Pass immutable
   candidate IDs between read-only validation and guarded publication. Require
   both native jobs and integration checks. Use the [artifact lifecycle](data-model.md)
   and [write order](contracts/release.md#write-order-and-recovery) on retries.
   Serialize promotion and check the live main tip on both sides of the write.
   Restrict publishing to trusted refs and verify [owner prerequisites](#publication-readiness).
4. **Discover and install** · US4 · FR-014, FR-015 · SC-005. Build the
   [catalog](contracts/release.md#catalog) from verified downloads. Share its
   implementation across automatic and manual refresh. Keep archive links relative
   and deploy the exact privately tested site. A dedicated rebuild runs only
   the [catalog checks](contracts/release.md#catalog). Test two versions through
   all three channels. Update the main README for artifact verification, executable
   installation, local builds, all deployment choices, migration and rollback.
   Include checkout, OCI, tarball, indexed, local image and digest examples in the chart
   guide. Follow both guides from clean environments as the acceptance check.

## Publication readiness

Document these checks in `README.md` for the repository owner to perform before enabling publication.

- Main branch protection and restrictions on creating or moving release tags.
- Access to native AMD64 and ARM64 runners and artifact retention covering the rerun window.
- GHCR image and chart publication access, GitHub release permissions and Pages configured for workflow deployment.
- Intended visibility and pull access for each package as soon as it exists.

Use read-only checks. Record confirmed, missing and unverifiable settings plus
outstanding owner actions in `tests/release/acceptance.md`. For a package that
does not exist yet, record the first-publication check separately. Keep settings
changes and live writes outside the implementation run.

Phase 0 decisions are recorded in [research](research.md). Phase 1 ends with
the [validation guide](quickstart.md). Implementation and task generation follow
separately.
